package bus

import (
	"sync"
	"testing"
)

func TestFanOut(t *testing.T) {
	b := New[int]()
	a, stopA := b.Subscribe(4)
	c, stopC := b.Subscribe(4)
	defer stopA()
	defer stopC()

	b.Publish(1)
	b.Publish(2)
	for _, ch := range []<-chan int{a, c} {
		if v := <-ch; v != 1 {
			t.Fatalf("got %d, want 1", v)
		}
		if v := <-ch; v != 2 {
			t.Fatalf("got %d, want 2", v)
		}
	}
}

func TestSlowSubscriberDropsAndOthersDont(t *testing.T) {
	b := New[int]()
	slow, stopSlow := b.Subscribe(1)
	fast, stopFast := b.Subscribe(10)
	defer stopSlow()
	defer stopFast()

	for i := range 5 {
		b.Publish(i) // never blocks, even though slow is full after one
	}
	if got := b.Dropped(); got != 4 {
		t.Fatalf("Dropped = %d, want 4", got)
	}
	if v := <-slow; v != 0 {
		t.Fatalf("slow got %d, want 0", v)
	}
	for i := range 5 {
		if v := <-fast; v != i {
			t.Fatalf("fast got %d, want %d", v, i)
		}
	}
}

func TestUnsubscribeClosesAndStopsDelivery(t *testing.T) {
	b := New[string]()
	ch, stop := b.Subscribe(2)
	stop()
	stop() // twice is fine
	if _, ok := <-ch; ok {
		t.Fatal("channel still open after unsubscribe")
	}
	b.Publish("x") // no subscriber, no panic
	if b.Subscribers() != 0 {
		t.Fatalf("Subscribers = %d, want 0", b.Subscribers())
	}
}

func TestClose(t *testing.T) {
	b := New[int]()
	ch, stop := b.Subscribe(1)
	b.Close()
	b.Close()
	if _, ok := <-ch; ok {
		t.Fatal("channel open after Close")
	}
	stop() // after Close: no double close
	late, _ := b.Subscribe(1)
	if _, ok := <-late; ok {
		t.Fatal("subscribe after Close got an open channel")
	}
	b.Publish(1)
}

func TestConcurrentPublishAndSubscribe(_ *testing.T) {
	b := New[int]()
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			ch, stop := b.Subscribe(16)
			for range 100 {
				b.Publish(1)
			}
			stop()
			for range ch {
			}
		})
	}
	wg.Wait()
}
