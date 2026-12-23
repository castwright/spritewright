package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
