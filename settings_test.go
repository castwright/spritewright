package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
)

func TestSourceFromSettings(t *testing.T) {
	conf := settings.Source{Castwright: "http://10.0.0.5:4466", TokenFile: "/tmp/tok", Chatwright: "http://127.0.0.1:3131/events"}
	noEnv := env(nil)

	got, note := sourceFromSettings(sourceFlags{chatwright: source.DefaultChatwrightURL}, noEnv, conf, false)
	if note != "" || got.castwright != conf.Castwright || got.tokenFile != conf.TokenFile {
		t.Errorf("no flags: %+v %q; want config.json's source", got, note)
	}
	if _, note := sourceFromSettings(sourceFlags{castwright: "http://127.0.0.1:4466"}, noEnv, conf, false); note == "" {
		t.Error("a -castwright flag should win, with a note")
	}
	if _, note := sourceFromSettings(sourceFlags{chatwright: "http://127.0.0.1:9/events"}, noEnv, conf, true); note == "" {
		t.Error("a -chatwright flag should win, with a note")
	}
	if _, note := sourceFromSettings(sourceFlags{}, env(map[string]string{"CASTWRIGHT_API": "http://127.0.0.1:4466"}), conf, false); note == "" {
		t.Error("a managed plugin's environment should win, with a note")
	}
}

// stubSource emits its name once, then waits for ctx.
type stubSource struct{ name string }

func (s stubSource) Name() string { return s.name }
func (s stubSource) Run(ctx context.Context, emit func(source.Event)) error {
	emit(source.Event{Kind: source.KindClear, Platform: s.name})
	<-ctx.Done()
	return nil
}

type stopSource struct{}

func (stopSource) Name() string                                  { return "stop" }
func (stopSource) Run(context.Context, func(source.Event)) error { return source.ErrShutdown }

func TestRunSourcesSwitches(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	next := make(chan source.Source, 1)
	var mu sync.Mutex
	var seen []string
	emit := func(e source.Event) { mu.Lock(); seen = append(seen, e.Platform); mu.Unlock() }
	done := make(chan error, 1)
	go func() { done <- runSources(ctx, stubSource{"a"}, next, emit, func(string, ...any) {}) }()

	wait := func(n int) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; {
			mu.Lock()
			got := len(seen)
			mu.Unlock()
			if got >= n {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("saw %v", seen)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	wait(1)
	next <- stubSource{"b"}
	wait(2)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("runSources = %v", err)
	}
	if seen[0] != "a" || seen[1] != "b" {
		t.Fatalf("seen = %v", seen)
	}
}

func TestRunSourcesReturnsWhenTheSourceStops(t *testing.T) {
	err := runSources(context.Background(), stopSource{}, make(chan source.Source), func(source.Event) {}, func(string, ...any) {})
	if err != source.ErrShutdown {
		t.Fatalf("runSources = %v", err)
	}
}

func TestTestEvents(t *testing.T) {
	s := settings.Defaults()
	s.Avatars.Redemptions = map[string]string{"Hydrate": "jump"}
	now := time.Now()
	for _, kind := range settings.TestKinds {
		ev := testEvent(kind, s, now)
		if ev.User.ID == "" || ev.Platform != "twitch" {
			t.Errorf("%s: %+v", kind, ev)
		}
		if kind == "chat" {
			if ev.Kind != source.KindChat || len(ev.Parts) == 0 {
				t.Errorf("chat: %+v", ev)
			}
			continue
		}
		if ev.Kind != source.KindStream || ev.Stream.Kind != kind || !ev.Stream.Test {
			t.Errorf("%s: %+v", kind, ev.Stream)
		}
	}
	if r := testEvent("raid", s, now); r.Stream.Amount.Viewers == 0 {
		t.Error("test raid has no party")
	}
	if r := testEvent("redemption", s, now); r.Stream.Reward.Title != "Hydrate" {
		t.Errorf("test redemption = %+v, want the mapped reward", r.Stream.Reward)
	}
}
