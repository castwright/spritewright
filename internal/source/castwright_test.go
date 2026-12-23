package source

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeEngine is a Castwright engine that checks the plugin's hello and then
// runs script on the connection.
type fakeEngine struct {
	t      *testing.T
	token  string
	conns  atomic.Int32
	script func(n int32, ctx context.Context, c *websocket.Conn)
	hellos chan map[string]any
}

func (e *fakeEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/ws" || r.URL.Query().Get("messages") != "1" {
		http.Error(w, "want /ws?messages=1, got "+r.URL.String(), http.StatusBadRequest)
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+e.token {
		http.Error(w, "bad token", http.StatusForbidden)
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer c.CloseNow()
	n := e.conns.Add(1)
	ctx := r.Context()

	_, b, err := c.Read(ctx)
	if err != nil {
		return
	}
	var req struct {
		ID     int            `json:"id"`
		Method string         `json:"method"`
		Params map[string]any `json:"params"`
	}
	if json.Unmarshal(b, &req) != nil || req.Method != "plugin.hello" {
		e.t.Errorf("first frame isn't plugin.hello: %s", b)
		return
	}
	if e.hellos != nil {
		e.hellos <- req.Params
	}
	e.script(n, ctx, c)
}

func send(ctx context.Context, c *websocket.Conn, s string) {
	_ = c.Write(ctx, websocket.MessageText, []byte(s))
}

const helloOK = `{"id":1,"result":{"api":"1","api_versions":["1"],"engine":{"version":"0.2.0"},"granted":["chat:read","events:read","sources:provide"],"providing":[]}}`

func fixtureLines(t *testing.T, name string) []string {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if sc.Text() != "" {
			lines = append(lines, sc.Text())
		}
	}
	return lines
}

type collector struct {
	mu  sync.Mutex
	evs []Event
}

func (c *collector) add(e Event) { c.mu.Lock(); c.evs = append(c.evs, e); c.mu.Unlock() }
func (c *collector) all() []Event {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]Event(nil), c.evs...)
}

func TestCastwrightSession(t *testing.T) {
	lines := fixtureLines(t, "castwright-session.jsonl")
	eng := &fakeEngine{t: t, token: "s3cret", hellos: make(chan map[string]any, 1)}
	eng.script = func(_ int32, ctx context.Context, c *websocket.Conn) {
		send(ctx, c, `{"event":"status","data":{}}`) // an event before the answer is skipped
		send(ctx, c, helloOK)
		for _, l := range lines {
			send(ctx, c, l)
		}
		send(ctx, c, `{"event":"plugin.shutdown","data":{"reason":"engine-exit","grace_ms":2000}}`)
		_, _, _ = c.Read(ctx) // until the plugin closes
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	cw := &Castwright{API: srv.URL, Token: "s3cret", Version: "0.1.0", BaseURL: "http://127.0.0.1:3232"}
	var got collector
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cw.Run(ctx, got.add); !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v, want ErrShutdown", err)
	}

	hello := <-eng.hellos
	if hello["id"] != "spritewright" || hello["version"] != "0.1.0" || hello["api"] != "1" || hello["base_url"] != "http://127.0.0.1:3232" {
		t.Errorf("hello params = %v", hello)
	}
	if p, _ := hello["provides"].(map[string]any); p == nil || len(p["sources"].([]any)) != 1 || p["sources"].([]any)[0] != "overlay" {
		t.Errorf("hello provides = %v, want sources [overlay]", hello["provides"])
	}

	evs := got.all()
	if len(evs) == 0 || evs[0].Kind != KindConnected {
		t.Fatalf("events = %+v, want connected first", evs)
	}
	evs = evs[1:]
	want := []struct {
		kind   Kind
		viewer ViewerID
	}{
		{KindChat, "twitch:solder_fumes"},
		{KindChat, "youtube:UCx9b0zW2c4n6m8p0r2t4v6x"},
		{KindStream, "youtube:UCx9b0zW2c4n6m8p0r2t4v6x"},
		{KindStream, "twitch:benchbuddy"}, // keyed by login, like its chat
		{KindDelete, "twitch:"},
		{KindDeleteUser, "youtube:UCx9b0zW2c4n6m8p0r2t4v6x"},
		{KindClear, ":"},
	}
	if len(evs) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(evs), len(want), evs)
	}
	for i, w := range want {
		if evs[i].Kind != w.kind || evs[i].Viewer() != w.viewer {
			t.Errorf("event %d = %s %s, want %s %s", i, evs[i].Kind, evs[i].Viewer(), w.kind, w.viewer)
		}
	}

	chat := evs[0]
	if chat.User.Display != "Solder_Fumes" || chat.User.Color != "#1E90FF" || len(chat.Parts) != 2 || chat.Parts[1].Alt != "Kappa" {
		t.Errorf("chat = %+v", chat)
	}
	if chat.At.IsZero() || chat.At.Year() != 2026 {
		t.Errorf("chat.At = %v", chat.At)
	}
	if sc := evs[2].Stream; sc == nil || sc.Kind != "super_chat" || sc.Amount == nil || sc.Amount.Micros != 5000000 || sc.Message != "for the flux budget" {
		t.Errorf("super chat = %+v", evs[2].Stream)
	}
	if raid := evs[3].Stream; raid.Amount == nil || raid.Amount.Viewers != 42 {
		t.Errorf("raid = %+v", raid)
	}
	if evs[4].MessageID != "b6f1c0de-5a5e-4f00-9d3b-2f1a7c9e8d11" {
		t.Errorf("delete = %+v", evs[4])
	}
}

func TestCastwrightRetriesAfterRefusedHello(t *testing.T) {
	eng := &fakeEngine{t: t, token: "tok"}
	eng.script = func(n int32, ctx context.Context, c *websocket.Conn) {
		if n == 1 {
			send(ctx, c, `{"id":1,"error":{"code":409,"message":"plugin is disabled"}}`)
			return
		}
		send(ctx, c, helloOK)
		send(ctx, c, `{"event":"plugin.shutdown","data":{"reason":"disabled"}}`)
		_, _, _ = c.Read(ctx)
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	var logs []string
	var waits []int
	cw := &Castwright{
		API: srv.URL, Token: "tok", Version: "0.1.0",
		Backoff: func(a int) time.Duration { waits = append(waits, a); return time.Millisecond },
		Log:     func(f string, _ ...any) { logs = append(logs, f) },
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cw.Run(ctx, func(Event) {}); !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v, want ErrShutdown", err)
	}
	if eng.conns.Load() != 2 || len(waits) != 1 || waits[0] != 0 {
		t.Fatalf("conns = %d, waits = %v; want 2 conns after one wait", eng.conns.Load(), waits)
	}
}

func TestCastwrightBadTokenRetries(t *testing.T) {
	eng := &fakeEngine{t: t, token: "right", script: func(int32, context.Context, *websocket.Conn) {}}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	tries := 0
	cw := &Castwright{API: srv.URL, Token: "wrong", Backoff: func(int) time.Duration {
		tries++
		if tries == 3 {
			cancel()
		}
		return time.Millisecond
	}}
	if err := cw.Run(ctx, func(Event) {}); err != nil {
		t.Fatalf("Run after cancel = %v, want nil", err)
	}
	if eng.conns.Load() != 0 || tries < 3 {
		t.Fatalf("conns = %d tries = %d; want refused dials and retries", eng.conns.Load(), tries)
	}
}

func TestCastwrightStopsOnCancel(t *testing.T) {
	eng := &fakeEngine{t: t, token: "tok"}
	eng.script = func(_ int32, ctx context.Context, c *websocket.Conn) {
		send(ctx, c, helloOK)
		_, _, _ = c.Read(ctx)
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	cw := &Castwright{API: srv.URL, Token: "tok"}
	go func() { done <- cw.Run(ctx, func(Event) {}) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't stop after cancel")
	}
}

func TestCastwrightWSURL(t *testing.T) {
	for in, want := range map[string]string{
		"http://127.0.0.1:4466":  "ws://127.0.0.1:4466/ws?messages=1",
		"http://127.0.0.1:4466/": "ws://127.0.0.1:4466/ws?messages=1",
		"https://engine.example": "wss://engine.example/ws?messages=1",
		"ws://127.0.0.1:4466":    "ws://127.0.0.1:4466/ws?messages=1",
	} {
		got, err := (&Castwright{API: in}).wsURL()
		if err != nil || got != want {
			t.Errorf("wsURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := (&Castwright{API: "ftp://x"}).wsURL(); err == nil {
		t.Error("wsURL accepted an ftp URL")
	}
}

func TestCastwrightEventDrops(t *testing.T) {
	for name, tc := range map[string]struct{ event, data string }{
		"unknown event":       {"status", `{}`},
		"chat without user":   {"chat.message", `{"id":"1","platform":"twitch","parts":[]}`},
		"chat without id":     {"chat.message", `{"platform":"twitch","user":{"id":"a"}}`},
		"delete without id":   {"chat.delete", `{"platform":"twitch"}`},
		"stream without kind": {"stream.event", `{"platform":"twitch","user":{"id":"a"}}`},
		"junk":                {"chat.message", `not json`},
	} {
		if ev, ok := castwrightEvent(tc.event, json.RawMessage(tc.data)); ok {
			t.Errorf("%s: kept %+v", name, ev)
		}
	}
}

func TestCastwrightAnswersActions(t *testing.T) {
	var mu sync.Mutex
	var answers []string
	eng := &fakeEngine{t: t, token: "tok", hellos: make(chan map[string]any, 1)}
	eng.script = func(_ int32, ctx context.Context, c *websocket.Conn) {
		send(ctx, c, helloOK)
		for _, data := range []string{
			`{"call_id":"c-1","action":"emotes.rain","params":{"count":12},"timeout_ms":5000,"trigger":{"rule":"raid-rain","kind":"raid","test":false}}`,
			`{"call_id":"c-2","action":"nope","params":{},"timeout_ms":5000}`,
			`{"call_id":"c-3","action":"broken","params":{},"timeout_ms":5000}`,
			`{"action":"emotes.rain"}`, // no call_id: no answer, no hang-up
		} {
			send(ctx, c, `{"event":"plugin.action","data":`+data+`}`)
		}
		for range 3 {
			_, b, err := c.Read(ctx)
			if err != nil {
				t.Errorf("read: %v", err)
				return
			}
			mu.Lock()
			answers = append(answers, string(b))
			mu.Unlock()
		}
		send(ctx, c, `{"event":"plugin.shutdown","data":{}}`)
		_, _, _ = c.Read(ctx)
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	cw := &Castwright{
		API: srv.URL, Token: "tok", BaseURL: "http://127.0.0.1:3232", Actions: []string{"emotes.rain"},
		Act: func(action string, params json.RawMessage) (any, error) {
			switch action {
			case "emotes.rain":
				return map[string]any{"got": params}, nil
			case "nope":
				return nil, &ActionError{Code: 404, Message: "no such action"}
			}
			return nil, errors.New("boom")
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cw.Run(ctx, func(Event) {}); !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v", err)
	}
	provides, _ := json.Marshal((<-eng.hellos)["provides"])
	if string(provides) != `{"actions":["emotes.rain"],"sources":["overlay","emotes"]}` {
		t.Errorf("provides = %s", provides)
	}
	mu.Lock()
	defer mu.Unlock()
	for i, want := range []string{
		`{"id":2,"method":"plugin.action.result","params":{"call_id":"c-1","result":{"got":{"count":12}}}}`,
		`{"id":2,"method":"plugin.action.result","params":{"call_id":"c-2","error":{"code":404,"message":"no such action"}}}`,
		`{"id":2,"method":"plugin.action.result","params":{"call_id":"c-3","error":{"code":500,"message":"boom"}}}`,
	} {
		if answers[i] != want {
			t.Errorf("answer %d = %s\nwant %s", i, answers[i], want)
		}
	}
}

// Effects that weren't approved don't take the avatars down with them.
func TestCastwrightFallsBackToAvatars(t *testing.T) {
	eng := &fakeEngine{t: t, token: "tok", hellos: make(chan map[string]any, 3)}
	eng.script = func(n int32, ctx context.Context, c *websocket.Conn) {
		if n <= 2 {
			send(ctx, c, `{"id":1,"error":{"code":409,"message":"offering actions needs `+"`actions:provide`"+`, which wasn't granted"}}`)
			return
		}
		send(ctx, c, helloOK)
		send(ctx, c, `{"event":"plugin.shutdown","data":{}}`)
		_, _, _ = c.Read(ctx)
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()

	cw := &Castwright{
		API: srv.URL, Token: "tok", BaseURL: "http://127.0.0.1:3232", Actions: []string{"emotes.rain"},
		Act:     func(string, json.RawMessage) (any, error) { return nil, nil },
		Backoff: func(int) time.Duration { return time.Millisecond },
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cw.Run(ctx, func(Event) {}); !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v", err)
	}
	<-eng.hellos
	<-eng.hellos // the engine may just not have noticed the last connection end
	provides, _ := json.Marshal((<-eng.hellos)["provides"])
	if string(provides) != `{"sources":["overlay"]}` {
		t.Errorf("third hello provides %s, want the avatars only", provides)
	}
}

func TestCastwrightKeepsEffectsThroughAPassingConflict(t *testing.T) {
	eng := &fakeEngine{t: t, token: "tok", hellos: make(chan map[string]any, 2)}
	eng.script = func(n int32, ctx context.Context, c *websocket.Conn) {
		if n == 1 {
			send(ctx, c, `{"id":1,"error":{"code":409,"message":"already connected"}}`)
			return
		}
		send(ctx, c, helloOK)
		send(ctx, c, `{"event":"plugin.shutdown","data":{}}`)
		_, _, _ = c.Read(ctx)
	}
	srv := httptest.NewServer(eng)
	defer srv.Close()
	cw := &Castwright{
		API: srv.URL, Token: "tok", BaseURL: "http://127.0.0.1:3232", Actions: []string{"emotes.rain"},
		Act:     func(string, json.RawMessage) (any, error) { return nil, nil },
		Backoff: func(int) time.Duration { return time.Millisecond },
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := cw.Run(ctx, func(Event) {}); !errors.Is(err, ErrShutdown) {
		t.Fatalf("Run = %v", err)
	}
	<-eng.hellos
	provides, _ := json.Marshal((<-eng.hellos)["provides"])
	if string(provides) != `{"actions":["emotes.rain"],"sources":["overlay","emotes"]}` {
		t.Errorf("second hello provides %s, want the effects too", provides)
	}
}
