package relay

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/panel"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
	"github.com/coder/websocket"
)

const (
	annKey     = "ann-key-ann-key-ann-key-ann-key-0"
	bobKey     = "bob-key-bob-key-bob-key-bob-key-0"
	png        = "\x89PNG\r\n\x1a\nrest"
	secretName = "SECRET"
)

var env = map[string]string{
	"SPRITEWRIGHT_SESSION_KEY": "session-session-session-session-0", "ANN": annKey, "BOB": bobKey, secretName: "twitch-secret",
	"EXT": base64.StdEncoding.EncodeToString([]byte(extSecret)),
}

func getenv(k string) string { return env[k] }

// rig is a relay with a pretend Twitch, and Spritewrights to connect to it.
type rig struct {
	*Server
	web   *httptest.Server
	login string       // who the pretend Twitch says is signing in
	sheet []byte       // what cat.png is
	sent  atomic.Int64 // how many pictures Spritewright has sent

	tokens, lookups atomic.Int64 // asked of the pretend Twitch, for the extension

	// The last Spritewright connected's.
	chat     func(platform, id, text string)
	commands *commands.Handler
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{login: "Ann", sheet: []byte(png)}
	twitch := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/oauth2/authorize":
			v := q.URL.Query()
			http.Redirect(w, q, v.Get("redirect_uri")+"?code=good&state="+v.Get("state"), http.StatusFound)
		case "/oauth2/token":
			if q.FormValue("grant_type") == "client_credentials" && q.FormValue("client_secret") == "twitch-secret" {
				r.tokens.Add(1)
				_, _ = io.WriteString(w, `{"access_token":"own"}`)
				return
			}
			if q.FormValue("code") != "good" || q.FormValue("client_secret") != "twitch-secret" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			_, _ = io.WriteString(w, `{"access_token":"tok"}`)
		case "/helix/users":
			if id := q.URL.Query().Get("id"); id != "" && q.Header.Get("Client-Id") == "app" {
				r.lookups.Add(1)
				if q.Header.Get("Authorization") != "Bearer own" {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				found := []map[string]string{}
				if name := map[string]string{"7": "Seven", "8": "Eight"}[id]; name != "" {
					found = append(found, map[string]string{"login": strings.ToLower(name), "display_name": name})
				}
				reply(w, 200, map[string]any{"data": found})
				return
			}
			if q.Header.Get("Authorization") != "Bearer tok" || q.Header.Get("Client-Id") != "app" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			reply(w, 200, map[string]any{"data": []map[string]string{{"login": r.login, "display_name": r.login}}})
		}
	}))
	t.Cleanup(twitch.Close)

	var handler http.Handler
	r.web = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) { handler.ServeHTTP(w, q) }))
	t.Cleanup(r.web.Close)
	cfg := Config{
		PublicURL: r.web.URL, SessionKeyEnv: "SPRITEWRIGHT_SESSION_KEY",
		Channels: []Channel{{ID: "ann", KeyEnv: "ANN", TwitchID: "100"}, {ID: "bob", KeyEnv: "BOB"}},
		Twitch:   Twitch{ClientID: "app", SecretEnv: secretName, ExtensionSecretEnv: "EXT"},
	}
	if err := cfg.finish(getenv); err != nil {
		t.Fatal(err)
	}
	pages := fstest.MapFS{"panel.html": {Data: []byte("the panel")}, "index.html": {Data: []byte("the overlay")}, "assets/a-1.js": {Data: []byte("js")}}
	r.Server = New(cfg, pages, func(string, ...any) {})
	r.twitchAuth, r.twitchAPI = twitch.URL, twitch.URL
	handler = r.Handler()
	return r
}

type countingFS struct {
	fstest.MapFS
	n *atomic.Int64
}

func (c countingFS) ReadFile(name string) ([]byte, error) { c.n.Add(1); return c.MapFS.ReadFile(name) }

// connect runs a Spritewright linked to channel until the test ends.
func (r *rig) connect(t *testing.T, channel, key string) (*panel.Link, *avatars.Engine) {
	t.Helper()
	p := &pack.Pack{ID: "zoo", Files: countingFS{fstest.MapFS{"cat.png": {Data: r.sheet}, "secret.txt": {Data: []byte("no")}}, &r.sent},
		Manifest: pack.Manifest{Avatars: []pack.Avatar{{ID: "cat", Sheet: "cat.png"}, {ID: "dog", Sheet: "dog.png"}}}}
	look := func(source.ViewerID) avatars.Look { return avatars.Look{Pack: "zoo", Sprite: "cat"} }
	e := avatars.New(avatars.Config{}, look, nil)
	h := &commands.Handler{Config: commands.Defaults(), Cooldowns: commands.NewCooldowns(), Engine: e,
		Choices: func() []commands.Choice { return []commands.Choice{{Pack: "zoo", Sprite: "dog"}} }}
	e.Commands = h.Hook
	events := make(chan source.Event, 64)
	svc := &panel.Service{Engine: e, Config: h.Current, Roles: h.Roles, Look: look,
		Packs: func() []*pack.Pack { return []*pack.Pack{p} }, Publish: func(ev source.Event) { events <- ev }, Codes: &panel.Codes{}}
	h.SignIn = func(platform string, who source.User, code string) {
		svc.Codes.Typed(panel.Viewer{Platform: platform, ID: who.ID, Name: who.Display}, code)
	}
	r.chat = func(platform, id, text string) {
		events <- source.Event{Kind: source.KindChat, Platform: platform, ChatKind: "chat", At: time.Now(),
			User: source.User{ID: id, Display: id + "!"}, Parts: []source.Part{{Type: "text", Text: text}}}
	}
	r.commands = h
	link := panel.NewLink(svc, panel.Address{URL: r.web.URL + "/c/" + channel, Key: key}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{}, 2)
	go func() { e.Run(ctx, events, func(wire.Command) {}, nil); done <- struct{}{} }()
	go func() { link.Run(ctx); done <- struct{}{} }()
	t.Cleanup(func() { cancel(); <-done; <-done })
	return link, e
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 500 {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("gave up waiting for %s", what)
}

func connected(l *panel.Link) func() bool {
	return func() bool { return strings.HasPrefix(l.Status(), "connected") }
}

// current is the connection channel's using.
func (r *rig) current(channel string) *websocket.Conn {
	ch := r.channels[channel]
	ch.mu.Lock()
	defer ch.mu.Unlock()
	return ch.conn
}

// linked waits for both ends to know they're connected.
func (r *rig) linked(t *testing.T, channel string, l *panel.Link) {
	t.Helper()
	eventually(t, "the link", func() bool { return connected(l)() && r.current(channel) != nil })
}

// browser keeps cookies, as a viewer's does.
func browser() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar}
}

func (r *rig) do(t *testing.T, c *http.Client, method, path, body string, headers ...string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, r.web.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if method == "POST" {
		req.Header.Set("X-Spritewright", "1")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestSignInThenPress(t *testing.T) {
	r := newRig(t)
	link, e := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	c := browser()

	code, body := r.do(t, c, "GET", "/c/ann/api/panel", "")
	if code != 401 || !strings.Contains(body, `"/login?channel=ann"`) {
		t.Fatalf("signed out: %d %s", code, body)
	}
	if code, body = r.do(t, c, "GET", "/login?channel=ann", ""); code != 200 || body != "the panel" {
		t.Fatalf("signing in ended at %d %s", code, body)
	}
	code, body = r.do(t, c, "GET", "/c/ann/api/panel", "")
	var st panel.State
	if err := json.Unmarshal([]byte(body), &st); code != 200 || err != nil || st.You.Name != "Ann" {
		t.Fatalf("%d %v %s", code, err, body)
	}
	if code, body = r.do(t, c, "POST", "/c/ann/api/panel", `{"command":"avatar","arg":"zoo/dog"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	// The login's lowercase, as it is in chat, so it's the same avatar.
	if now, look, ok := e.Present("twitch:ann"); !ok || look.Sprite != "dog" || now.Name != "Ann" {
		t.Fatalf("on stream: %+v %+v %v", now, look, ok)
	}
	if code, body = r.do(t, c, "POST", "/c/ann/api/panel", `{"command":"avatar","arg":"zoo/dog"}`); code != 409 || !strings.Contains(body, "few seconds") {
		t.Fatalf("cooldown: %d %s", code, body)
	}
	if code, _ = r.do(t, c, "POST", "/logout", ""); code != 200 {
		t.Fatal(code)
	}
	if code, _ = r.do(t, c, "GET", "/c/ann/api/panel", ""); code != 401 {
		t.Fatalf("after signing out: %d", code)
	}
}

func TestNobodyActsAsSomeoneElse(t *testing.T) {
	r := newRig(t)
	link, e := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	c := browser()
	r.login = "Mallory"
	r.do(t, c, "GET", "/login?channel=ann", "")
	// Anything in the request that names a viewer is ignored.
	code, body := r.do(t, c, "POST", "/c/ann/api/panel?as=twitch:ann", `{"command":"jump","viewer":{"platform":"twitch","id":"ann"}}`)
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if _, _, ok := e.Present("twitch:ann"); ok {
		t.Error("ann moved")
	}
	if _, _, ok := e.Present("twitch:mallory"); !ok {
		t.Error("mallory didn't")
	}

	good := r.seal(sessionCookie, session{Viewer: panel.Viewer{Platform: "twitch", ID: "ann"}, Expires: time.Now().Add(time.Hour).Unix()})
	p, sig, _ := strings.Cut(good, ".")
	for name, cookie := range map[string]string{
		"another payload":    "e30." + sig,
		"no signature":       p + ".",
		"another use's":      r.seal(stateCookie, session{Viewer: panel.Viewer{Platform: "twitch", ID: "ann"}, Expires: time.Now().Add(time.Hour).Unix()}),
		"one that's run out": r.seal(sessionCookie, session{Viewer: panel.Viewer{Platform: "twitch", ID: "ann"}, Expires: time.Now().Add(-time.Hour).Unix()}),
	} {
		if code, _ := r.do(t, &http.Client{}, "GET", "/c/ann/api/panel", "", "Cookie", sessionCookie+"="+cookie); code != 401 {
			t.Errorf("%s got in: %d", name, code)
		}
	}
	if code, _ := r.do(t, &http.Client{}, "GET", "/c/ann/api/panel", "", "Cookie", sessionCookie+"="+good); code != 200 {
		t.Errorf("the real one didn't: %d", code)
	}
}

func TestPostsOnlyFromThePage(t *testing.T) {
	r := newRig(t)
	c := browser()
	r.do(t, c, "GET", "/login?channel=ann", "")
	for _, path := range []string{"/c/ann/api/panel", "/logout"} {
		if code, _ := r.do(t, c, "POST", path, `{}`, "X-Spritewright", ""); code != 403 {
			t.Errorf("%s without the header: %d", path, code)
		}
		if code, _ := r.do(t, c, "POST", path, `{}`, "Sec-Fetch-Site", "cross-site"); code != 403 {
			t.Errorf("%s from another site: %d", path, code)
		}
	}
}

func TestSignInNeedsItsOwnTrip(t *testing.T) {
	r := newRig(t)
	if code, _ := r.do(t, browser(), "GET", "/login/callback?code=good&state=x", ""); code != 400 {
		t.Errorf("a callback out of nowhere: %d", code)
	}
	if code, _ := r.do(t, browser(), "GET", "/login?channel=nobody", ""); code != 404 {
		t.Errorf("an unknown channel: %d", code)
	}
}

func TestLinkNeedsItsKey(t *testing.T) {
	r := newRig(t)
	for _, key := range []string{"", "wrong", bobKey} { // bob's is good, for bob's
		req, _ := http.NewRequest("GET", r.web.URL+"/link/ann", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 401 {
			t.Errorf("%q: %d", key, res.StatusCode)
		}
	}
	link, _ := r.connect(t, "ann", bobKey)
	eventually(t, "being turned away", func() bool { return strings.Contains(link.Status(), "doesn't know this channel and key") })
}

func TestChannelsAreApart(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "bob", bobKey)
	r.linked(t, "bob", link)
	c := browser()
	r.do(t, c, "GET", "/login?channel=ann", "")
	if code, body := r.do(t, c, "GET", "/c/ann/api/panel", ""); code != 503 || !strings.Contains(body, "off right now") {
		t.Errorf("ann's, not connected: %d %s", code, body)
	}
	if code, _ := r.do(t, c, "GET", "/c/bob/api/panel", ""); code != 200 {
		t.Errorf("bob's: %d", code)
	}
	if code, _ := r.do(t, c, "GET", "/c/carol/api/panel", ""); code != 404 {
		t.Errorf("carol's: %d", code)
	}
}

func TestNewestLinkWinsAndStays(t *testing.T) {
	r := newRig(t)
	first, _ := r.connect(t, "ann", annKey)
	eventually(t, "the first", connected(first))
	second, _ := r.connect(t, "ann", annKey)
	eventually(t, "the first to stop", func() bool { return strings.HasPrefix(first.Status(), "off: another Spritewright") })
	time.Sleep(2500 * time.Millisecond) // past when it would have come back
	if !connected(second)() || connected(first)() {
		t.Errorf("first %q, second %q", first.Status(), second.Status())
	}
}

// Whatever one viewer sends, the link stays up for the rest.
func TestOversizedRequestsDontDropTheLink(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	c := browser()
	r.do(t, c, "GET", "/login?channel=ann", "")
	conn := r.current("ann")
	long := strings.Repeat("<", 4000) // six bytes each once it's JSON
	if code, _ := r.do(t, c, "POST", "/c/ann/api/panel", `{"command":"jump","arg":"`+long+`"}`); code != 400 {
		t.Errorf("a long arg: %d", code)
	}
	if code, _ := r.do(t, c, "GET", "/c/ann/packs/zoo/"+strings.Repeat("&", 4000), ""); code != 404 {
		t.Errorf("a long file: %d", code)
	}
	// And should some other field ever get through.
	if _, err := r.channels["ann"].ask(t.Context(), panel.Request{Op: panel.OpDo, Arg: long}); !errors.Is(err, errTooLong) {
		t.Errorf("asking directly: %v", err)
	}
	if code, _ := r.do(t, c, "GET", "/c/ann/api/panel", ""); code != 200 {
		t.Errorf("after: %d", code)
	}
	if r.current("ann") != conn {
		t.Error("the link was dropped")
	}
}

func TestBigSheetSharedByEveryone(t *testing.T) {
	r := newRig(t)
	r.sheet = append([]byte(png), bytes.Repeat([]byte("0123456789"), 100_000)...) // about 1 MB, in many parts
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			got, err := r.picture(t.Context(), r.channels["ann"], "zoo", "cat.png")
			if err != nil || !bytes.Equal(got.Sheet, r.sheet) {
				t.Errorf("%v, %d bytes, %q", err, len(got.Sheet), got.Error)
			}
		})
	}
	wg.Wait()
	if n := r.sent.Load(); n != 1 {
		t.Errorf("Spritewright sent it %d times", n)
	}
}

func TestWrongKeysAreLimitedAndRightOnesAreNot(t *testing.T) {
	r := newRig(t)
	last := 0
	for range 15 {
		last, _ = r.do(t, browser(), "GET", "/link/ann", "", "Authorization", "Bearer nope")
	}
	if last != 429 {
		t.Errorf("15 wrong keys: %d", last)
	}
	link, _ := r.connect(t, "ann", annKey) // from the same address
	r.linked(t, "ann", link)
}

func TestLinkSwitchesOff(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	link.Set(panel.Address{})
	c := browser()
	r.do(t, c, "GET", "/login?channel=ann", "")
	eventually(t, "the panel to be off", func() bool { code, _ := r.do(t, c, "GET", "/c/ann/api/panel", ""); return code == 503 })
	if link.Status() != "" {
		t.Errorf("status = %q", link.Status())
	}
}

func TestSheets(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	if code, _ := r.do(t, browser(), "GET", "/c/ann/packs/zoo/cat.png", ""); code != 401 {
		t.Errorf("signed out: %d", code)
	}
	for _, who := range []string{"Ann", "Bob"} {
		c := browser()
		r.login = who
		r.do(t, c, "GET", "/login?channel=ann", "")
		if code, body := r.do(t, c, "GET", "/c/ann/packs/zoo/cat.png", ""); code != 200 || body != png {
			t.Errorf("%s: %d %q", who, code, body)
		}
		for _, path := range []string{"zoo/secret.txt", "zoo/..%2fsecret.txt", "zoo/pack.json", "other/cat.png", "zoo/dog.png"} {
			if code, _ := r.do(t, c, "GET", "/c/ann/packs/"+path, ""); code != 409 {
				t.Errorf("%s: %d", path, code)
			}
		}
	}
	if r.sheets.size != len(png) || r.sent.Load() != 1 {
		t.Errorf("Spritewright sent it %d times; want once", r.sent.Load())
	}
}

func TestPages(t *testing.T) {
	r := newRig(t)
	for path, want := range map[string]int{
		"/": 200, "/c/": 200, "/c/?channel=%20@Ann": 200, "/c/?channel=carol": 404, "/nope/nope": 404, "/login?channel=carol": 404,
		"/art/default/slime.png": 200, "/art/cats/ginger-cat.png": 200, "/art/default/pack.json": 404, "/art/nope/slime.png": 404, "/art/cats/..%2fdogs%2fakita.png": 404,
		"/c/ann/": 200, "/c/ann": 200, "/c/carol/": 404, "/c/ann/assets/a-1.js": 200, "/c/ann/assets/b.js": 404,
		"/index.html": 404, "/c/ann/index.html": 404, "/healthz": 200,
	} {
		if code, _ := r.do(t, browser(), "GET", path, ""); code != want {
			t.Errorf("%s: %d, want %d", path, code, want)
		}
	}
	res, err := http.Get(r.web.URL + "/c/ann/")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if csp := res.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "frame-ancestors 'none'") {
		t.Errorf("CSP = %q", csp)
	}
}

func TestFrontPages(t *testing.T) {
	r := newRig(t)
	r.pages = fstest.MapFS{
		"front.html": {Data: []byte(`<link href="./assets/a.css"><!--listed-->`)},
		"lost.html":  {Data: []byte(`<h1><!--why--></h1><!--back-->`)},
	}
	get := func(path string) (int, string) { return r.do(t, browser(), "GET", path, "") }

	if _, body := get("/"); body != `<link href="/assets/a.css">` { // nobody asked to be on it
		t.Errorf("nobody listed: %s", body)
	}
	r.cfg.Channels[0].ListAs = "Ann <3"
	if _, body := get("/"); !strings.Contains(body, `href="/c/ann/">Open Ann &lt;3&#39;s panel<`) || strings.Contains(body, "bob") {
		t.Errorf("one listed: %s", body)
	}
	for path, want := range map[string]string{
		"/nope":                               "nothing at this address",
		"/c/carol/":                           "for “carol”",
		"/c/?channel=%3Cscript%3E":            "for “&lt;script&gt;”",
		"/login?channel=":                     "no panel at this address",
		"/c/" + strings.Repeat("x", 90) + "/": "for “" + strings.Repeat("x", 40) + "…”",
	} {
		if code, body := get(path); code != 404 || !strings.Contains(body, want) || !strings.Contains(body, `href="/"`) {
			t.Errorf("%s: %d %s", path, code, body)
		}
	}
	if code, body := get("/login/callback"); code != 400 || !strings.Contains(body, "ran out") {
		t.Errorf("a sign-in out of nowhere: %d %s", code, body)
	}
}

func TestLimits(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLimiter(2, time.Second)
	got := ""
	for _, at := range []time.Duration{0, 0, 0, time.Second, time.Second, time.Hour, time.Hour, time.Hour} {
		if l.allow("a", now.Add(at)) {
			got += "y"
		} else {
			got += "n"
		}
	}
	if got != "yynynyyn" {
		t.Errorf("got %s", got)
	}

	r := newRig(t)
	last := 0
	for range 25 {
		last, _ = r.do(t, browser(), "GET", "/login?channel=nobody", "")
	}
	if last != 429 {
		t.Errorf("25 sign-ins in a row: %d", last)
	}
}

func TestClientAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:99"
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 9.9.9.9")
	s := &Server{}
	if got := s.client(r); got != "10.0.0.1" {
		t.Errorf("untrusted: %s", got)
	}
	s.cfg.TrustForwarded = true
	if got := s.client(r); got != "9.9.9.9" {
		t.Errorf("trusted: %s", got)
	}
	r.Header.Set("X-Forwarded-For", "2001:db8:1:2:3::4")
	if got := s.client(r); got != "2001:db8:1:2::/64" {
		t.Errorf("IPv6: %s", got)
	}
}

func TestLoadConfig(t *testing.T) {
	const good = `{"public_url":"https://a.example/","channels":[{"id":"ann","key_env":"ANN"}],"twitch":{"client_id":"app","client_secret_env":"SECRET"}}`
	load := func(text string) (Config, error) {
		path := filepath.Join(t.TempDir(), "relay.json")
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return LoadConfig(path, getenv)
	}
	c, err := load(good)
	if err != nil || c.PublicURL != "https://a.example" || c.Addr != ":8080" {
		t.Fatalf("%v %+v", err, c)
	}
	for old, bad := range map[string]string{
		`"https://a.example/"`: `"a.example"`,
		`"id":"ann"`:           `"id":"Ann/../x"`,
		`"key_env":"ANN"`:      `"key_env":"NOPE"`,
		`"client_id":"app"`:    `"client_id":""`,
		`"ANN"`:                `"SPRITEWRIGHT_SESSION_KEY"`,
		`"channels"`:           `"chanels"`,
	} {
		_, err := load(strings.Replace(good, old, bad, 1))
		if err == nil {
			t.Errorf("%s was fine", bad)
		} else if strings.Contains(err.Error(), annKey) || bytes.Contains([]byte(err.Error()), []byte("session-session")) {
			t.Errorf("a secret's in %q", err)
		}
	}
}
