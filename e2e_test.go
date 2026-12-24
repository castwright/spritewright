package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/wire"
	"github.com/coder/websocket"
)

// A chat line from Chatwright becomes a spawn and a bubble on /ws.
// The old -duplexchat flag does the same and says it's deprecated.
func TestChatToOverlay(t *testing.T) {
	for _, name := range []string{"-chatwright", "-duplexchat"} {
		t.Run(name, func(t *testing.T) {
			out := chatToOverlay(t, name)
			if warned := strings.Contains(out, "-duplexchat is deprecated"); warned != (name == "-duplexchat") {
				t.Errorf("deprecation notice = %v; log:\n%s", warned, out)
			}
		})
	}
}

func chatToOverlay(t *testing.T, feedFlag string) string {
	t.Helper()
	release := make(chan struct{})
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"hello\",\"history\":[],\"sources\":[{\"id\":\"tw1\",\"platform\":\"twitch\"}]}\n\n")
		w.(http.Flusher).Flush()
		select {
		case <-release: // the overlay is connected: now chat
		case <-r.Context().Done():
			return
		}
		_, _ = io.WriteString(w, `data: {"type":"msg","id":"tw:1","kind":"chat","author":{"name":"Solder_Fumes","color":"#1E90FF","roles":[],"key":"solder_fumes"},"parts":[{"t":"text","v":"that cap is cooked"}],"source":"tw1","platform":"twitch","channel":"x","ts":1700000000000}`+"\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer feed.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0", feedFlag, feed.URL + "/events"}, &out, io.Discard)
	}()
	url := waitURL(t, &out)

	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	next := func() wire.Command {
		t.Helper()
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("read: %v; log:\n%s", err, out.String())
			}
			var cmd wire.Command
			if err := json.Unmarshal(b, &cmd); err != nil {
				t.Fatal(err)
			}
			if cmd.Type != wire.TypeMove { // wandering may start any time
				return cmd
			}
		}
	}
	if snap := next(); snap.Type != wire.TypeSnapshot || len(snap.Avatars) != 0 {
		t.Fatalf("first = %+v", snap)
	}
	close(release)
	spawn := next()
	if spawn.Type != wire.TypeSpawn || spawn.Avatar.ID != "twitch:solder_fumes" || spawn.Avatar.Color != "#1E90FF" {
		t.Fatalf("spawn = %+v", spawn)
	}
	if say := next(); say.Type != wire.TypeSay || say.Parts[0].Text != "that cap is cooked" {
		t.Fatalf("say = %+v", say)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run = %v", err)
	}
	return out.String()
}

// Browsers open spare connections. One mustn't hold up quitting, or turn it
// into an error.
func TestQuitWithAnUnusedConnection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0", "-config", filepath.Join(dir, "config.json"), "-db", filepath.Join(dir, "viewers.db"), "-chatwright", "http://127.0.0.1:1/events"}, &out, io.Discard)
	}()
	url := waitURL(t, &out)
	c, err := net.Dial("tcp", strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	resp, err := http.Get(url) // answered after c is accepted, so the server knows c
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("run = %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Error("still running")
	}
}

// An emote in chat ends up in the effect the settings page's test button
// fires, on the /emotes socket. With no page open the button says so.
func TestChatEmoteToEffect(t *testing.T) {
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"hello\",\"history\":[],\"sources\":[{\"id\":\"tw1\",\"platform\":\"twitch\"}]}\n\n")
		_, _ = io.WriteString(w, `data: {"type":"msg","id":"tw:1","kind":"chat","author":{"name":"A","roles":[],"key":"a"},"parts":[{"t":"emote","url":"https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/2.0","alt":"Kappa"}],"source":"tw1","platform":"twitch","channel":"x","ts":1700000000000}`+"\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer feed.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-v", "-addr", "127.0.0.1:0", "-chatwright", feed.URL + "/events"}, &out, io.Discard)
	}()
	url := waitURL(t, &out)
	fire := func() int {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, "POST", url+"api/test/emotes", strings.NewReader(`{"preset":"rain","count":5}`))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Spritewright", "1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	if code := fire(); code != http.StatusConflict {
		t.Errorf("no page open = %d, want 409", code)
	}

	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"ws/emotes", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	read := func() wire.Command {
		t.Helper()
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v; log:\n%s", err, out.String())
		}
		var cmd wire.Command
		if err := json.Unmarshal(b, &cmd); err != nil {
			t.Fatal(err)
		}
		return cmd
	}
	if first := read(); first.Type != wire.TypeSnapshot {
		t.Fatalf("first = %+v", first)
	}
	// The chat line may still be on its way, so ask until its emote is in one.
	for {
		if code := fire(); code != http.StatusOK {
			t.Fatalf("test = %d", code)
		}
		cmd := read() // no avatar commands here: only the effect
		if cmd.Type != wire.TypeEmotes || cmd.Burst.Preset != emotes.Rain {
			t.Fatalf("got %+v", cmd)
		}
		if len(cmd.Burst.URLs) == 1 {
			if got := cmd.Burst.URLs[0]; got != "https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/3.0" {
				t.Fatalf("url = %s", got)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run = %v", err)
	}
}

// Swapping packs on the settings page changes an avatar that's already on
// screen, and !avatar's list with it.
func TestPacksApplyLive(t *testing.T) {
	dir := t.TempDir()
	copyDefaultPack(t, filepath.Join(dir, "packs", "extra"))
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{
			"-addr", "127.0.0.1:0", "-chatwright", "http://127.0.0.1:1/events", "-packs", filepath.Join(dir, "packs"),
			"-config", filepath.Join(dir, "config.json"), "-db", filepath.Join(dir, "v.db"),
		}, &out, io.Discard)
	}()
	url := waitURL(t, &out)

	send := func(method, path, body string) {
		t.Helper()
		r, _ := http.NewRequestWithContext(ctx, method, url+path, strings.NewReader(body))
		r.Header.Set("X-Spritewright", "1")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s %s = %d", method, path, resp.StatusCode)
		}
	}
	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	next := func(kind string) wire.Command {
		t.Helper()
		for {
			_, b, err := c.Read(ctx)
			if err != nil {
				t.Fatalf("waiting for %s: %v; log:\n%s", kind, err, out.String())
			}
			var cmd wire.Command
			if err := json.Unmarshal(b, &cmd); err != nil {
				t.Fatal(err)
			}
			if cmd.Type == kind {
				return cmd
			}
		}
	}
	next(wire.TypeSnapshot)
	send("POST", "api/test", `{"kind":"chat"}`)
	if a := next(wire.TypeSpawn).Avatar; a.Pack != "default" {
		t.Fatalf("a new install spawned %+v", a)
	}
	s := settings.Defaults()
	s.Avatars.Packs = []string{"extra"}
	b, _ := json.Marshal(s)
	send("PUT", "api/settings", string(b))
	if a := next(wire.TypeUpdate).Avatar; a.Pack != "extra" {
		t.Fatalf("after turning default off = %+v", a)
	}
	cancel()
	<-done
}
