package panel

import "testing"

func TestCheckAddress(t *testing.T) {
	for url, want := range map[string]bool{
		"":                                     true,
		"https://a.example/c/me":               true,
		"https://a.example/c/me/":              true,
		"https://a.example/avatars/c/me":       true,
		"http://127.0.0.1:8080/c/me":           true,
		"http://localhost:8080/c/me":           true,
		"http://a.example/c/me":                false, // the key would be readable on the way
		"https://a.example":                    false,
		"https://a.example/c/":                 false,
		"https://a.example/c/me/x":             false,
		"https://user:pw@a.example/c/me":       false,
		"https://a.example/c/me?key=something": false,
		"a.example/c/me":                       false,
	} {
		if err := CheckAddress(Address{URL: url, Key: "k"}); (err == nil) != want {
			t.Errorf("%q: %v", url, err)
		}
	}
	if CheckAddress(Address{URL: "https://a.example/c/me"}) == nil || CheckAddress(Address{URL: "https://a.example/c/me", Key: "a b"}) == nil {
		t.Error("a missing or broken key was fine")
	}
	if got, _ := linkURL("https://a.example/x/c/me/"); got != "https://a.example/x/link/me" {
		t.Errorf("link = %s", got)
	}
}

func TestAnswerTurnsAwayWhoeverIsNotFromChat(t *testing.T) {
	s := running(t)
	for _, v := range []Viewer{{}, {"hero", "x", "X"}, {"test", "panel", "X"}, {"twitch", "", "X"}} {
		if r := s.Answer(t.Context(), Request{Op: OpDo, Viewer: v, Command: "jump"}); r.Error == "" {
			t.Errorf("%+v got an answer", v)
		}
	}
	if s.Engine.Len() != 0 {
		t.Error("someone walked on")
	}
	if r := s.Answer(t.Context(), Request{ID: 7, Op: "future", Viewer: ann}); r.ID != 7 || r.Error == "" {
		t.Errorf("an op it doesn't know: %+v", r)
	}
}
