package avatars

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// EventHeroLevelUp is the EventEffects key for a questwright hero gaining a
// level. It's ours, not a stream event.
const EventHeroLevelUp = "hero_level_up"

// Hero is an online questwright hero.
type Hero struct {
	ID    string // stable and opaque
	Name  string
	Class string // "" until they pick one
	Level int
	Chat  []source.ViewerID // which chatters they are, as HeroChatter spells them
}

// HeroChatter is the viewer behind one of a hero's chat accounts. Both chat
// sources know Twitch viewers by login and YouTube ones by channel ID. An
// account that can't be matched is "".
func HeroChatter(platform, userID, login string) source.ViewerID {
	if platform == "twitch" {
		userID = login
	}
	if platform == "" || userID == "" {
		return ""
	}
	return chatterKey(source.NewViewerID(platform, userID))
}

// chatterKey is id with a Twitch login's case taken out.
func chatterKey(id source.ViewerID) source.ViewerID {
	if platformOf(string(id)) == "twitch" {
		return source.ViewerID(strings.ToLower(string(id)))
	}
	return id
}

// heroAvatarID is the id of a hero's own avatar, for one whose player isn't
// chatting. No chat platform is called "hero".
func heroAvatarID(hero string) source.ViewerID { return source.NewViewerID("hero", hero) }

// SetHeroes says who's playing questwright right now; none means nobody, or
// that questwright is off or away. A chatter who plays wears their class,
// unless they've chosen their own avatar. The
// other heroes get avatars of their own, in the room chatters leave.
//
// A chat avatar never gets its hero's name: which accounts belong to one
// person isn't ours to show.
func (e *Engine) SetHeroes(heroes []Hero, now time.Time) []wire.Command {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.setHeroes(heroes, now)
}

func (e *Engine) setHeroes(heroes []Hero, now time.Time) []wire.Command {
	was := make(map[string]int, len(e.heroes))
	for _, h := range e.heroes {
		was[h.ID] = h.Level
	}
	e.heroes = slices.Clone(heroes)
	slices.SortStableFunc(e.heroes, func(a, b Hero) int { return cmp.Compare(b.Level, a.Level) })
	e.heroOf = map[source.ViewerID]*Hero{}
	for i := range e.heroes {
		h := &e.heroes[i]
		for _, id := range h.Chat {
			if _, taken := e.heroOf[id]; !taken && id != "" {
				e.heroOf[id] = h
			}
		}
	}

	var out []wire.Command
	chatting := map[string]*avatar{} // hero id → their chat avatar, the one who spoke last
	chatters := 0
	for _, a := range e.ordered() {
		if a.hero != "" {
			continue
		}
		chatters++
		if e.dress(a) {
			out = append(out, e.update(a))
		}
		if h := e.heroOf[chatterKey(source.ViewerID(a.ID))]; h != nil {
			if best := chatting[h.ID]; best == nil || a.lastChat.After(best.lastChat) {
				chatting[h.ID] = a
			}
		}
	}

	// Heroes nobody's chatting as. The ones already here stay ahead of new
	// ones, so a change in the rankings doesn't swap people in and out.
	var here, waiting []*Hero
	for i := range e.heroes {
		h := &e.heroes[i]
		if h.ID == "" || chatting[h.ID] != nil || e.unwelcome(h) {
			continue
		}
		if e.avatars[heroAvatarID(h.ID)] != nil {
			here = append(here, h)
		} else {
			waiting = append(waiting, h)
		}
	}
	show := append(here, waiting...)
	show = show[:min(len(show), max(0, min(e.cfg.Heroes, e.cfg.MaxAvatars-chatters)))]
	keep := make(map[string]*Hero, len(show))
	for _, h := range show {
		keep[h.ID] = h
	}
	for _, a := range e.ordered() {
		if a.hero == "" {
			continue
		}
		h := keep[a.hero]
		if h == nil {
			out = append(out, e.despawn(a))
			continue
		}
		renamed := a.Name != h.Name
		a.Name = h.Name
		if e.dressAs(a, h) || renamed {
			out = append(out, e.update(a))
		}
	}
	for _, h := range show {
		id := heroAvatarID(h.ID)
		if e.avatars[id] != nil {
			continue
		}
		a := e.place(id, h.Name, "", Look{}, now)
		a.hero = h.ID
		e.dressAs(a, h)
		w := a.Avatar
		out = append(out, wire.Command{Type: wire.TypeSpawn, Avatar: &w})
	}

	name := e.cfg.EventEffects[EventHeroLevelUp]
	spec, ok := e.cfg.Effects[name]
	if !ok {
		return out
	}
	for i := range e.heroes {
		h := &e.heroes[i]
		if old, known := was[h.ID]; !known || h.Level <= old {
			continue
		}
		// One avatar only: two going off together would say they're the same
		// person.
		a := chatting[h.ID]
		if a == nil {
			a = e.avatars[heroAvatarID(h.ID)]
		}
		if a != nil {
			out = append(out, wire.Command{Type: wire.TypeEffect, ID: a.ID, Name: name, Effect: &spec})
		}
	}
	return out
}

// Playing reports whether a viewer is on screen as their hero: on their chat
// avatar, or as the hero walking about while they aren't chatting.
func (e *Engine) Playing(viewer source.ViewerID) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.heroOf[chatterKey(viewer)]
	if h == nil {
		return false
	}
	if a := e.avatars[viewer]; a != nil {
		return !a.own.Own
	}
	return e.avatars[heroAvatarID(h.ID)] != nil
}

// Hero is the look of a viewer's hero, whether or not they're showing it. ok
// is false when they have no hero online.
func (e *Engine) Hero(viewer source.ViewerID) (look Look, ok bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.heroOf[chatterKey(viewer)]
	if h == nil {
		return Look{}, false
	}
	return e.heroLook(h), true
}

func (e *Engine) heroLook(h *Hero) Look {
	if e.HeroLook != nil {
		return e.HeroLook(h.Class)
	}
	return Look{Pack: "questwright", Sprite: strings.ToLower(h.Class)}
}

// unwelcome reports whether a hero shouldn't get an avatar of their own: the
// ignore list names them, or a moderator removed one of their chat accounts.
func (e *Engine) unwelcome(h *Hero) bool {
	if e.cfg.ignored(h.Name) {
		return true
	}
	for _, id := range h.Chat {
		if e.removed[id] || e.cfg.ignored(strings.TrimPrefix(string(id), platformOf(string(id))+":")) {
			return true
		}
	}
	return false
}

// dress gives a chat avatar its hero's look or its own, whichever they're
// showing. It reports
// whether anything changed.
func (e *Engine) dress(a *avatar) bool {
	if a.own.Own {
		return e.dressAs(a, nil)
	}
	return e.dressAs(a, e.heroOf[chatterKey(source.ViewerID(a.ID))])
}

func (e *Engine) dressAs(a *avatar, h *Hero) bool {
	look, level := a.own, 0
	if h != nil {
		look = e.heroLook(h)
		if e.cfg.HeroLevels {
			level = h.Level
		}
	}
	if a.Pack == look.Pack && a.Sprite == look.Sprite && a.Level == level {
		return false
	}
	a.Pack, a.Sprite, a.Level = look.Pack, look.Sprite, level
	return true
}

// takeOver removes the avatar of the hero this viewer plays, now that they
// have one from chatting.
func (e *Engine) takeOver(viewer source.ViewerID) []wire.Command {
	h := e.heroOf[chatterKey(viewer)]
	if h == nil {
		return nil
	}
	a := e.avatars[heroAvatarID(h.ID)]
	if a == nil {
		return nil
	}
	return []wire.Command{e.despawn(a)}
}

// makeRoom clears a spot for a chatter: heroes nobody's chatting as leave
// first, lowest level first, then the oldest avatar.
func (e *Engine) makeRoom() []wire.Command {
	var out []wire.Command
	for i := len(e.heroes) - 1; i >= 0 && len(e.avatars) >= e.cfg.MaxAvatars; i-- {
		if a := e.avatars[heroAvatarID(e.heroes[i].ID)]; a != nil {
			out = append(out, e.despawn(a))
		}
	}
	for len(e.avatars) >= e.cfg.MaxAvatars {
		out = append(out, e.despawn(e.ordered()[0]))
	}
	return out
}
