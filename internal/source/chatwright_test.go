package source

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func TestChatwrightFeed(t *testing.T) {
	feed, err := os.ReadFile("testdata/chatwright-feed.sse")
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/events" || r.Header.Get("Accept") != "text/event-stream" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write(feed)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var got collector
	d := &Chatwright{URL: srv.URL + "/events", Backoff: func(int) time.Duration {
		cancel() // the feed ended once; that's the whole fixture
		return time.Millisecond
	}}
	if err := d.Run(ctx, got.add); err != nil {
		t.Fatalf("Run = %v", err)
	}

	evs := got.all()
	if len(evs) == 0 || evs[0].Kind != KindConnected {
		t.Fatalf("events = %+v, want connected first", evs)
	}
	evs = evs[1:]
	want := []struct {
		kind   Kind
		viewer ViewerID
		chat   string
	}{
		{KindChat, "twitch:solder_fumes", "chat"},
		{KindChat, "youtube:UCrich", "highlight"},
		{KindChat, "twitch:examplesub", "system"},
		{KindDelete, "twitch:", ""}, // tw:old, learned from hello's history
		{KindDelete, ":", ""},       // tw:never-seen: from longer ago than the history
		{KindDeleteUser, "youtube:UCrich", ""},
		{KindClear, "twitch:", ""},
		{KindClear, ":", ""},
	}
	if len(evs) != len(want) {
		t.Fatalf("got %d events, want %d: %+v", len(evs), len(want), evs)
	}
	for i, w := range want {
		if evs[i].Kind != w.kind || evs[i].Viewer() != w.viewer || evs[i].ChatKind != w.chat {
			t.Errorf("event %d = %s %s %q, want %s %s %q", i, evs[i].Kind, evs[i].Viewer(), evs[i].ChatKind, w.kind, w.viewer, w.chat)
		}
	}
	if evs[3].MessageID != "tw:old" || evs[4].MessageID != "tw:never-seen" {
		t.Errorf("deletes = %+v, want tw:old and tw:never-seen", evs[3:5])
	}
	u := evs[0].User
	if u.Display != "Solder_Fumes" || u.Login != "solder_fumes" || u.Color != "#1E90FF" ||
		len(u.Roles) != 2 || u.Roles[0] != "subscriber" || u.Roles[1] != "vip" {
		t.Errorf("user = %+v", u)
	}
	if p := evs[0].Parts; len(p) != 2 || p[1].Type != "emote" || p[1].Alt != "Kappa" {
		t.Errorf("parts = %+v", p)
	}
	if evs[0].At.UnixMilli() != 1700000000000 {
		t.Errorf("At = %v", evs[0].At)
	}
	if p := evs[2].Parts; len(p) != 1 || p[0].Text != "ExampleSub subscribed with Prime." {
		t.Errorf("system parts = %+v", p)
	}
	if hits.Load() != 1 {
		t.Errorf("feed fetched %d times, want 1", hits.Load())
	}
}

func TestChatwrightRetriesWhenDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	var waits []int
	d := &Chatwright{URL: srv.URL, Backoff: func(a int) time.Duration {
		waits = append(waits, a)
		if len(waits) == 3 {
			cancel()
		}
		return time.Millisecond
	}}
	if err := d.Run(ctx, func(Event) {}); err != nil {
		t.Fatalf("Run = %v", err)
	}
	if len(waits) != 3 || waits[0] != 0 || waits[1] != 1 || waits[2] != 2 {
		t.Fatalf("waits = %v, want [0 1 2]", waits)
	}
}

func TestFeedChat(t *testing.T) {
	str := func(s string) *string { return &s }
	for name, tc := range map[string]struct {
		f    feedFrame
		ok   bool
		user User
		text string
	}{
		"no author":      {feedFrame{ID: "1", Platform: "twitch"}, false, User{}, ""},
		"no id":          {feedFrame{Platform: "twitch", Author: &feedAuthor{Name: "a", Key: str("a")}}, false, User{}, ""},
		"other platform": {feedFrame{ID: "1", Platform: "kick", Author: &feedAuthor{Name: "a"}}, false, User{}, ""},
		"name only": {
			feedFrame{ID: "1", Platform: "youtube", Author: &feedAuthor{Name: " Flux Pen "}, Parts: []feedPart{{T: "text", V: "hi"}}},
			true, User{ID: "Flux Pen", Display: "Flux Pen"}, "hi",
		},
		"bad colour and unknown role dropped": {
			feedFrame{ID: "1", Platform: "twitch", Author: &feedAuthor{Name: "A", Key: str("a"), Color: str("red"), Roles: []string{"mod", "mod", "artist"}}},
			true, User{ID: "a", Login: "a", Display: "A", Roles: []string{"moderator"}}, "",
		},
		"emote without https becomes text": {
			feedFrame{ID: "1", Platform: "twitch", Author: &feedAuthor{Name: "A", Key: str("a")}, Parts: []feedPart{{T: "emote", URL: "http://x/e.png", Alt: "Kappa"}}},
			true, User{ID: "a", Login: "a", Display: "A"}, "Kappa",
		},
	} {
		ev, ok := feedChat(tc.f)
		if ok != tc.ok {
			t.Errorf("%s: ok = %v, want %v", name, ok, tc.ok)
			continue
		}
		if !ok {
			continue
		}
		u := ev.User
		if u.ID != tc.user.ID || u.Login != tc.user.Login || u.Display != tc.user.Display || u.Color != "" || len(u.Roles) != len(tc.user.Roles) {
			t.Errorf("%s: user = %+v, want %+v", name, u, tc.user)
		}
		text := ""
		for _, p := range ev.Parts {
			if p.Type == "text" {
				text += p.Text
			}
		}
		if text != tc.text {
			t.Errorf("%s: text = %q, want %q", name, text, tc.text)
		}
	}
}

func TestBackoff(t *testing.T) {
	want := []time.Duration{1, 2, 4, 8, 16, 30, 30, 30}
	for i, w := range want {
		if got := Backoff(i); got != w*time.Second {
			t.Errorf("Backoff(%d) = %s, want %s", i, got, w*time.Second)
		}
	}
}
