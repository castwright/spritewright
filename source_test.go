package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/coder/websocket"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func tokenFile(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPickSourceDuplexchatByDefault(t *testing.T) {
	src, err := pickSource(sourceFlags{duplexchat: "http://127.0.0.1:3131/events"}, env(nil), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(*source.Duplexchat)
	if !ok || d.URL != "http://127.0.0.1:3131/events" {
		t.Fatalf("got %#v, want duplexchat on 3131", src)
	}
}

func TestPickSourceManagedByCastwright(t *testing.T) {
	tf := tokenFile(t, "tok123\n")
	src, err := pickSource(sourceFlags{duplexchat: source.DefaultDuplexchatURL},
		env(map[string]string{"CASTWRIGHT_API": "http://127.0.0.1:4466", "CASTWRIGHT_PLUGIN_TOKEN_FILE": tf}),
		"http://127.0.0.1:3232", nil)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := src.(*source.Castwright)
	if !ok {
		t.Fatalf("got %T, want Castwright: Castwright wins over duplexchat", src)
	}
	if c.API != "http://127.0.0.1:4466" || c.Token != "tok123" || c.BaseURL != "http://127.0.0.1:3232" {
		t.Fatalf("castwright = %+v", c)
	}
}

func TestPickSourceAttachedFlagsWin(t *testing.T) {
	tf := tokenFile(t, "flagtok")
	src, err := pickSource(sourceFlags{castwright: "http://10.0.0.1:4466", tokenFile: tf},
		env(map[string]string{"CASTWRIGHT_API": "http://127.0.0.1:4466"}), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if c := src.(*source.Castwright); c.API != "http://10.0.0.1:4466" || c.Token != "flagtok" {
		t.Fatalf("castwright = %+v", c)
	}
}

func TestPickSourceTokenErrors(t *testing.T) {
	for name, f := range map[string]sourceFlags{
		"no token file":    {castwright: "http://127.0.0.1:4466"},
		"missing file":     {castwright: "http://127.0.0.1:4466", tokenFile: filepath.Join(t.TempDir(), "nope")},
		"empty token file": {castwright: "http://127.0.0.1:4466", tokenFile: tokenFile(t, " \n")},
	} {
		if _, err := pickSource(f, env(nil), "", nil); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestPickSourceTokenNeverInError(t *testing.T) {
	// The error for a bad engine must not echo the token.
	tf := tokenFile(t, "supersecret")
	src, err := pickSource(sourceFlags{castwright: "http://127.0.0.1:4466", tokenFile: tf}, env(nil), "", nil)
	if err != nil || strings.Contains(src.Name(), "supersecret") {
		t.Fatalf("src = %v, err = %v", src, err)
	}
}

// TestRunExitsOnPluginShutdown runs the binary's run as an attached plugin
// against a fake engine that says hello and then shutdown.
func TestRunExitsOnPluginShutdown(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		if _, _, err := c.Read(ctx); err != nil { // plugin.hello
			return
		}
		ok, _ := json.Marshal(map[string]any{"id": 1, "result": map[string]any{"api": "1"}})
		_ = c.Write(ctx, websocket.MessageText, ok)
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"event":"chat.message","data":{"id":"m1","platform":"twitch","user":{"id":"a","display":"A"},"parts":[{"type":"text","text":"hi"}]}}`))
		_ = c.Write(ctx, websocket.MessageText, []byte(`{"event":"plugin.shutdown","data":{"reason":"engine-exit"}}`))
		_, _, _ = c.Read(ctx)
	}))
	defer engine.Close()

	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	args := []string{"-addr", "127.0.0.1:0", "-castwright", engine.URL, "-castwright-token-file", tokenFile(t, "tok"), "-v"}
	if err := run(ctx, args, &out, io.Discard); err != nil {
		t.Fatalf("run = %v, want nil after plugin.shutdown", err)
	}
	if ctx.Err() != nil {
		t.Fatal("run only stopped at the test timeout")
	}
	for _, want := range []string{"reading events from castwright", "chat twitch:a (A): 1 parts"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}
