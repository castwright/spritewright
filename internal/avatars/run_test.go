package avatars

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func TestRunBroadcastsAndStops(t *testing.T) {
	e := newEngine(Config{})
	events := make(chan source.Event, 1)
	var mu sync.Mutex
	var got []wire.Command
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		e.Run(ctx, events, func(c wire.Command) { mu.Lock(); got = append(got, c); mu.Unlock() }, nil)
		close(done)
	}()

	events <- chat("twitch", "a", "A", "1", "hi")
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no spawn and say broadcast")
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't stop")
	}
	mu.Lock()
	defer mu.Unlock()
	if got[0].Type != wire.TypeSpawn || got[1].Type != wire.TypeSay {
		t.Fatalf("got %s", types(got))
	}
}

func TestRunStopsWhenEventsClose(t *testing.T) {
	e := newEngine(Config{})
	events := make(chan source.Event)
	close(events)
	done := make(chan struct{})
	go func() { e.Run(context.Background(), events, func(wire.Command) {}, nil); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run didn't stop when events closed")
	}
}
