package panel

import (
	"strings"
	"testing"
	"time"
)

func TestCodes(t *testing.T) {
	now := time.Unix(1000, 0)
	c := &Codes{now: func() time.Time { return now }}
	ann, bob := Viewer{"youtube", "UCann", "Ann"}, Viewer{"twitch", "bob", ""}

	code, key, ok := c.Open()
	if !ok || len(code) != 6 || len(key) < 32 {
		t.Fatal(code, key, ok)
	}
	if v, ok := c.Collect(key); !ok || v != nil {
		t.Fatalf("before anyone's typed it: %v %v", v, ok)
	}
	if _, ok := c.Collect(code); ok {
		t.Error("the code collects; everyone in chat can see it")
	}
	if c.Typed(ann, "0000") || c.Typed(ann, "") {
		t.Error("a code nobody was given worked")
	}
	if c.open != 1 {
		t.Errorf("%d waiting", c.open)
	}
	for _, v := range []Viewer{{"test", "panel", ""}, {"hero", "x", ""}, {"youtube", "", ""}, {"youtube", strings.Repeat("x", 65), ""}} {
		if c.Typed(v, code) {
			t.Errorf("%+v signed in", v)
		}
	}
	if !c.Typed(ann, code) || c.Typed(bob, code) {
		t.Error("it should be the first to type it, and only them")
	}
	for range 2 { // an answer can get lost on the way
		if v, ok := c.Collect(key); !ok || v == nil || *v != ann {
			t.Fatalf("%v %v", v, ok)
		}
	}
	code, key, _ = c.Open()
	now = now.Add(codeFor)
	if c.Typed(bob, code) {
		t.Error("typed after it ran out")
	}
	if _, ok := c.Collect(key); ok {
		t.Error("collected after it ran out")
	}
	if len(c.byCode)+len(c.byKey)+c.open != 0 {
		t.Errorf("%d, %d and %d kept", len(c.byCode), len(c.byKey), c.open)
	}
}

func TestCodesHaveALimitAndDontRepeat(t *testing.T) {
	now := time.Unix(1000, 0)
	c := &Codes{now: func() time.Time { return now }}
	seen := map[string]bool{}
	for range maxCodes {
		code, _, ok := c.Open()
		if !ok || seen[code] {
			t.Fatal("refused or repeated: ", code)
		}
		seen[code] = true
	}
	for code := range seen {
		c.Typed(Viewer{"twitch", "bob", ""}, code)
		break
	}
	if _, _, ok := c.Open(); !ok {
		t.Error("one that's been typed still takes up a place")
	}
	if _, _, ok := c.Open(); ok {
		t.Error("one too many")
	}
	now = now.Add(codeFor)
	if _, _, ok := c.Open(); !ok {
		t.Error("the old ones never made room")
	}
}
