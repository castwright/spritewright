package emotes

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func chat(platform, user, msg string, urls ...string) source.Event {
	e := source.Event{Kind: source.KindChat, Platform: platform, MessageID: msg, User: source.User{ID: user}}
	e.Parts = append(e.Parts, source.Part{Type: "text", Text: "hi "})
	for _, u := range urls {
		e.Parts = append(e.Parts, source.Part{Type: "emote", URL: u})
	}
	return e
}

func TestPoolLatestFirstWithoutRepeats(t *testing.T) {
	var p Pool
	p.Handle(chat("twitch", "a", "1", "https://x/a", "https://x/b", "https://x/a"))
	p.Handle(chat("twitch", "b", "2", "https://x/c"))
	p.Handle(chat("twitch", "b", "3", "https://x/a"))
	if got, want := p.URLs(10), []string{"https://x/a", "https://x/c", "https://x/b"}; !slices.Equal(got, want) {
		t.Errorf("URLs = %v, want %v", got, want)
	}
	if got := p.URLs(1); len(got) != 1 {
		t.Errorf("URLs(1) = %v", got)
	}
	for i := range poolSize * 2 {
		p.Handle(chat("twitch", "a", fmt.Sprint(i), fmt.Sprintf("https://x/%d", i)))
	}
	if got := len(p.URLs(poolSize * 2)); got != poolSize {
		t.Errorf("pool holds %d, want %d", got, poolSize)
	}
}

func TestPoolForgetsWhatModeratorsRemove(t *testing.T) {
	for name, tc := range map[string]struct {
		mod  source.Event
		want []string
	}{
		"one message":  {source.Event{Kind: source.KindDelete, Platform: "twitch", MessageID: "1"}, []string{"y", "t2"}},
		"a ban":        {source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "a"}}, []string{"y"}},
		"one platform": {source.Event{Kind: source.KindClear, Platform: "youtube"}, []string{"t2", "t1"}},
		"everything":   {source.Event{Kind: source.KindClear}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			var p Pool
			p.Handle(chat("twitch", "a", "1", "t1"))
			p.Handle(chat("twitch", "a", "2", "t2"))
			p.Handle(chat("youtube", "a", "1", "y"))
			p.Handle(tc.mod)
			if got := p.URLs(10); !slices.Equal(got, tc.want) {
				t.Errorf("left = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLarger(t *testing.T) {
	for in, want := range map[string]string{
		"https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/1.0": "https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/3.0",
		"https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/2.0": "https://static-cdn.jtvnw.net/emoticons/v2/25/default/dark/3.0",
		"https://cdn.betterttv.net/emote/abc/2x":                        "https://cdn.betterttv.net/emote/abc/3x",
		"https://cdn.7tv.app/emote/abc/2x.webp":                         "https://cdn.7tv.app/emote/abc/4x.webp",
		"https://cdn.frankerfacez.com/emote/1/2":                        "https://cdn.frankerfacez.com/emote/1/2",
		"https://yt3.ggpht.com/abc=w24-h24":                             "https://yt3.ggpht.com/abc=w24-h24",
		"https://evil.example/https://cdn.7tv.app/emote/abc/2x.webp":    "https://evil.example/https://cdn.7tv.app/emote/abc/2x.webp",
	} {
		if got := larger(in); got != want {
			t.Errorf("larger(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestPlanScalesWithCount(t *testing.T) {
	for _, preset := range Presets {
		plan := func(count int) wire.EmoteBurst {
			t.Helper()
			b, err := Plan(Request{Preset: preset, Count: count, Text: "gg"})
			if err != nil {
				t.Fatal(err)
			}
			return b
		}
		one, five, hundred := plan(1), plan(5), plan(100)
		if one.Size >= five.Size || five.Size >= hundred.Size {
			t.Errorf("%s sizes: %d, %d, %d", preset, one.Size, five.Size, hundred.Size)
		}
		if preset != Spell && (one.Count >= five.Count || five.Count >= hundred.Count) {
			t.Errorf("%s counts: %d, %d, %d", preset, one.Count, five.Count, hundred.Count)
		}
		if preset != Explode && one.SpreadMillis >= hundred.SpreadMillis {
			t.Errorf("%s lengths: %d, %d", preset, one.SpreadMillis, hundred.SpreadMillis)
		}
		if a, b := plan(-3), plan(0); a.Size != one.Size || b.Count != one.Count {
			t.Errorf("%s: a count under 1 should be 1", preset)
		}
		if top := plan(1 << 30); top.Count > 400 || top.SpreadMillis > 10_000 || top.Size > 96 {
			t.Errorf("%s has no ceiling: %+v", preset, top)
		}
	}
}

func TestPlanText(t *testing.T) {
	if b, err := Plan(Request{Preset: Spell, Text: "  thank   you! "}); err != nil || b.Text != "THANK YOU!" {
		t.Errorf("text = %q, %v", b.Text, err)
	}
	for _, text := range []string{"", "   ", "日本", "seventeen letters"} {
		if _, err := Plan(Request{Preset: Spell, Text: text}); err == nil {
			t.Errorf("%q should be refused", text)
		}
	}
	if _, err := Plan(Request{Preset: "nuke"}); err == nil {
		t.Error("unknown preset accepted")
	}
}

// The page's font and spellChars have to agree, or a letter goes missing.
func TestFontHasEveryCharacter(t *testing.T) {
	b, err := os.ReadFile("../../overlay/src/emoteFont.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range spellChars {
		if !strings.Contains(string(b), fmt.Sprintf("  %q: [", string(c))) {
			t.Errorf("emoteFont.ts has no %q", c)
		}
	}
}

func TestFire(t *testing.T) {
	var sent []wire.Command
	pages := 0
	s := &Show{Pool: &Pool{}, Pages: func() int { return pages }, Send: func(c wire.Command) { sent = append(sent, c) }}
	if err := s.Fire(Request{Preset: Rain}); !errors.Is(err, ErrNoPage) || len(sent) != 0 {
		t.Fatalf("no page: %v, sent %v", err, sent)
	}
	pages = 1
	s.Pool.Handle(chat("twitch", "a", "1", "https://x/a"))
	if err := s.Fire(Request{Preset: Rain, Count: 5}); err != nil {
		t.Fatal(err)
	}
	if len(sent) != 1 || sent[0].Type != wire.TypeEmotes || !slices.Equal(sent[0].Burst.URLs, []string{"https://x/a"}) {
		t.Fatalf("sent = %+v", sent)
	}
	if err := s.Fire(Request{Preset: "nuke"}); err == nil || len(sent) != 1 {
		t.Fatalf("bad preset: %v, sent %d", err, len(sent))
	}
}

func TestRaidRainPicksTheRaidersEmotes(t *testing.T) {
	sent := make(chan []string, 1)
	var asked string
	var theirs []string
	s := &Show{
		Pool: &Pool{}, Pages: func() int { return 1 },
		Send:   func(c wire.Command) { sent <- c.Burst.URLs },
		Lookup: func(_ context.Context, id string) []string { asked = id; return theirs },
	}
	s.Pool.Handle(chat("twitch", "solder_fumes", "1", "raider"))
	s.Pool.Handle(chat("twitch", "someone", "2", "chat"))
	fire := func(r Request) []string {
		t.Helper()
		asked = ""
		if err := s.Fire(r); err != nil {
			t.Fatal(err)
		}
		return <-sent
	}

	raid := Request{Preset: Rain, Count: 12, Channel: "41245072", Login: "Solder_Fumes"}
	theirs = []string{"channel"}
	if got := fire(raid); !slices.Equal(got, theirs) || asked != "41245072" {
		t.Errorf("channel emotes: got %v, asked for %q", got, asked)
	}
	theirs = nil
	if got := fire(raid); !slices.Equal(got, []string{"raider"}) {
		t.Errorf("no channel emotes: got %v, want the raider's own", got)
	}
	raid.Login = "quiet"
	if got := fire(raid); !slices.Equal(got, []string{"chat", "raider"}) {
		t.Errorf("raider never chatted: got %v, want everyone's", got)
	}
	theirs = make([]string, 500)
	for i := range theirs {
		theirs[i] = fmt.Sprint(i)
	}
	if got := fire(raid); len(got) != maxURLs || theirs[0] != "0" || theirs[499] != "499" {
		t.Errorf("a big set: got %d emotes, or the remembered set was shuffled", len(got))
	}
	// Nobody is asked about a channel unless it's rain with one.
	for _, r := range []Request{{Preset: Rain}, {Preset: Explode, Channel: "41245072"}} {
		if fire(r); asked != "" {
			t.Errorf("%+v looked a channel up", r)
		}
	}
}
