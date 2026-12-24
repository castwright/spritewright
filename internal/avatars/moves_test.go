package avatars

import (
	"math"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// stage puts viewers a, b, c… on stage at these places, standing until told
// otherwise.
func stage(cfg Config, xs ...float64) *Engine {
	e := newEngine(cfg)
	for i, x := range xs {
		id := string(rune('a' + i))
		e.Handle(chat("twitch", id, "Name-"+id, id, "hi"), t0)
		a := e.avatars[source.NewViewerID("twitch", id)]
		a.X, a.target, a.until = x, x, t0.Add(time.Hour)
	}
	return e
}

func at(s float64) time.Time { return t0.Add(time.Duration(s * float64(time.Second))) }

func snap(e *Engine, id string, now time.Time) wire.Avatar {
	for _, a := range e.Snapshot(now) {
		if a.ID == id {
			return a
		}
	}
	return wire.Avatar{}
}

// tickTo ticks four times a second up to and including to.
func tickTo(e *Engine, from, to float64) []wire.Command {
	var out []wire.Command
	for s := from + 0.25; s <= to; s += 0.25 {
		out = append(out, e.Tick(at(s))...)
	}
	return out
}

func hearts(cmds []wire.Command) int {
	n := 0
	for _, c := range cmds {
		if c.Type == wire.TypeEffect && c.Name == "hearts" && c.Effect != nil {
			n++
		}
	}
	return n
}

func TestDanceStopsAWalkAndEnds(t *testing.T) {
	e := stage(Config{}, 100)
	a := e.avatars["twitch:a"]
	a.State, a.from, a.target, a.until = wire.StateWalk, t0, 500, at(4)

	cmd, ok := e.Dance("twitch:a", at(1))
	if !ok || cmd.State != wire.StateDance || cmd.X != 200 {
		t.Fatalf("dance = %+v %v, want it where the walk had got to", cmd, ok)
	}
	if s := snap(e, "twitch:a", at(3)); s.State != wire.StateDance || s.X != 200 {
		t.Fatalf("snapshot mid-dance = %+v", s)
	}
	if cmds := tickTo(e, 1, 5.75); len(cmds) != 0 {
		t.Fatalf("mid-dance: %+v", cmds)
	}
	cmds := e.Tick(at(6))
	if len(cmds) != 1 || cmds[0].State != wire.StateIdle || cmds[0].X != 200 {
		t.Fatalf("after the dance: %+v", cmds)
	}
	if _, ok := e.Dance("twitch:nobody", t0); ok {
		t.Fatal("danced with no avatar")
	}
}

func TestSitStaysPut(t *testing.T) {
	e := stage(Config{IdleTimeout: 5 * time.Minute}, 300)
	if cmd, ok := e.Sit("twitch:a", t0); !ok || cmd.State != wire.StateSit || cmd.X != 300 {
		t.Fatalf("sit = %+v %v", cmd, ok)
	}
	if cmds := tickTo(e, 0, 299); len(cmds) != 0 {
		t.Fatalf("a sitter moved: %+v", cmds)
	}
	if s := snap(e, "twitch:a", at(299)); s.State != wire.StateSit || s.X != 300 {
		t.Fatalf("snapshot = %+v", s)
	}
	if got := types(e.Tick(at(300))); got != "despawn" {
		t.Fatalf("at the idle timeout: %q", got)
	}
	if _, ok := e.Sit("twitch:a", at(301)); ok {
		t.Fatal("sat with no avatar")
	}
}

func TestSitAgainStands(t *testing.T) {
	e := stage(Config{}, 300)
	e.Sit("twitch:a", t0)
	if cmd, _ := e.Sit("twitch:a", at(1)); cmd.State != wire.StateIdle {
		t.Fatalf("second sit = %+v", cmd)
	}
	moved := false
	for _, c := range tickTo(e, 1, 120) {
		moved = moved || c.State == wire.StateWalk
	}
	if !moved {
		t.Fatal("never wandered off again")
	}
}

func TestAttackedWhileSitting(t *testing.T) {
	e := stage(Config{}, 300, 600)
	e.Sit("twitch:a", t0)
	e.Attack("twitch:b", "a", at(1))
	if s := snap(e, "twitch:a", at(1)); s.State != wire.StateJump {
		t.Fatalf("not knocked up: %+v", s)
	}
	tickTo(e, 1, 4)
	if s := snap(e, "twitch:a", at(4)); s.State != wire.StateSit || s.X != 300 {
		t.Fatalf("after landing = %+v, want sitting where it was", s)
	}

	// Standing up mid-air means landing on their feet.
	e.Attack("twitch:b", "a", at(5))
	if _, ok := e.Stand("twitch:a", at(5)); ok {
		t.Fatal("stood up mid-air")
	}
	tickTo(e, 5, 6)
	if s := snap(e, "twitch:a", at(6)); s.State != wire.StateIdle {
		t.Fatalf("landed as %+v", s)
	}
}

func TestHugWalksOverAndHugs(t *testing.T) {
	for name, tc := range map[string]struct {
		a, b, stop float64
		facing     int
	}{
		"from the left":          {300, 900, 900 - hugGap, 1},
		"from the right":         {900, 300, 300 + hugGap, -1},
		"no room on the left":    {45, 60, 60 + hugGap, -1},
		"no room on the right":   {1875, 1860, 1860 - hugGap, 1},
		"already standing there": {900 - hugGap, 900, 900 - hugGap, 1},
	} {
		e := stage(Config{}, tc.a, tc.b)
		cmds, ok := e.Hug("twitch:a", "NAME-B", t0)
		if !ok {
			t.Errorf("%s: nobody to hug", name)
			continue
		}
		var hugAt float64
		for s := 0.0; s <= hugWalk.Seconds()+0.25 && hearts(cmds) == 0; s += 0.25 {
			cmds, hugAt = append(cmds, e.Tick(at(s))...), s
		}
		if hearts(cmds) != 1 {
			t.Errorf("%s: no hearts: %+v", name, cmds)
			continue
		}
		a, b := snap(e, "twitch:a", at(hugAt)), snap(e, "twitch:b", at(hugAt))
		if a.State != wire.StateHug || b.State != wire.StateHug || a.X != tc.stop || b.X != tc.b || a.Facing != tc.facing || b.Facing != -tc.facing {
			t.Errorf("%s: hugging as %+v and %+v", name, a, b)
		}
		e.Tick(at(hugAt + 2.25))
		a, b = snap(e, "twitch:a", at(hugAt+2.25)), snap(e, "twitch:b", at(hugAt+2.25))
		if a.State != wire.StateIdle || b.State != wire.StateIdle {
			t.Errorf("%s: after the hug %s and %s", name, a.State, b.State)
		}
	}
}

func TestHugStopsTheTarget(t *testing.T) {
	e := stage(Config{}, 100, 1000)
	b := e.avatars["twitch:b"]
	b.State, b.from, b.target, b.until = wire.StateWalk, t0, 1800, at(8)
	cmds, _ := e.Hug("twitch:a", "b", at(1))
	if types(cmds) != "move,move" || cmds[0].ID != "twitch:b" || cmds[0].State != wire.StateIdle || cmds[0].X != 1100 {
		t.Fatalf("hug = %+v", cmds)
	}
	b.until = at(1) // even with its rest over, it waits
	for _, c := range tickTo(e, 1, 6) {
		if c.ID == "twitch:b" && c.State != wire.StateHug && c.State != "" {
			t.Fatalf("the target went off: %+v", c)
		}
	}
	if hearts(tickTo(e, 6, 7.25)) != 1 {
		t.Fatal("never got there")
	}
}

func TestHugNobody(t *testing.T) {
	e := stage(Config{}, 300)
	e.Handle(chat("youtube", "yt", "Elsewhere", "9", "hi"), t0)
	for _, target := range []string{"a", "Name-a", "nobody", "Elsewhere"} {
		if cmds, ok := e.Hug("twitch:a", target, t0); ok || len(cmds) != 0 {
			t.Errorf("hugged %s: %+v", target, cmds)
		}
	}
	if _, ok := e.Hug("twitch:nobody", "a", t0); ok {
		t.Error("hugged with no avatar")
	}
}

func TestHugTargetLeaves(t *testing.T) {
	e := stage(Config{}, 100, 1000)
	e.Hug("twitch:a", "b", t0)
	e.Handle(source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "b"}}, at(1))
	// Back before the hugger gets there, somewhere else: that's not who it was going to.
	e.Handle(chat("twitch", "b", "Name-b", "2", "back"), at(2))
	cmds := tickTo(e, 2, 6)
	if hearts(cmds) != 0 {
		t.Fatalf("hugged someone who left: %+v", cmds)
	}
	if s := snap(e, "twitch:a", at(6)); s.State != wire.StateIdle {
		t.Fatalf("the hugger is %+v", s)
	}
	wandered := false
	for _, c := range tickTo(e, 6, 120) {
		wandered = wandered || c.ID == "twitch:a" && c.State == wire.StateWalk
	}
	if !wandered {
		t.Fatal("the hugger never wandered again")
	}
}

func TestHuggerLeavesAndTheTargetMovesOn(t *testing.T) {
	e := stage(Config{}, 100, 1000)
	e.Hug("twitch:a", "b", t0)
	e.avatars["twitch:b"].until = at(1)
	if cmds := tickTo(e, 0, 2); len(cmds) != 0 {
		t.Fatalf("while waiting: %+v", cmds)
	}
	e.Handle(source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "a"}}, at(2))
	if cmds := tickTo(e, 2, 60); len(cmds) == 0 {
		t.Fatal("the target's still waiting")
	}
}

func TestHugSomeoneSitting(t *testing.T) {
	e := stage(Config{}, 800, 1000)
	e.Sit("twitch:b", t0)
	cmds, _ := e.Hug("twitch:a", "b", t0)
	cmds = append(cmds, tickTo(e, 0, 7)...)
	if hearts(cmds) != 1 {
		t.Fatalf("hearts = %d", hearts(cmds))
	}
	for _, c := range cmds {
		if c.ID == "twitch:b" && c.Type != wire.TypeEffect {
			t.Fatalf("the sitter was disturbed: %+v", c)
		}
	}
	if s := snap(e, "twitch:b", at(7)); s.State != wire.StateSit {
		t.Fatalf("sitter = %+v", s)
	}
}

func TestHugCalledOff(t *testing.T) {
	for name, act := range map[string]func(e *Engine){
		"hugger dances":      func(e *Engine) { e.Dance("twitch:a", at(1)) },
		"hugger jumps":       func(e *Engine) { e.Jump("twitch:a", at(1)) },
		"hugger sits":        func(e *Engine) { e.Sit("twitch:a", at(1)) },
		"hugger is attacked": func(e *Engine) { e.Attack("twitch:c", "a", at(1)) },
	} {
		e := stage(Config{}, 100, 1000, 500)
		e.Hug("twitch:a", "b", t0)
		act(e)
		if e.awaited(e.avatars["twitch:b"]) {
			t.Errorf("%s: the target's still waiting", name)
		}
		if n := hearts(tickTo(e, 1, 10)); n != 0 {
			t.Errorf("%s: hugged anyway", name)
		}
	}
}

// Both going for each other meets in one hug, not a stand-off.
func TestHugEachOther(t *testing.T) {
	e := stage(Config{}, 100, 1000)
	cmds, _ := e.Hug("twitch:a", "b", t0)
	more, _ := e.Hug("twitch:b", "a", at(1))
	cmds = append(append(cmds, more...), tickTo(e, 1, 10)...)
	if hearts(cmds) != 1 {
		t.Fatalf("hearts = %d", hearts(cmds))
	}
}

func TestDanceAndSitRedemptions(t *testing.T) {
	e := newEngine(Config{Redemptions: map[string]string{"Boogie": ActionDance, "Rest": ActionSit}})
	redeem := func(title string, s float64) string {
		ev := streamEvent("twitch", "redemption", "r", "R")
		ev.Stream.Reward = &source.Reward{Title: title}
		cmds := e.Handle(ev, at(s))
		return cmds[len(cmds)-1].State
	}
	if got := redeem("boogie", 0); got != wire.StateDance {
		t.Errorf("dance = %s", got)
	}
	if got := redeem("rest", 1); got != wire.StateSit {
		t.Errorf("sit = %s", got)
	}
	// Dancing from a chair ends back in it.
	redeem("boogie", 2)
	tickTo(e, 2, 8)
	if s := snap(e, "twitch:r", at(8)); s.State != wire.StateSit {
		t.Errorf("after dancing = %+v", s)
	}
}

// A raid party's avatars have no names, so "@" on its own would find one.
func TestNobodyIsCalledNothing(t *testing.T) {
	e := stage(Config{}, 100)
	ev := streamEvent("twitch", "raid", "benchbuddy", "BenchBuddy")
	ev.Stream.Amount = &source.StreamAmount{Viewers: 3}
	e.Handle(ev, t0)
	if cmds, ok := e.Hug("twitch:a", "", at(1)); ok || len(cmds) > 0 {
		t.Errorf("hugged someone: %s", types(cmds))
	}
	if cmds, ok := e.Attack("twitch:a", "", at(1)); ok || len(cmds) > 0 {
		t.Errorf("attacked someone: %s", types(cmds))
	}
}

// rested has the avatar at 300 sit down by itself, as an idle one does now
// and then, and returns when.
func rested(t *testing.T) (*Engine, float64) {
	t.Helper()
	e := stage(Config{IdleTimeout: 24 * time.Hour}, 300)
	for s := 3600.0; s < 7200; s += 0.25 { // stage leaves it alone for the first hour
		for _, c := range e.Tick(at(s)) {
			if c.State == wire.StateSit {
				return e, s
			}
		}
	}
	t.Fatal("never sat down")
	return nil, 0
}

func TestRestingEnds(t *testing.T) {
	e, from := rested(t)
	if s := snap(e, "twitch:a", at(from+7.75)); s.State != wire.StateSit {
		t.Fatalf("state = %s", s.State)
	}
	for s := from + 0.25; s <= from+20.25; s += 0.25 {
		if cmds := e.Tick(at(s)); len(cmds) > 0 {
			if s < from+8 || cmds[0].State != wire.StateIdle {
				t.Errorf("%v s in: %+v", s-from, cmds)
			}
			return
		}
	}
	t.Error("still sitting")
}

// !sit during a rest makes it last.
func TestSitDuringARestStays(t *testing.T) {
	e, from := rested(t)
	if cmd, ok := e.Sit("twitch:a", at(from+1)); !ok || cmd.State != wire.StateSit {
		t.Fatalf("cmd = %+v, %v", cmd, ok)
	}
	if cmds := tickTo(e, from+1, from+120); len(cmds) > 0 {
		t.Errorf("moved: %+v", cmds)
	}
}

// A snail walks slower than a horse, hugs included.
func TestPackSpeed(t *testing.T) {
	speeds := map[string]float64{}
	for sprite, factor := range map[string]float64{"snail": 0.5, "horse": 2} {
		e := stage(Config{WalkSpeed: 100}, 300, 1500)
		e.Speed = func(_, s string) float64 { return map[string]float64{sprite: factor}[s] }
		a := e.avatars["twitch:a"]
		a.Sprite = sprite
		cmd := e.walkFromTo(a, 900, t0)
		if cmd.Speed < 80*factor || cmd.Speed > 120*factor {
			t.Errorf("%s walks at %v", sprite, cmd.Speed)
		}
		if d := a.until.Sub(t0).Seconds(); math.Abs(d-600/cmd.Speed) > 0.01 {
			t.Errorf("%s arrives after %vs at %v", sprite, d, cmd.Speed)
		}
		a.X, a.target, a.State = 300, 300, wire.StateIdle
		cmds, ok := e.Hug("twitch:a", "Name-b", t0)
		if !ok {
			t.Fatal("no hug")
		}
		speeds[sprite] = cmds[len(cmds)-1].Speed
	}
	if speeds["horse"] != 600 || speeds["snail"] >= speeds["horse"] || speeds["snail"] < 1100/hugWalk.Seconds() {
		t.Errorf("hug speeds = %v", speeds)
	}
}
