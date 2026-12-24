package emotes

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/source"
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
	// Channel is a raider's Twitch channel id, and Login their login. Rain
	// falls in their emotes when it has them; the others ignore it.
	Channel string `json:"channel"`
	Login   string `json:"login"`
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
	// Lookup finds the emotes a Twitch channel has added, by its id. nil
	// means don't.
	Lookup func(ctx context.Context, channel string) []string
	// Own fills in when chat hasn't used enough emotes; nil means don't.
	Own *Own

	// mu also keeps sends in order: a burst never follows the command that
	// takes its emotes away.
	mu    sync.Mutex
	chat  ChatConfig
	land  bool
	last  time.Time // the last burst chat set off
	raids []*raid
}

// raid is a rain that's looking for its emotes, or was sent lately.
type raid struct {
	viewers []source.ViewerID // the raider: by id, and by login
	banned  bool
	urls    []string  // their channel's emotes, once sent
	until   time.Time // when the rain is over; zero while looking
}

// rainFor is longer than the longest rain stays up, its pile included.
const rainFor = 90 * time.Second

// SetLand is whether emotes land and pile up, or fall off the bottom.
func (s *Show) SetLand(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.land = on
}

// Handle keeps up with chat and its moderation. What a moderator removes
// leaves the pool, and any effect that's playing. It's meant for every event.
func (s *Show) Handle(e source.Event, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	gone := s.Pool.Handle(e)
	if e.Kind == source.KindClear && e.Platform == "" {
		s.Send(wire.Command{Type: wire.TypeEmotesDrop})
		return
	}
	s.raids = slices.DeleteFunc(s.raids, func(r *raid) bool { return !r.until.IsZero() && now.After(r.until) })
	if e.Kind == source.KindDeleteUser {
		for _, r := range s.raids {
			if slices.Contains(r.viewers, e.Viewer()) {
				r.banned = true
				gone = append(gone, r.urls...)
			}
		}
	}
	if len(gone) > 0 {
		s.Send(wire.Command{Type: wire.TypeEmotesDrop, URLs: gone})
	}
}

// Fire plans an effect and sends it, in the emotes chat has used, then the
// channel's own. Having neither is fine: the page has shapes to throw.
func (s *Show) Fire(r Request) error {
	b, err := Plan(r)
	if err != nil {
		return err
	}
	if s.Pages() == 0 {
		return ErrNoPage
	}
	if r.Preset == Rain && (r.Channel != "" || r.Login != "") {
		// Finding the raider's emotes takes a moment, and whoever asked for the
		// effect shouldn't wait for it.
		go s.raid(r, b)
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send(b, s.Own.Fill(s.Pool.URLs(maxURLs), maxURLs))
	return nil
}

func (s *Show) send(b wire.EmoteBurst, urls []string) {
	b.URLs, b.Land = slices.Clip(urls), s.land
	s.Send(wire.Command{Type: wire.TypeEmotes, Burst: &b})
}

// raid sends a raid's rain in the emotes the raider's channel has added, else
// ones the raider has used in this chat, else everyone's. A raider who's
// banned before it's ready gets everyone's.
func (s *Show) raid(r Request, b wire.EmoteBurst) {
	// Chat through Chatwright is keyed by login, other chat by id.
	this := &raid{viewers: []source.ViewerID{
		source.NewViewerID("twitch", r.Channel), source.NewViewerID("twitch", strings.ToLower(r.Login)),
	}}
	s.mu.Lock()
	s.raids = append(s.raids, this)
	s.mu.Unlock()

	var urls []string
	if s.Lookup != nil && r.Channel != "" {
		ctx, cancel := context.WithTimeout(context.Background(), lookupBudget)
		defer cancel()
		urls = slices.Clone(s.Lookup(ctx, r.Channel))
		rand.Shuffle(len(urls), func(i, j int) { urls[i], urls[j] = urls[j], urls[i] })
		urls = urls[:min(len(urls), maxURLs)]
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	this.until = time.Now().Add(rainFor)
	if this.banned {
		urls = nil
	}
	this.urls = urls
	if len(urls) == 0 {
		urls = s.Pool.From(maxURLs, this.viewers...)
	}
	if len(urls) == 0 {
		urls = s.Own.Fill(s.Pool.URLs(maxURLs), maxURLs)
	}
	s.send(b, urls)
}
