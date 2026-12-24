package commands

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	cfg := Defaults()
	for _, tc := range []struct {
		text string
		ok   bool
		id   string
		args []string
	}{
		{"!jump", true, Jump, nil},
		{"  !JUMP  ", true, Jump, nil},
		{"!color #ff8800", true, Color, []string{"#ff8800"}},
		{"!color   hot pink", true, Color, []string{"hot", "pink"}},
		{"!attack @Solder_Fumes", true, Attack, []string{"@Solder_Fumes"}},
		{"!avatar bot", true, Avatar, []string{"bot"}},
		{"!avatars", true, Avatars, nil},
		{"jump", false, "", nil},
		{"!", false, "", nil},
		{"! jump", true, Jump, nil},
		{"!cartwheel", false, "", nil},
		{"hey !jump", false, "", nil},
	} {
		c, ok := cfg.Parse(tc.text)
		if ok != tc.ok || c.ID != tc.id || len(c.Args) != len(tc.args) {
			t.Errorf("Parse(%q) = %+v %v, want %s %v %v", tc.text, c, ok, tc.id, tc.args, tc.ok)
			continue
		}
		for i := range tc.args {
			if c.Args[i] != tc.args[i] {
				t.Errorf("Parse(%q) args = %v, want %v", tc.text, c.Args, tc.args)
			}
		}
	}
}

func TestRenameDisableAndPrefix(t *testing.T) {
	cfg := Defaults()
	cfg.Prefix = "?"
	j := cfg.Commands[Jump]
	j.Word = "hop"
	cfg.Commands[Jump] = j
	a := cfg.Commands[Attack]
	a.Enabled = false
	cfg.Commands[Attack] = a

	if c, ok := cfg.Parse("?hop"); !ok || c.ID != Jump {
		t.Fatalf("renamed: %+v %v", c, ok)
	}
	if _, ok := cfg.Parse("?jump"); ok {
		t.Fatal("old word still works")
	}
	if _, ok := cfg.Parse("!hop"); ok {
		t.Fatal("old prefix still works")
	}
	if _, ok := cfg.Parse("?attack @x"); ok {
		t.Fatal("disabled command parsed")
	}
}

func TestAllowed(t *testing.T) {
	for _, tc := range []struct {
		level string
		roles []string
		want  bool
	}{
		{Everyone, nil, true},
		{Subscriber, nil, false},
		{Subscriber, []string{"subscriber"}, true},
		{Subscriber, []string{"member"}, true},
		{Subscriber, []string{"vip"}, true},
		{VIP, []string{"subscriber"}, false},
		{Moderator, []string{"vip", "subscriber"}, false},
		{Moderator, []string{"moderator"}, true},
		{Broadcaster, []string{"moderator"}, false},
		{Broadcaster, []string{"broadcaster"}, true},
		{"made-up", []string{"moderator"}, false},
		{"made-up", []string{"broadcaster"}, true},
	} {
		if got := Allowed(tc.level, tc.roles); got != tc.want {
			t.Errorf("Allowed(%s, %v) = %v, want %v", tc.level, tc.roles, got, tc.want)
		}
	}
}

func TestCooldowns(t *testing.T) {
	t0 := time.Date(2026, 12, 20, 20, 0, 0, 0, time.UTC)
	spec := Spec{Level: Everyone, UserCooldown: 10 * time.Second, GlobalCooldown: 2 * time.Second}
	c := NewCooldowns()

	steps := []struct {
		at     time.Duration
		viewer string
		roles  []string
		want   string
	}{
		{0, "a", nil, OK},
		{time.Second, "b", nil, GlobalCooled},             // someone else, inside the global cooldown
		{3 * time.Second, "b", nil, OK},                   // global cooldown over
		{4 * time.Second, "a", nil, UserCooling},          // a's own cooldown still running
		{5 * time.Second, "m", []string{"moderator"}, OK}, // mods skip cooldowns
		{5 * time.Second, "m", []string{"moderator"}, OK},
		{11 * time.Second, "a", nil, OK},
	}
	for i, s := range steps {
		if got := c.Try(spec, Jump, s.viewer, s.roles, t0.Add(s.at)); got != s.want {
			t.Errorf("step %d (%s at %s) = %q, want %q", i, s.viewer, s.at, got, s.want)
		}
	}
	if got := c.Try(Spec{Level: VIP}, Color, "a", nil, t0); got != NotAllowed {
		t.Errorf("below level = %q", got)
	}
}
