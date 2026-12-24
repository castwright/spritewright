package avatars

import (
	"math"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

const (
	danceFor = 5 * time.Second
	hugFor   = 2 * time.Second
	hugGap   = 44              // how far apart two hugging avatars stand
	hugWalk  = 6 * time.Second // the longest it takes to reach someone, from anywhere
	hugFx    = "hearts"
)

// pose puts a in a state that stays on the spot, dropping whatever it was
// doing. Callers set a.X first when it may be mid-walk.
func (e *Engine) pose(a *avatar, state string, d time.Duration, now time.Time) wire.Command {
	a.hugging = nil
	a.State = state
	a.from, a.until = now, now.Add(d)
	a.target = a.X
	return wire.Command{Type: wire.TypeMove, ID: a.ID, State: state, X: a.X}
}

// face turns a towards b.
func (a *avatar) face(b *avatar) {
	if b.X < a.X {
		a.Facing = -1
	} else {
		a.Facing = 1
	}
}

// Dance has a viewer's avatar dance on the spot for a few seconds. It
// reports whether they have one.
func (e *Engine) Dance(viewer source.ViewerID, now time.Time) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	return e.dance(a, now), true
}

func (e *Engine) dance(a *avatar, now time.Time) wire.Command {
	a.X = a.posAt(now)
	return e.pose(a, wire.StateDance, danceFor, now)
}

// Sit sits a viewer's avatar down, or stands it up if it's sitting. An attack
// or a hug doesn't end it: they sit back down after. It reports whether they
// have an avatar.
func (e *Engine) Sit(viewer source.ViewerID, now time.Time) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil {
		return wire.Command{}, false
	}
	return e.toggleSit(a, now), true
}

func (e *Engine) toggleSit(a *avatar, now time.Time) wire.Command {
	a.X = a.posAt(now)
	a.sitting = !a.sitting
	return e.idle(a, now)
}

// Stand ends a viewer's sit. It reports whether there's anything to show for
// it: one knocked into the air just doesn't sit back down.
func (e *Engine) Stand(viewer source.ViewerID, now time.Time) (wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[viewer]
	if a == nil || !a.sitting {
		return wire.Command{}, false
	}
	a.sitting = false
	if a.State != wire.StateSit {
		return wire.Command{}, false
	}
	return e.idle(a, now), true
}

// Hug sends a viewer's avatar over to another's, found as Attack finds them,
// to hug them. The other one stops walking until it's over; Tick does the hug
// on arrival. It reports whether there was anyone to hug.
func (e *Engine) Hug(hugger source.ViewerID, target string, now time.Time) ([]wire.Command, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a := e.avatars[hugger]
	if a == nil {
		return nil, false
	}
	b := e.other(a, target)
	if b == nil {
		return nil, false
	}
	var out []wire.Command
	a.X, b.X = a.posAt(now), b.posAt(now)
	if b.State == wire.StateWalk {
		out = append(out, e.idle(b, now))
	}
	x := e.beside(a, b)
	dist := math.Abs(x - a.X)
	if dist < 1 {
		a.target, a.hugging = a.X, b
		return append(out, e.embrace(a, now)...), true
	}
	speed := max(3*e.cfg.WalkSpeed, dist/hugWalk.Seconds())
	out = append(out, e.walkAt(a, x, speed, now))
	a.hugging = b
	return out, true
}

// beside is where a stands to hug b: on the side it comes from, unless that's
// off the stage.
func (e *Engine) beside(a, b *avatar) float64 {
	left, right := b.X-hugGap, b.X+hugGap
	if a.X < b.X && left >= e.cfg.Margin || right > e.cfg.StageWidth-e.cfg.Margin {
		return left
	}
	return right
}

// embrace is a arriving at whoever it's hugging. If they've left or moved off
// meanwhile, a just stops there.
func (e *Engine) embrace(a *avatar, now time.Time) []wire.Command {
	b := a.hugging
	a.X = a.target
	if e.avatars[source.ViewerID(b.ID)] != b || b.State == wire.StateWalk || math.Abs(b.X-a.X) > hugGap+1 {
		return []wire.Command{e.idle(a, now)}
	}
	a.face(b)
	out := []wire.Command{e.pose(a, wire.StateHug, hugFor, now), e.update(a)}
	switch b.State {
	case wire.StateIdle, wire.StateDance, wire.StateHug:
		b.face(a)
		out = append(out, e.pose(b, wire.StateHug, hugFor, now), e.update(b))
	}
	if spec, ok := e.cfg.Effects[hugFx]; ok {
		out = append(out, wire.Command{Type: wire.TypeEffect, ID: b.ID, Name: hugFx, Effect: &spec})
	}
	return out
}

// awaited reports whether someone's on their way to hug a.
func (e *Engine) awaited(a *avatar) bool {
	for _, h := range e.avatars {
		if h.hugging == a {
			return true
		}
	}
	return false
}
