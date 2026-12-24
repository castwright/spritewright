package avatars

import (
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

var t0 = time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)

func newEngine(cfg Config) *Engine {
	return New(cfg, func(source.ViewerID) Look { return Look{Pack: "default", Sprite: "slime"} }, rand.New(rand.NewPCG(1, 2)))
}

func chat(platform, id, name, msgID, text string, roles ...string) source.Event {
	return source.Event{
		Kind: source.KindChat, Platform: platform, MessageID: msgID, ChatKind: "chat",
		User:  source.User{ID: id, Login: id, Display: name, Roles: roles},
		Parts: []source.Part{{Type: "text", Text: text}},
	}
}

func types(cmds []wire.Command) string {
	var s []string
	for _, c := range cmds {
		s = append(s, c.Type)
	}
	return strings.Join(s, ",")
}

func TestFirstChatSpawnsAndSays(t *testing.T) {
	e := newEngine(Config{})
	cmds := e.Handle(chat("twitch", "solder_fumes", "Solder_Fumes", "m1", "that cap is cooked"), t0)
	if types(cmds) != "spawn,say" {
		t.Fatalf("commands = %s", types(cmds))
	}
	a := cmds[0].Avatar
	if a.ID != "twitch:solder_fumes" || a.Name != "Solder_Fumes" || a.Pack != "default" || a.Sprite != "slime" || a.State != wire.StateIdle {
		t.Fatalf("avatar = %+v", a)
	}
	if a.X < 40 || a.X > 1880 || (a.Facing != 1 && a.Facing != -1) {
		t.Fatalf("placed at %v facing %d", a.X, a.Facing)
	}
	if !strings.HasPrefix(a.Color, "#") {
		t.Fatalf("no name colour: %q", a.Color)
	}
	say := cmds[1]
	if say.ID != a.ID || say.MessageID != "m1" || say.Parts[0].Text != "that cap is cooked" || say.TTLMillis < 5000 {
		t.Fatalf("say = %+v", say)
	}

	// Their next message only talks.
	if got := types(e.Handle(chat("twitch", "solder_fumes", "Solder_Fumes", "m2", "again"), t0.Add(time.Second))); got != "say" {
		t.Fatalf("second chat = %s", got)
	}
	if e.Len() != 1 {
		t.Fatalf("Len = %d", e.Len())
	}
}

func TestSamePersonOtherPlatformIsAnotherAvatar(t *testing.T) {
	e := newEngine(Config{})
	e.Handle(chat("twitch", "fluxpen", "Flux Pen", "1", "hi"), t0)
	e.Handle(chat("youtube", "fluxpen", "Flux Pen", "2", "hi"), t0)
	if e.Len() != 2 {
		t.Fatalf("Len = %d, want 2: identity is platform + id", e.Len())
	}
}

func TestWhoNeverSpawns(t *testing.T) {
	e := newEngine(Config{Ignore: []string{"nightbot", "Spammy"}})
	bot := chat("twitch", "nightbot", "Nightbot", "1", "!commands")
	byName := chat("youtube", "UCx", "spammy", "2", "buy followers")
	system := chat("twitch", "examplesub", "ExampleSub", "3", "ExampleSub subscribed")
	system.ChatKind = "system"
	blank := chat("twitch", "quiet", "Quiet", "4", "   ")
	for _, ev := range []source.Event{bot, byName, system} {
		if cmds := e.Handle(ev, t0); len(cmds) != 0 {
			t.Errorf("%s spawned: %s", ev.User.Display, types(cmds))
		}
	}
	// A blank message still spawns its sender, with no bubble.
	if got := types(e.Handle(blank, t0)); got != "spawn" {
		t.Errorf("blank message = %s, want spawn only", got)
	}
}

func TestSubscribersOnly(t *testing.T) {
	e := newEngine(Config{Spawn: SpawnSubscribers})
	if cmds := e.Handle(chat("twitch", "lurker", "Lurker", "1", "hi"), t0); len(cmds) != 0 {
		t.Fatalf("non-sub spawned: %s", types(cmds))
	}
	for i, role := range []string{"subscriber", "member", "vip", "moderator", "broadcaster"} {
		ev := chat("twitch", role, role, string(rune('a'+i)), "hi", role)
		if got := types(e.Handle(ev, t0)); got != "spawn,say" {
			t.Errorf("%s: %s", role, got)
		}
	}
}

func TestCapRemovesOldestFirst(t *testing.T) {
	e := newEngine(Config{MaxAvatars: 2})
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	e.Handle(chat("twitch", "b", "B", "2", "hi"), t0.Add(time.Second))
	e.Handle(chat("twitch", "a", "A", "3", "still here"), t0.Add(2*time.Second)) // talking doesn't make A younger
	cmds := e.Handle(chat("twitch", "c", "C", "4", "hi"), t0.Add(3*time.Second))
	if types(cmds) != "despawn,spawn,say" || cmds[0].ID != "twitch:a" {
		t.Fatalf("commands = %s %+v", types(cmds), cmds[0])
	}
	snap := e.Snapshot(t0.Add(3 * time.Second))
	if len(snap) != 2 || snap[0].ID != "twitch:b" || snap[1].ID != "twitch:c" {
		t.Fatalf("snapshot = %+v", snap)
	}
}

func TestIdleTimeoutDespawns(t *testing.T) {
	e := newEngine(Config{IdleTimeout: time.Minute})
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	e.Handle(chat("twitch", "b", "B", "2", "hi"), t0.Add(30*time.Second))
	cmds := e.Tick(t0.Add(time.Minute))
	var gone []string
	for _, c := range cmds {
		if c.Type == wire.TypeDespawn {
			gone = append(gone, c.ID)
		}
	}
	if len(gone) != 1 || gone[0] != "twitch:a" {
		t.Fatalf("despawned %v, want only twitch:a", gone)
	}
	if e.Len() != 1 {
		t.Fatalf("Len = %d", e.Len())
	}
}

func TestModerationRemovesBubbleOrAvatar(t *testing.T) {
	e := newEngine(Config{})
	e.Handle(chat("twitch", "a", "A", "m1", "something rude"), t0)
	e.Handle(chat("youtube", "b", "B", "m2", "fine"), t0)

	del := source.Event{Kind: source.KindDelete, Platform: "twitch", MessageID: "m1"}
	if cmds := e.Handle(del, t0); types(cmds) != "unsay" || cmds[0].ID != "twitch:a" || cmds[0].MessageID != "m1" {
		t.Fatalf("delete = %s %+v", types(cmds), cmds)
	}
	if cmds := e.Handle(del, t0); len(cmds) != 0 {
		t.Fatalf("second delete = %s", types(cmds))
	}

	clearYT := source.Event{Kind: source.KindClear, Platform: "youtube"}
	if cmds := e.Handle(clearYT, t0); types(cmds) != "unsay" || cmds[0].ID != "youtube:b" {
		t.Fatalf("clear youtube = %s", types(cmds))
	}

	ban := source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "a"}}
	if cmds := e.Handle(ban, t0); types(cmds) != "despawn" || cmds[0].ID != "twitch:a" {
		t.Fatalf("ban = %s", types(cmds))
	}
	if cmds := e.Handle(ban, t0); len(cmds) != 0 {
		t.Fatalf("ban of someone with no avatar = %s", types(cmds))
	}
	if e.Len() != 1 {
		t.Fatalf("Len = %d", e.Len())
	}
}

func TestClearAllPlatforms(t *testing.T) {
	e := newEngine(Config{})
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	e.Handle(chat("youtube", "b", "B", "2", "hi"), t0)
	if cmds := e.Handle(source.Event{Kind: source.KindClear}, t0); types(cmds) != "unsay,unsay" {
		t.Fatalf("clear = %s", types(cmds))
	}
}

func TestBubbleTrimming(t *testing.T) {
	e := newEngine(Config{BubbleText: 10})
	ev := chat("twitch", "a", "A", "1", "")
	ev.Parts = []source.Part{{Type: "text", Text: "0123456789abcdef"}, {Type: "text", Text: "more"}}
	for range 10 {
		ev.Parts = append(ev.Parts, source.Part{Type: "emote", URL: "https://e/1.png", Alt: "Kappa"})
	}
	cmds := e.Handle(ev, t0)
	say := cmds[len(cmds)-1]
	if say.Parts[0].Text != "0123456789…" {
		t.Fatalf("text = %q", say.Parts[0].Text)
	}
	emotes := 0
	for _, p := range say.Parts {
		if p.Type == "emote" {
			emotes++
		}
		if p.Text == "more" {
			t.Fatal("text past the budget was kept")
		}
	}
	if emotes != 8 {
		t.Fatalf("emotes = %d, want 8", emotes)
	}
	if say.TTLMillis > 15000 {
		t.Fatalf("ttl = %d, want at most 3× 5 s", say.TTLMillis)
	}
}

// Over a few simulated minutes every avatar wanders, stays on stage, and
// walks finish where they said they would.
func TestWandering(t *testing.T) {
	e := newEngine(Config{StageWidth: 800, Margin: 20, IdleTimeout: time.Hour})
	for i, id := range []string{"a", "b", "c"} {
		e.Handle(chat("twitch", id, id, string(rune('1'+i)), "hi"), t0)
	}
	states := map[string]int{}
	walking := map[string]wire.Command{}
	for step := 1; step <= 1200; step++ { // 5 minutes at 4 ticks a second
		now := t0.Add(time.Duration(step) * 250 * time.Millisecond)
		for _, c := range e.Tick(now) {
			if c.Type != wire.TypeMove {
				t.Fatalf("unexpected %s", c.Type)
			}
			states[c.State]++
			if c.X < 20 || c.X > 780 {
				t.Fatalf("%s heading off stage to %v", c.ID, c.X)
			}
			if prev, ok := walking[c.ID]; ok && c.State == wire.StateIdle && c.X != prev.X {
				t.Fatalf("%s stopped at %v, but was walking to %v", c.ID, c.X, prev.X)
			}
			delete(walking, c.ID)
			if c.State == wire.StateWalk {
				if c.Speed < 48 || c.Speed > 72 {
					t.Fatalf("speed %v", c.Speed)
				}
				walking[c.ID] = c
			}
		}
		for _, a := range e.Snapshot(now) {
			if a.X < 20 || a.X > 780 {
				t.Fatalf("%s at %v, off stage", a.ID, a.X)
			}
		}
	}
	for _, s := range []string{wire.StateWalk, wire.StateIdle, wire.StateJump, wire.StateFall, wire.StateSit} {
		if states[s] == 0 {
			t.Errorf("never saw %s: %v", s, states)
		}
	}
	if states[wire.StateJump] != states[wire.StateFall] {
		t.Errorf("every jump lands: %v", states)
	}
}

func TestSnapshotMidWalk(t *testing.T) {
	e := newEngine(Config{})
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	a := e.avatars["twitch:a"]
	a.State, a.X, a.target = wire.StateWalk, 100, 300
	a.from, a.until = t0, t0.Add(4*time.Second)
	if x := e.Snapshot(t0.Add(time.Second))[0].X; x != 150 {
		t.Fatalf("x a quarter of the way = %v, want 150", x)
	}
	if x := e.Snapshot(t0.Add(10 * time.Second))[0].X; x != 300 {
		t.Fatalf("x after arriving = %v, want 300", x)
	}
}

func TestJumpCommand(t *testing.T) {
	e := newEngine(Config{})
	if _, ok := e.Jump("twitch:nobody", t0); ok {
		t.Fatal("jumped with no avatar")
	}
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	cmd, ok := e.Jump("twitch:a", t0)
	if !ok || cmd.Type != wire.TypeMove || cmd.State != wire.StateJump {
		t.Fatalf("jump = %+v %v", cmd, ok)
	}
	if _, ok := e.Jump("twitch:a", t0); ok {
		t.Fatal("jumped again mid-air")
	}
}

func TestNameColour(t *testing.T) {
	if c := nameColor("twitch:a", "#1E90FF"); c != "#1E90FF" {
		t.Fatalf("given colour not kept: %s", c)
	}
	first := nameColor("youtube:UCx", "")
	for range 3 {
		if nameColor("youtube:UCx", "") != first {
			t.Fatal("picked colour isn't stable")
		}
	}
	if !strings.HasPrefix(first, "#") {
		t.Fatalf("picked colour %q", first)
	}
}

func TestChosenColourWinsOverPlatformColour(t *testing.T) {
	e := New(Config{}, func(source.ViewerID) Look { return Look{Pack: "default", Sprite: "bot", Color: "#ffcc33"} }, rand.New(rand.NewPCG(1, 2)))
	ev := chat("twitch", "a", "A", "1", "hi")
	ev.User.Color = "#1E90FF"
	cmds := e.Handle(ev, t0)
	if a := cmds[0].Avatar; a.Color != "#ffcc33" || a.Sprite != "bot" {
		t.Fatalf("spawned %+v", a)
	}
}
