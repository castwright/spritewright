// Package bus is spritewright's in-process event bus: sources publish, the
// avatar engine and anything else subscribe.
package bus

import (
	"sync"
	"sync/atomic"
)

// Bus fans each published value out to every subscriber. A subscriber whose
// queue is full misses that value — it's counted in Dropped — so one slow
// reader never holds up the rest or the publisher.
type Bus[T any] struct {
	mu      sync.Mutex
	subs    map[*sub[T]]struct{}
	closed  bool
	dropped atomic.Uint64
}

type sub[T any] struct {
	ch   chan T
	once sync.Once
}

// New returns an empty bus.
func New[T any]() *Bus[T] {
	return &Bus[T]{subs: map[*sub[T]]struct{}{}}
}

// Subscribe returns a channel of everything published from now on, queued
// up to buffer values, and a function that unsubscribes and closes it.
func (b *Bus[T]) Subscribe(buffer int) (<-chan T, func()) {
	s := &sub[T]{ch: make(chan T, buffer)}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		close(s.ch)
		return s.ch, func() {}
	}
	b.subs[s] = struct{}{}
	b.mu.Unlock()
	return s.ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[s]; ok {
			delete(b.subs, s)
			s.once.Do(func() { close(s.ch) })
		}
		b.mu.Unlock()
	}
}

// Publish sends v to every subscriber without blocking.
func (b *Bus[T]) Publish(v T) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for s := range b.subs {
		select {
		case s.ch <- v:
		default:
			b.dropped.Add(1)
		}
	}
}

// Close closes every subscriber's channel; later subscribers get a closed
// channel and later publishes go nowhere.
func (b *Bus[T]) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return
	}
	b.closed = true
	for s := range b.subs {
		s.once.Do(func() { close(s.ch) })
		delete(b.subs, s)
	}
}

// Dropped is how many values subscribers have missed because their queue
// was full.
func (b *Bus[T]) Dropped() uint64 { return b.dropped.Load() }

// Subscribers is how many subscribers there are now.
func (b *Bus[T]) Subscribers() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.subs)
}
