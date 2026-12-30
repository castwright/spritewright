package source

import (
	"context"
	"fmt"
	"math/rand/v2"
	"net/url"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/pack/hats"
)

// MaxDemo is the most chatters a Demo makes up.
const MaxDemo = 300

const (
	demoArrive  = 3 * time.Second        // everyone's on screen this soon…
	demoArrival = 100 * time.Millisecond // …and nobody waits longer than this for the next
	demoEach    = 40 * time.Second       // about how often one chatter talks…
	demoFastest = 250 * time.Millisecond // …unless that's more chat than this
	demoSlowest = 8 * time.Second        // or less than this
)

// demoStream is the stream events a demo goes round, 12 to 20 seconds apart.
// One raid a lap keeps raids further apart than a raid party's two minutes.
var demoStream = []string{
	"follow", "sub", "cheer", "raid", "follow", "cheer",
	"follow", "sub", "follow", "cheer", "sub", "follow",
}

var demoAnimals = []string{
	"Otter", "Badger", "Heron", "Newt", "Moth", "Yak", "Gecko", "Puffin", "Lynx", "Toad",
	"Ferret", "Magpie", "Walrus", "Beetle", "Quokka", "Stoat", "Tapir", "Wombat", "Shrimp", "Crow",
}

var demoLines = []string{
	"hello!", "o7", "just got here, what did I miss?", "gg", "that was close",
	"snack break", "love this song", "wait, what?", "nice one", "lol", "one more round",
	"it's always the last place you look", "good morning from a made-up timezone",
	"I'm not real and even I saw that coming", "how long have you been live?",
	"this is a longer message, so there's a bubble on screen that has to wrap onto a second and third line",
}

var demoColors = []string{"red", "orange", "yellow", "green", "teal", "blue", "purple", "pink", "gold", "#7fd4ff"}

// demoEmotes are drawn here and sent whole, as data: URLs, so a demo never
// fetches an emote from anywhere.
var demoEmotes = []Part{
	demoEmote("DemoSmile", `<circle cx="64" cy="64" r="56" fill="#ffd23f"/><circle cx="44" cy="52" r="8"/><circle cx="84" cy="52" r="8"/><path d="M36 76q28 34 56 0" fill="none" stroke="#000" stroke-width="8" stroke-linecap="round"/>`),
	demoEmote("DemoGhost", `<path d="M20 120V60a44 44 0 0 1 88 0v60l-15-14-14 14-15-14-15 14-14-14z" fill="#e8ecff"/><circle cx="48" cy="58" r="8"/><circle cx="80" cy="58" r="8"/>`),
	demoEmote("DemoMug", `<path d="M84 48h12a18 18 0 0 1 0 40H84" fill="none" stroke="#c8553d" stroke-width="10"/><path d="M20 36h68v60a16 16 0 0 1-16 16H36a16 16 0 0 1-16-16z" fill="#f28f3b"/><path d="M40 24v-14M54 24v-14M68 24v-14" stroke="#fff" stroke-width="6"/>`),
	demoEmote("DemoCat", `<path d="M18 14l28 22h36l28-22v56a46 46 0 0 1-92 0z" fill="#8d99ae"/><circle cx="46" cy="66" r="8"/><circle cx="82" cy="66" r="8"/><path d="M56 84l8 8 8-8" fill="none" stroke="#000" stroke-width="6"/>`),
}

func demoEmote(alt, shapes string) Part {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="128" height="128" viewBox="0 0 128 128">` + shapes + `</svg>`
	return Part{Type: "emote", URL: "data:image/svg+xml," + url.PathEscape(svg), Alt: alt}
}

// Demo is a source with nobody behind it: N made-up chatters who turn up
// within seconds, talk, use the chat commands, and follow, sub, cheer and
// raid. It touches no network. The same seed plays the same show.
type Demo struct {
	N int
	// Command is what a viewer types for one of the chat commands, by id
	// ("jump" → "!jump"), or "" when it's off. nil means the default words.
	Command func(id string) string
	Avatars []string // what they pick from with !avatar
	Seed    uint64

	// Test seams; zero means the real clock.
	Now   func() time.Time
	Sleep func(ctx context.Context, d time.Duration) bool // false once ctx ends
}

// Name is "a demo with N made-up chatters".
func (d *Demo) Name() string { return fmt.Sprintf("a demo with %d made-up chatters", d.N) }

// Run plays the show until ctx ends.
func (d *Demo) Run(ctx context.Context, emit func(Event)) error {
	now, wait := d.Now, d.Sleep
	if now == nil {
		now = time.Now
	}
	if wait == nil {
		wait = sleep
	}
	s := newDemoShow(d)
	var at time.Duration
	for {
		next, e := s.next()
		// Waiting out each gap, rather than for a time on the clock, means a
		// laptop that slept doesn't wake to an hour of chat at once.
		if !wait(ctx, next-at) {
			return nil
		}
		at = next
		e.At = now()
		if e.Stream != nil {
			e.Stream.At = e.At.Format(time.RFC3339)
		}
		emit(e)
	}
}

// demoShow works out what happens next. Times are since the show started.
type demoShow struct {
	*Demo
	rng     *rand.Rand
	arrived int   // how many have turned up
	round   []int // who's still to talk this time round
	sent    int   // messages so far, for their ids
	laps    int   // stream events so far

	chatAt, streamAt time.Duration
}

func newDemoShow(d *Demo) *demoShow {
	return &demoShow{Demo: d, rng: rand.New(rand.NewPCG(d.Seed, uint64(d.N))), streamAt: demoArrive + 2*time.Second}
}

func (s *demoShow) next() (time.Duration, Event) {
	if s.streamAt < s.chatAt {
		at := s.streamAt
		s.streamAt += 12*time.Second + time.Duration(s.rng.Int64N(int64(8*time.Second)))
		return at, s.stream()
	}
	at := s.chatAt
	if s.arrived < s.N {
		s.chatAt += min(demoArrive/time.Duration(s.N), demoArrival)
		s.arrived++
		return at, s.arrive(s.arrived)
	}
	gap := min(max(demoEach/time.Duration(s.N), demoFastest), demoSlowest)
	s.chatAt += gap/2 + time.Duration(s.rng.Int64N(int64(gap)))
	return at, s.talk()
}

// demoUser is chatter n, from 1. No Twitch login has a hyphen in it, so the
// ids can't be anyone's.
func demoUser(n int) User {
	id := fmt.Sprintf("spritewright-demo-%d", n)
	u := User{ID: id, Login: id, Display: fmt.Sprintf("Demo%s%d", demoAnimals[(n-1)%len(demoAnimals)], n)}
	switch {
	case n%10 == 0:
		u.Roles = []string{"moderator"}
	case n%3 == 0:
		u.Roles = []string{"subscriber"}
	}
	return u
}

func (s *demoShow) say(n int, parts ...Part) Event {
	s.sent++
	return Event{
		Kind: KindChat, Platform: "twitch", ChatKind: "chat",
		MessageID: fmt.Sprintf("demo-%d", s.sent), User: demoUser(n), Parts: parts,
	}
}

// arrive is a first message. Most hop on without a word, or a big demo opens
// with a wall of bubbles.
func (s *demoShow) arrive(n int) Event {
	if text := s.command("jump"); text != "" && n%4 != 1 {
		return s.say(n, Part{Type: "text", Text: text})
	}
	return s.say(n, Part{Type: "text", Text: "hello!"})
}

// talk is the next chatter's line or command. Everyone gets a turn before
// anyone gets two, so nobody goes quiet long enough to leave.
func (s *demoShow) talk() Event {
	if len(s.round) == 0 {
		s.round = s.rng.Perm(s.N)
	}
	n := s.round[0] + 1
	s.round = s.round[1:]
	if text := s.typed(n); text != "" {
		return s.say(n, Part{Type: "text", Text: text})
	}
	line := pick(s.rng, demoLines)
	if s.rng.IntN(4) > 0 {
		return s.say(n, Part{Type: "text", Text: line})
	}
	return s.say(n, Part{Type: "text", Text: line + " "}, pick(s.rng, demoEmotes))
}

// typed is a command for chatter n to use, or "" when they're just talking
// or that command's off.
func (s *demoShow) typed(n int) string {
	id, arg := "", ""
	switch r := s.rng.IntN(100); {
	case r < 10:
		id = "jump"
	case r < 17:
		id, arg = "color", pick(s.rng, demoColors)
	case r < 24:
		if len(s.Avatars) == 0 {
			return ""
		}
		id, arg = "avatar", pick(s.rng, s.Avatars)
	case r < 30:
		if s.N < 2 {
			return ""
		}
		id, arg = "attack", s.other(n)
	case r < 31:
		id = "avatars"
	case r < 37:
		id = "dance"
	case r < 42:
		if s.N < 2 {
			return ""
		}
		id, arg = "hug", s.other(n)
	case r < 44:
		id = "sit"
	case r < 50:
		id, arg = "hat", hats.All[s.rng.IntN(len(hats.All))].ID
	default:
		return ""
	}
	text := s.command(id)
	if text == "" {
		return ""
	}
	return strings.TrimSpace(text + " " + arg)
}

// other is how anyone but chatter n is called in a command.
func (s *demoShow) other(n int) string {
	return "@" + demoUser((n+s.rng.IntN(s.N-1))%s.N+1).Display
}

func (s *demoShow) command(id string) string {
	if s.Command == nil {
		return "!" + id
	}
	return s.Command(id)
}

func (s *demoShow) stream() Event {
	kind := demoStream[s.laps%len(demoStream)]
	s.laps++
	u := demoUser(s.rng.IntN(s.N) + 1)
	se := &StreamEvent{
		Platform: "twitch", Kind: kind, Test: true,
		User: StreamUser{ID: u.ID, Login: u.Login, Display: u.Display},
	}
	switch kind {
	case "cheer":
		se.Amount = &StreamAmount{Bits: pick(s.rng, []int64{100, 250, 500, 1000})}
	case "raid":
		se.Amount = &StreamAmount{Viewers: 5 + s.rng.Int64N(40)}
	}
	return Event{Kind: KindStream, Platform: "twitch", User: u, Stream: se}
}

func pick[T any](rng *rand.Rand, from []T) T { return from[rng.IntN(len(from))] }
