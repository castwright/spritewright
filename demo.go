package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/source"
)

// checkDemo says why -demo can't run as asked. set holds the flags that were
// given.
func checkDemo(n int, set map[string]bool, getenv func(string) string) error {
	if n < 1 || n > source.MaxDemo {
		return fmt.Errorf("-demo %d: use 1 to %d chatters", n, source.MaxDemo)
	}
	if getenv("CASTWRIGHT_API") != "" || getenv("CASTWRIGHT_PLUGIN_TOKEN_FILE") != "" {
		return errors.New("-demo can't run as a Castwright plugin: made-up chatters would end up on your stream. Run it by hand instead")
	}
	for _, name := range []string{"castwright", "castwright-token-file", "chatwright", "duplexchat"} {
		if set[name] {
			return fmt.Errorf("-demo makes up its own chat, so it can't be used with -%s; drop one of them", name)
		}
	}
	return nil
}

// demoAvatars is c with room for n chatters, who stay. config.json's own
// numbers aren't touched.
func demoAvatars(c avatars.Config, n int) avatars.Config {
	c.Spawn = avatars.SpawnEveryone
	// Past the chatters: a raid party is up to 50, and the settings page's test
	// buttons bring their own viewers and raids.
	c.MaxAvatars = n + 100
	c.IdleTimeout = max(c.IdleTimeout, 10*time.Minute)
	c.RaidStay = min(c.RaidStay, 2*time.Minute) // or party after party piles up
	return c
}

// demoCommand is what a viewer types to run a command, or "" when it's off.
func demoCommand(c commands.Config, id string) string {
	spec, ok := c.Commands[id]
	if !ok || !spec.Enabled {
		return ""
	}
	return c.Prefix + spec.Word
}

// demoEffect is the emote effect a demo's stream event sets off, standing in
// for the event rules Castwright would have.
func demoEffect(e source.Event) (emotes.Request, bool) {
	if e.Kind != source.KindStream || e.Stream == nil {
		return emotes.Request{}, false
	}
	switch s := e.Stream; {
	case s.Kind == "follow":
		return emotes.Request{Preset: emotes.Fountain}, true
	case s.Kind == "sub":
		return emotes.Request{Preset: emotes.Explode}, true
	case s.Kind == "cheer" && s.Amount != nil && s.Amount.Bits >= 500:
		return emotes.Request{Preset: emotes.Spell, Text: "HYPE", Count: int(s.Amount.Bits)}, true
	case s.Kind == "cheer" && s.Amount != nil:
		return emotes.Request{Preset: emotes.Firework, Count: int(s.Amount.Bits)}, true
	case s.Kind == "raid" && s.Amount != nil:
		return emotes.Request{Preset: emotes.Rain, Count: int(s.Amount.Viewers)}, true
	}
	return emotes.Request{}, false
}
