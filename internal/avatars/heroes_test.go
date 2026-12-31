package avatars

import (
	"slices"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func hero(id, name, class string, level int, chat ...source.ViewerID) Hero {
	return Hero{ID: id, Name: name, Class: class, Level: level, Chat: chat}
}

func onStage(e *Engine) map[string]wire.Avatar {
	out := map[string]wire.Avatar{}
	for _, a := range e.Snapshot(t0) {
		out[a.ID] = a
	}
	return out
}

func TestHeroChatter(t *testing.T) {
	for _, c := range []struct {
		platform, id, login string
		want                source.ViewerID
	}{
		{"twitch", "1234", "Bob_TV", "twitch:bob_tv"},
		{"twitch", "1234", "", ""}, // the numeric id could be someone else's login
		{"youtube", "UCaB", "", "youtube:UCaB"},
		{"youtube", "", "", ""},
		{"", "x", "x", ""},
	} {
		if got := HeroChatter(c.platform, c.id, c.login); got != c.want {
			t.Errorf("%+v = %q", c, got)
		}
	}
}

func TestAChatterWearsTheirHeroUntilItGoes(t *testing.T) {
	e := newEngine(Config{Heroes: 30})
	e.Handle(chat("twitch", "bob_tv", "Bob_TV", "1", "hi"), t0)
	e.Handle(chat("youtube", "UCother", "Someone", "2", "hi"), t0)

	bob := hero("h1", "Sir Secret", "wizard", 12, "twitch:bob_tv")
	cmds := e.SetHeroes([]Hero{bob}, t0)
	if types(cmds) != "update" || cmds[0].Avatar.Pack != "questwright" || cmds[0].Avatar.Sprite != "wizard" {
		t.Fatalf("commands = %+v", cmds)
	}
	if a := onStage(e)["twitch:bob_tv"]; a.Name != "Bob_TV" || a.Level != 0 {
		t.Fatalf("a chat avatar shows %q, level %d", a.Name, a.Level)
	}
	if !e.Playing("twitch:bob_tv") || e.Playing("youtube:UCother") {
		t.Fatal("Playing is wrong")
	}
	if cmds := e.SetHeroes([]Hero{bob}, t0); len(cmds) != 0 {
		t.Fatalf("nothing changed, but got %s", types(cmds))
	}

	// The hero logs off, and their own look is back.
	cmds = e.SetHeroes(nil, t0)
	if types(cmds) != "update" || cmds[0].Avatar.Pack != "default" {
		t.Fatalf("their own look didn't come back: %+v", cmds)
	}
}

func TestHeroOrOwnAvatar(t *testing.T) {
	e := newEngine(Config{Heroes: 30, HeroLevels: true})
	const bob = "twitch:bob"
	e.Handle(chat("twitch", "bob", "Bob", "1", "hi"), t0)
	if _, ok := e.Hero(bob); ok {
		t.Fatal("a hero, with nobody playing")
	}
	online := []Hero{hero("h1", "Sir Secret", "wizard", 12, bob)}
	e.SetHeroes(online, t0)

	// A pick shows at once, without the hero's level.
	cmd, ok := e.SetLook(bob, Look{Pack: "default", Sprite: "bot"})
	if !ok || cmd.Avatar.Sprite != "bot" || cmd.Avatar.Level != 0 || e.Playing(bob) {
		t.Fatalf("the pick isn't showing: %+v", cmd.Avatar)
	}
	if look, ok := e.Hero(bob); !ok || look.Sprite != "wizard" {
		t.Errorf("their hero = %+v, %v", look, ok)
	}
	// It stays, and the hero doesn't walk on by itself: that would say whose it is.
	online[0].Level = 13
	e.SetHeroes(online, t0)
	if got := onStage(e); len(got) != 1 || got[bob].Sprite != "bot" {
		t.Errorf("on stage = %+v", got)
	}
	// Back and forth keeps the pick.
	if cmd, _ := e.ShowHero(bob, true); cmd.Avatar.Sprite != "wizard" || cmd.Avatar.Level != 13 || !e.Playing(bob) {
		t.Errorf("back to the hero = %+v", cmd.Avatar)
	}
	if cmd, _ := e.ShowHero(bob, false); cmd.Avatar.Sprite != "bot" {
		t.Errorf("back to the pick = %+v", cmd.Avatar)
	}
	if _, ok := e.ShowHero("twitch:nobody", true); ok {
		t.Error("changed someone who isn't here")
	}
}

func TestSpawningAsAHero(t *testing.T) {
	e := newEngine(Config{Heroes: 30})
	cmds := e.SetHeroes([]Hero{hero("h1", "Sir Secret", "rogue", 3, "twitch:bob_tv")}, t0)
	if types(cmds) != "spawn" || cmds[0].Avatar.ID != "hero:h1" || cmds[0].Avatar.Name != "Sir Secret" || cmds[0].Avatar.Sprite != "rogue" {
		t.Fatalf("commands = %+v", cmds)
	}
	// They don't leave for being quiet.
	e.Tick(t0.Add(time.Hour))
	if e.Len() != 1 {
		t.Fatal("a quiet hero left")
	}
	// Chatting swaps it for their chat avatar, already dressed. A Twitch
	// login's case doesn't matter.
	cmds = e.Handle(chat("twitch", "Bob_TV", "Bob_TV", "1", "hi"), t0)
	if types(cmds) != "despawn,spawn,say" || cmds[0].ID != "hero:h1" || cmds[1].Avatar.Sprite != "rogue" || cmds[1].Avatar.Name != "Bob_TV" {
		t.Fatalf("commands = %+v", cmds)
	}
	if e.SetHeroes([]Hero{hero("h1", "Sir Secret", "rogue", 3, "twitch:bob_tv")}, t0); e.Len() != 1 {
		t.Fatalf("Len = %d, want just the chat avatar", e.Len())
	}
}

func TestHeroesFillWhatChattersLeave(t *testing.T) {
	e := newEngine(Config{Heroes: 30, MaxAvatars: 3})
	e.Handle(chat("twitch", "a", "A", "1", "hi"), t0)
	heroes := []Hero{hero("low", "Low", "", 1), hero("high", "High", "bard", 9), hero("mid", "Mid", "bard", 5)}
	e.SetHeroes(heroes, t0)
	got := onStage(e)
	if len(got) != 3 || got["hero:high"].ID == "" || got["hero:mid"].ID == "" {
		t.Fatalf("on stage: %v", got)
	}
	// Climbing past someone doesn't swap them out.
	heroes[0].Level = 7
	if cmds := e.SetHeroes(heroes, t0); len(cmds) != 0 {
		t.Fatalf("commands = %s", types(cmds))
	}
	// A chatter gets the lowest hero's spot, never another chatter's.
	cmds := e.Handle(chat("twitch", "b", "B", "2", "hi"), t0)
	if types(cmds) != "despawn,spawn,say" || cmds[0].ID != "hero:mid" {
		t.Fatalf("commands = %+v", cmds)
	}
	e.Handle(chat("twitch", "c", "C", "3", "hi"), t0)
	if cmds := e.SetHeroes(heroes, t0); e.Len() != 3 || len(cmds) != 0 {
		t.Fatalf("a full stage: %d avatars, %s", e.Len(), types(cmds))
	}
}

func TestHeroLimitAppliesOnTheNextTick(t *testing.T) {
	e := newEngine(Config{Heroes: 2})
	e.SetHeroes([]Hero{hero("a", "A", "bard", 3), hero("b", "B", "bard", 2), hero("c", "C", "bard", 1)}, t0)
	if e.Len() != 2 {
		t.Fatalf("Len = %d", e.Len())
	}
	e.SetConfig(Config{Heroes: 1, HeroLevels: true})
	e.Tick(t0)
	if got := onStage(e); len(got) != 1 || got["hero:a"].Level != 3 {
		t.Fatalf("on stage: %v", got)
	}
	e.SetConfig(Config{Heroes: 0})
	e.Tick(t0)
	if e.Len() != 0 {
		t.Fatal("0 still shows heroes")
	}
}

func TestIgnoredAndBannedHeroesStayOff(t *testing.T) {
	e := newEngine(Config{Heroes: 30, Ignore: []string{"nightbot", "Rude Name"}})
	bob := hero("h", "Hero", "bard", 1, "youtube:UCx", "twitch:bob")
	e.SetHeroes([]Hero{hero("1", "Bot", "bard", 1, "twitch:nightbot"), hero("2", "rude name", "bard", 1), bob}, t0)
	if got := onStage(e); len(got) != 1 || got["hero:h"].ID == "" {
		t.Fatalf("on stage: %v", got)
	}
	ban := source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "bob"}}
	if cmds := e.Handle(ban, t0); types(cmds) != "despawn" || cmds[0].ID != "hero:h" {
		t.Fatalf("ban = %+v", cmds)
	}
	if e.SetHeroes([]Hero{bob}, t0); e.Len() != 0 {
		t.Fatal("a ban put them back under their hero's name")
	}
	// A timeout ends: they chat, and that's that.
	e.Handle(chat("twitch", "bob", "Bob", "1", "hi"), t0)
	e.Tick(t0.Add(time.Hour))
	if e.SetHeroes([]Hero{bob}, t0); onStage(e)["hero:h"].ID == "" {
		t.Fatal("still kept off after chatting again")
	}
}

func TestLinkedAccountsStayPrivate(t *testing.T) {
	e := newEngine(Config{Heroes: 30})
	h := hero("h", "Hero", "cleric", 1, "youtube:UCx", "twitch:bob")
	e.Handle(chat("twitch", "bob", "Bob", "1", "hi"), t0)
	e.Handle(chat("youtube", "UCx", "Robert", "2", "hi"), t0.Add(time.Second))
	e.SetHeroes([]Hero{h}, t0)
	got := onStage(e)
	if len(got) != 2 || got["twitch:bob"].Name != "Bob" || got["youtube:UCx"].Name != "Robert" {
		t.Fatalf("on stage: %v", got)
	}
	// A level up shows on one of them, the last to speak.
	h.Level = 2
	cmds := e.SetHeroes([]Hero{h}, t0)
	if types(cmds) != "effect" || cmds[0].ID != "youtube:UCx" {
		t.Fatalf("level up = %+v", cmds)
	}
}

func TestLevelUps(t *testing.T) {
	e := newEngine(Config{Heroes: 30})
	h := hero("h", "Hero", "cleric", 5)
	if cmds := e.SetHeroes([]Hero{h}, t0); slices.Contains([]string{types(cmds)}, "spawn,effect") {
		t.Fatal("coming online isn't a level up")
	}
	h.Level = 6
	if cmds := e.SetHeroes([]Hero{h}, t0); types(cmds) != "effect" || cmds[0].Effect == nil {
		t.Fatalf("level up = %+v", cmds)
	}
	h.Level = 1 // a rebirth
	if cmds := e.SetHeroes([]Hero{h}, t0); len(cmds) != 0 {
		t.Fatalf("levels lost = %s", types(cmds))
	}
	e.SetConfig(Config{Heroes: 30, EventEffects: map[string]string{}})
	h.Level = 9
	if cmds := e.SetHeroes([]Hero{h}, t0); len(cmds) != 0 {
		t.Fatalf("turned off, but got %s", types(cmds))
	}
}

func TestRelook(t *testing.T) {
	e := newEngine(Config{Heroes: 5})
	e.Handle(chat("twitch", "a", "A", "m1", "hi"), t0)
	e.Handle(chat("twitch", "b", "B", "m2", "hi"), t0)
	e.Handle(chat("twitch", "c", "C", "m3", "hi"), t0)
	e.SetHeroes([]Hero{
		{ID: "h1", Name: "One", Class: "bard", Chat: []source.ViewerID{"twitch:c"}},
		{ID: "h2", Name: "Two", Class: "wizard"},
	}, t0)
	asked := map[source.ViewerID]Look{}
	e.Relook(func(viewer source.ViewerID, now Look) Look {
		asked[viewer] = now
		if viewer == "twitch:b" {
			return now
		}
		return Look{Pack: "zoo", Sprite: "cat", Color: "#123456"}
	})

	cmds := e.Tick(t0)
	if len(cmds) != 1 || cmds[0].Type != wire.TypeUpdate || cmds[0].ID != "twitch:a" || cmds[0].Avatar.Pack != "zoo" || cmds[0].Avatar.Sprite != "cat" || cmds[0].Avatar.Color != nameColor("twitch:a", "") {
		t.Fatalf("commands = %+v; want a's new look, and nothing else", cmds)
	}
	// c is asked about the look under their hero, and heroes aren't asked about.
	if len(asked) != 3 || asked["twitch:c"].Pack != "default" {
		t.Errorf("asked about %+v", asked)
	}
	if cmds := e.Tick(t0); len(cmds) != 0 {
		t.Errorf("a second tick did it again: %+v", cmds)
	}
	// c's hero logs off: the new look is there.
	for _, c := range e.SetHeroes(nil, t0) {
		if c.ID == "twitch:c" && (c.Avatar == nil || c.Avatar.Pack != "zoo") {
			t.Errorf("after the hero = %+v", c)
		}
	}
	for _, a := range e.Snapshot(t0) {
		if want := map[string]string{"twitch:a": "zoo", "twitch:b": "default", "twitch:c": "zoo"}[a.ID]; a.Pack != want {
			t.Errorf("%s wears %s, want %s", a.ID, a.Pack, want)
		}
	}
}
