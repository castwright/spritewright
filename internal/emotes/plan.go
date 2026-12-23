package emotes

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/castwright/spritewright/internal/wire"
)

// The presets.
const (
	Explode  = "explode"  // out from the middle, all at once
	Fountain = "fountain" // up from the bottom and back down
	Rain     = "rain"     // down from the top, the whole width
	Firework = "firework" // shells that climb, then burst
	Spell    = "spell"    // a word, written in emotes
)

// Presets are all of them, in the order the settings page shows them.
var Presets = []string{Explode, Fountain, Rain, Firework, Spell}

const (
	// maxText is the most characters Spell writes: more gets too small to read.
	maxText = 16
	// spellChars are what the page's font can write (overlay/src/emoteFont.ts).
	spellChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!?.'+-#& "
	// maxURLs is how many different emotes one effect mixes.
	maxURLs = 24
	// maxLevel stops the scaling: 1024 gifts look the same as 5000.
	maxLevel = 10
)

// Request asks for one effect.
type Request struct {
	Preset string `json:"preset"`
	// Count is how big the moment was: gifts, bits, raiders. Under 1 is 1.
	Count int `json:"count"`
	// Text is what Spell writes; the others ignore it.
	Text string `json:"text"`
}

// Plan turns a request into what the page draws. It scales with the log of
// the count, so 5 gifts clearly beat 1 while 1000 bits don't bury the stream.
func Plan(r Request) (wire.EmoteBurst, error) {
	level := min(math.Log2(float64(max(r.Count, 1))), maxLevel)
	scale := func(base, perLevel float64) int { return int(math.Round(base + perLevel*level)) }
	b := wire.EmoteBurst{Preset: r.Preset, Size: scale(56, 4)}
	switch r.Preset {
	case Explode:
		b.Count = scale(30, 22)
	case Fountain:
		b.Count, b.SpreadMillis = scale(40, 26), scale(3000, 500)
	case Rain:
		b.Count, b.SpreadMillis = scale(50, 35), scale(4000, 600)
	case Firework:
		b.Shells = scale(2, 0.5)
		b.Count, b.SpreadMillis = scale(60, 26), 600*b.Shells
	case Spell:
		text, err := spellable(r.Text)
		if err != nil {
			return wire.EmoteBurst{}, err
		}
		b.Text, b.SpreadMillis = text, scale(4000, 200)
	default:
		return wire.EmoteBurst{}, fmt.Errorf("no preset called %q; use one of %s", r.Preset, strings.Join(Presets, ", "))
	}
	return b, nil
}

func spellable(text string) (string, error) {
	text = strings.Join(strings.Fields(strings.ToUpper(text)), " ")
	if text == "" {
		return "", errors.New("spell needs some text")
	}
	if n := len([]rune(text)); n > maxText {
		return "", fmt.Errorf("spell writes up to %d characters; that's %d", maxText, n)
	}
	if i := strings.IndexFunc(text, func(c rune) bool { return !strings.ContainsRune(spellChars, c) }); i >= 0 {
		return "", fmt.Errorf("spell can't write %q; use letters, numbers and ! ? . ' + - # &", []rune(text[i:])[0])
	}
	return text, nil
}

// ErrNoPage means nothing is showing /emotes, so there's nowhere to draw.
var ErrNoPage = errors.New("no emotes page is open: add the /emotes source to a scene, or open it in a browser")

// Show sends effects to the /emotes pages.
type Show struct {
	Pool  *Pool
	Pages func() int         // how many pages are connected
	Send  func(wire.Command) // to all of them
}

// Fire plans an effect and sends it. An empty pool is fine: the page has
// shapes of its own to throw until chat uses an emote.
func (s *Show) Fire(r Request) error {
	b, err := Plan(r)
	if err != nil {
		return err
	}
	if s.Pages() == 0 {
		return ErrNoPage
	}
	b.URLs = slices.Clip(s.Pool.URLs(maxURLs))
	s.Send(wire.Command{Type: wire.TypeEmotes, Burst: &b})
	return nil
}
