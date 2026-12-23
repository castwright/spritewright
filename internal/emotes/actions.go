package emotes

import (
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strings"

	"github.com/castwright/spritewright/internal/source"
)

// actionPrefix comes before a preset's name in its Castwright action.
const actionPrefix = "emotes."

// Actions are the plugin actions Castwright's event rules and Stream Deck
// keys can call, one per preset: emotes.explode and so on. The manifest
// declares the same ones, with a params schema each.
func Actions() []string {
	var out []string
	for _, p := range Presets {
		out = append(out, actionPrefix+p)
	}
	return out
}

// Act runs one action. The engine has already checked params against the
// action's schema, so this only reads what it uses.
func (s *Show) Act(action string, params json.RawMessage) (any, error) {
	preset, ok := strings.CutPrefix(action, actionPrefix)
	if !ok {
		return nil, &source.ActionError{Code: http.StatusNotFound, Message: "no action called " + action}
	}
	var p struct {
		Count float64 `json:"count"` // a number, not an int: {amount} can be 5.5
		Tier  string  `json:"tier"`
		Text  string  `json:"text"`
		// For rain on a raid.
		Channel string `json:"channel"`
		Login   string `json:"login"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &source.ActionError{Code: http.StatusBadRequest, Message: err.Error()}
		}
	}
	err := s.Fire(Request{
		Preset:  preset,
		Count:   int(min(max(p.Count, 1), math.MaxInt32)) * tierWeight(p.Tier),
		Text:    fit(p.Text),
		Channel: p.Channel,
		Login:   p.Login,
	})
	if errors.Is(err, ErrNoPage) {
		return nil, &source.ActionError{Code: http.StatusConflict, Message: err.Error()}
	}
	if err != nil {
		return nil, &source.ActionError{Code: http.StatusBadRequest, Message: err.Error()}
	}
	return map[string]any{"pages": s.Pages()}, nil
}

// tierWeight is how many Tier 1 subs a sub tier counts as, about what it
// costs. Membership levels have names of their own and count as one.
func tierWeight(tier string) int {
	switch strings.TrimSpace(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(tier)), "tier")) {
	case "2", "2000":
		return 2
	case "3", "3000":
		return 5
	}
	return 1
}

// fit makes text from an event rule writable: a rule's {user} can hold
// anything, and most of a name beats no effect at all. Underscores become
// spaces, what the font lacks goes, and the rest is cut to length.
func fit(text string) string {
	text = strings.Map(func(c rune) rune {
		switch {
		case c == '_':
			return ' '
		case strings.ContainsRune(spellChars, c):
			return c
		}
		return -1
	}, strings.ToUpper(text))
	text = strings.Join(strings.Fields(text), " ")
	return strings.TrimSpace(text[:min(len(text), maxText)]) // all ASCII by now
}
