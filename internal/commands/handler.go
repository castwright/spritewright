package commands

import (
	"regexp"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// Choice is an avatar a viewer can pick with !avatar.
type Choice struct {
	Pack, Sprite, Name string
}

// Handler runs commands against the avatar engine. Set it as the engine's
// Commands hook with Hook.
type Handler struct {
	Config    Config
	Cooldowns *Cooldowns
	Engine    *avatars.Engine
	Choices   func() []Choice // what !avatar and !avatars offer
	Log       func(format string, args ...any)
}

// Hook is the engine's Commands hook: it reads a chat event as a command,
// hides it from the bubble when the config says to, and returns what the
// command does once the sender's avatar exists.
func (h *Handler) Hook(ev source.Event) (source.Event, func(time.Time) []wire.Command) {
	call, ok := h.Config.Parse(plainText(ev.Parts))
	if !ok {
		return ev, nil
	}
	if h.Config.Hide {
		ev.Parts = nil
	}
	viewer := ev.Viewer()
	roles := ev.User.Roles
	return ev, func(now time.Time) []wire.Command {
		spec := h.Config.Commands[call.ID]
		if why := h.Cooldowns.Try(spec, call.ID, string(viewer), roles, now); why != OK {
			h.logf("%s %s: refused (%s)", viewer, call.ID, why)
			return nil
		}
		return h.run(call, viewer, now)
	}
}

func (h *Handler) logf(format string, args ...any) {
	if h.Log != nil {
		h.Log(format, args...)
	}
}

func (h *Handler) run(call Call, viewer source.ViewerID, now time.Time) []wire.Command {
	e := h.Engine
	one := func(c wire.Command, ok bool) []wire.Command {
		if !ok {
			return nil
		}
		return []wire.Command{c}
	}
	switch call.ID {
	case Jump:
		return one(e.Jump(viewer, now))
	case Color:
		c, ok := ParseColor(strings.Join(call.Args, ""))
		if !ok {
			return one(e.Say(viewer, "Colours: a name like "+strings.Join(colorNames, ", ")+", or #rrggbb", now))
		}
		return one(e.Color(viewer, c))
	case Avatar:
		want := strings.Join(call.Args, " ")
		for _, ch := range h.choices() {
			if strings.EqualFold(ch.Sprite, want) || strings.EqualFold(ch.Name, want) {
				return one(e.SetLook(viewer, avatars.Look{Pack: ch.Pack, Sprite: ch.Sprite}))
			}
		}
		return one(e.Say(viewer, h.list(), now))
	case Avatars:
		return one(e.Say(viewer, h.list(), now))
	case Attack:
		if len(call.Args) == 0 {
			return nil
		}
		cmds, _ := e.Attack(viewer, strings.TrimPrefix(call.Args[0], "@"), now)
		return cmds
	}
	return nil
}

func (h *Handler) choices() []Choice {
	if h.Choices == nil {
		return nil
	}
	return h.Choices()
}

func (h *Handler) list() string {
	var names []string
	for _, ch := range h.choices() {
		names = append(names, ch.Sprite)
	}
	if len(names) == 0 {
		return "No avatars to pick from"
	}
	word := h.Config.Commands[Avatar].Word
	return "Pick one with " + h.Config.Prefix + word + ": " + strings.Join(names, ", ")
}

// plainText is a message's text parts joined.
func plainText(parts []source.Part) string {
	var b strings.Builder
	for _, p := range parts {
		if p.Type == "text" {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

var namedColors = map[string]string{
	"red": "#ff5a5a", "orange": "#ffa040", "yellow": "#ffe14d", "green": "#5ad16a",
	"teal": "#3fd0c0", "blue": "#5aa0ff", "purple": "#a77bff", "pink": "#ff7ac8",
	"white": "#ffffff", "gray": "#b0b0b0", "grey": "#b0b0b0", "gold": "#ffcc33",
}

var colorNames = []string{"red", "orange", "yellow", "green", "teal", "blue", "purple", "pink", "white", "gray", "gold"}

var hexColor = regexp.MustCompile(`^#?([0-9a-fA-F]{6}|[0-9a-fA-F]{3})$`)

// ParseColor reads a colour name or hex code as #rrggbb.
func ParseColor(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := namedColors[s]; ok {
		return c, true
	}
	m := hexColor.FindStringSubmatch(s)
	if m == nil {
		return "", false
	}
	h := m[1]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	return "#" + h, true
}
