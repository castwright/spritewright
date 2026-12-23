package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

func TestConfigSourceExpandsHome(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	for in, want := range map[string]string{"~/tok": filepath.Join(home, "tok"), "/etc/tok": "/etc/tok", "a~/tok": "a~/tok", "": ""} {
		if got := configSource(settings.Source{TokenFile: in}).tokenFile; got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
}

// A token file that's gone mustn't stop spritewright starting, or saving
// anything else: the settings page is where it gets fixed.
func TestMissingTokenLeavesTheSettingsPageUp(t *testing.T) {
	dir := t.TempDir()
	config, token := filepath.Join(dir, "config.json"), filepath.Join(dir, "token")
	s := settings.Defaults()
	s.Source = settings.Source{Castwright: "http://127.0.0.1:1", TokenFile: token, Chatwright: "http://127.0.0.1:1/events"}
	if err := settings.Save(config, s); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0", "-config", config, "-db", filepath.Join(dir, "v.db")}, &out, io.Discard)
	}()
	url := waitURL(t, &out)
	if !strings.Contains(out.String(), "plugin token") {
		t.Errorf("the log doesn't say what's wrong:\n%s", out.String())
	}

	put := func(maxAvatars int) (int, string) {
		t.Helper()
		s.Avatars.MaxAvatars = maxAvatars
		b, _ := json.Marshal(s)
		r, _ := http.NewRequest("PUT", url+"api/settings", strings.NewReader(string(b)))
		r.Header.Set("Origin", strings.TrimSuffix(url, "/"))
		r.Header.Set("X-Spritewright", "1")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body)
	}
	if code, body := put(12); code != http.StatusUnprocessableEntity || !strings.Contains(body, "plugin token") {
		t.Errorf("saving a missing token = %d %s", code, body)
	}
	if on, err := settings.Load(config); err != nil || on.Avatars.MaxAvatars == 12 {
		t.Errorf("refused settings were written: %+v %v", on.Avatars, err)
	}

	if err := os.WriteFile(token, []byte("tok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, body := put(13); code != http.StatusOK {
		t.Errorf("saving once the token is there = %d %s", code, body)
	}
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(out.String(), "reading events from castwright"); {
		if time.Now().After(deadline) {
			t.Fatalf("never switched to Castwright:\n%s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not shut down")
	}
}
