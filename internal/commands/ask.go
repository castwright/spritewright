package commands

import (
	"slices"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// Reasons a panel click is refused, on top of Cooldowns' own.
const (
	Off       = "off"        // the command's turned off, or there's no such one
	BadChoice = "bad-choice" // no such avatar or colour
	NoTarget  = "no-target"  // nobody by that name on screen
	NoAvatar  = "no-avatar"  // they can't have one: ignored, banned, or not a subscriber
)

// maxRoles is how many viewers' roles are kept. Past it they're forgotten and
// picked up again from chat: until then a subscriber counts as anyone.
const maxRoles = 20_000

// remember keeps the roles a viewer's message came with.
func (h *Handler) remember(ev source.Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(ev.User.Roles) == 0 {
		delete(h.roles, ev.Viewer())
		return
	}
	if h.roles == nil || len(h.roles) >= maxRoles {
		h.roles = map[source.ViewerID][]string{}
	}
	h.roles[ev.Viewer()] = slices.Clone(ev.User.Roles)
}

// Roles is what a viewer was when they last chatted.
func (h *Handler) Roles(viewer source.ViewerID) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.roles[viewer]
}

// ask is Hook for a click on the viewer panel. Unlike a typed command, it's
// answered: with a bad choice nothing happens and no cooldown starts.
func (h *Handler) ask(cfg Config, ev source.Event) (source.Event, func(time.Time) []wire.Command) {
	viewer := ev.Viewer()
	ev.Parts = nil
	ev.User.Roles = h.Roles(viewer) // whether they may have an avatar can depend on it
	roles, ask := ev.User.Roles, ev.Ask
	return ev, func(now time.Time) []wire.Command {
		out, why := h.answer(cfg, Call{ID: ask.Command, Args: ask.Args}, viewer, roles, now)
		if why != OK {
			h.logf("%s %s from the panel: refused (%s)", viewer, ask.Command, why)
		}
		if ask.Answer != nil {
			ask.Answer(why)
		}
		return out
	}
}

func (h *Handler) answer(cfg Config, call Call, viewer source.ViewerID, roles []string, now time.Time) ([]wire.Command, string) {
	spec, ok := cfg.Commands[call.ID]
	if !ok || !spec.Enabled || call.ID == Avatars || call.ID == Panel { // no use to someone who's on it
		return nil, Off
	}
	if _, _, ok := h.Engine.Present(viewer); !ok {
		return nil, NoAvatar
	}
	arg := strings.Join(call.Args, " ")
	switch call.ID {
	case Avatar:
		if _, ok := find(h.choices(), arg); !ok {
			return nil, BadChoice
		}
	case Color:
		if _, ok := ParseColor(arg); !ok {
			return nil, BadChoice
		}
	case Attack, Hug:
		if len(call.Args) != 1 || !h.Engine.CanReach(viewer, strings.TrimPrefix(arg, "@")) {
			return nil, NoTarget
		}
	}
	if why := h.Cooldowns.Try(spec, call.ID, string(viewer), roles, now); why != OK {
		return nil, why
	}
	return append(h.stand(call, viewer, now), h.run(cfg, call, viewer, now)...), OK
}

// NamedColor is a colour !color knows by name.
type NamedColor struct {
	Name  string `json:"name"`
	Value string `json:"value"` // #rrggbb
}

// NamedColors is what !color knows by name, in the order it lists them.
func NamedColors() []NamedColor {
	out := make([]NamedColor, 0, len(colorNames))
	for _, n := range colorNames {
		out = append(out, NamedColor{Name: n, Value: namedColors[n]})
	}
	return out
}
