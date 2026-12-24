// Package avatars is the avatar engine: it turns chat and moderation events
// into avatars that spawn, wander, talk and leave, and tells the overlay
// what to draw. All of it is plain Go driven by Handle and Tick with an
// explicit clock, so it's tested without a browser.
package avatars

import (
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// Who may spawn an avatar by chatting.
const (
	SpawnEveryone    = "everyone"
	SpawnSubscribers = "subscribers" // subscribers, members, VIPs, moderators and the broadcaster
)

// DefaultBubbleText is how much text a bubble keeps unless Config says
// otherwise.
const DefaultBubbleText = 140

// Config is how the engine behaves. Zero values take the defaults.
type Config struct {
	Spawn       string        // SpawnEveryone or SpawnSubscribers
	IdleTimeout time.Duration // an avatar leaves this long after its viewer's last chat
	MaxAvatars  int           // at most this many on screen; the oldest leaves first
	Ignore      []string      // chatters who never spawn (bots), by login, id or name

	Heroes     int  // at most this many questwright heroes nobody's chatting as; 0 for none
	HeroLevels bool // name tags show a hero's level

	StageWidth float64 // stage width positions are given in; wire.StageWidth
	Margin     float64 // avatars keep this far from each edge
	WalkSpeed  float64 // pixels per second

	BubbleTTL  time.Duration // how long a short message stays up; longer ones get more
	BubbleText int           // characters of text kept in a bubble

	Effects      map[string]wire.EffectSpec // particle effects by name
	EventEffects map[string]string          // stream event kind → effect name
	Redemptions  map[string]string          // channel-point reward title (any case) → jump, attack or an effect name
	RaidParty    int                        // at most this many walk in behind a raider; below 0 for none
	RaidStay     time.Duration              // how long the raid party stays
}

// DefaultIgnore are chat bots that shouldn't get avatars.
var DefaultIgnore = []string{
	"nightbot", "streamelements", "streamlabs", "moobot", "fossabot", "wizebot",
	"sery_bot", "soundalerts", "kofistreambot", "commanderroot", "botrixoficial",
}

func (c Config) withDefaults() Config {
	if c.Spawn == "" {
		c.Spawn = SpawnEveryone
	}
	if c.IdleTimeout <= 0 {
		c.IdleTimeout = 10 * time.Minute
	}
	if c.MaxAvatars <= 0 {
		c.MaxAvatars = 50
	}
	if c.Ignore == nil {
		c.Ignore = DefaultIgnore
	}
	if c.StageWidth <= 0 {
		c.StageWidth = wire.StageWidth
	}
	if c.Margin <= 0 {
		c.Margin = 40
	}
	if c.WalkSpeed <= 0 {
		c.WalkSpeed = 60
	}
	if c.BubbleTTL <= 0 {
		c.BubbleTTL = 5 * time.Second
	}
	if c.BubbleText <= 0 {
		c.BubbleText = DefaultBubbleText
	}
	if c.Effects == nil {
		c.Effects = DefaultEffects
	}
	if c.EventEffects == nil {
		c.EventEffects = DefaultEventEffects
	}
	if c.Redemptions == nil {
		c.Redemptions = map[string]string{}
	} else {
		lower := make(map[string]string, len(c.Redemptions))
		for title, action := range c.Redemptions {
			lower[strings.ToLower(strings.TrimSpace(title))] = action
		}
		c.Redemptions = lower
	}
	if c.RaidParty == 0 {
		c.RaidParty = 8
	}
	if c.RaidStay <= 0 {
		c.RaidStay = 2 * time.Minute
	}
	return c
}

// Ignores reports whether u is one of the chatters Ignore names.
func (c Config) Ignores(u source.User) bool { return c.ignored(u.ID, u.Login, u.Display) }

func (c Config) ignored(ids ...string) bool {
	for _, id := range ids {
		if id == "" {
			continue
		}
		for _, ig := range c.Ignore {
			if strings.EqualFold(id, ig) {
				return true
			}
		}
	}
	return false
}
