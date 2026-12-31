package avatars

import (
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// Look is which pack and sprite a viewer's avatar uses, and the name tag
// colour they chose (empty: their platform's, or one picked for them).
type Look struct {
	Pack, Sprite, Color string
	Own                 bool // they'd sooner wear this than their questwright hero
}

// Chooser picks a new avatar's look. #8 will remember viewers' choices;
// until then it's a stable pick from the viewer id.
type Chooser func(viewer source.ViewerID) Look

// Engine owns every live avatar. Handle and Tick return the commands for
// the overlay; Snapshot is what a newly connected page gets. Its methods
// are safe to call from different goroutines.
type Engine struct {
	// Commands, when set, sees each chat event before the engine does. It
	// returns the event to handle (a hidden command's text taken out) and,
	// optionally, what to do once the sender's avatar exists.
	Commands func(source.Event) (source.Event, func(time.Time) []wire.Command)
	// Heroes, when set, brings Run who's playing questwright.
	Heroes <-chan []Hero
	// HeroLook is the look for a hero's class.
	HeroLook func(class string) Look
	// Speed, when set, is how fast a pack's avatar walks, times WalkSpeed.
	Speed func(pack, sprite string) float64

	cfg    Config
	choose Chooser
	rng    *rand.Rand

	mu      sync.Mutex
	avatars map[source.ViewerID]*avatar
	heroes  []Hero                           // online now, highest level first
	heroOf  map[source.ViewerID]*Hero        // by chatterKey
	recheck bool                             // the config changed: go over the heroes on the next tick
	relook  func(source.ViewerID, Look) Look // set by Relook, for the next tick
	removed map[source.ViewerID]bool         // by chatterKey: banned or timed out, and not back yet
}

type avatar struct {
	wire.Avatar
	own      Look   // what they wear when they aren't showing their hero
	hero     string // the hero's id, on an avatar that's a hero nobody's chatting as
	spawned  time.Time
	lastChat time.Time

	// Movement: x is where it was at from; it reaches target at until
	// (walk), or until is when the current state ends (idle, jump, fall, dance, hug).
	from   time.Time
	target float64
	until  time.Time

	sitting bool    // sits back down whenever something else ends
	hugging *avatar // who it's walking over to hug

	bubble  string // message id of the bubble showing, "" for none
	bubbled time.Time
}

// New returns an engine. rng drives wandering; pass a seeded one in tests.
func New(cfg Config, choose Chooser, rng *rand.Rand) *Engine {
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	return &Engine{cfg: cfg.withDefaults(), choose: choose, rng: rng, avatars: map[source.ViewerID]*avatar{}, removed: map[source.ViewerID]bool{}}
}

// SetConfig changes how the engine behaves from now on. Live avatars stay;
// a lower cap trims the oldest on the next spawn, a shorter idle timeout on
// the next tick.
func (e *Engine) SetConfig(cfg Config) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cfg = cfg.withDefaults()
	e.recheck = true
}

// Relook goes over the live chat avatars on the next tick: pick gets each
// viewer and the look they have now, heroes aside, and returns the one they
// should have. Colours stay.
func (e *Engine) Relook(pick func(viewer source.ViewerID, now Look) Look) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.relook, e.recheck = pick, true
}

// Len is how many avatars are live.
func (e *Engine) Len() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.avatars)
}

// Snapshot is every live avatar, oldest first, where it is at now.
func (e *Engine) Snapshot(now time.Time) []wire.Avatar {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]wire.Avatar, 0, len(e.avatars))
	for _, a := range e.ordered() {
		w := a.Avatar
		w.X = a.posAt(now)
		out = append(out, w)
	}
	return out
}

// ordered is the avatars oldest first. Callers hold mu.
func (e *Engine) ordered() []*avatar {
	all := make([]*avatar, 0, len(e.avatars))
	for _, a := range e.avatars {
		all = append(all, a)
	}
	slices.SortFunc(all, func(a, b *avatar) int {
		if c := a.spawned.Compare(b.spawned); c != 0 {
			return c
		}
		return compareStrings(a.ID, b.ID)
	})
	return all
}

func compareStrings(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// posAt is where the avatar is at t: part way along a walk, or where it
// stands.
func (a *avatar) posAt(t time.Time) float64 {
	if a.State != wire.StateWalk || !t.Before(a.until) {
		if a.State == wire.StateWalk {
			return a.target
		}
		return a.X
	}
	total := a.until.Sub(a.from).Seconds()
	if total <= 0 {
		return a.target
	}
	f := t.Sub(a.from).Seconds() / total
	return a.X + (a.target-a.X)*f
}

// Handle applies one event and returns the overlay commands it causes.
func (e *Engine) Handle(ev source.Event, now time.Time) []wire.Command {
	e.mu.Lock()
	defer e.mu.Unlock()
	switch ev.Kind {
	case source.KindChat:
		return e.chat(ev, now)
	case source.KindDelete:
		for _, a := range e.avatars {
			if a.bubble != "" && a.bubble == ev.MessageID {
				a.bubble = ""
				return []wire.Command{{Type: wire.TypeUnsay, ID: a.ID, MessageID: ev.MessageID}}
			}
		}
	case source.KindDeleteUser:
		// Their hero goes too, and stays away until they chat again.
		e.removed[chatterKey(ev.Viewer())] = true
		out := e.takeOver(ev.Viewer())
		if a := e.avatars[ev.Viewer()]; a != nil {
			out = append(out, e.despawn(a))
		}
		return out
	case source.KindStream:
		return e.stream(ev, now)
	case source.KindClear:
		var out []wire.Command
		for _, a := range e.ordered() {
			if a.bubble != "" && (ev.Platform == "" || platformOf(a.ID) == ev.Platform) {
				out = append(out, wire.Command{Type: wire.TypeUnsay, ID: a.ID, MessageID: a.bubble})
				a.bubble = ""
			}
		}
		return out
	}
	return nil
}

func platformOf(id string) string {
	for i := 0; i < len(id); i++ {
		if id[i] == ':' {
			return id[:i]
		}
	}
	return ""
}

func (e *Engine) mayChat(ev source.Event) bool {
	if ev.ChatKind == "system" {
		return false // a platform notice, not a viewer talking
	}
	u := ev.User
	return !e.cfg.ignored(u.Login, u.ID, u.Display)
}

func (e *Engine) maySpawn(ev source.Event) bool {
	if e.cfg.Spawn != SpawnSubscribers {
		return true
	}
	for _, r := range ev.User.Roles {
		switch r {
		case "subscriber", "member", "vip", "moderator", "broadcaster":
			return true
		}
	}
	return false
}

// chat spawns the viewer's avatar if it isn't live and shows the message.
func (e *Engine) chat(ev source.Event, now time.Time) []wire.Command {
	if !e.mayChat(ev) {
		return nil
	}
	id := ev.Viewer()
	if ev.Ask != nil && e.removed[chatterKey(id)] {
		return nil // chatting again shows a ban is over; a click on the panel doesn't
	}
	delete(e.removed, chatterKey(id))
	var out []wire.Command
	a := e.avatars[id]
	if a == nil {
		if !e.maySpawn(ev) {
			return nil
		}
		out = append(e.takeOver(id), e.makeRoom()...)
		a = e.spawn(ev, now)
		out = append(out, wire.Command{Type: wire.TypeSpawn, Avatar: &a.Avatar})
	} else if ev.User.Display != "" && ev.User.Display != a.Name {
		a.Name = ev.User.Display // a rename shows on the next spawn; keep it current
	}
	a.lastChat = now

	parts := e.bubbleParts(ev.Parts)
	if len(parts) == 0 {
		return out
	}
	a.bubble = ev.MessageID
	a.bubbled = now
	out = append(out, wire.Command{
		Type: wire.TypeSay, ID: a.ID, MessageID: ev.MessageID, Parts: parts,
		TTLMillis: int(e.bubbleTTL(parts) / time.Millisecond),
	})
	return out
}

func (e *Engine) spawn(ev source.Event, now time.Time) *avatar {
	id := ev.Viewer()
	look := Look{Pack: "default", Sprite: ""}
	if e.choose != nil {
		look = e.choose(id)
	}
	a := e.place(id, ev.User.Display, ev.User.Color, look, now)
	e.dress(a)
	return a
}

// place puts a new avatar on the stage.
func (e *Engine) place(id source.ViewerID, name, color string, look Look, now time.Time) *avatar {
	facing := 1
	if e.rng.IntN(2) == 0 {
		facing = -1
	}
	a := &avatar{
		Avatar: wire.Avatar{
			ID:     string(id),
			Name:   name,
			Color:  nameColor(id, color),
			Pack:   look.Pack,
			Sprite: look.Sprite,
			X:      e.randomX(),
			Facing: facing,
			State:  wire.StateIdle,
		},
		own:     look,
		spawned: now,
		from:    now,
		until:   now.Add(e.idleFor()),
	}
	if look.Color != "" {
		a.Color = look.Color
	}
	a.target = a.X
	e.avatars[id] = a
	return a
}

func (e *Engine) despawn(a *avatar) wire.Command {
	delete(e.avatars, source.ViewerID(a.ID))
	return wire.Command{Type: wire.TypeDespawn, ID: a.ID}
}

// bubbleParts trims a message for a bubble: text to BubbleText characters,
// at most 8 emotes.
func (e *Engine) bubbleParts(parts []source.Part) []source.Part {
	var out []source.Part
	budget := e.cfg.BubbleText
	emotes := 0
	for _, p := range parts {
		switch p.Type {
		case "text":
			if budget <= 0 || p.Text == "" {
				continue
			}
			t := p.Text
			if n := utf8.RuneCountInString(t); n > budget {
				t = string([]rune(t)[:budget]) + "…"
				budget = 0
			} else {
				budget -= n
			}
			out = append(out, source.Part{Type: "text", Text: t})
		case "emote":
			if emotes < 8 && p.URL != "" {
				emotes++
				out = append(out, p)
			}
		}
	}
	// A message of only spaces says nothing.
	for _, p := range out {
		if p.Type == "emote" || strings.TrimSpace(p.Text) != "" {
			return out
		}
	}
	return nil
}

// bubbleTTL is BubbleTTL plus a little per character, at most 3× it.
func (e *Engine) bubbleTTL(parts []source.Part) time.Duration {
	n := 0
	for _, p := range parts {
		n += utf8.RuneCountInString(p.Text)
		if p.Type == "emote" {
			n += 3
		}
	}
	ttl := e.cfg.BubbleTTL + time.Duration(n)*60*time.Millisecond
	return min(ttl, 3*e.cfg.BubbleTTL)
}

// Tick moves the avatars on: idle ones may set off, walks and jumps finish,
// quiet viewers' avatars leave. Call it a few times a second.
func (e *Engine) Tick(now time.Time) []wire.Command {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []wire.Command
	if e.recheck {
		e.recheck = false
		if e.relook != nil {
			for _, a := range e.ordered() {
				if a.hero == "" {
					look := e.relook(source.ViewerID(a.ID), a.own)
					a.own.Pack, a.own.Sprite, a.own.Own = look.Pack, look.Sprite, look.Own
				}
			}
			e.relook = nil
		}
		// This dresses everyone, so it sends the new looks too.
		out = e.setHeroes(e.heroes, now)
	}
	for _, a := range e.ordered() {
		if a.hero == "" && now.Sub(a.lastChat) >= e.cfg.IdleTimeout {
			out = append(out, e.despawn(a))
			continue
		}
		if a.bubble != "" && now.Sub(a.bubbled) > 3*e.cfg.BubbleTTL {
			a.bubble = "" // the overlay has dropped it by now
		}
		if now.Before(a.until) {
			continue
		}
		if a.State == wire.StateWalk && a.hugging != nil {
			out = append(out, e.embrace(a, now)...)
			continue
		}
		if a.State == wire.StateIdle && e.awaited(a) {
			continue
		}
		if cmd, ok := e.next(a, now); ok {
			out = append(out, cmd)
		}
	}
	return out
}

// next is an avatar's next state once its current one has run out.
func (e *Engine) next(a *avatar, now time.Time) (wire.Command, bool) {
	switch a.State {
	case wire.StateWalk:
		a.X = a.target
		return e.idle(a, now), true
	case wire.StateJump:
		a.State = wire.StateFall
		a.from, a.until = now, now.Add(400*time.Millisecond)
		return wire.Command{Type: wire.TypeMove, ID: a.ID, State: wire.StateFall, X: a.X}, true
	case wire.StateFall, wire.StateDance, wire.StateHug:
		return e.idle(a, now), true
	case wire.StateSit:
		if a.sitting {
			return wire.Command{}, false // until its viewer says otherwise
		}
		return e.idle(a, now), true
	}
	// Idle has run out: mostly wander, sometimes hop or sit a while, sometimes stay.
	switch r := e.rng.Float64(); {
	case r < 0.60:
		return e.walk(a, now), true
	case r < 0.70:
		return e.jump(a, now), true
	case r < 0.80:
		return e.pose(a, wire.StateSit, e.restFor(), now), true
	default:
		a.until = now.Add(e.idleFor())
		return wire.Command{}, false
	}
}

// idle puts a at rest where it is: standing, or sitting if that's what its
// viewer asked for.
func (e *Engine) idle(a *avatar, now time.Time) wire.Command {
	if a.sitting {
		return e.pose(a, wire.StateSit, 0, now)
	}
	return e.pose(a, wire.StateIdle, e.idleFor(), now)
}

func (e *Engine) walk(a *avatar, now time.Time) wire.Command {
	return e.walkFromTo(a, e.randomX(), now)
}

// walkFromTo sends a walking from where it is to target.
func (e *Engine) walkFromTo(a *avatar, target float64, now time.Time) wire.Command {
	if math.Abs(target-a.X) < 1 {
		return e.idle(a, now)
	}
	return e.walkAt(a, target, e.pace(a)*(0.8+0.4*e.rng.Float64()), now)
}

// pace is how fast a walks, before the bit of chance.
func (e *Engine) pace(a *avatar) float64 {
	if e.Speed == nil {
		return e.cfg.WalkSpeed
	}
	return e.cfg.WalkSpeed * e.Speed(a.Pack, a.Sprite)
}

func (e *Engine) walkAt(a *avatar, target, speed float64, now time.Time) wire.Command {
	dist := math.Abs(target - a.X)
	a.hugging = nil
	a.State = wire.StateWalk
	a.target = target
	if target < a.X {
		a.Facing = -1
	} else {
		a.Facing = 1
	}
	a.from = now
	a.until = now.Add(time.Duration(dist / speed * float64(time.Second)))
	return wire.Command{Type: wire.TypeMove, ID: a.ID, State: wire.StateWalk, X: target, Speed: speed}
}

func (e *Engine) jump(a *avatar, now time.Time) wire.Command {
	a.hugging = nil
	a.State = wire.StateJump
	a.from, a.until = now, now.Add(500*time.Millisecond)
	return wire.Command{Type: wire.TypeMove, ID: a.ID, State: wire.StateJump, X: a.X}
}

// Jump makes a viewer's avatar jump now, as !jump will (#7). It reports
// whether the viewer has a live avatar that isn't mid-air.
func (e *Engine) Jump(viewer source.ViewerID, now time.Time) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil || a.State == wire.StateJump || a.State == wire.StateFall {
		return wire.Command{}, false
	}
	a.X = a.posAt(now)
	return e.jump(a, now), true
}

func (e *Engine) idleFor() time.Duration {
	return time.Duration(2000+e.rng.IntN(5000)) * time.Millisecond
}

// restFor is how long an avatar that sat down by itself stays there.
func (e *Engine) restFor() time.Duration {
	return time.Duration(8000+e.rng.IntN(12000)) * time.Millisecond
}

func (e *Engine) randomX() float64 {
	span := e.cfg.StageWidth - 2*e.cfg.Margin
	if span <= 0 {
		return e.cfg.StageWidth / 2
	}
	return float64(int(e.cfg.Margin + e.rng.Float64()*span))
}

// nameColors are name tag colours for viewers whose platform gives none
// (YouTube), picked by viewer so each keeps theirs.
var nameColors = []string{
	"#ff7a7a", "#ffb35c", "#ffe066", "#8ee66a", "#5ce0c6",
	"#66b8ff", "#a78bff", "#ff85d6", "#c9c9c9", "#ffd1a1",
}

func nameColor(id source.ViewerID, given string) string {
	if given != "" {
		return given
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return nameColors[h.Sum32()%uint32(len(nameColors))]
}

// Color sets a viewer's name tag colour.
func (e *Engine) Color(viewer source.ViewerID, color string) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	a.Color = color
	return e.update(a), true
}

// SetLook changes a viewer's pack and sprite. It shows at once, over their
// hero too: they've just asked for it.
func (e *Engine) SetLook(viewer source.ViewerID, look Look) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	a.own.Pack, a.own.Sprite, a.own.Own = look.Pack, look.Sprite, true
	e.dress(a)
	return e.update(a), true
}

// ShowHero says whether a viewer who plays shows up as their hero or as their
// own avatar. The one they aren't showing is kept.
func (e *Engine) ShowHero(viewer source.ViewerID, hero bool) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	a.own.Own = !hero
	e.dress(a)
	return e.update(a), true
}

// Leave takes a viewer's avatar off the screen. They can come back like anyone.
func (e *Engine) Leave(viewer source.ViewerID) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	return e.despawn(a), true
}

// Present is a viewer's live avatar, wearing what they picked even while their
// hero's look covers it. ok is false when they aren't on screen.
func (e *Engine) Present(viewer source.ViewerID) (now wire.Avatar, picked Look, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Avatar{}, Look{}, false
	}
	return a.Avatar, a.own, true
}

func (e *Engine) update(a *avatar) wire.Command {
	w := a.Avatar
	return wire.Command{Type: wire.TypeUpdate, ID: a.ID, Avatar: &w}
}

// other finds the avatar a viewer means by login or name: on a's platform,
// and not a itself. It's nil when there's none.
func (e *Engine) other(a *avatar, name string) *avatar {
	if name == "" { // a raid party's names are empty too
		return nil
	}
	for _, v := range e.ordered() {
		if v == a || platformOf(v.ID) != platformOf(a.ID) {
			continue
		}
		user := v.ID[len(platformOf(v.ID))+1:]
		if strings.EqualFold(user, name) || strings.EqualFold(v.Name, name) {
			return v
		}
	}
	return nil
}

// CanReach reports whether Attack or Hug would find target for viewer.
func (e *Engine) CanReach(viewer source.ViewerID, target string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	return a != nil && e.other(a, target) != nil
}

// Attack has a viewer's avatar swing at another's, found by login or name
// on the same platform: the attacker turns to face them and attacks, and
// the target is knocked into a hop.
func (e *Engine) Attack(attacker source.ViewerID, target string, now time.Time) ([]wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[attacker]
	if a == nil {
		return nil, false
	}
	victim := e.other(a, target)
	if victim == nil {
		return nil, false
	}
	a.X = a.posAt(now)
	victim.X = victim.posAt(now)
	a.face(victim)
	out := []wire.Command{e.idle(a, now), e.update(a), {Type: wire.TypeAct, ID: a.ID, Name: "attack"}}
	if victim.State != wire.StateJump && victim.State != wire.StateFall {
		out = append(out, e.jump(victim, now))
	}
	return out, true
}

// Say puts text in a viewer's bubble, as the engine itself (!avatars'
// answer). It reports whether they have an avatar.
func (e *Engine) Say(viewer source.ViewerID, text string, now time.Time) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	parts := e.bubbleParts([]source.Part{{Type: "text", Text: text}})
	a.bubble, a.bubbled = "", now
	return wire.Command{Type: wire.TypeSay, ID: a.ID, Parts: parts, TTLMillis: int(e.bubbleTTL(parts) / time.Millisecond)}, true
}
