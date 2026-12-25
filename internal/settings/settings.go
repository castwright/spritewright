// Package settings is spritewright's config.json: where events come from,
// how avatars behave, and the chat commands. The settings page edits it and
// changes apply without a restart.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/panel"
	"github.com/castwright/spritewright/internal/questwright"
	"github.com/castwright/spritewright/internal/source"
)

// Settings is config.json. Durations are whole seconds or minutes so the
// file reads easily.
type Settings struct {
	Source      Source      `json:"source"`
	Avatars     Avatars     `json:"avatars"`
	Commands    Commands    `json:"commands"`
	Emotes      Emotes      `json:"emotes"`
	Questwright Questwright `json:"questwright"`
	Panel       Panel       `json:"panel"`
}

// Source is where events come from. Castwright wins when it's set.
// Command-line flags and a managed plugin's environment win over both.
type Source struct {
	Castwright string `json:"castwright"`            // engine URL, to attach as a plugin; "" for none
	TokenFile  string `json:"castwright_token_file"` // the plugin token's file
	Chatwright string `json:"chatwright"`            // Chatwright's /events feed
}

// UnmarshalJSON also reads "duplexchat", Chatwright's name before its 2.0,
// so a config.json saved back then still loads. "chatwright" wins when both
// are there, and saving writes only that.
func (s *Source) UnmarshalJSON(b []byte) error {
	type plain Source // drops this method, so decoding doesn't recurse
	in := struct {
		*plain
		Chatwright *string `json:"chatwright"`
		Duplexchat *string `json:"duplexchat"`
	}{plain: (*plain)(s)}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields() // the outer decoder's strictness stops here
	if err := dec.Decode(&in); err != nil {
		return err
	}
	if in.Chatwright != nil {
		s.Chatwright = *in.Chatwright
	} else if in.Duplexchat != nil {
		s.Chatwright = *in.Duplexchat
	}
	return nil
}

// Avatars is how avatars behave.
type Avatars struct {
	Spawn         string            `json:"spawn"` // everyone or subscribers
	Packs         []string          `json:"packs"` // ids of the sprite packs viewers can get; none means the default one
	IdleMinutes   int               `json:"idle_minutes"`
	MaxAvatars    int               `json:"max_avatars"`
	Ignore        []string          `json:"ignore"`
	WalkSpeed     int               `json:"walk_speed"` // px/s
	BubbleSeconds int               `json:"bubble_seconds"`
	RaidParty     int               `json:"raid_party"`
	RaidMinutes   int               `json:"raid_minutes"`
	EventEffects  map[string]string `json:"event_effects"` // stream event kind → effect ("" for none)
	Redemptions   map[string]string `json:"redemptions"`   // reward title → jump, attack, dance, sit or an effect
}

// Commands is the chat commands.
type Commands struct {
	Prefix   string                 `json:"prefix"`
	Hide     bool                   `json:"hide"`
	Commands map[string]CommandSpec `json:"commands"`
}

// Emotes is the emote effects page.
type Emotes struct {
	Chat         bool `json:"chat"`          // a message with emotes sets off a small burst
	ChatCooldown int  `json:"chat_cooldown"` // seconds between those
	Land         bool `json:"land"`          // emotes land and pile up instead of falling off the bottom
	Channel      bool `json:"channel"`       // the channel's own emotes fill in until chat has used enough
}

// Questwright is the game whose heroes chatters' avatars become.
type Questwright struct {
	URL    string `json:"url"`    // the world's address, ending in /w/<id>; "" for off
	Token  string `json:"token"`  // its stream token; the settings API never sends it back
	Heroes int    `json:"heroes"` // at most this many heroes who aren't chatting
	Levels bool   `json:"levels"` // name tags show levels
}

// Panel is the viewer panel's relay, which lets viewers reach it.
type Panel struct {
	URL string `json:"url"` // the page viewers open, ending in /c/<channel>; "" for off
	Key string `json:"key"` // the channel's key; the settings API never sends it back
}

// CommandSpec is one command.
type CommandSpec struct {
	Word           string `json:"word"`
	Enabled        bool   `json:"enabled"`
	Level          string `json:"level"`
	UserCooldown   int    `json:"user_cooldown"`   // seconds
	GlobalCooldown int    `json:"global_cooldown"` // seconds
}

// Defaults is a fresh install's settings.
func Defaults() Settings {
	cmd := commands.Defaults()
	specs := map[string]CommandSpec{}
	for id, c := range cmd.Commands {
		specs[id] = CommandSpec{
			Word: c.Word, Enabled: c.Enabled, Level: c.Level,
			UserCooldown: int(c.UserCooldown / time.Second), GlobalCooldown: int(c.GlobalCooldown / time.Second),
		}
	}
	effects := map[string]string{}
	for k, v := range avatars.DefaultEventEffects {
		effects[k] = v
	}
	return Settings{
		Source: Source{Chatwright: "http://127.0.0.1:3131/events"},
		Avatars: Avatars{
			Spawn: avatars.SpawnEveryone, Packs: []string{pack.DefaultID}, IdleMinutes: 10, MaxAvatars: 50,
			Ignore: slices.Clone(avatars.DefaultIgnore), WalkSpeed: 60, BubbleSeconds: 5,
			RaidParty: 8, RaidMinutes: 2, EventEffects: effects, Redemptions: map[string]string{},
		},
		Commands: Commands{Prefix: cmd.Prefix, Hide: cmd.Hide, Commands: specs},
		// Off until asked for: it lets chat draw over the whole canvas.
		Emotes: Emotes{ChatCooldown: 10, Land: true, Channel: true},
		// Levels are off because questwright's boards are public: a class and an
		// exact level next to a chat name can say whose hero it is.
		Questwright: Questwright{Heroes: 30},
	}
}

// Validate reports everything wrong, one message per problem.
func (s Settings) Validate() []string {
	var errs []string
	bad := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }

	for name, u := range map[string]string{"source.castwright": s.Source.Castwright, "source.chatwright": s.Source.Chatwright} {
		if u == "" {
			continue
		}
		p, err := url.Parse(u)
		if err != nil || (p.Scheme != "http" && p.Scheme != "https") || p.Host == "" {
			bad("%s: %q isn't an http URL", name, u)
		}
	}
	if s.Source.Castwright != "" && s.Source.TokenFile == "" {
		bad("source.castwright_token_file: Castwright needs the plugin token's file")
	}
	if s.Source.Castwright == "" && s.Source.Chatwright == "" {
		bad("source: set Castwright or Chatwright")
	}

	// avatars.packs isn't checked: a pack folder that's gone, or a typo, mustn't
	// cost someone the rest of their config.json. Unknown ones are skipped.
	a := s.Avatars
	if a.Spawn != avatars.SpawnEveryone && a.Spawn != avatars.SpawnSubscribers {
		bad("avatars.spawn: %q; use everyone or subscribers", a.Spawn)
	}
	inRange := func(name string, v, lo, hi int) {
		if v < lo || v > hi {
			bad("%s: %d; must be %d to %d", name, v, lo, hi)
		}
	}
	inRange("avatars.idle_minutes", a.IdleMinutes, 1, 240)
	inRange("avatars.max_avatars", a.MaxAvatars, 1, 300)
	inRange("avatars.walk_speed", a.WalkSpeed, 5, 600)
	inRange("avatars.bubble_seconds", a.BubbleSeconds, 1, 60)
	inRange("avatars.raid_party", a.RaidParty, 0, 50)
	inRange("avatars.raid_minutes", a.RaidMinutes, 1, 60)
	for kind, effect := range a.EventEffects {
		if effect != "" && !isEffect(effect) {
			bad("avatars.event_effects.%s: no effect called %q", kind, effect)
		}
	}
	for title, action := range a.Redemptions {
		if strings.TrimSpace(title) == "" {
			bad("avatars.redemptions: a reward title is empty")
		}
		if !avatars.IsAction(action) && !isEffect(action) {
			bad("avatars.redemptions.%q: %q isn't jump, attack, dance, sit or an effect", title, action)
		}
	}

	inRange("emotes.chat_cooldown", s.Emotes.ChatCooldown, 0, 3600)

	q := s.Questwright
	inRange("questwright.heroes", q.Heroes, 0, 300)
	if q.URL != "" {
		// Not echoed back: someone may have pasted a password or token into it.
		if u, err := url.Parse(q.URL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			bad("questwright.url: use the world's plain http address, like http://localhost:8080/w/default")
		}
		if q.Token == "" {
			bad("questwright.token: enter this world's stream token")
		} else if strings.ContainsFunc(q.Token, func(r rune) bool { return r <= ' ' || r > '~' }) {
			bad("questwright.token: it can't have spaces or special characters in it")
		}
	}

	if err := panel.CheckAddress(s.PanelAddress()); err != nil {
		bad("panel: %v", err)
	}

	c := s.Commands
	if c.Prefix == "" || strings.ContainsAny(c.Prefix, " \t") || len(c.Prefix) > 3 {
		bad("commands.prefix: %q; use one to three characters, no spaces", c.Prefix)
	}
	words := map[string]string{}
	for _, id := range slices.Sorted(mapKeys(c.Commands)) {
		spec := c.Commands[id]
		w := strings.ToLower(spec.Word)
		if w == "" || strings.ContainsAny(w, " \t") {
			bad("commands.%s.word: %q; one word", id, spec.Word)
		}
		if other, ok := words[w]; ok && spec.Enabled {
			bad("commands.%s.word: %q is also %s's", id, spec.Word, other)
		}
		if spec.Enabled {
			words[w] = id
		}
		if _, ok := levels[spec.Level]; !ok {
			bad("commands.%s.level: %q", id, spec.Level)
		}
		inRange("commands."+id+".user_cooldown", spec.UserCooldown, 0, 3600)
		inRange("commands."+id+".global_cooldown", spec.GlobalCooldown, 0, 3600)
	}
	return errs
}

var levels = map[string]bool{
	commands.Everyone: true, commands.Subscriber: true, commands.VIP: true,
	commands.Moderator: true, commands.Broadcaster: true,
}

func isEffect(name string) bool {
	_, ok := avatars.DefaultEffects[name]
	return ok
}

func mapKeys[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// AvatarConfig is the engine's config for these settings.
func (s Settings) AvatarConfig() avatars.Config {
	a := s.Avatars
	effects := map[string]string{}
	for k, v := range a.EventEffects {
		if v != "" {
			effects[k] = v
		}
	}
	raidParty := a.RaidParty
	if raidParty == 0 {
		raidParty = -1 // the engine takes 0 as not set
	}
	return avatars.Config{
		Spawn:        a.Spawn,
		IdleTimeout:  time.Duration(a.IdleMinutes) * time.Minute,
		MaxAvatars:   a.MaxAvatars,
		Ignore:       slices.Clone(a.Ignore),
		WalkSpeed:    float64(a.WalkSpeed),
		BubbleTTL:    time.Duration(a.BubbleSeconds) * time.Second,
		EventEffects: effects,
		Redemptions:  a.Redemptions,
		RaidParty:    raidParty,
		RaidStay:     time.Duration(a.RaidMinutes) * time.Minute,
		Heroes:       s.Questwright.Heroes,
		HeroLevels:   s.Questwright.Levels,
	}
}

// QuestwrightWorld is the world to ask for heroes; empty for none.
func (s Settings) QuestwrightWorld() questwright.World {
	return questwright.World{URL: s.Questwright.URL, Token: s.Questwright.Token}
}

// PanelAddress is the relay to connect to; empty for none.
func (s Settings) PanelAddress() panel.Address {
	return panel.Address{URL: s.Panel.URL, Key: s.Panel.Key}
}

// EmoteChatConfig is the emote chat trigger's config for these settings.
// Chatters who never get an avatar don't set off effects either.
func (s Settings) EmoteChatConfig() emotes.ChatConfig {
	a := s.AvatarConfig()
	return emotes.ChatConfig{
		On: s.Emotes.Chat, Cooldown: time.Duration(s.Emotes.ChatCooldown) * time.Second,
		Ignore: func(e source.Event) bool { return a.Ignores(e.User) },
	}
}

// CommandConfig is the command handler's config for these settings.
func (s Settings) CommandConfig() commands.Config {
	out := commands.Config{Prefix: s.Commands.Prefix, Hide: s.Commands.Hide, Commands: map[string]commands.Spec{}}
	for id, c := range s.Commands.Commands {
		out.Commands[id] = commands.Spec{
			Word: c.Word, Enabled: c.Enabled, Level: c.Level,
			UserCooldown:   time.Duration(c.UserCooldown) * time.Second,
			GlobalCooldown: time.Duration(c.GlobalCooldown) * time.Second,
		}
	}
	return out
}

// Load reads path over the defaults: keys the file leaves out keep their
// default, so an old config.json gains new settings as they're added. A
// missing file is the defaults.
func Load(path string) (Settings, error) {
	s := Defaults()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := Decode(b, &s); err != nil {
		return Defaults(), fmt.Errorf("%s: %w", path, err)
	}
	if err := s.yieldWords(b); err != nil {
		return Defaults(), fmt.Errorf("%s: %w", path, err)
	}
	if errs := s.Validate(); len(errs) > 0 {
		return Defaults(), fmt.Errorf("%s: %s", path, strings.Join(errs, "; "))
	}
	return s, nil
}

// yieldWords turns off commands file doesn't mention whose word it already
// uses for another. Someone who renamed jump to "dance" before there was a
// !dance keeps theirs, rather than losing the whole config to a duplicate.
func (s *Settings) yieldWords(file []byte) error {
	var in Settings
	if err := Decode(file, &in); err != nil {
		return err
	}
	used := map[string]bool{}
	for _, c := range in.Commands.Commands {
		if c.Enabled {
			used[strings.ToLower(c.Word)] = true
		}
	}
	for id, c := range s.Commands.Commands {
		if _, ok := in.Commands.Commands[id]; !ok && used[strings.ToLower(c.Word)] {
			c.Enabled = false
			s.Commands.Commands[id] = c
		}
	}
	return nil
}

// Decode reads JSON strictly into s (unknown keys are errors).
func Decode(b []byte, s *Settings) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(s); err != nil {
		return err
	}
	// The questwright pack only ever means a hero, so it can't be turned on.
	s.Avatars.Packs = slices.DeleteFunc(s.Avatars.Packs, func(id string) bool { return id == heropack.ID })
	return nil
}

// Save writes s to path atomically: a crash mid-write leaves the old file.
func Save(path string, s Settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
