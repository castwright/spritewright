package commands

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/pack/hats"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/store"
	"github.com/castwright/spritewright/internal/wire"
)

// Choice is an avatar a viewer can pick with !avatar.
type Choice struct {
	Pack, Sprite, Name string
	Palette            string // set when it's another avatar recoloured: the colouring's id
}

// Handler runs commands against the avatar engine. Set it as the engine's
// Commands hook with Hook.
type Handler struct {
	mu        sync.Mutex
	Config    Config // set before use; change it later with SetConfig
	Cooldowns *Cooldowns
	Engine    *avatars.Engine
	Choices   func() []Choice                // what !avatar and !avatars offer
	CanWear   func(pack, sprite string) bool // whether an avatar has somewhere for a hat; nil for never
	Saved     Saver                          // remembers choices between streams; may be nil
	Log       func(format string, args ...any)
	SignIn    func(platform string, who source.User, code string) // !panel; nil for no such thing

	roles map[source.ViewerID][]string // from each viewer's last message: a panel click has none
}

// Saver remembers a viewer's choices (store.Store).
type Saver interface {
	SetLook(id, pack, sprite string, t time.Time) error
	SetColor(id, color string, t time.Time) error
	SetShow(id, show string, t time.Time) error
	Forget(id string) error
}

func (h *Handler) save(what string, err error) {
	if err != nil {
		h.logf("saving %s: %v", what, err)
	}
}

// Hook is the engine's Commands hook: it reads a chat event as a command,
// hides it from the bubble when the config says to, and returns what the
// command does once the sender's avatar exists.
func (h *Handler) Hook(ev source.Event) (source.Event, func(time.Time) []wire.Command) {
	cfg := h.config()
	if ev.Ask != nil {
		return h.ask(cfg, ev)
	}
	h.remember(ev)
	call, ok := cfg.Parse(plainText(ev.Parts))
	if !ok {
		return ev, nil
	}
	if call.ID == Panel && !isCode(call.Args) {
		return ev, nil // meant for a chat bot, or just talk
	}
	if cfg.Hide {
		ev.Parts = nil
	}
	viewer := ev.Viewer()
	roles := ev.User.Roles
	return ev, func(now time.Time) []wire.Command {
		spec := cfg.Commands[call.ID]
		if why := h.Cooldowns.Try(spec, call.ID, string(viewer), roles, now); why != OK {
			h.logf("%s %s: refused (%s)", viewer, call.ID, why)
			return nil
		}
		if call.ID == Panel { // the panel says how it went; it's nothing to do with the avatar
			if h.SignIn != nil {
				h.SignIn(ev.Platform, ev.User, call.Args[0])
			}
			return nil
		}
		return append(h.stand(call, viewer, now), h.run(cfg, call, viewer, now)...)
	}
}

// isCode reports whether what came after !panel could be a sign-in code.
func isCode(args []string) bool {
	return len(args) == 1 && strings.Trim(args[0], "0123456789") == ""
}

// stand gets a sitting viewer up for any command but !sit, which does its own.
func (h *Handler) stand(call Call, viewer source.ViewerID, now time.Time) []wire.Command {
	if call.ID == Sit {
		return nil
	}
	if c, ok := h.Engine.Stand(viewer, now); ok {
		return []wire.Command{c}
	}
	return nil
}

func (h *Handler) logf(format string, args ...any) {
	if h.Log != nil {
		h.Log(format, args...)
	}
}

// SetConfig changes the commands from now on.
func (h *Handler) SetConfig(cfg Config) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.Config = cfg
}

// Current is the commands as they are now.
func (h *Handler) Current() Config { return h.config() }

func (h *Handler) config() Config {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.Config
}

func (h *Handler) run(cfg Config, call Call, viewer source.ViewerID, now time.Time) []wire.Command {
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
		cmd, ok := e.Color(viewer, c)
		if ok && h.Saved != nil {
			h.save("colour", h.Saved.SetColor(string(viewer), c, now))
		}
		return one(cmd, ok)
	case Avatar:
		want := strings.Join(call.Args, " ")
		if show, ok := h.show(viewer, want); ok {
			cmd, ok := e.ShowHero(viewer, show == store.ShowHero)
			if ok && h.Saved != nil {
				h.save("hero or avatar", h.Saved.SetShow(string(viewer), show, now))
			}
			return one(cmd, ok)
		}
		if ch, ok := find(h.choices(), want); ok {
			sprite := ch.Sprite
			_, was, _ := e.Present(viewer)
			if _, hat, on := strings.Cut(was.Sprite, "+"); on && h.canWear(ch.Pack, ch.Sprite) {
				sprite += "+" + hat // it's their hat, not the avatar's
			}
			return h.wear(viewer, ch.Pack, sprite, ch.Name, cfg, now)
		}
		return one(e.Say(viewer, h.list(cfg), now))
	case Avatars:
		return one(e.Say(viewer, h.list(cfg), now))
	case Hat:
		want := strings.Join(call.Args, " ")
		hat, ok := findHat(want)
		if !ok {
			return one(e.Say(viewer, hatList(cfg), now))
		}
		if e.Playing(viewer) {
			return one(e.Say(viewer, "Your hero can't wear hats. "+cfg.Prefix+cfg.Commands[Avatar].Word+" own puts your own avatar on", now))
		}
		_, was, _ := e.Present(viewer)
		bare, _, _ := strings.Cut(was.Sprite, "+")
		if hat.ID == "" {
			return h.wear(viewer, was.Pack, bare, "no hat", cfg, now)
		}
		if !h.canWear(was.Pack, bare) {
			return one(e.Say(viewer, "There's no hat that fits this one. Try another avatar", now))
		}
		return h.wear(viewer, was.Pack, bare+"+"+hat.ID, hat.Name, cfg, now)
	case Attack:
		if len(call.Args) == 0 {
			return nil
		}
		cmds, _ := e.Attack(viewer, strings.TrimPrefix(call.Args[0], "@"), now)
		return cmds
	case Dance:
		return one(e.Dance(viewer, now))
	case Hug:
		if len(call.Args) == 0 {
			return nil
		}
		cmds, _ := e.Hug(viewer, strings.TrimPrefix(call.Args[0], "@"), now)
		return cmds
	case Sit:
		return one(e.Sit(viewer, now))
	}
	return nil
}

// show is what someone who's playing questwright means by !avatar hero or
// !avatar own. For anyone else they're only words.
func (h *Handler) show(viewer source.ViewerID, want string) (string, bool) {
	want = strings.ToLower(want)
	if want != store.ShowHero && want != store.ShowOwn {
		return "", false
	}
	_, ok := h.Engine.Hero(viewer)
	return want, ok
}

// wear puts a look on a viewer's avatar and saves it. Someone who was showing
// their hero hears how to get it back.
func (h *Handler) wear(viewer source.ViewerID, pack, sprite, name string, cfg Config, now time.Time) []wire.Command {
	playing := h.Engine.Playing(viewer)
	cmd, ok := h.Engine.SetLook(viewer, avatars.Look{Pack: pack, Sprite: sprite})
	if !ok {
		return nil
	}
	if h.Saved != nil {
		h.save("avatar", h.Saved.SetLook(string(viewer), pack, sprite, now))
	}
	out := []wire.Command{cmd}
	if playing {
		if say, ok := h.Engine.Say(viewer, "Got it: "+name+". "+cfg.Prefix+cfg.Commands[Avatar].Word+" hero brings your hero back", now); ok {
			out = append(out, say)
		}
	}
	return out
}

func (h *Handler) canWear(pack, sprite string) bool {
	return h.CanWear != nil && h.CanWear(pack, sprite)
}

// findHat is the hat someone means, or an empty one to take theirs off.
func findHat(want string) (hats.Hat, bool) {
	switch strings.ToLower(want) {
	case "off", "none", "no":
		return hats.Hat{}, true
	}
	return hats.Find(want)
}

func hatList(cfg Config) string {
	var ids []string
	for _, h := range hats.All {
		ids = append(ids, h.ID)
	}
	intro, off := "Hats: ", ". "+cfg.Prefix+cfg.Commands[Hat].Word+" off takes it off"
	return intro + some([][]string{ids}, avatars.DefaultBubbleText-utf8.RuneCountInString(intro+off)) + off
}

func (h *Handler) choices() []Choice {
	if h.Choices == nil {
		return nil
	}
	return h.Choices()
}

// find is the choice someone means by want: pack/name, or a name alone, which
// is the first pack's that has it. "slime orange" is as good as "slime-orange".
func find(choices []Choice, want string) (Choice, bool) {
	named := func(ch Choice, name string) bool {
		return strings.EqualFold(ch.Sprite, strings.ReplaceAll(name, " ", "-")) || strings.EqualFold(ch.Name, name)
	}
	if pack, name, ok := strings.Cut(want, "/"); ok {
		for _, ch := range choices {
			if strings.EqualFold(ch.Pack, pack) && named(ch, name) {
				return ch, true
			}
		}
	}
	for _, ch := range choices {
		if named(ch, want) {
			return ch, true
		}
	}
	return Choice{}, false
}

// fold leaves out the recoloured avatars, and gives the palettes each of the
// others has. A recoloured one comes right after what it's made from.
func fold(choices []Choice) (bases []Choice, palettes [][]string) {
	for _, ch := range choices {
		if n := len(palettes); ch.Palette != "" && n > 0 {
			palettes[n-1] = append(palettes[n-1], ch.Palette)
			continue
		}
		bases, palettes = append(bases, ch), append(palettes, nil)
	}
	return bases, palettes
}

func (h *Handler) list(cfg Config) string {
	everyone := h.choices()
	choices, palettes := fold(everyone)
	if len(choices) == 0 {
		return "No avatars to pick from"
	}
	// first is the pack a name alone gets, as find reads it. Another pack's
	// avatar with that name is listed the way it has to be typed: pack/name.
	first := map[string]string{}
	for _, ch := range everyone {
		for _, name := range []string{ch.Sprite, ch.Name} {
			if name = strings.ToLower(name); first[name] == "" {
				first[name] = ch.Pack
			}
		}
	}
	var packs [][]string // each pack's names, in order
	var names []string   // with their palettes
	for i, ch := range choices {
		name := ch.Sprite
		if first[strings.ToLower(name)] != ch.Pack {
			name = ch.Pack + "/" + name
		}
		if i == 0 || choices[i-1].Pack != ch.Pack {
			packs = append(packs, nil)
		}
		packs[len(packs)-1] = append(packs[len(packs)-1], name)
		if len(palettes[i]) > 0 {
			name += " (" + strings.Join(palettes[i], ", ") + ")"
		}
		names = append(names, name)
	}
	intro := "Pick one with " + cfg.Prefix + cfg.Commands[Avatar].Word + ": "
	all := intro + strings.Join(names, ", ")
	if utf8.RuneCountInString(all) <= avatars.DefaultBubbleText {
		return all
	}
	// Room for the avatars matters more than for their palettes.
	return intro + some(packs, avatars.DefaultBubbleText-utf8.RuneCountInString(intro))
}

// some is as many names as fit in size characters, taking one from each pack
// in turn so every pack gets a look in, and how many it left out. If they all
// fit, they stay in order.
func some(packs [][]string, size int) string {
	if all := strings.Join(slices.Concat(packs...), ", "); len(all) <= size { // pack, avatar and hat ids are ASCII
		return all
	}
	var names []string
	for i := 0; ; i++ {
		before := len(names)
		for _, p := range packs {
			if i < len(p) {
				names = append(names, p[i])
			}
		}
		if len(names) == before {
			break
		}
	}
	out := names[0] + fmt.Sprintf(" and %d more", len(names)-1)
	for n := 2; n < len(names); n++ {
		next := strings.Join(names[:n], ", ") + fmt.Sprintf(" and %d more", len(names)-n)
		if len(next) > size {
			break
		}
		out = next
	}
	return out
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
