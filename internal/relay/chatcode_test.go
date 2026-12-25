package relay

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/panel"
	"github.com/coder/websocket"
)

// code asks for one and returns what the page would show.
func (r *rig) code(t *testing.T, c *http.Client, channel string) string {
	t.Helper()
	status, body := r.do(t, c, "POST", "/c/"+channel+"/api/code", "")
	var got struct {
		Type string
		For  int
	}
	if err := json.Unmarshal([]byte(body), &got); status != 200 || err != nil || !strings.HasPrefix(got.Type, "!panel ") || got.For != 300 {
		t.Fatalf("%d %v %s", status, err, body)
	}
	if strings.Contains(body, "key") {
		t.Errorf("the page can read the key: %s", body)
	}
	return got.Type
}

func (r *rig) typedYet(t *testing.T, c *http.Client, channel string) (int, bool) {
	t.Helper()
	code, body := r.do(t, c, "GET", "/c/"+channel+"/api/code", "", "X-Spritewright", "1")
	return code, strings.Contains(body, `"signed_in":true`)
}

func TestSignInFromChat(t *testing.T) {
	r := newRig(t)
	link, e := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	c, nosy := browser(), browser()

	typing := r.code(t, c, "ann")
	r.code(t, nosy, "ann") // someone else's page, waiting for its own
	if again := r.code(t, c, "ann"); again != typing {
		t.Errorf("a second tab got %q, so the first one's %q is lost", again, typing)
	}
	if code, in := r.typedYet(t, c, "ann"); code != 200 || in {
		t.Fatalf("before it's typed: %d %v", code, in)
	}
	r.chat("youtube", "UCviv", "!panel")
	r.chat("youtube", "UCviv", typing)
	eventually(t, "the sign-in", func() bool { _, in := r.typedYet(t, c, "ann"); return in })
	if _, in := r.typedYet(t, nosy, "ann"); in {
		t.Error("everyone waiting got signed in")
	}
	if code, body := r.do(t, c, "POST", "/c/ann/api/panel", `{"command":"avatar","arg":"zoo/dog"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if _, look, ok := e.Present("youtube:UCviv"); !ok || look.Sprite != "dog" {
		t.Errorf("on stream: %+v %v", look, ok)
	}
	if code, _ := r.typedYet(t, c, "ann"); code != 410 {
		t.Errorf("collected twice: %d", code)
	}
}

// A streamer's own machine says who typed a code, so it can't be allowed to
// speak for anyone on another streamer's panel.
func TestAChatSignInIsForOneChannel(t *testing.T) {
	r := newRig(t)
	bobs, _ := r.connect(t, "bob", bobKey)
	r.linked(t, "bob", bobs)
	anns, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", anns)
	c := browser()
	typing := r.code(t, c, "ann")
	if code, _ := r.typedYet(t, c, "bob"); code != 410 {
		t.Errorf("ann's code at bob's: %d", code)
	}
	r.chat("twitch", "viv", typing)
	eventually(t, "the sign-in", func() bool { _, in := r.typedYet(t, c, "ann"); return in })
	if code, _ := r.do(t, c, "GET", "/c/ann/api/panel", ""); code != 200 {
		t.Errorf("ann's: %d", code)
	}
	if code, _ := r.do(t, c, "GET", "/c/bob/api/panel", ""); code != 401 {
		t.Errorf("bob's: %d", code)
	}
	// Nor by passing ann's off as something else.
	u, _ := url.Parse(r.web.URL)
	for _, ck := range c.Jar.Cookies(u) {
		for _, name := range []string{sessionCookie, chatCookie + "bob"} {
			if code, _ := r.do(t, &http.Client{}, "GET", "/c/bob/api/panel", "", "Cookie", name+"="+ck.Value); code != 401 {
				t.Errorf("%s as %s: %d", ck.Name, name, code)
			}
		}
	}
	if code, _ := r.do(t, c, "POST", "/c/bob/api/panel", `{"command":"jump"}`); code != 401 {
		t.Errorf("a press at bob's: %d", code)
	}
}

func TestCodeRefusals(t *testing.T) {
	r := newRig(t)
	c := browser()
	if code, _ := r.do(t, c, "POST", "/c/ann/api/code", ""); code != 503 {
		t.Errorf("stream off: %d", code)
	}
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	if code, _ := r.do(t, c, "POST", "/c/ann/api/code", "", "X-Spritewright", ""); code != 403 {
		t.Errorf("not from the page: %d", code)
	}
	if code, _ := r.do(t, c, "GET", "/c/ann/api/code", ""); code != 403 {
		t.Errorf("checking, not from the page: %d", code)
	}
	if code, _ := r.do(t, c, "POST", "/c/nobody/api/code", ""); code != 404 {
		t.Errorf("no such channel: %d", code)
	}
	if code, _ := r.typedYet(t, c, "ann"); code != 410 {
		t.Errorf("no code: %d", code)
	}
	// A cookie of another kind isn't a code, however well it's signed.
	other := r.seal(codeCookie+"bob", chatCode{Key: "x", Expires: time.Now().Add(time.Hour).Unix()})
	if code, _ := r.do(t, &http.Client{}, "GET", "/c/ann/api/code", "", "X-Spritewright", "1", "Cookie", codeCookie+"ann="+other); code != 410 {
		t.Errorf("another cookie: %d", code)
	}

	off := commands.Defaults()
	spec := off.Commands[commands.Panel]
	spec.Enabled = false
	off.Commands[commands.Panel] = spec
	r.commands.SetConfig(off)
	if code, body := r.do(t, c, "POST", "/c/ann/api/code", ""); code != 409 || !strings.Contains(body, "turned off") {
		t.Errorf("switched off: %d %s", code, body)
	}
	r.commands.SetConfig(commands.Defaults())

	last := 0
	for range 20 {
		last, _ = r.do(t, c, "POST", "/c/ann/api/code", "")
	}
	if last != 429 {
		t.Errorf("twenty codes in a row: %d", last)
	}
}

// fake connects as ann's Spritewright, answering whatever it likes.
func (r *rig) fake(t *testing.T, answer func(panel.Request) panel.Reply) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	u, _ := url.Parse(r.web.URL)
	conn, _, err := websocket.Dial(ctx, "ws://"+u.Host+"/link/ann", &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + annKey}}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, b, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var req panel.Request
			_ = json.Unmarshal(b, &req)
			got := answer(req)
			got.ID = req.ID
			b, _ = json.Marshal(got)
			_ = conn.Write(ctx, websocket.MessageText, b)
		}
	}()
	t.Cleanup(func() { cancel(); _ = conn.CloseNow(); <-done })
	eventually(t, "the link", func() bool { return r.current("ann") != nil })
}

func TestOddAnswersDontSignAnyoneIn(t *testing.T) {
	r := newRig(t)
	var code *panel.Code
	var who *panel.Viewer
	r.fake(t, func(q panel.Request) panel.Reply {
		if q.Op == panel.OpCode && (q.Viewer.Platform != "twitch" || q.Viewer.ID == "") {
			return panel.Reply{Error: "Sign in again."} // as one from before codes would
		}
		return panel.Reply{Code: code, Who: who}
	})
	c := browser()
	for name, bad := range map[string]*panel.Code{
		"none": nil, "no time": {Type: "!panel 1", Key: "k"}, "too long": {Type: "!panel 1", Key: "k", For: 1e6},
		"a huge key": {Type: "!panel 1", Key: strings.Repeat("k", 5000), For: 300},
	} {
		code = bad
		if got, _ := r.do(t, c, "POST", "/c/ann/api/code", ""); got != 502 {
			t.Errorf("%s: %d", name, got)
		}
	}
	code = &panel.Code{Type: "!panel 1", Key: "k", For: 300}
	if got, _ := r.do(t, c, "POST", "/c/ann/api/code", ""); got != 200 {
		t.Fatal(got)
	}
	for _, bad := range []panel.Viewer{{Platform: "test", ID: "panel"}, {Platform: "youtube"}, {Platform: "youtube", ID: strings.Repeat("x", 100)}} {
		who = &bad
		if got, in := r.typedYet(t, c, "ann"); got != 502 || in {
			t.Errorf("%+v: %d %v", bad, got, in)
		}
	}
}

// Signing in from one streamer's chat leaves every other sign-in alone.
func TestSignInsLiveSideBySide(t *testing.T) {
	r := newRig(t)
	bobs, _ := r.connect(t, "bob", bobKey)
	r.linked(t, "bob", bobs)
	bobChat := r.chat
	anns, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", anns)
	c := browser()
	name := func(channel string) string {
		code, body := r.do(t, c, "GET", "/c/"+channel+"/api/panel", "")
		var st panel.State
		_ = json.Unmarshal([]byte(body), &st)
		if code != 200 {
			return ""
		}
		return st.You.Name
	}
	forAnn, forBob := r.code(t, c, "ann"), r.code(t, c, "bob")
	r.do(t, c, "GET", "/login?channel=ann", "") // as Ann, on Twitch, in another tab
	r.chat("youtube", "viv", forAnn)
	bobChat("youtube", "zed", forBob)
	eventually(t, "ann's", func() bool { _, in := r.typedYet(t, c, "ann"); return in })
	eventually(t, "bob's", func() bool { _, in := r.typedYet(t, c, "bob"); return in })
	if a, b := name("ann"), name("bob"); a != "viv!" || b != "zed!" {
		t.Errorf("signed in as %q and %q", a, b)
	}
	// Twitch again, from ann's panel: that's who they want to be there.
	r.do(t, c, "GET", "/login?channel=ann", "")
	if a, b := name("ann"), name("bob"); a != "Ann" || b != "zed!" {
		t.Errorf("after Twitch: %q and %q", a, b)
	}
	r.do(t, c, "POST", "/logout", "")
	if a, b := name("ann"), name("bob"); a != "" || b != "" {
		t.Errorf("after signing out: %q and %q", a, b)
	}
}
