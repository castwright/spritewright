package settings

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/emotes"
)

func service(t *testing.T) (*Service, *http.ServeMux, *[]Settings, *[]string) {
	t.Helper()
	var applied []Settings
	var tests []string
	sv := NewService(filepath.Join(t.TempDir(), "config.json"), Defaults())
	sv.Apply = func(s Settings) error { applied = append(applied, s); return nil }
	sv.Test = func(kind string) error { tests = append(tests, kind); return nil }
	sv.TestEmotes = func(r emotes.Request) error { tests = append(tests, r.Preset); return nil }
	mux := http.NewServeMux()
	sv.Register(mux)
	return sv, mux, &applied, &tests
}

// req is a request as the settings page sends it, from this machine.
func req(method, path, body string) *http.Request {
	r := httptest.NewRequest(method, "http://127.0.0.1:3232"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("Origin", "http://127.0.0.1:3232")
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("X-Spritewright", "1")
	return r
}

func do(mux *http.ServeMux, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func TestGetSettings(t *testing.T) {
	_, mux, _, _ := service(t)
	w := do(mux, httptest.NewRequest("GET", "/api/settings", nil))
	var v view
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %v", w.Code, err)
	}
	if v.Settings.Avatars.MaxAvatars != 50 || len(v.Effects) != 4 || len(v.Tests) != 6 {
		t.Fatalf("view = %+v", v)
	}
}

func TestPutSavesAndApplies(t *testing.T) {
	sv, mux, applied, _ := service(t)
	s := Defaults()
	s.Avatars.MaxAvatars = 12
	b, _ := json.Marshal(s)
	if w := do(mux, req("PUT", "/api/settings", string(b))); w.Code != 200 {
		t.Fatalf("PUT = %d %s", w.Code, w.Body.String())
	}
	if len(*applied) != 1 || (*applied)[0].Avatars.MaxAvatars != 12 || sv.Current().Avatars.MaxAvatars != 12 {
		t.Fatalf("applied = %+v", *applied)
	}
	if back, err := Load(sv.Path); err != nil || back.Avatars.MaxAvatars != 12 {
		t.Fatalf("saved = %+v %v", back.Avatars, err)
	}
}

func TestPutRefusesInvalid(t *testing.T) {
	sv, mux, applied, _ := service(t)
	s := Defaults()
	s.Avatars.MaxAvatars = 0
	b, _ := json.Marshal(s)
	w := do(mux, req("PUT", "/api/settings", string(b)))
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "max_avatars") {
		t.Fatalf("PUT = %d %s", w.Code, w.Body.String())
	}
	if len(*applied) != 0 || sv.Current().Avatars.MaxAvatars != 50 {
		t.Fatal("invalid settings were applied")
	}
	if w := do(mux, req("PUT", "/api/settings", `{"nope": 1}`)); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown key = %d", w.Code)
	}
}

func TestGateRefuses(t *testing.T) {
	_, mux, applied, tests := service(t)
	b, _ := json.Marshal(Defaults())
	for name, edit := range map[string]func(*http.Request){
		"from the LAN":     func(r *http.Request) { r.RemoteAddr = "192.168.1.20:50000" },
		"rebinding host":   func(r *http.Request) { r.Host = "evil.example:3232" },
		"other origin":     func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
		"cross-site fetch": func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"no page header":   func(r *http.Request) { r.Header.Del("X-Spritewright") },
		"through a proxy":  func(r *http.Request) { r.Header.Set("X-Forwarded-For", "1.2.3.4") },
	} {
		for _, path := range []string{"/api/settings", "/api/test", "/api/test/emotes"} {
			method, body := "PUT", string(b)
			switch path {
			case "/api/test":
				method, body = "POST", `{"kind":"chat"}`
			case "/api/test/emotes":
				method, body = "POST", `{"preset":"rain"}`
			}
			r := req(method, path, body)
			edit(r)
			if w := do(mux, r); w.Code != http.StatusForbidden {
				t.Errorf("%s %s = %d, want 403", name, path, w.Code)
			}
		}
	}
	if len(*applied) != 0 || len(*tests) != 0 {
		t.Fatal("a refused request got through")
	}
	// localhost and [::1] are fine.
	for _, host := range []string{"localhost:3232", "[::1]:3232"} {
		r := req("POST", "/api/test", `{"kind":"sub"}`)
		r.Host = host
		r.Header.Set("Origin", "http://"+host)
		if w := do(mux, r); w.Code != 200 {
			t.Errorf("%s = %d", host, w.Code)
		}
	}
}

func TestTestEndpoint(t *testing.T) {
	_, mux, _, tests := service(t)
	for _, k := range TestKinds {
		if w := do(mux, req("POST", "/api/test", `{"kind":"`+k+`"}`)); w.Code != 200 {
			t.Errorf("%s = %d", k, w.Code)
		}
	}
	if w := do(mux, req("POST", "/api/test", `{"kind":"nuke"}`)); w.Code != 400 {
		t.Errorf("unknown kind = %d", w.Code)
	}
	if len(*tests) != len(TestKinds) {
		t.Fatalf("tests = %v", *tests)
	}
}

func TestTestEmotesEndpoint(t *testing.T) {
	sv, mux, _, _ := service(t)
	var got emotes.Request
	var fail error
	sv.TestEmotes = func(r emotes.Request) error { got = r; return fail }
	post := func(body string) int { return do(mux, req("POST", "/api/test/emotes", body)).Code }
	if code := post(`{"preset":"spell","count":5,"text":"gg"}`); code != 200 || got != (emotes.Request{Preset: "spell", Count: 5, Text: "gg"}) {
		t.Errorf("= %d, %+v", code, got)
	}
	if code := post(`nope`); code != http.StatusBadRequest {
		t.Errorf("not JSON = %d", code)
	}
	fail = emotes.ErrNoPage
	if code := post(`{"preset":"rain"}`); code != http.StatusConflict {
		t.Errorf("no page = %d", code)
	}
}

func TestQuestwrightTokenStaysHere(t *testing.T) {
	const token = "0123456789abcdef-secret"
	sv, mux, applied, _ := service(t)
	put := func(url, tok string) *httptest.ResponseRecorder {
		s := Defaults()
		s.Questwright.URL, s.Questwright.Token = url, tok
		b, _ := json.Marshal(s)
		return do(mux, req("PUT", "/api/settings", string(b)))
	}
	const world = "http://localhost:8080/w/default"
	if w := put(world, token); w.Code != 200 {
		t.Fatalf("PUT = %d %s", w.Code, w.Body)
	}
	w := do(mux, httptest.NewRequest("GET", "/api/settings", nil))
	if strings.Contains(w.Body.String(), token) || !strings.Contains(w.Body.String(), `"questwright_token_set":true`) {
		t.Fatalf("GET = %s", w.Body)
	}
	// Saving the page again keeps it.
	if w := put(world, ""); w.Code != 200 || (*applied)[1].Questwright.Token != token {
		t.Fatalf("blank token: %d, applied %d", w.Code, len(*applied))
	}
	// A new address doesn't get the old token.
	if w := put("http://elsewhere.example/w/default", ""); w.Code != 422 || !strings.Contains(w.Body.String(), "questwright.token") {
		t.Fatalf("new address = %d %s", w.Code, w.Body)
	}
	// Turning it off forgets it.
	if w := put("", ""); w.Code != 200 || sv.Current().Questwright.Token != "" {
		t.Fatalf("off = %d, token kept: %v", w.Code, sv.Current().Questwright.Token != "")
	}
	for _, bad := range []string{"localhost:8080", "ftp://x/w/a", "http://me:pass@x/w/a", "http://x/w/a?token=1"} {
		if w := put(bad, token); w.Code != 422 || strings.Contains(w.Body.String(), "pass") {
			t.Errorf("%s = %d %s", bad, w.Code, w.Body)
		}
	}
	if w := put(world, "two words"); w.Code != 422 || strings.Contains(w.Body.String(), "two words") {
		t.Errorf("a token with a space = %d %s", w.Code, w.Body)
	}
}

func TestGetListsPacks(t *testing.T) {
	sv, mux, _, _ := service(t)
	get := func() string { return do(mux, httptest.NewRequest("GET", "/api/settings", nil)).Body.String() }
	if got := get(); !strings.Contains(got, `"packs":[],`) {
		t.Errorf("with no packs wired = %s", got)
	}
	sv.Packs = func() []Pack { return []Pack{{ID: "default", Name: "Spritewright default"}} }
	if got := get(); !strings.Contains(got, `"packs":[{"id":"default","name":"Spritewright default"}],`) {
		t.Errorf("= %s", got)
	}
}

func TestPanelKeyStaysHere(t *testing.T) {
	const key = "0123456789abcdef-secret"
	sv, mux, _, _ := service(t)
	put := func(url, key string) int {
		s := Defaults()
		s.Panel = Panel{URL: url, Key: key}
		b, _ := json.Marshal(s)
		return do(mux, req("PUT", "/api/settings", string(b))).Code
	}
	const at = "https://a.example/c/me"
	if code := put(at, key); code != 200 {
		t.Fatalf("PUT = %d", code)
	}
	body := do(mux, httptest.NewRequest("GET", "/api/settings", nil)).Body.String()
	if strings.Contains(body, key) || !strings.Contains(body, `"panel_key_set":true`) {
		t.Fatalf("GET = %s", body)
	}
	if code := put(at, ""); code != 200 || sv.Current().Panel.Key != key {
		t.Fatalf("blank key: %d", code)
	}
	if code := put("https://elsewhere.example/c/me", ""); code != 422 { // it doesn't get the old key
		t.Fatalf("new address: %d", code)
	}
	if code := put("", ""); code != 200 || sv.Current().Panel.Key != "" {
		t.Fatalf("off: %d", code)
	}
}
