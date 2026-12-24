package settings

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/source"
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
		"no source":           {func(s *Settings) { s.Source = Source{} }, "set Castwright or Chatwright"},
		"bad url":             {func(s *Settings) { s.Source.Chatwright = "ftp://x" }, "isn't an http URL"},
		"castwright no token": {func(s *Settings) { s.Source.Castwright = "http://127.0.0.1:4466" }, "plugin token"},
		"spawn rule":          {func(s *Settings) { s.Avatars.Spawn = "followers" }, "avatars.spawn"},
		"cap":                 {func(s *Settings) { s.Avatars.MaxAvatars = 0 }, "avatars.max_avatars: 0"},
		"effect":              {func(s *Settings) { s.Avatars.EventEffects["sub"] = "fireworks" }, `no effect called "fireworks"`},
		"redemption":          {func(s *Settings) { s.Avatars.Redemptions["Hydrate"] = "cartwheel" }, `"cartwheel" isn't jump`},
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

func TestEveryActionIsARedemption(t *testing.T) {
	s := Defaults()
	for _, a := range []string{"jump", "attack", "dance", "sit", "hearts"} {
		s.Avatars.Redemptions["Do a "+a] = a
	}
	if errs := s.Validate(); len(errs) > 0 {
		t.Fatal(errs)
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

// A config.json from before !dance, !hug and !sit gains them, minus any whose
// word it already uses.
func TestLoadAddsNewCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	old := func(jump string, on bool) Settings {
		s := Defaults()
		for _, id := range []string{"dance", "hug", "sit"} {
			delete(s.Commands.Commands, id)
		}
		c := s.Commands.Commands["jump"]
		c.Word, c.Enabled = jump, on
		s.Commands.Commands["jump"] = c
		s.Avatars.MaxAvatars = 21
		return s
	}
	for name, tc := range map[string]struct {
		file      Settings
		dance     bool // whether it ends up on
		wantDance string
	}{
		"untouched":          {old("jump", true), true, "dance"},
		"word taken":         {old("Dance", true), false, "jump"},
		"taken but off":      {old("dance", false), true, "dance"},
		"other word renamed": {old("hop", true), true, "dance"},
	} {
		if err := Save(path, tc.file); err != nil {
			t.Fatal(err)
		}
		s, err := Load(path)
		if err != nil || s.Avatars.MaxAvatars != 21 {
			t.Errorf("%s: the config was thrown away: %v", name, err)
			continue
		}
		got := s.Commands.Commands
		want := Defaults().Commands.Commands
		want["dance"] = CommandSpec{Word: "dance", Enabled: tc.dance, Level: "everyone", UserCooldown: 10}
		for _, id := range []string{"dance", "hug", "sit"} {
			if got[id] != want[id] {
				t.Errorf("%s: %s = %+v, want %+v", name, id, got[id], want[id])
			}
		}
		if call, ok := s.CommandConfig().Parse("!dance"); !ok || call.ID != tc.wantDance {
			t.Errorf("%s: !dance runs %q, want %q", name, call.ID, tc.wantDance)
		}
		// It stays that way once the settings page has saved it.
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		if again, err := Load(path); err != nil || again.Commands.Commands["dance"] != got["dance"] {
			t.Errorf("%s: after saving: %+v, %v", name, again.Commands.Commands["dance"], err)
		}
	}

	// Two commands the file itself gives one word are still an error.
	s := old("attack", true)
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("a duplicate in the file loaded")
	}
}

// Chatwright was duplexchat before its 2.0, and so was its key here.
func TestLoadReadsTheOldFeedKey(t *testing.T) {
	const def = "http://127.0.0.1:3131/events"
	path := filepath.Join(t.TempDir(), "config.json")
	for name, tc := range map[string]struct{ body, want string }{
		"old key":            {`{"source": {"duplexchat": "http://10.0.0.5:3131/events"}}`, "http://10.0.0.5:3131/events"},
		"new key":            {`{"source": {"chatwright": "http://10.0.0.6:3131/events"}}`, "http://10.0.0.6:3131/events"},
		"both":               {`{"source": {"chatwright": "http://10.0.0.6/", "duplexchat": "http://10.0.0.5/"}}`, "http://10.0.0.6/"},
		"neither keeps ours": {`{"source": {"castwright": ""}}`, def},
	} {
		if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if s, err := Load(path); err != nil || s.Source.Chatwright != tc.want {
			t.Errorf("%s: %q, %v; want %q", name, s.Source.Chatwright, err, tc.want)
		}
	}

	if err := os.WriteFile(path, []byte(`{"source": {"chatwrong": "x"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("an unknown source key should still be an error")
	}

	s := Defaults()
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); strings.Contains(string(b), "duplexchat") || !strings.Contains(string(b), `"chatwright"`) {
		t.Errorf("saved config uses the old key:\n%s", b)
	}
}

func TestEmoteChatConfig(t *testing.T) {
	s := Defaults()
	if s.Emotes.Chat {
		t.Error("the chat trigger should be off by default")
	}
	s.Emotes = Emotes{Chat: true, ChatCooldown: 30}
	c := s.EmoteChatConfig()
	if !c.On || c.Cooldown != 30*time.Second {
		t.Errorf("config = %+v", c)
	}
	if !c.Ignore(source.Event{User: source.User{ID: "1", Login: "NightBot"}}) || c.Ignore(source.Event{User: source.User{ID: "2", Login: "viewer"}}) {
		t.Error("the avatar ignore list should apply, and only that")
	}
	s.Emotes.ChatCooldown = -1
	if errs := s.Validate(); len(errs) != 1 || !strings.Contains(errs[0], "emotes.chat_cooldown") {
		t.Errorf("errs = %v", errs)
	}
}

func TestPacksSetting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	for name, tc := range map[string]struct{ body, want string }{
		"an old file":           {`{"avatars": {"max_avatars": 20}}`, "default"},
		"packs we may not have": {`{"avatars": {"max_avatars": 20, "packs": ["zoo", "Not An Id"]}}`, "zoo,Not An Id"},
		"none":                  {`{"avatars": {"max_avatars": 20, "packs": []}}`, ""},
		"null":                  {`{"avatars": {"max_avatars": 20, "packs": null}}`, ""},
		"questwright stays off": {`{"avatars": {"max_avatars": 20, "packs": ["questwright", "zoo"]}}`, "zoo"},
	} {
		if err := os.WriteFile(path, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		s, err := Load(path)
		if err != nil || s.Avatars.MaxAvatars != 20 || strings.Join(s.Avatars.Packs, ",") != tc.want {
			t.Errorf("%s: %+v, %v; want packs %q", name, s.Avatars, err, tc.want)
		}
	}
}

// The engine reads 0 as not set, so a raid party of 0 has to reach it as none.
func TestRaidPartyOfNone(t *testing.T) {
	s := Defaults()
	raid := source.Event{
		Kind: source.KindStream, Platform: "twitch", User: source.User{ID: "benchbuddy", Display: "BenchBuddy"},
		Stream: &source.StreamEvent{Kind: "raid", Platform: "twitch", User: source.StreamUser{ID: "benchbuddy", Display: "BenchBuddy"}, Amount: &source.StreamAmount{Viewers: 42}},
	}
	for party, want := range map[int]int{0: 1, 3: 4, 8: 9} { // the raider comes either way
		s.Avatars.RaidParty = party
		e := avatars.New(s.AvatarConfig(), nil, nil)
		e.Handle(raid, time.Unix(0, 0))
		if got := e.Len(); got != want {
			t.Errorf("a party of %d put %d avatars on screen, want %d", party, got, want)
		}
	}
}
