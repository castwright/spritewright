// Package panel is the viewer panel: what one viewer can see and do about
// their own avatar without typing a command. It says who may do what by
// sending each click down the path chat commands take.
//
// It never decides who a viewer is. Whoever calls State and Do has to have
// settled that.
package panel

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/hats"
	"github.com/castwright/spritewright/internal/source"
)

// Viewer is who's using the panel, with the same id they have in chat.
type Viewer struct {
	Platform string `json:"platform"`
	ID       string `json:"id"`
	Name     string `json:"name"`
}

func (v Viewer) key() source.ViewerID { return source.NewViewerID(v.Platform, v.ID) }

// Service answers for one running Spritewright. Set every field before use.
type Service struct {
	Engine  *avatars.Engine
	Config  func() commands.Config
	Roles   func(source.ViewerID) []string
	Packs   func() []*pack.Pack                // the ones viewers can pick from
	Look    func(source.ViewerID) avatars.Look // what they'd come on wearing
	Publish func(source.Event)                 // to the engine
	Heroes  func() *pack.Pack                  // the questwright looks; nil for none
	Saved   func(source.ViewerID) bool         // whether anything's kept about them; nil for never
	Codes   *Codes                             // for signing in from chat; nil for no such thing
}

// State is everything the page draws.
type State struct {
	You      You                   `json:"you"`
	Commands []Command             `json:"commands"` // only the ones they may use
	Packs    []Pack                `json:"packs"`
	Colors   []commands.NamedColor `json:"colors"`
	Hats     []Hat                 `json:"hats"`
	People   []Person              `json:"people"`         // who they can hug or attack
	Hero     *Pack                 `json:"hero,omitempty"` // only their hero, while it's online
}

// You is the viewer's own avatar.
type You struct {
	Name     string `json:"name"`
	Pack     string `json:"pack"`
	Sprite   string `json:"sprite"`
	Color    string `json:"color"` // "" when they've no avatar up and never picked one
	OnScreen bool   `json:"on_screen"`
	Hero     bool   `json:"hero"`  // they're showing their Questwright hero, not this
	Saved    bool   `json:"saved"` // there's something kept about them to delete
}

// Command is one they may use.
type Command struct {
	ID       string `json:"id"`
	Cooldown int    `json:"cooldown"` // seconds between their own uses
}

// Pack is a sprite pack, with what it takes to draw a still or idling avatar.
type Pack struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Frame   pack.Size      `json:"frame"`
	Idle    pack.Animation `json:"idle"`
	Avatars []Avatar       `json:"avatars"`
}

// Avatar is one they can pick.
type Avatar struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Sheet string `json:"sheet"` // under packs/<pack>/
	Hat   bool   `json:"hat"`   // whether it can wear one
}

// Hat is one they can put on an avatar that has somewhere for it.
type Hat struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Person is someone else on screen.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// State is the panel as v sees it now.
func (s *Service) State(v Viewer) State {
	id := v.key()
	roles := s.Roles(id)
	st := State{Colors: commands.NamedColors(), Commands: []Command{}, Packs: []Pack{}, People: []Person{}}

	now, look, on := s.Engine.Present(id)
	heroLook, playing := s.Engine.Hero(id)
	if on {
		st.You = You{Name: now.Name, Color: now.Color, OnScreen: true, Hero: s.Engine.Playing(id)}
	} else {
		look = s.Look(id)
		// Their hero may be out there without them. If there's no room for it,
		// say which of the two would walk on.
		out := s.Engine.Playing(id)
		st.You = You{Name: v.Name, Color: look.Color, OnScreen: out, Hero: out || playing && !look.Own}
	}
	st.You.Pack, st.You.Sprite = look.Pack, look.Sprite
	st.You.Saved = s.Saved != nil && s.Saved(id)

	cfg := s.Config()
	// In a fixed order: a map's would shuffle the buttons on every load.
	for _, c := range []string{commands.Avatar, commands.Hat, commands.Color, commands.Jump, commands.Dance, commands.Sit, commands.Hug, commands.Attack} {
		if spec := cfg.Commands[c]; spec.Enabled && commands.Allowed(spec.Level, roles) {
			cool := int(spec.UserCooldown / time.Second)
			if commands.Allowed(commands.Moderator, roles) {
				cool = 0
			}
			st.Commands = append(st.Commands, Command{ID: c, Cooldown: cool})
		}
	}
	for _, p := range s.Packs() {
		st.Packs = append(st.Packs, shown(p, p.Manifest.Avatars))
	}
	if playing {
		if p := s.heroes(); p != nil && p.ID == heroLook.Pack {
			hero := shown(p, []pack.Avatar{p.Avatar(heroLook.Sprite)})
			st.Hero = &hero
		}
	}
	for _, h := range hats.All {
		st.Hats = append(st.Hats, Hat{ID: h.ID, Name: h.Name})
	}
	for _, p := range s.OnScreen() {
		if p.Platform == v.Platform && p.ID != v.ID {
			st.People = append(st.People, Person{ID: p.ID, Name: p.Name})
		}
	}
	return st
}

// shown is a pack as the page gets it, with only these of its avatars.
func shown(p *pack.Pack, avatars []pack.Avatar) Pack {
	out := Pack{ID: p.ID, Name: p.Manifest.Name, Frame: p.Manifest.Frame, Idle: p.Manifest.Animations["idle"]}
	for _, a := range avatars {
		out.Avatars = append(out.Avatars, Avatar{ID: a.ID, Name: a.Name, Sheet: a.Sheet, Hat: a.Head != nil})
	}
	return out
}

func (s *Service) heroes() *pack.Pack {
	if s.Heroes == nil {
		return nil
	}
	return s.Heroes()
}

// OnScreen is every chatter with an avatar up, by name. Raid parties and
// heroes nobody's chatting as aren't anyone who could open a panel.
func (s *Service) OnScreen() []Viewer {
	var out []Viewer
	for _, a := range s.Engine.Snapshot(time.Now()) {
		platform, id, _ := strings.Cut(a.ID, ":")
		if a.Name == "" || platform == "hero" {
			continue
		}
		out = append(out, Viewer{Platform: platform, ID: id, Name: a.Name})
	}
	slices.SortFunc(out, func(a, b Viewer) int {
		return strings.Compare(strings.ToLower(a.Name)+a.ID, strings.ToLower(b.Name)+b.ID)
	})
	return out
}

// Busy is the reason when the engine didn't answer in time.
const Busy = "busy"

// answerWithin is how long Do waits. The engine normally takes microseconds;
// under a flood of chat it can drop an event, and then nobody answers.
const answerWithin = 3 * time.Second

// Do runs a command for v, bringing their avatar on first if it isn't up. It
// returns "" or why not: a reason from package commands, or Busy.
func (s *Service) Do(ctx context.Context, v Viewer, command, arg string) string {
	var args []string
	if arg != "" {
		args = []string{arg}
	}
	answer := make(chan string, 1)
	s.Publish(source.Event{
		Kind: source.KindChat, Platform: v.Platform, At: time.Now(), ChatKind: "chat",
		User: source.User{ID: v.ID, Login: v.ID, Display: v.Name},
		Ask:  &source.Ask{Command: command, Args: args, Answer: func(why string) { answer <- why }},
	})
	ctx, cancel := context.WithTimeout(ctx, answerWithin)
	defer cancel()
	select {
	case why := <-answer:
		return why
	case <-ctx.Done():
		return Busy
	}
}

// Say is a reason in words for the viewer; "" stays "".
func Say(why string) string {
	switch why {
	case "":
		return ""
	case commands.Off:
		return "That's turned off here."
	case commands.NotAllowed:
		return "The streamer keeps that one for subscribers, VIPs or mods."
	case commands.UserCooling:
		return "Give it a few seconds."
	case commands.GlobalCooled:
		return "Someone just did that. Try again in a moment."
	case commands.BadChoice:
		return "That one isn't available any more."
	case commands.NoTarget:
		return "They've left the screen."
	case commands.NoAvatar:
		return "You can't have an avatar here right now."
	case commands.NotSaved:
		return "That couldn't be deleted. Try again."
	}
	return "The stream didn't answer. Try again."
}
