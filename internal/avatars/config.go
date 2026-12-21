// Package avatars is the avatar engine: it turns chat and moderation events
// into avatars that spawn, wander, talk and leave, and tells the overlay
// what to draw. All of it is plain Go driven by Handle and Tick with an
// explicit clock, so it's tested without a browser.
package avatars

import (
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/wire"
)

// Who may spawn an avatar by chatting.
const (
	SpawnEveryone    = "everyone"
	SpawnSubscribers = "subscribers" // subscribers, members, VIPs, moderators and the broadcaster
)

// Config is how the engine behaves. Zero values take the defaults.
type Config struct {
	Spawn       string        // SpawnEveryone or SpawnSubscribers
	IdleTimeout time.Duration // an avatar leaves this long after its viewer's last chat
	MaxAvatars  int           // at most this many on screen; the oldest leaves first
	Ignore      []string      // chatters who never spawn (bots), by login, id or name

	StageWidth float64 // stage width positions are given in; wire.StageWidth
	Margin     float64 // avatars keep this far from each edge
	WalkSpeed  float64 // pixels per second

	BubbleTTL  time.Duration // how long a short message stays up; longer ones get more
	BubbleText int           // characters of text kept in a bubble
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
		c.BubbleText = 140
	}
	return c
}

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
