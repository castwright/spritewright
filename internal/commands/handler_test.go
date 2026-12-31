package commands

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/pack/hats"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

var t0 = time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)

func setup() (*avatars.Engine, *Handler) {
	e := avatars.New(avatars.Config{}, func(source.ViewerID) avatars.Look { return avatars.Look{Pack: "default", Sprite: "slime"} },
		rand.New(rand.NewPCG(3, 4)))
	h := &Handler{
		Config: Defaults(), Cooldowns: NewCooldowns(), Engine: e,
		Choices: func() []Choice {
			return []Choice{{Pack: "default", Sprite: "slime", Name: "Slime"}, {Pack: "default", Sprite: "bot", Name: "Bot"}}
		},
	}
	e.Commands = h.Hook
	return e, h
}

func chat(id, text string, roles ...string) source.Event {
	return source.Event{
		Kind: source.KindChat, Platform: "twitch", MessageID: id + text, ChatKind: "chat",
		User:  source.User{ID: id, Login: id, Display: strings.ToUpper(id[:1]) + id[1:], Roles: roles},
		Parts: []source.Part{{Type: "text", Text: text}},
	}
}

// send runs one event through the hook and the engine, as Engine.Run does.
func send(e *avatars.Engine, ev source.Event, now time.Time) []wire.Command {
	var after func(time.Time) []wire.Command
	ev, after = e.Commands(ev)
	out := e.Handle(ev, now)
	if after != nil {
		out = append(out, after(now)...)
	}
	return out
}

func types(cmds []wire.Command) string {
	var s []string
	for _, c := range cmds {
		s = append(s, c.Type+"/"+c.State+c.Name)
	}
	return strings.Join(s, " ")
}

func TestFirstMessageCommandSpawnsHiddenAndJumps(t *testing.T) {
	e, _ := setup()
	got := types(send(e, chat("a", "!jump"), t0))
	if got != "spawn/ move/jump" {
		t.Fatalf("commands = %s; want spawn then jump, no bubble", got)
	}
}

func TestVisibleCommandsWhenNotHidden(t *testing.T) {
	e, h := setup()
	h.Config.Hide = false
	if got := types(send(e, chat("a", "!jump"), t0)); got != "spawn/ say/ move/jump" {
		t.Fatalf("commands = %s", got)
	}
}

func TestOrdinaryChatUntouched(t *testing.T) {
	e, _ := setup()
	if got := types(send(e, chat("a", "hello there"), t0)); got != "spawn/ say/" {
		t.Fatalf("commands = %s", got)
	}
}

func TestColor(t *testing.T) {
	e, _ := setup()
	cmds := send(e, chat("a", "!color #F80"), t0)
	u := cmds[len(cmds)-1]
	if u.Type != wire.TypeUpdate || u.Avatar.Color != "#ff8800" {
		t.Fatalf("update = %+v", u)
	}
	cmds = send(e, chat("a", "!color plaid"), t0.Add(time.Minute))
	if s := cmds[len(cmds)-1]; s.Type != wire.TypeSay || !strings.Contains(s.Parts[0].Text, "#rrggbb") {
		t.Fatalf("bad colour answer = %+v", s)
	}
}

func TestAvatarAndAvatars(t *testing.T) {
	e, _ := setup()
	cmds := send(e, chat("a", "!avatar BOT"), t0)
	u := cmds[len(cmds)-1]
	if u.Type != wire.TypeUpdate || u.Avatar.Sprite != "bot" || u.Avatar.Pack != "default" {
		t.Fatalf("update = %+v", u)
	}
	cmds = send(e, chat("b", "!avatars"), t0)
	if s := cmds[len(cmds)-1]; s.Type != wire.TypeSay || s.Parts[0].Text != "Pick one with !avatar: slime, bot" {
		t.Fatalf("list = %+v", s)
	}
	cmds = send(e, chat("a", "!avatar dragon"), t0.Add(time.Minute))
	if s := cmds[len(cmds)-1]; s.Type != wire.TypeSay || !strings.Contains(s.Parts[0].Text, "slime, bot") {
		t.Fatalf("unknown avatar answer = %+v", s)
	}
}

func TestAttack(t *testing.T) {
	e, _ := setup()
	send(e, chat("victim", "hi"), t0)
	cmds := send(e, chat("a", "!attack @Victim"), t0.Add(time.Second))
	got := types(cmds)
	if !strings.Contains(got, "act/attack") || !strings.Contains(got, "move/jump") {
		t.Fatalf("attack = %s", got)
	}
	for _, c := range cmds {
		if c.Type == wire.TypeMove && c.State == wire.StateJump && c.ID != "twitch:victim" {
			t.Fatalf("the wrong avatar hopped: %+v", c)
		}
	}
	// Nobody by that name: nothing happens.
	if got := types(send(e, chat("b", "!attack @nobody"), t0.Add(time.Minute))); got != "spawn/" {
		t.Fatalf("attack on nobody = %s", got)
	}
}

func TestHug(t *testing.T) {
	e, _ := setup()
	send(e, chat("victim", "hi"), t0)
	if got := types(send(e, chat("a", "!hug @Victim"), t0)); got != "spawn/ move/walk" {
		t.Fatalf("hug = %s", got)
	}
	for i, text := range []string{"!hug", "!hug @nobody", "!hug @b"} {
		want := ""
		if i == 0 {
			want = "spawn/"
		}
		if got := types(send(e, chat("b", text), t0.Add(time.Duration(i+1)*time.Minute))); got != want {
			t.Errorf("%s = %q, want %q", text, got, want)
		}
	}
}

func TestDance(t *testing.T) {
	e, _ := setup()
	if got := types(send(e, chat("a", "!dance"), t0)); got != "spawn/ move/dance" {
		t.Fatalf("dance = %s", got)
	}
}

func TestSitLastsUntilACommand(t *testing.T) {
	e, _ := setup()
	now := t0
	say := func(text string) string {
		now = now.Add(time.Minute)
		return types(send(e, chat("a", text), now))
	}
	for _, tc := range []struct{ text, want string }{
		{"!sit", "spawn/ move/sit"},
		{"just chatting", "say/"},
		{"!sit", "move/idle"},
		{"!sit", "move/sit"},
		{"!jump", "move/idle move/jump"},
		{"!sit", "move/sit"},
		{"!color red", "move/idle update/"},
	} {
		if got := say(tc.text); got != tc.want {
			t.Errorf("%s = %q, want %q", tc.text, got, tc.want)
		}
	}
	// A refused command doesn't get them up.
	say("!sit")
	if got := types(send(e, chat("a", "!color blue"), now.Add(-55*time.Second))); got != "" {
		t.Errorf("command in its cooldown = %q", got)
	}
}

func TestPermissionAndCooldownGateTheEffect(t *testing.T) {
	e, h := setup()
	spec := h.Config.Commands[Jump]
	spec.Level = Subscriber
	h.Config.Commands[Jump] = spec
	// A non-sub's !jump still spawns them (and hides the text), but doesn't jump.
	if got := types(send(e, chat("a", "!jump"), t0)); got != "spawn/" {
		t.Fatalf("non-sub jump = %s", got)
	}
	if got := types(send(e, chat("s", "!jump", "subscriber"), t0)); got != "spawn/ move/jump" {
		t.Fatalf("sub jump = %s", got)
	}
	// Inside the 5 s cooldown: refused.
	if got := types(send(e, chat("s", "!jump", "subscriber"), t0.Add(2*time.Second))); got != "" {
		t.Fatalf("jump in cooldown = %s", got)
	}
}

func TestParseColor(t *testing.T) {
	for in, want := range map[string]string{
		"red": "#ff5a5a", "GREY": "#b0b0b0", "#abc": "#aabbcc", "ABCDEF": "#abcdef", "#00ff88": "#00ff88",
	} {
		if got, ok := ParseColor(in); !ok || got != want {
			t.Errorf("ParseColor(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "plaid", "#12", "#gggggg", "#1234567"} {
		if _, ok := ParseColor(bad); ok {
			t.Errorf("ParseColor(%q) accepted", bad)
		}
	}
}

type fakeSaver struct {
	looks, colors map[string]string
	show          string // the last one
	forgot        []string
	err           error // what Forget says
}

func (f *fakeSaver) SetLook(id, pack, sprite string, _ time.Time) error {
	f.looks[id] = pack + "/" + sprite
	return nil
}

func (f *fakeSaver) Forget(id string) error {
	f.forgot = append(f.forgot, id)
	return f.err
}

func (f *fakeSaver) SetShow(_, show string, _ time.Time) error {
	f.show = show
	return nil
}

func (f *fakeSaver) SetColor(id, color string, _ time.Time) error {
	f.colors[id] = color
	return nil
}

func TestChoicesAreSaved(t *testing.T) {
	e, h := setup()
	saved := &fakeSaver{looks: map[string]string{}, colors: map[string]string{}}
	h.Saved = saved
	send(e, chat("a", "!avatar bot"), t0)
	send(e, chat("a", "!color gold"), t0.Add(time.Minute))
	send(e, chat("b", "!color plaid"), t0) // not a colour: nothing saved
	if saved.looks["twitch:a"] != "default/bot" || saved.colors["twitch:a"] != "#ffcc33" || len(saved.colors) != 1 {
		t.Fatalf("saved = %+v", saved)
	}
}

func TestHeroOrOwnAvatar(t *testing.T) {
	e, h := setup()
	saved := &fakeSaver{looks: map[string]string{}, colors: map[string]string{}}
	h.Saved = saved
	h.CanWear = func(_, _ string) bool { return true }
	now := t0
	// say is what the avatar looks like after a message, and its answer.
	say := func(text string) (sprite, answer string) {
		now = now.Add(time.Minute) // past every cooldown
		for _, c := range send(e, chat("a", text), now) {
			if c.Type == wire.TypeSay {
				answer = c.Parts[0].Text
			}
		}
		return e.Snapshot(now)[0].Sprite, answer
	}
	// Not playing, so "hero" is just a name it doesn't know.
	if sprite, answer := say("!avatar hero"); sprite != "slime" || !strings.Contains(answer, "Pick one") || saved.show != "" {
		t.Errorf("without a hero: %s, %q, saved %q", sprite, answer, saved.show)
	}
	e.SetHeroes([]avatars.Hero{{ID: "h", Name: "Secret", Class: "bard", Chat: []source.ViewerID{"twitch:a"}}}, now)
	for _, step := range []struct{ text, sprite, says, show string }{
		{"!hat crown", "bard", "!avatar own", ""},
		{"!avatar own", "slime", "", "own"},
		{"!avatar hero", "bard", "", "hero"},
		{"!avatar bot", "bot", "!avatar hero", "hero"}, // the store clears it with the pick
		{"!avatar slime", "slime", "", "hero"},
		{"!hat crown", "slime+crown", "", "hero"},
	} {
		sprite, answer := say(step.text)
		if sprite != step.sprite || !strings.Contains(answer, step.says) || (step.says == "" && answer != "") || saved.show != step.show {
			t.Errorf("%s: %s, %q, saved %q; want %+v", step.text, sprite, answer, saved.show, step)
		}
	}
	if saved.looks["twitch:a"] != "default/slime+crown" {
		t.Errorf("saved %v", saved.looks)
	}
}

func TestAvatarNamesAcrossPacks(t *testing.T) {
	choices := []Choice{
		{Pack: "default", Sprite: "slime", Name: "Slime"}, {Pack: "default", Sprite: "bot", Name: "Bot"},
		{Pack: "arcade", Sprite: "bot", Name: "Old Bot"}, {Pack: "arcade", Sprite: "acdc", Name: "AC/DC"},
		{Pack: "zoo", Sprite: "bot", Name: "Bot"}, {Pack: "zoo", Sprite: "cat", Name: "Big Cat"},
	}
	for want, look := range map[string]string{
		"bot": "default/bot", "BOT": "default/bot", // the first pack's
		"arcade/bot": "arcade/bot", "Zoo/Bot": "zoo/bot", "default/bot": "default/bot",
		"cat": "zoo/cat", "big cat": "zoo/cat", "zoo/big cat": "zoo/cat", "old bot": "arcade/bot",
		"ac/dc": "arcade/acdc", // a slash in a name still works
		"zoo/":  "", "arcade/cat": "", "nope/bot": "", "": "",
	} {
		got := ""
		if ch, ok := find(choices, want); ok {
			got = ch.Pack + "/" + ch.Sprite
		}
		if got != look {
			t.Errorf("!avatar %s = %q, want %q", want, got, look)
		}
	}

	e, h := setup()
	h.Choices = func() []Choice { return choices }
	saved := &fakeSaver{looks: map[string]string{}, colors: map[string]string{}}
	h.Saved = saved
	send(e, chat("a", "!avatar zoo/bot"), t0)
	if saved.looks["twitch:a"] != "zoo/bot" {
		t.Errorf("saved %v", saved.looks)
	}
	if got, want := h.list(Defaults()), "Pick one with !avatar: slime, bot, arcade/bot, acdc, zoo/bot, cat"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}
}

func TestPalettes(t *testing.T) {
	choices := []Choice{
		{Pack: "default", Sprite: "slime", Name: "Slime"},
		{Pack: "default", Sprite: "slime-orange", Name: "Slime (Orange)", Palette: "orange"},
		{Pack: "default", Sprite: "slime-blue", Name: "Slime (Blue)", Palette: "blue"},
		{Pack: "default", Sprite: "bot", Name: "Bot"},
	}
	for want, sprite := range map[string]string{
		"slime": "slime", "slime orange": "slime-orange", "Slime-Blue": "slime-blue",
		"slime (blue)": "slime-blue", "default/slime orange": "slime-orange",
		"slime green": "", "orange": "", "bot orange": "",
	} {
		if ch, _ := find(choices, want); ch.Sprite != sprite {
			t.Errorf("!avatar %s = %q, want %q", want, ch.Sprite, sprite)
		}
	}
	h := &Handler{Choices: func() []Choice { return choices }}
	if got, want := h.list(Defaults()), "Pick one with !avatar: slime (orange, blue), bot"; got != want {
		t.Errorf("list = %q, want %q", got, want)
	}

	// find gives slime-orange to the first pack, whoever's own avatar it is.
	both := append(choices[:len(choices):len(choices)], Choice{Pack: "zoo", Sprite: "slime-orange", Name: "Orange"})
	h.Choices = func() []Choice { return both }
	if got := h.list(Defaults()); !strings.HasSuffix(got, "bot, zoo/slime-orange") {
		t.Errorf("list = %q; !avatar slime-orange is the other one", got)
	}
	h.Choices = func() []Choice { return choices }

	// When they don't fit, the palettes go before any avatar does.
	var one []Choice
	for i := range 12 {
		id := fmt.Sprintf("cat%d", i)
		one = append(one, Choice{Pack: "zoo", Sprite: id, Name: id}, Choice{Pack: "zoo", Sprite: id + "-orange", Name: id, Palette: "orange"})
	}
	if got := (&Handler{Choices: func() []Choice { return one }}).list(Defaults()); strings.Contains(got, "orange") || !strings.HasSuffix(got, ", cat11") {
		t.Errorf("one pack = %q", got)
	}
	for i := range 12 {
		choices = append(choices, Choice{Pack: "zoo", Sprite: fmt.Sprintf("cat%d", i), Name: "Cat"},
			Choice{Pack: "zoo", Sprite: fmt.Sprintf("cat%d-orange", i), Name: "Cat (Orange)", Palette: "orange"})
	}
	if got := h.list(Defaults()); !strings.HasPrefix(got, "Pick one with !avatar: slime, bot, cat0, ") || !strings.HasSuffix(got, ", cat11") {
		t.Errorf("long list = %q", got)
	}
}

func TestLongListFitsABubble(t *testing.T) {
	var choices []Choice
	for _, pack := range []string{"default", "arcade", "zoo"} {
		for i := range 60 {
			id := fmt.Sprintf("%s%d", pack[:1], i)
			choices = append(choices, Choice{Pack: pack, Sprite: id, Name: id})
		}
	}
	h := &Handler{Choices: func() []Choice { return choices }}
	got := h.list(Defaults())
	if len(got) > avatars.DefaultBubbleText || !strings.HasPrefix(got, "Pick one with !avatar: d0, a0, z0, d1, a1, z1, ") {
		t.Fatalf("list (%d) = %q", len(got), got)
	}
	names, more, _ := strings.Cut(strings.TrimPrefix(got, "Pick one with !avatar: "), " and ")
	if n := len(strings.Split(names, ", ")); more != fmt.Sprintf("%d more", len(choices)-n) {
		t.Errorf("%d names, then %q", n, more)
	}

	// One pack's no different.
	choices = choices[:60]
	if got := h.list(Defaults()); len(got) > avatars.DefaultBubbleText || !strings.Contains(got, ": d0, d1, d2, ") || !strings.HasSuffix(got, " more") {
		t.Errorf("one pack = %q", got)
	}
}

func TestPanelCodes(t *testing.T) {
	e, h := setup()
	var got []string
	h.SignIn = func(platform string, who source.User, code string) {
		got = append(got, platform+" "+who.ID+" "+code)
	}
	// These are for a chat bot, or just talk: they show like any message, and
	// don't use up the cooldown.
	for i, text := range []string{"!panel", "!panel help", "!panel 12 34"} {
		if cmds := types(send(e, chat("a", text), t0.Add(time.Duration(i)*time.Millisecond))); !strings.Contains(cmds, "say/") {
			t.Errorf("%q: %s; want it in a bubble", text, cmds)
		}
	}
	if cmds := types(send(e, chat("a", "!panel 482163"), t0.Add(time.Second))); cmds != "" {
		t.Errorf("a code did %s on screen", cmds)
	}
	if strings.Join(got, ",") != "twitch a 482163" {
		t.Errorf("signed in: %v", got)
	}
}

func TestHat(t *testing.T) {
	e, h := setup()
	saved := &fakeSaver{looks: map[string]string{}, colors: map[string]string{}}
	h.Saved = saved
	h.CanWear = func(_, sprite string) bool { return sprite == "slime" || sprite == "bot" }
	h.Choices = func() []Choice {
		return []Choice{{Pack: "default", Sprite: "slime", Name: "Slime"}, {Pack: "default", Sprite: "bot", Name: "Bot"}, {Pack: "zoo", Sprite: "snake", Name: "Snake"}}
	}
	now := t0
	say := func(text string) string {
		t.Helper()
		now = now.Add(time.Minute) // past every cooldown
		for _, c := range send(e, chat("a", text), now) {
			if c.Type == wire.TypeSay {
				return c.Parts[0].Text
			}
		}
		return ""
	}
	for _, step := range []struct{ text, look, says string }{
		{"!avatar slime", "default/slime", ""},
		{"!hat Top Hat", "default/slime+top-hat", ""},
		{"!hat", "default/slime+top-hat", "Hats: crown, "},
		{"!hat fez", "default/slime+top-hat", "Hats: crown, "},
		{"!avatar bot", "default/bot+top-hat", ""}, // the hat comes along
		{"!hat crown", "default/bot+crown", ""},
		{"!hat off", "default/bot", ""},
		{"!hat crown", "default/bot+crown", ""},
		{"!avatar snake", "zoo/snake", ""}, // it hasn't got a head for one
		{"!hat crown", "zoo/snake", "no hat that fits"},
		{"!hat off", "zoo/snake", ""},
	} {
		got := say(step.text)
		if saved.looks["twitch:a"] != step.look || !strings.Contains(got, step.says) || (step.says == "" && got != "") {
			t.Errorf("%s: saved %q, said %q; want %q, %q", step.text, saved.looks["twitch:a"], got, step.look, step.says)
		}
	}
	list := hatList(Defaults())
	if n := len(list); n > avatars.DefaultBubbleText {
		t.Errorf("the list of hats is %d characters; a bubble fits %d", n, avatars.DefaultBubbleText)
	}
	names, more, _ := strings.Cut(strings.TrimPrefix(list, "Hats: "), " and ")
	if left := len(hats.All) - len(strings.Split(names, ", ")); more != fmt.Sprintf("%d more. !hat off takes it off", left) {
		t.Errorf("the list of hats is %q", list)
	}
}
