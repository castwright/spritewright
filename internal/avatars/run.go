package avatars

import (
	"context"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// TickEvery is how often Run moves the avatars on.
const TickEvery = 250 * time.Millisecond

// Run feeds events to the engine and ticks it until ctx ends or events
// closes, sending every command to broadcast. now is time.Now outside
// tests.
func (e *Engine) Run(ctx context.Context, events <-chan source.Event, broadcast func(wire.Command), now func() time.Time) {
	if now == nil {
		now = time.Now
	}
	tick := time.NewTicker(TickEvery)
	defer tick.Stop()
	send := func(cmds []wire.Command) {
		for _, c := range cmds {
			broadcast(c)
		}
	}
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			t := now()
			var after func(time.Time) []wire.Command
			if e.Commands != nil && ev.Kind == source.KindChat {
				ev, after = e.Commands(ev)
			}
			send(e.Handle(ev, t))
			if after != nil {
				send(after(t))
			}
		case heroes := <-e.Heroes:
			send(e.SetHeroes(heroes, now()))
		case <-tick.C:
			send(e.Tick(now()))
		}
	}
}
