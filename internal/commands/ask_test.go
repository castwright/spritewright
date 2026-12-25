package commands

import (
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/source"
)

// click sends a panel click through and returns its answer and the commands.
func click(t *testing.T, e *avatars.Engine, id, command string, now time.Time, args ...string) (why, cmds string) {
	t.Helper()
	answers := 0
	ev := chat(id, "")
	ev.Parts = nil
	ev.Ask = &source.Ask{Command: command, Args: args, Answer: func(w string) { why = w; answers++ }}
	cmds = types(send(e, ev, now))
	if answers != 1 {
		t.Fatalf("answered %d times", answers)
	}
	return why, cmds
}

func TestAskSpawnsAndRuns(t *testing.T) {
	e, _ := setup()
	if why, cmds := click(t, e, "a", Jump, t0); why != OK || cmds != "spawn/ move/jump" {
		t.Fatalf("%q, %s", why, cmds)
	}
	if why, _ := click(t, e, "a", Avatar, t0, "default/bot"); why != OK {
		t.Fatalf("avatar: %q", why)
	}
	if _, look, _ := e.Present("twitch:a"); look.Sprite != "bot" {
		t.Fatalf("look = %+v", look)
	}
}

func TestAskSharesCooldownsWithChat(t *testing.T) {
	e, _ := setup()
	send(e, chat("a", "!jump"), t0)
	if why, cmds := click(t, e, "a", Jump, t0.Add(time.Second)); why != UserCooling || cmds != "" {
		t.Fatalf("%q, %s", why, cmds)
	}
	if why, _ := click(t, e, "a", Jump, t0.Add(time.Minute)); why != OK {
		t.Fatalf("after the cooldown: %q", why)
	}
}

func TestAskBadChoicesCostNothing(t *testing.T) {
	e, _ := setup()
	send(e, chat("a", "hi"), t0)
	for _, c := range []struct{ command, arg, want string }{
		{Avatar, "default/dragon", BadChoice},
		{Color, "plaid", BadChoice},
		{Hug, "nobody", NoTarget},
		{Attack, "a", NoTarget}, // themselves
		{Avatars, "", Off},
		{"explode", "", Off},
	} {
		if why, cmds := click(t, e, "a", c.command, t0, c.arg); why != c.want || cmds != "" {
			t.Errorf("%s %s: %q, %s; want %q", c.command, c.arg, why, cmds, c.want)
		}
	}
	if why, _ := click(t, e, "a", Color, t0, "red"); why != OK {
		t.Errorf("a bad colour started the cooldown: %q", why)
	}
}

func TestAskUsesRolesFromChat(t *testing.T) {
	e, h := setup()
	spec := h.Config.Commands[Dance]
	spec.Level = Subscriber
	h.Config.Commands[Dance] = spec
	if why, _ := click(t, e, "a", Dance, t0); why != NotAllowed {
		t.Fatalf("a stranger: %q", why)
	}
	send(e, chat("a", "hi", "subscriber"), t0)
	if why, _ := click(t, e, "a", Dance, t0); why != OK {
		t.Fatalf("a subscriber: %q", why)
	}
	send(e, chat("a", "hi"), t0) // it lapsed
	if why, _ := click(t, e, "a", Dance, t0.Add(time.Minute)); why != NotAllowed {
		t.Fatalf("a lapsed one: %q", why)
	}
}

func TestAskDoesNotBringBackTheBanned(t *testing.T) {
	e, _ := setup()
	send(e, chat("a", "hi"), t0)
	e.Handle(source.Event{Kind: source.KindDeleteUser, Platform: "twitch", User: source.User{ID: "a"}}, t0)
	for range 2 { // the first click mustn't lift it for the second
		if why, cmds := click(t, e, "a", Jump, t0); why != NoAvatar || cmds != "" {
			t.Fatalf("%q, %s", why, cmds)
		}
	}
	if got := types(send(e, chat("a", "back"), t0)); got != "spawn/ say/" {
		t.Fatalf("chatting again: %s", got)
	}
}

func TestAskIgnoredAndSubscribersOnly(t *testing.T) {
	e, _ := setup()
	e.SetConfig(avatars.Config{Ignore: []string{"bot"}, Spawn: avatars.SpawnSubscribers})
	for _, id := range []string{"bot", "a"} {
		if why, cmds := click(t, e, id, Jump, t0); why != NoAvatar || cmds != "" {
			t.Errorf("%s: %q, %s", id, why, cmds)
		}
	}
}
