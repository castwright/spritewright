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

func TestPickSourceChatwrightByDefault(t *testing.T) {
	src, err := pickSource(sourceFlags{chatwright: "http://127.0.0.1:3131/events"}, env(nil), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	d, ok := src.(*source.Chatwright)
	if !ok || d.URL != "http://127.0.0.1:3131/events" {
		t.Fatalf("got %#v, want Chatwright on 3131", src)
	}
}

func TestPickSourceManagedByCastwright(t *testing.T) {
	tf := tokenFile(t, "tok123\n")
	src, err := pickSource(sourceFlags{chatwright: source.DefaultChatwrightURL},
		env(map[string]string{"CASTWRIGHT_API": "http://127.0.0.1:4466", "CASTWRIGHT_PLUGIN_TOKEN_FILE": tf}),
		"http://127.0.0.1:3232", nil)
	if err != nil {
		t.Fatal(err)
	}
	c, ok := src.(*source.Castwright)
	if !ok {
		t.Fatalf("got %T, want Castwright: Castwright wins over Chatwright", src)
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

// TestHelloAddress is what Castwright is told: the public address when there
// is one, and never the 0.0.0.0 it listens on.
func TestHelloAddress(t *testing.T) {
	for name, c := range map[string]struct{ args, want []string }{
		"public":          {[]string{"-addr", "127.0.0.1:0", "-public-url", "https://avatars.example.com/"}, []string{"https://avatars.example.com", "overlay at https://avatars.example.com/", "settings at http://127.0.0.1:"}},
		"every interface": {[]string{"-addr", "0.0.0.0:0"}, []string{"http://127.0.0.1:", "overlay at http://127.0.0.1:"}},
	} {
		t.Run(name, func(t *testing.T) {
			told := make(chan string, 1)
			engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c, err := websocket.Accept(w, r, nil)
				if err != nil {
					return
				}
				defer c.CloseNow()
				_, b, err := c.Read(r.Context())
				var hello struct {
					Params struct {
						BaseURL string `json:"base_url"`
					} `json:"params"`
				}
				if err != nil || json.Unmarshal(b, &hello) != nil {
					return
				}
				select {
				case told <- hello.Params.BaseURL:
				default:
				}
				_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"id":1,"result":{"api":"1"}}`))
				_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"event":"plugin.shutdown","data":{}}`))
				_, _, _ = c.Read(r.Context())
			}))
			defer engine.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			dir := t.TempDir()
			var out bytes.Buffer
			args := append(c.args, "-castwright", engine.URL, "-castwright-token-file", tokenFile(t, "tok"), "-config", filepath.Join(dir, "config.json"), "-db", filepath.Join(dir, "x.db"))
			if err := run(ctx, args, &out, io.Discard); err != nil {
				t.Fatal(err)
			}
			if got := <-told; !strings.HasPrefix(got, c.want[0]) {
				t.Errorf("base_url = %q, want %s", got, c.want[0])
			}
			for _, w := range c.want[1:] {
				if !strings.Contains(out.String(), w) {
					t.Errorf("log lacks %q:\n%s", w, out.String())
				}
			}
		})
	}
}
