package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
)

// defaultConfigPath is config.json next to the binary.
func defaultConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}

// sourceFromSettings fills in what flags left empty from config.json.
// Flags and a managed plugin's environment win, so it reports whether they
// decided, and why, for the settings page.
func sourceFromSettings(f sourceFlags, getenv func(string) string, s settings.Source, chatwrightFlagSet bool) (sourceFlags, string) {
	if f.demo > 0 {
		return f, fmt.Sprintf("A demo is running (-demo %d): the chatters are made up, and Castwright, Chatwright and Questwright aren't being read. "+
			"The source, who gets an avatar, how long they stay and how many fit apply once you restart without it.", f.demo)
	}
	if getenv("CASTWRIGHT_API") != "" {
		return f, "Castwright started spritewright as a plugin, so it's the source."
	}
	if f.castwright != "" || chatwrightFlagSet {
		return f, "Command-line flags set the source; the settings below apply once they're gone."
	}
	return configSource(s), ""
}

// configSource is config.json's source as flags. No shell has been near it, so
// a leading ~/ in the token's path is expanded here.
func configSource(s settings.Source) sourceFlags {
	token := s.TokenFile
	if rest, ok := strings.CutPrefix(token, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			token = filepath.Join(home, rest)
		}
	}
	return sourceFlags{castwright: s.Castwright, tokenFile: token, chatwright: s.Chatwright}
}

// runSources runs the current source until ctx ends or it stops on its
// own, switching to whatever arrives on next.
func runSources(ctx context.Context, cur source.Source, next <-chan source.Source, emit func(source.Event), logf func(string, ...any)) error {
	for {
		sctx, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func(s source.Source) { done <- s.Run(sctx, emit) }(cur)
		select {
		case err := <-done:
			cancel()
			return err
		case n := <-next:
			cancel()
			if err := <-done; err != nil {
				logf("%s stopped: %v", cur.Name(), err)
			}
			cur = n
			logf("reading events from %s", cur.Name())
		}
	}
}

// testEvent makes a fake chat line or stream event for the settings page's
// test buttons, from one of a few made-up viewers on a made-up platform id.
func testEvent(kind string, s settings.Settings, now time.Time) source.Event {
	n := rand.IntN(5) + 1
	user := source.User{ID: fmt.Sprintf("spritewright-test-%d", n), Login: fmt.Sprintf("spritewright-test-%d", n), Display: fmt.Sprintf("Test Viewer %d", n)}
	if kind == "chat" {
		lines := []string{"hello from the settings page", "is this thing on?", "test, test", "o7"}
		return source.Event{
			Kind: source.KindChat, Platform: "twitch", At: now, ChatKind: "chat",
			MessageID: fmt.Sprintf("test-%d", now.UnixNano()), User: user,
			Parts: []source.Part{{Type: "text", Text: lines[rand.IntN(len(lines))]}},
		}
	}
	se := &source.StreamEvent{
		Platform: "twitch", Kind: kind, At: now.Format(time.RFC3339), Test: true,
		User: source.StreamUser{ID: user.ID, Login: user.Login, Display: user.Display},
	}
	switch kind {
	case "raid":
		se.Amount = &source.StreamAmount{Viewers: 25}
	case "cheer":
		se.Amount = &source.StreamAmount{Bits: 100}
	case "redemption":
		title := "Test reward"
		for t := range s.Avatars.Redemptions {
			title = t
			break
		}
		se.Reward = &source.Reward{Title: title}
	}
	return source.Event{Kind: source.KindStream, Platform: "twitch", At: now, User: user, Stream: se}
}
