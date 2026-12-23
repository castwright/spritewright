package emotes

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func TestAct(t *testing.T) {
	var last *wire.EmoteBurst
	pages := 1
	s := &Show{Pool: &Pool{}, Pages: func() int { return pages }, Send: func(c wire.Command) { last = c.Burst }}
	act := func(action, params string) (int, *wire.EmoteBurst) {
		t.Helper()
		last = nil
		_, err := s.Act(action, json.RawMessage(params))
		var ae *source.ActionError
		if errors.As(err, &ae) {
			return ae.Code, last
		}
		if err != nil {
			t.Fatalf("%s: %v isn't an ActionError", action, err)
		}
		return 0, last
	}

	for _, a := range Actions() {
		if code, b := act(a, `{"text":"gg"}`); code != 0 || b == nil || "emotes."+b.Preset != a {
			t.Errorf("%s = %d, %+v", a, code, b)
		}
	}
	// The rules in Castwright's docs/alerts.md, as the engine fills them in.
	_, tier1 := act("emotes.explode", `{"count":1,"tier":"Tier 1"}`)
	_, tier3 := act("emotes.explode", `{"count":1,"tier":"Tier 3"}`)
	if tier3.Count <= tier1.Count {
		t.Errorf("tier 3 throws %d, tier 1 %d", tier3.Count, tier1.Count)
	}
	// A raid's rain is sent once the raider's emotes are found, after the answer.
	sent := make(chan wire.Command, 1)
	raid := &Show{Pool: &Pool{}, Pages: s.Pages, Send: func(c wire.Command) { sent <- c }}
	if _, err := raid.Act("emotes.rain", json.RawMessage(`{"channel":"41245072","login":"solder_fumes","count":12}`)); err != nil {
		t.Errorf("raid rain = %v", err)
	}
	if c := <-sent; c.Burst.Preset != Rain || c.Burst.Count <= 50 {
		t.Errorf("raid rain sent %+v", c.Burst)
	}
	for _, params := range []string{"", "{}", `{"count":0}`, `{"count":5.5}`, `{"count":1e300,"tier":"3000"}`} {
		if code, b := act("emotes.fountain", params); code != 0 || b.Count < 40 {
			t.Errorf("params %q = %d, %+v", params, code, b)
		}
	}

	for name, tc := range map[string]struct {
		action, params string
		want           int
	}{
		"unknown preset":   {"emotes.nuke", `{}`, 400},
		"unknown action":   {"preset", `{}`, 404},
		"wrong type":       {"emotes.rain", `{"count":"lots"}`, 400},
		"nothing to spell": {"emotes.spell", `{"text":"日本"}`, 400},
	} {
		if code, b := act(tc.action, tc.params); code != tc.want || b != nil {
			t.Errorf("%s = %d, want %d", name, code, tc.want)
		}
	}
	pages = 0
	if code, _ := act("emotes.rain", `{}`); code != 409 {
		t.Errorf("no page = %d, want 409", code)
	}
}

func TestFit(t *testing.T) {
	for in, want := range map[string]string{
		"solder_fumes":               "SOLDER FUMES",
		"Zoë":                        "ZO",
		"thank you 💜 so very much!":  "THANK YOU SO VER",
		"exactly sixteen characters": "EXACTLY SIXTEEN",
		"日本":                         "",
	} {
		if got := fit(in); got != want {
			t.Errorf("fit(%q) = %q, want %q", in, got, want)
		}
	}
}
