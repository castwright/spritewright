package avatars

import (
	"fmt"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// Effects are the particle bursts stream events can play, by name. Config
// can replace or add to them.
var DefaultEffects = map[string]wire.EffectSpec{
	"sparkle":  {Particles: 18, Colors: []string{"#fff6a8", "#ffe14d", "#ffffff"}, Shape: "square", Size: 3, Speed: 90, Gravity: 60, LifeMillis: 900},
	"confetti": {Particles: 40, Colors: []string{"#ff5a5a", "#ffa040", "#ffe14d", "#5ad16a", "#5aa0ff", "#a77bff"}, Shape: "square", Size: 4, Speed: 220, Gravity: 380, LifeMillis: 1600},
	"hearts":   {Particles: 14, Colors: []string{"#ff7ac8", "#ff5a8a"}, Shape: "circle", Size: 5, Speed: 70, Gravity: -40, LifeMillis: 1400},
	"coins":    {Particles: 24, Colors: []string{"#ffcc33", "#ffdd66", "#e0a800"}, Shape: "circle", Size: 4, Speed: 200, Gravity: 420, LifeMillis: 1300},
}

// DefaultEventEffects says which effect each stream event plays.
var DefaultEventEffects = map[string]string{
	"follow":           "sparkle",
	"sub":              "confetti",
	"resub":            "confetti",
	"gift":             "confetti",
	"member":           "confetti",
	"member_milestone": "confetti",
	"member_gift":      "confetti",
	"cheer":            "sparkle",
	"super_chat":       "coins",
	"super_sticker":    "coins",
	"donation":         "coins",
	"charity":          "hearts",
	EventHeroLevelUp:   "sparkle",
}

// Redemption actions that aren't effect names.
const (
	ActionJump   = "jump"
	ActionAttack = "attack"
	ActionDance  = "dance"
	ActionSit    = "sit"
)

// IsAction reports whether name is one of those.
func IsAction(name string) bool {
	switch name {
	case ActionJump, ActionAttack, ActionDance, ActionSit:
		return true
	}
	return false
}

// stream handles a stream event: a raid brings a party, a redemption runs
// its mapped action, and the rest play an effect on the viewer's avatar,
// spawning it if they haven't chatted yet. Callers hold mu.
func (e *Engine) stream(ev source.Event, now time.Time) []wire.Command {
	s := ev.Stream
	if s == nil || ev.User.ID == "" || s.User.Anonymous {
		return nil // an anonymous gift has nobody to celebrate
	}
	switch s.Kind {
	case "raid":
		return e.raid(ev, now)
	case "redemption":
		if s.Reward == nil {
			return nil
		}
		action := e.cfg.Redemptions[strings.ToLower(strings.TrimSpace(s.Reward.Title))]
		if action == "" {
			return nil
		}
		return e.playAction(ev, action, now)
	}
	name := e.cfg.EventEffects[s.Kind]
	if name == "" {
		return nil
	}
	return e.playAction(ev, name, now)
}

// playAction runs one of the actions above or an effect on the event's viewer,
// spawning them first if they have no avatar.
func (e *Engine) playAction(ev source.Event, action string, now time.Time) []wire.Command {
	out, a := e.ensure(ev, now)
	switch action {
	case ActionJump:
		if a.State != wire.StateJump && a.State != wire.StateFall {
			a.X = a.posAt(now)
			out = append(out, e.jump(a, now))
		}
	case ActionAttack:
		out = append(out, wire.Command{Type: wire.TypeAct, ID: a.ID, Name: ActionAttack})
	case ActionDance:
		out = append(out, e.dance(a, now))
	case ActionSit:
		out = append(out, e.toggleSit(a, now))
	default:
		spec, ok := e.cfg.Effects[action]
		if !ok {
			return out
		}
		out = append(out, wire.Command{Type: wire.TypeEffect, ID: a.ID, Name: action, Effect: &spec})
	}
	return out
}

// ensure returns the event viewer's avatar, spawning it if needed, and the
// commands that took. A stream event counts as being active.
func (e *Engine) ensure(ev source.Event, now time.Time) ([]wire.Command, *avatar) {
	var out []wire.Command
	a := e.avatars[ev.Viewer()]
	if a == nil {
		out = append(e.takeOver(ev.Viewer()), e.makeRoom()...)
		a = e.spawn(ev, now)
		out = append(out, wire.Command{Type: wire.TypeSpawn, Avatar: &a.Avatar})
	}
	a.lastChat = now
	return out, a
}

// raid spawns the raider and a party behind them, off the left edge, all
// walking in together. Party members have no name tag and leave after
// RaidStay; the raider stays like anyone who chatted.
func (e *Engine) raid(ev source.Event, now time.Time) []wire.Command {
	viewers := int64(0)
	if ev.Stream.Amount != nil {
		viewers = ev.Stream.Amount.Viewers
	}
	party := int(min(viewers, int64(e.cfg.RaidParty)))

	_, already := e.avatars[ev.Viewer()]
	out, leader := e.ensure(ev, now)
	start := -e.cfg.Margin
	if !already {
		out = append(out, e.walkTo(leader, start, e.randomX(), now)...) // a new raider walks in with their party
	}
	meet := leader.target
	for i := range party {
		pev := source.Event{
			Platform: ev.Platform,
			User:     source.User{ID: fmt.Sprintf("raid-%s-%d", ev.User.ID, i+1)},
		}
		if old := e.avatars[pev.Viewer()]; old != nil {
			out = append(out, e.despawn(old))
		}
		out = append(out, e.makeRoom()...)
		m := e.spawn(pev, now)
		m.Name = ""
		m.Color = leader.Color
		m.lastChat = now.Add(e.cfg.RaidStay - e.cfg.IdleTimeout)
		out = append(out, wire.Command{Type: wire.TypeSpawn, Avatar: &m.Avatar})
		x := start - float64(i+1)*28
		out = append(out, e.walkTo(m, x, meet-float64(i+1)*28*float64(1-2*(i%2)), now)...)
	}
	return out
}

// walkTo puts a at from and sends it walking to x.
func (e *Engine) walkTo(a *avatar, from, x float64, now time.Time) []wire.Command {
	x = min(max(x, e.cfg.Margin), e.cfg.StageWidth-e.cfg.Margin)
	a.X = from
	cmd := e.walkFromTo(a, x, now)
	return []wire.Command{{Type: wire.TypeMove, ID: a.ID, State: wire.StateIdle, X: from}, cmd}
}
