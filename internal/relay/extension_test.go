package relay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/panel"
)

const extSecret = "extension-secret-extension-secre"

// signed is a token as Twitch makes them.
func signed(alg, secret string, claims map[string]any) string {
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	s := enc(map[string]string{"alg": alg, "typ": "JWT"}) + "." + enc(claims)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(s))
	return s + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// claims are a viewer's who's shared who they are, on ann's channel.
func claims(change ...any) map[string]any {
	c := map[string]any{"exp": time.Now().Add(time.Hour).Unix(), "channel_id": "100", "role": "viewer", "opaque_user_id": "U123", "user_id": "7"}
	for i := 0; i+1 < len(change); i += 2 {
		c[change[i].(string)] = change[i+1]
	}
	return c
}

func (r *rig) ext(t *testing.T, method, path, body, token string) (int, string) {
	t.Helper()
	// As the page does it: no cookies, and none of our own header.
	return r.do(t, &http.Client{}, method, path, body, "Authorization", "Bearer "+token, "X-Spritewright", "", "Sec-Fetch-Site", "cross-site")
}

func TestExtensionPresses(t *testing.T) {
	r := newRig(t)
	link, e := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	tok := signed("HS256", extSecret, claims())

	code, body := r.ext(t, "GET", "/ext/api/panel", "", tok)
	var st panel.State
	if err := json.Unmarshal([]byte(body), &st); code != 200 || err != nil || st.You.Name != "Seven" {
		t.Fatalf("%d %v %s", code, err, body)
	}
	if code, body = r.ext(t, "POST", "/ext/api/panel", `{"command":"avatar","arg":"zoo/dog"}`, tok); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	// By login, so it's the avatar chat gives them.
	if now, look, ok := e.Present("twitch:seven"); !ok || look.Sprite != "dog" || now.Name != "Seven" {
		t.Fatalf("on stream: %+v %+v %v", now, look, ok)
	}
	if code, body = r.ext(t, "GET", "/ext/packs/zoo/cat.png", "", tok); code != 200 || body != png {
		t.Fatalf("a picture: %d %q", code, body)
	}
	if n := r.lookups.Load(); n != 1 {
		t.Errorf("asked Twitch for one viewer's name %d times", n)
	}
	if n := r.tokens.Load(); n != 1 {
		t.Errorf("got %d tokens", n)
	}
}

func TestExtensionTurnsAway(t *testing.T) {
	r := newRig(t)
	link, e := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	good := signed("HS256", extSecret, claims())
	head, rest, _ := strings.Cut(good, ".")
	payload, sig, _ := strings.Cut(rest, ".")
	other, _, _ := strings.Cut(strings.SplitN(signed("HS256", extSecret, claims("user_id", "8")), ".", 2)[1], ".")
	none, _, _ := strings.Cut(signed("none", extSecret, claims()), ".")

	for name, c := range map[string]struct {
		token string
		code  int
		says  string
	}{
		"no token":            {"", 401, "Reload"},
		"rubbish":             {"a.b.c", 401, "Reload"},
		"another secret":      {signed("HS256", "not-the-secret-not-the-secret-no", claims()), 401, "Reload"},
		"another payload":     {head + "." + other + "." + sig, 401, "Reload"},
		"no signature":        {head + "." + payload + ".", 401, "Reload"},
		"alg none, unsigned":  {none + "." + payload + ".", 401, "Reload"},
		"alg none, signed":    {signed("none", extSecret, claims()), 401, "Reload"},
		"an extra part":       {head + "." + payload + "." + payload + "." + sig, 401, "Reload"},
		"run out":             {signed("HS256", extSecret, claims("exp", time.Now().Add(-time.Second).Unix())), 401, "Reload"},
		"no time on it":       {signed("HS256", extSecret, claims("exp", 0)), 401, "Reload"},
		"a server's own":      {signed("HS256", extSecret, claims("role", "external")), 401, "Reload"},
		"a channel we aren't": {signed("HS256", extSecret, claims("channel_id", "999")), 404, "set up"},
		"no channel":          {signed("HS256", extSecret, claims("channel_id", "")), 404, "set up"},
		"not logged in":       {signed("HS256", extSecret, claims("user_id", "", "opaque_user_id", "Axyz")), 401, "Log in"},
		"hasn't shared":       {signed("HS256", extSecret, claims("user_id", "")), 401, `"share":true`},
		"nobody Twitch knows": {signed("HS256", extSecret, claims("user_id", "404")), 502, "Try again"},
	} {
		for _, method := range []string{"GET", "POST"} {
			if code, body := r.ext(t, method, "/ext/api/panel", `{"command":"jump"}`, c.token); code != c.code || !strings.Contains(body, c.says) {
				t.Errorf("%s: %s: %d %s", name, method, code, body)
			}
		}
	}
	if got := e.Snapshot(time.Now()); len(got) != 0 {
		t.Errorf("someone got on stream: %+v", got)
	}
	// A sign-in here is no use there, and the other way round.
	c := browser()
	r.do(t, c, "GET", "/login?channel=ann", "")
	if code, _ := r.do(t, c, "GET", "/ext/api/panel", ""); code != 401 {
		t.Errorf("a cookie at the extension's address: %d", code)
	}
	if code, _ := r.ext(t, "GET", "/c/ann/api/panel", "", good); code != 401 {
		t.Errorf("an extension's token at the page's: %d", code)
	}
}

func TestExtensionGetsAnotherToken(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	r.names.token = "stale"
	if code, body := r.ext(t, "GET", "/ext/api/panel", "", signed("HS256", extSecret, claims())); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if n := r.tokens.Load(); n != 1 {
		t.Errorf("got %d tokens", n)
	}
	// A name's looked up again after a while, in case it's changed.
	r.now = func() time.Time { return time.Now().Add(nameFor + time.Minute) }
	late := signed("HS256", extSecret, claims("exp", time.Now().Add(3*time.Hour).Unix()))
	before := r.lookups.Load()
	if code, _ := r.ext(t, "GET", "/ext/api/panel", "", late); code != 200 || r.lookups.Load() != before+1 {
		t.Errorf("%d, %d lookups", code, r.lookups.Load()-before)
	}
}

func TestExtensionSaysWhichChannel(t *testing.T) {
	r := newRig(t)
	var said []string
	r.log = func(format string, a ...any) { said = append(said, fmt.Sprintf(format, a...)) }
	for range 3 {
		r.ext(t, "GET", "/ext/api/panel", "", signed("HS256", extSecret, claims("channel_id", "999")))
	}
	if len(said) != 1 || !strings.Contains(said[0], `"999"`) {
		t.Errorf("%q", said)
	}
}

func TestExtensionSlowsDown(t *testing.T) {
	r := newRig(t)
	link, _ := r.connect(t, "ann", annKey)
	r.linked(t, "ann", link)
	tok, slowed := signed("HS256", extSecret, claims()), false
	for range 20 {
		code, _ := r.ext(t, "POST", "/ext/api/panel", `{"command":"jump"}`, tok)
		slowed = slowed || code == 429
	}
	if !slowed {
		t.Error("twenty presses at once were fine")
	}
	if code, _ := r.ext(t, "POST", "/ext/api/panel", `{"command":"jump"}`, signed("HS256", extSecret, claims("user_id", "8"))); code == 429 {
		t.Error("someone else was slowed down too")
	}
}

func TestExtensionFromTwitchsFrame(t *testing.T) {
	r := newRig(t)
	for method, want := range map[string]int{"OPTIONS": 204, "GET": 401} {
		req, _ := http.NewRequest(method, r.web.URL+"/ext/api/panel", nil)
		req.Header.Set("Origin", "https://abc.ext-twitch.tv")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		h := res.Header
		if res.StatusCode != want || h.Get("Access-Control-Allow-Origin") != "*" || h.Get("Access-Control-Allow-Credentials") != "" {
			t.Errorf("%s: %d %v", method, res.StatusCode, h)
		}
		if method == "OPTIONS" && !strings.Contains(h.Get("Access-Control-Allow-Headers"), "Authorization") {
			t.Errorf("the token's header isn't allowed: %v", h)
		}
	}
	// The page's own addresses stay closed to other sites.
	req, _ := http.NewRequest("GET", r.web.URL+"/c/ann/api/panel", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.Header.Get("Access-Control-Allow-Origin") != "" {
		t.Error("/c/ is open to other sites")
	}
}

func TestExtensionConfig(t *testing.T) {
	try := func(secret string, ids ...string) error {
		c := Config{PublicURL: "https://a.example", SessionKeyEnv: "SPRITEWRIGHT_SESSION_KEY",
			Channels: []Channel{{ID: "ann", KeyEnv: "ANN", TwitchID: ids[0]}, {ID: "bob", KeyEnv: "BOB", TwitchID: ids[1]}},
			Twitch:   Twitch{ClientID: "app", SecretEnv: secretName, ExtensionSecretEnv: "EXT"}}
		return c.finish(func(k string) string {
			if k == "EXT" {
				return secret
			}
			return getenv(k)
		})
	}
	good := base64.StdEncoding.EncodeToString([]byte(extSecret))
	if err := try(good, "100", ""); err != nil {
		t.Error(err)
	}
	for name, err := range map[string]error{
		"extension_secret_env": try("", "100", ""),
		"copied whole":         try("not base64!", "100", ""),
		"needs a twitch_id":    try(good, "", ""),
		"not its name":         try(good, "ann", ""),
		"needs its own":        try(good, "100", "100"),
	} {
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// Without a secret there's no such address.
	r := newRig(t)
	r.cfg.Twitch.extSecret = nil
	r.web.Config.Handler = r.Handler()
	if code, _ := r.ext(t, "GET", "/ext/api/panel", "", signed("HS256", extSecret, claims())); code != 404 {
		t.Errorf("switched off: %d", code)
	}
}
