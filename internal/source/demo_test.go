package source

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// play runs d on a clock of its own for a pretend length of time.
func play(t *testing.T, d Demo, length time.Duration) []Event {
	t.Helper()
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	clock := start
	d.Now = func() time.Time { return clock }
	d.Sleep = func(_ context.Context, wait time.Duration) bool {
		if wait < 0 {
			t.Fatalf("waited %s: the show went backwards", wait)
		}
		clock = clock.Add(wait)
		return clock.Sub(start) < length
	}
	var got []Event
	if err := d.Run(context.Background(), func(e Event) { got = append(got, e) }); err != nil {
		t.Fatalf("Run = %v", err)
	}
	return got
}

func text(e Event) string {
	var b strings.Builder
	for _, p := range e.Parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func TestDemoReplays(t *testing.T) {
	a, b := play(t, Demo{N: 20, Seed: 1}, 5*time.Minute), play(t, Demo{N: 20, Seed: 1}, 5*time.Minute)
	if len(a) == 0 || !reflect.DeepEqual(a, b) {
		t.Error("the same seed played a different show")
	}
	if reflect.DeepEqual(a, play(t, Demo{N: 20, Seed: 2}, 5*time.Minute)) {
		t.Error("another seed played the same show")
	}
}

func TestDemoFillsTheStageAndKeepsIt(t *testing.T) {
	for _, n := range []int{1, 2, 20, 100, MaxDemo} {
		evs := play(t, Demo{N: n, Seed: 1}, 30*time.Minute)
		start := evs[0].At
		last := map[ViewerID]time.Time{}
		for _, e := range evs {
			if e.Kind != KindChat {
				if _, on := last[e.Viewer()]; !on {
					t.Errorf("N=%d: %s from %s, who isn't here", n, e.Stream.Kind, e.Viewer())
				}
				continue
			}
			was, on := last[e.Viewer()]
			if !on && e.At.Sub(start) > 3*time.Second {
				t.Errorf("N=%d: %s only turned up after %s", n, e.Viewer(), e.At.Sub(start))
			}
			if on && e.At.Sub(was) > 5*time.Minute {
				t.Errorf("N=%d: %s was quiet for %s", n, e.Viewer(), e.At.Sub(was))
			}
			last[e.Viewer()] = e.At
		}
		if len(last) != n {
			t.Errorf("N=%d: %d chatters", n, len(last))
		}
	}
}

func TestDemoDoesABitOfEverything(t *testing.T) {
	evs := play(t, Demo{N: 20, Seed: 1, Avatars: []string{"slime"}}, 20*time.Minute)
	ids, streams, commands, emotes := map[string]bool{}, map[string]int{}, map[string]int{}, 0
	var lastStream, lastRaid time.Time
	for _, e := range evs {
		if !strings.HasPrefix(e.User.ID, "spritewright-demo-") || !strings.HasPrefix(e.User.Display, "Demo") || strings.Contains(e.User.Display, " ") {
			t.Fatalf("user = %+v", e.User)
		}
		if e.Kind == KindStream {
			streams[e.Stream.Kind]++
			if !e.Stream.Test || e.Stream.At == "" {
				t.Errorf("stream event = %+v", e.Stream)
			}
			if !lastStream.IsZero() && e.At.Sub(lastStream) < 12*time.Second {
				t.Errorf("stream events %s apart", e.At.Sub(lastStream))
			}
			lastStream = e.At
			if e.Stream.Kind == "raid" {
				if !lastRaid.IsZero() && e.At.Sub(lastRaid) < 2*time.Minute {
					t.Errorf("raids %s apart: the parties pile up", e.At.Sub(lastRaid))
				}
				lastRaid = e.At
			}
			continue
		}
		if ids[e.MessageID] {
			t.Errorf("message id %s used twice", e.MessageID)
		}
		ids[e.MessageID] = true
		if s := text(e); strings.HasPrefix(s, "!") {
			fields := strings.Fields(s)
			commands[fields[0]]++
			if (fields[0] == "!attack" || fields[0] == "!hug") && fields[1] == "@"+e.User.Display {
				t.Errorf("%s attacks or hugs themselves", e.User.Display)
			}
		}
		for _, p := range e.Parts {
			if p.Type == "emote" {
				emotes++
				if !strings.HasPrefix(p.URL, "data:image/svg+xml,") {
					t.Errorf("emote %s would be fetched", p.URL)
				}
			}
		}
	}
	for _, k := range []string{"follow", "sub", "cheer", "raid"} {
		if streams[k] == 0 {
			t.Errorf("no %s", k)
		}
	}
	for _, c := range []string{"!jump", "!color", "!avatar", "!avatars", "!attack", "!dance", "!hug", "!sit"} {
		if commands[c] == 0 {
			t.Errorf("nobody used %s", c)
		}
	}
	if emotes == 0 {
		t.Error("no emotes")
	}
}

func TestDemoTypesTheCommandsAsSetUp(t *testing.T) {
	d := Demo{N: 10, Seed: 1, Command: func(id string) string {
		if id == "jump" {
			return "?hop"
		}
		return ""
	}}
	hops := 0
	for _, e := range play(t, d, 10*time.Minute) {
		s := text(e)
		if s == "?hop" {
			hops++
		}
		if strings.HasPrefix(s, "!") || (s == "" && e.Kind == KindChat) {
			t.Errorf("typed %q", s)
		}
	}
	if hops == 0 {
		t.Error("nobody used the renamed command")
	}
	d.Command = func(string) string { return "" }
	if slices.ContainsFunc(play(t, d, time.Minute), func(e Event) bool { return e.Kind == KindChat && text(e) == "" }) {
		t.Error("an empty message where a turned-off command would be")
	}
}

func TestDemoStopsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	n := 0
	err := (&Demo{N: 5}).Run(ctx, func(Event) { n++; cancel() })
	if err != nil || n == 0 || n > 2 {
		t.Errorf("Run = %v after %d events", err, n)
	}
}
