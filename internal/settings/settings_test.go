package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultsAreValid(t *testing.T) {
	if errs := Defaults().Validate(); len(errs) > 0 {
		t.Fatal(errs)
	}
}

func TestValidateCatches(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*Settings)
		want string
	}{
		"no source":           {func(s *Settings) { s.Source = Source{} }, "set Castwright or duplexchat"},
		"bad url":             {func(s *Settings) { s.Source.Duplexchat = "ftp://x" }, "isn't an http URL"},
		"castwright no token": {func(s *Settings) { s.Source.Castwright = "http://127.0.0.1:4466" }, "plugin token"},
		"spawn rule":          {func(s *Settings) { s.Avatars.Spawn = "followers" }, "avatars.spawn"},
		"cap":                 {func(s *Settings) { s.Avatars.MaxAvatars = 0 }, "avatars.max_avatars: 0"},
		"effect":              {func(s *Settings) { s.Avatars.EventEffects["sub"] = "fireworks" }, `no effect called "fireworks"`},
		"redemption":          {func(s *Settings) { s.Avatars.Redemptions["Hydrate"] = "dance" }, `"dance" isn't jump`},
		"prefix":              {func(s *Settings) { s.Commands.Prefix = "" }, "commands.prefix"},
		"two words": {func(s *Settings) {
			c := s.Commands.Commands["jump"]
			c.Word = "attack"
			s.Commands.Commands["jump"] = c
		}, "is also"},
		"level": {func(s *Settings) { c := s.Commands.Commands["jump"]; c.Level = "god"; s.Commands.Commands["jump"] = c }, "commands.jump.level"},
		"cooldown": {func(s *Settings) {
			c := s.Commands.Commands["jump"]
			c.UserCooldown = -1
			s.Commands.Commands["jump"] = c
		}, "user_cooldown"},
	} {
		s := Defaults()
		tc.edit(&s)
		if errs := strings.Join(s.Validate(), "\n"); !strings.Contains(errs, tc.want) {
			t.Errorf("%s: errors %q lack %q", name, errs, tc.want)
		}
	}
}

func TestNoEffectIsAllowed(t *testing.T) {
	s := Defaults()
	s.Avatars.EventEffects["follow"] = ""
	if errs := s.Validate(); len(errs) > 0 {
		t.Fatal(errs)
	}
	if _, ok := s.AvatarConfig().EventEffects["follow"]; ok {
		t.Fatal("an empty effect should mean none")
	}
}

func TestConversions(t *testing.T) {
	s := Defaults()
	s.Avatars.IdleMinutes = 3
	s.Avatars.BubbleSeconds = 7
	c := s.Commands.Commands["jump"]
	c.Word, c.UserCooldown = "hop", 12
	s.Commands.Commands["jump"] = c

	a := s.AvatarConfig()
	if a.IdleTimeout != 3*time.Minute || a.BubbleTTL != 7*time.Second || a.RaidStay != 2*time.Minute {
		t.Fatalf("avatar config = %+v", a)
	}
	cc := s.CommandConfig()
	if cc.Commands["jump"].Word != "hop" || cc.Commands["jump"].UserCooldown != 12*time.Second {
		t.Fatalf("command config = %+v", cc.Commands["jump"])
	}
	if call, ok := cc.Parse("!hop"); !ok || call.ID != "jump" {
		t.Fatal("renamed command doesn't parse")
	}
}

func TestLoadAndSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	s, err := Load(path)
	if err != nil || s.Avatars.MaxAvatars != 50 {
		t.Fatalf("missing file: %+v %v", s.Avatars, err)
	}

	// A file with only some keys keeps the defaults for the rest.
	if err := os.WriteFile(path, []byte(`{"avatars": {"max_avatars": 20}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err = Load(path)
	if err != nil || s.Avatars.MaxAvatars != 20 || s.Avatars.IdleMinutes != 10 || s.Commands.Prefix != "!" {
		t.Fatalf("partial file: %+v %v", s, err)
	}

	s.Commands.Prefix = "?"
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	back, err := Load(path)
	if err != nil || back.Commands.Prefix != "?" || back.Avatars.MaxAvatars != 20 {
		t.Fatalf("round trip: %+v %v", back, err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("Save left temp files: %v", entries)
	}

	for name, body := range map[string]string{"typo": `{"avatarz": {}}`, "invalid": `{"avatars": {"max_avatars": 0}}`, "junk": `{`} {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(path); err == nil || s.Avatars.MaxAvatars != 50 {
			t.Errorf("%s: %v, %+v; want an error and the defaults", name, err, s.Avatars)
		}
	}
}
