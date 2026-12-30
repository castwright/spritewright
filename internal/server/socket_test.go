package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castwright/spritewright/internal/wire"
	"github.com/coder/websocket"
)

func dial(t *testing.T, srv *httptest.Server) (*websocket.Conn, context.Context) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.CloseNow() })
	return c, ctx
}

func read(ctx context.Context, t *testing.T, c *websocket.Conn) wire.Command {
	t.Helper()
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var cmd wire.Command
	if err := json.Unmarshal(b, &cmd); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return cmd
}

func waitClients(t *testing.T, h *Hub, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); h.Clients() != n; {
		if time.Now().After(deadline) {
			t.Fatalf("Clients = %d, want %d", h.Clients(), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSocketSnapshotThenBroadcasts(t *testing.T) {
	live := []wire.Avatar{{ID: "twitch:a", Name: "A", X: 100, Facing: 1, State: wire.StateIdle}}
	hub := NewHub(func() []wire.Avatar { return live })
	hub.Build = "b1"
	srv := httptest.NewServer(New(fstest.MapFS{}, hub))
	defer srv.Close()

	c, ctx := dial(t, srv)
	snap := read(ctx, t, c)
	if snap.Type != wire.TypeSnapshot || snap.Build != "b1" || len(snap.Avatars) != 1 || snap.Avatars[0].ID != "twitch:a" {
		t.Fatalf("first command = %+v, want the snapshot", snap)
	}
	waitClients(t, hub, 1)

	hub.Broadcast(wire.Command{Type: wire.TypeMove, ID: "twitch:a", State: wire.StateWalk, X: 300, Speed: 40})
	hub.Broadcast(wire.Command{Type: wire.TypeDespawn, ID: "twitch:a"})
	if m := read(ctx, t, c); m.Type != wire.TypeMove || m.X != 300 || m.Speed != 40 {
		t.Fatalf("got %+v, want the move", m)
	}
	if d := read(ctx, t, c); d.Type != wire.TypeDespawn || d.ID != "twitch:a" {
		t.Fatalf("got %+v, want the despawn", d)
	}
}

func TestSocketEmptySnapshot(t *testing.T) {
	srv := httptest.NewServer(New(fstest.MapFS{}, NewHub(nil)))
	defer srv.Close()
	c, ctx := dial(t, srv)
	_, b, err := c.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"type":"snapshot"}` { // the overlay reads a missing list as none
		t.Fatalf("snapshot = %s", b)
	}
}

func TestSocketEveryPageGetsEveryCommand(t *testing.T) {
	hub := NewHub(nil)
	srv := httptest.NewServer(New(fstest.MapFS{}, hub))
	defer srv.Close()
	a, ctxA := dial(t, srv)
	b, ctxB := dial(t, srv)
	read(ctxA, t, a)
	read(ctxB, t, b)
	waitClients(t, hub, 2)

	hub.Broadcast(wire.Command{Type: wire.TypeAct, ID: "x", Name: "jump"})
	for _, p := range []struct {
		c   *websocket.Conn
		ctx context.Context
	}{{a, ctxA}, {b, ctxB}} {
		if got := read(p.ctx, t, p.c); got.Type != wire.TypeAct || got.Name != "jump" {
			t.Fatalf("got %+v", got)
		}
	}
}

func TestSocketPageLeaving(t *testing.T) {
	hub := NewHub(nil)
	srv := httptest.NewServer(New(fstest.MapFS{}, hub))
	defer srv.Close()
	c, ctx := dial(t, srv)
	read(ctx, t, c)
	waitClients(t, hub, 1)
	c.Close(websocket.StatusNormalClosure, "bye")
	waitClients(t, hub, 0)
}

func TestSocketRefusesOtherSites(t *testing.T) {
	srv := httptest.NewServer(New(fstest.MapFS{}, NewHub(nil)))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws",
		&websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://evil.example"}}})
	if err == nil {
		t.Fatal("a page from another site connected")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("resp = %v, want 403", resp)
	}
}

func TestBroadcastCutsOffAFullPage(t *testing.T) {
	hub := NewHub(nil)
	slow := &client{out: make(chan []byte, 1), gone: make(chan struct{})}
	hub.clients[slow] = struct{}{}

	hub.Broadcast(wire.Command{Type: wire.TypeAct, ID: "1"})
	hub.Broadcast(wire.Command{Type: wire.TypeAct, ID: "2"}) // queue full
	select {
	case <-slow.gone:
	default:
		t.Fatal("full page wasn't cut off")
	}
	if hub.Clients() != 0 {
		t.Fatalf("Clients = %d, want 0", hub.Clients())
	}
	hub.Broadcast(wire.Command{Type: wire.TypeAct, ID: "3"}) // no panic on a gone page
}
