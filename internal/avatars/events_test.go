package avatars

import (
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func streamEvent(platform, kind, id, name string) source.Event {
	return source.Event{
		Kind: source.KindStream, Platform: platform, At: t0,
		User:   source.User{ID: id, Login: id, Display: name},
		Stream: &source.StreamEvent{Platform: platform, Kind: kind, User: source.StreamUser{ID: id, Login: id, Display: name}},
	}
}

func TestSubPlaysEffectAndSpawnsIfNeeded(t *testing.T) {
	e := newEngine(Config{})
	cmds := e.Handle(streamEvent("twitch", "sub", "fan", "Fan"), t0)
	if types(cmds) != "spawn,effect" {
		t.Fatalf("commands = %s", types(cmds))
	}
	fx := cmds[1]
	if fx.ID != "twitch:fan" || fx.Name != "confetti" || fx.Effect == nil || fx.Effect.Particles != 40 {
		t.Fatalf("effect = %+v", fx)
	}
	// Already here: just the effect.
	if got := types(e.Handle(streamEvent("twitch", "follow", "fan", "Fan"), t0)); got != "effect" {
		t.Fatalf("second event = %s", got)
	}
}

func TestEveryDefaultEventEffectExists(t *testing.T) {
	for kind, name := range DefaultEventEffects {
		if _, ok := DefaultEffects[name]; !ok {
			t.Errorf("%s plays %q, which isn't an effect", kind, name)
		}
	}
}

func TestEventsWithNothingToShow(t *testing.T) {
	e := newEngine(Config{})
	anon := streamEvent("twitch", "gift", "x", "x")
	anon.Stream.User.Anonymous = true
	hype := streamEvent("twitch", "hype_train", "x", "x")
	noUser := streamEvent("twitch", "sub", "", "")
	unmapped := streamEvent("twitch", "redemption", "x", "x")
	unmapped.Stream.Reward = &source.Reward{Title: "Hydrate"}
	for name, ev := range map[string]source.Event{"anonymous gift": anon, "hype train": hype, "no user": noUser, "unmapped redemption": unmapped} {
		if cmds := e.Handle(ev, t0); len(cmds) != 0 {
			t.Errorf("%s: %s", name, types(cmds))
		}
	}
}

func TestRedemptions(t *testing.T) {
	e := newEngine(Config{Redemptions: map[string]string{" Make Me Jump ": "jump", "rain": "coins", "Bonk": "attack"}})
	for title, want := range map[string]string{"make me jump": "spawn,move", "RAIN": "effect", "bonk": "act"} {
		ev := streamEvent("twitch", "redemption", "r", "R")
		ev.Stream.Reward = &source.Reward{Title: title}
		got := types(e.Handle(ev, t0))
		if !strings.HasSuffix(got, strings.Split(want, ",")[len(strings.Split(want, ","))-1]) {
			t.Errorf("%q: %s, want ending %s", title, got, want)
		}
	}
}

func TestRaidBringsAParty(t *testing.T) {
	e := newEngine(Config{RaidParty: 3, RaidStay: time.Minute, IdleTimeout: 10 * time.Minute})
	ev := streamEvent("twitch", "raid", "benchbuddy", "BenchBuddy")
	ev.Stream.Amount = &source.StreamAmount{Viewers: 42}
	cmds := e.Handle(ev, t0)

	spawns, walks := 0, 0
	for _, c := range cmds {
		switch {
		case c.Type == wire.TypeSpawn:
			spawns++
			if c.Avatar.ID != "twitch:benchbuddy" && c.Avatar.Name != "" {
				t.Errorf("party member has a name tag: %+v", c.Avatar)
			}
		case c.Type == wire.TypeMove && c.State == wire.StateWalk:
			walks++
			if c.X < 40 || c.X > 1880 {
				t.Errorf("walking off stage to %v", c.X)
			}
		case c.Type == wire.TypeMove && c.State == wire.StateIdle:
			if c.X >= 0 {
				t.Errorf("party should start off the left edge, got %v", c.X)
			}
		}
	}
	if spawns != 4 || walks != 4 {
		t.Fatalf("spawns = %d walks = %d, want 4 each (raider + 3, capped from 42): %s", spawns, walks, types(cmds))
	}

	// The party leaves after RaidStay; the raider stays.
	var gone []string
	for _, c := range e.Tick(t0.Add(time.Minute + time.Second)) {
		if c.Type == wire.TypeDespawn {
			gone = append(gone, c.ID)
		}
	}
	if len(gone) != 3 || e.avatars["twitch:benchbuddy"] == nil {
		t.Fatalf("despawned %v", gone)
	}
}

func TestRaiderAlreadyHereDoesntTeleport(t *testing.T) {
	e := newEngine(Config{RaidParty: 1})
	e.Handle(chat("twitch", "benchbuddy", "BenchBuddy", "1", "incoming"), t0)
	x := e.avatars["twitch:benchbuddy"].X
	ev := streamEvent("twitch", "raid", "benchbuddy", "BenchBuddy")
	ev.Stream.Amount = &source.StreamAmount{Viewers: 5}
	e.Handle(ev, t0)
	if got := e.avatars["twitch:benchbuddy"].X; got != x {
		t.Fatalf("raider moved from %v to %v", x, got)
	}
}
