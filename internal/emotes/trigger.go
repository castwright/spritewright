package emotes

import (
	"slices"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// ChatConfig is whether, and how often, emotes in chat set off a burst of
// their own.
type ChatConfig struct {
	On       bool
	Cooldown time.Duration           // for everyone together
	Ignore   func(source.Event) bool // chatters who never set one off; nil for none
}

// SetChat changes the chat trigger.
func (s *Show) SetChat(c ChatConfig) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.chat = c
}

// SetLand says whether effects sent from now on land and pile up at the
// bottom. What's already playing carries on as it was sent.
func (s *Show) SetLand(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.land = on
}

// Chat plays a small fountain of a message's own emotes, when that's on and
// the last one was long enough ago. It's meant for every event.
func (s *Show) Chat(e source.Event, now time.Time) {
	if e.Kind != source.KindChat || e.ChatKind == "system" {
		return
	}
	var urls []string
	n := 0
	for _, p := range e.Parts {
		if p.Type != "emote" || p.URL == "" {
			continue
		}
		n++
		if u := larger(p.URL); !slices.Contains(urls, u) && len(urls) < maxURLs {
			urls = append(urls, u)
		}
	}
	if n == 0 || s.Pages() == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	ready := s.chat.On && (s.last.IsZero() || now.Sub(s.last) >= s.chat.Cooldown) && (s.chat.Ignore == nil || !s.chat.Ignore(e))
	if !ready {
		return
	}
	s.last = now
	s.send(wire.EmoteBurst{Preset: Fountain, Count: min(4+2*n, 16), Size: 48, SpreadMillis: 600}, urls)
}
