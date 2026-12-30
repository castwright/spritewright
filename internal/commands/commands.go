// Package commands reads chat commands (!jump, !color, …) and decides
// whether a viewer may run one now: it's enabled, they have the role, and
// neither their cooldown nor the global one is running. What a command does
// is up to the caller.
package commands

import (
	"strings"
	"sync"
	"time"
	"unicode"
)

// Command ids. A command's trigger word can be renamed; its id can't.
const (
	Jump    = "jump"
	Color   = "color"
	Avatar  = "avatar"
	Attack  = "attack"
	Avatars = "avatars"
	Dance   = "dance"
	Hug     = "hug"
	Sit     = "sit"
	Hat     = "hat"
	Panel   = "panel" // signs in to the viewer panel, with the code it shows
)

// Permission levels, lowest first.
const (
	Everyone    = "everyone"
	Subscriber  = "subscriber" // subscribers and YouTube members
	VIP         = "vip"
	Moderator   = "moderator"
	Broadcaster = "broadcaster"
)

var levelRank = map[string]int{Everyone: 0, Subscriber: 1, VIP: 2, Moderator: 3, Broadcaster: 4}

// Spec is one command's settings.
type Spec struct {
	Word           string        `json:"word"` // what's typed after the prefix
	Enabled        bool          `json:"enabled"`
	Level          string        `json:"level"` // lowest role that may run it
	UserCooldown   time.Duration `json:"user_cooldown"`
	GlobalCooldown time.Duration `json:"global_cooldown"`
}

// Config is every command's settings.
type Config struct {
	Prefix   string          `json:"prefix"`
	Hide     bool            `json:"hide"` // command messages don't show in bubbles
	Commands map[string]Spec `json:"commands"`
}

// Defaults is the out-of-the-box config.
func Defaults() Config {
	return Config{
		Prefix: "!",
		Hide:   true,
		Commands: map[string]Spec{
			Jump:    {Word: "jump", Enabled: true, Level: Everyone, UserCooldown: 5 * time.Second},
			Color:   {Word: "color", Enabled: true, Level: Everyone, UserCooldown: 10 * time.Second},
			Avatar:  {Word: "avatar", Enabled: true, Level: Everyone, UserCooldown: 10 * time.Second},
			Attack:  {Word: "attack", Enabled: true, Level: Everyone, UserCooldown: 15 * time.Second, GlobalCooldown: 2 * time.Second},
			Avatars: {Word: "avatars", Enabled: true, Level: Everyone, GlobalCooldown: 30 * time.Second},
			Dance:   {Word: "dance", Enabled: true, Level: Everyone, UserCooldown: 10 * time.Second},
			Hug:     {Word: "hug", Enabled: true, Level: Everyone, UserCooldown: 15 * time.Second, GlobalCooldown: 2 * time.Second},
			Sit:     {Word: "sit", Enabled: true, Level: Everyone, UserCooldown: 2 * time.Second},
			Hat:     {Word: "hat", Enabled: true, Level: Everyone, UserCooldown: 10 * time.Second},
			Panel:   {Word: "panel", Enabled: true, Level: Everyone, UserCooldown: 3 * time.Second},
		},
	}
}

// Call is a command someone typed.
type Call struct {
	ID   string   // Jump, Color, …
	Args []string // the words after it
}

// Parse reads text as a command under cfg. ok is false when it isn't one,
// including a command that's turned off or a word nothing is mapped to.
func (cfg Config) Parse(text string) (Call, bool) {
	text = strings.TrimSpace(text)
	prefix := cfg.Prefix
	if prefix == "" {
		prefix = "!"
	}
	if !strings.HasPrefix(text, prefix) {
		return Call{}, false
	}
	fields := strings.FieldsFunc(text[len(prefix):], unicode.IsSpace)
	if len(fields) == 0 {
		return Call{}, false
	}
	word := strings.ToLower(fields[0])
	for id, spec := range cfg.Commands {
		if spec.Enabled && strings.EqualFold(spec.Word, word) {
			return Call{ID: id, Args: fields[1:]}, true
		}
	}
	return Call{}, false
}

// Allowed reports whether someone with these roles meets level.
func Allowed(level string, roles []string) bool {
	need, ok := levelRank[level]
	if !ok {
		need = levelRank[Broadcaster] // an unknown level locks the command, not opens it
	}
	have := 0
	for _, r := range roles {
		switch r {
		case "broadcaster":
			have = max(have, levelRank[Broadcaster])
		case "moderator":
			have = max(have, levelRank[Moderator])
		case "vip":
			have = max(have, levelRank[VIP])
		case "subscriber", "member":
			have = max(have, levelRank[Subscriber])
		}
	}
	return have >= need
}

// Reasons a call is refused.
const (
	OK           = ""
	NotAllowed   = "not-allowed"
	UserCooling  = "user-cooldown"
	GlobalCooled = "global-cooldown"
)

// Cooldowns remembers when commands last ran. The broadcaster and
// moderators skip cooldowns. It's safe to use from several goroutines.
type Cooldowns struct {
	mu     sync.Mutex
	user   map[string]time.Time // id + "\x00" + viewer → last run
	global map[string]time.Time // id → last run
}

// NewCooldowns returns an empty tracker.
func NewCooldowns() *Cooldowns {
	return &Cooldowns{user: map[string]time.Time{}, global: map[string]time.Time{}}
}

// Try checks a call by viewer and, when it may run, records it. It returns
// OK or the reason it's refused.
func (c *Cooldowns) Try(spec Spec, id, viewer string, roles []string, now time.Time) string {
	if !Allowed(spec.Level, roles) {
		return NotAllowed
	}
	exempt := Allowed(Moderator, roles)
	c.mu.Lock()
	defer c.mu.Unlock()
	key := id + "\x00" + viewer
	if !exempt {
		if last, ok := c.user[key]; ok && spec.UserCooldown > 0 && now.Sub(last) < spec.UserCooldown {
			return UserCooling
		}
		if last, ok := c.global[id]; ok && spec.GlobalCooldown > 0 && now.Sub(last) < spec.GlobalCooldown {
			return GlobalCooled
		}
	}
	c.user[key] = now
	c.global[id] = now
	return OK
}
