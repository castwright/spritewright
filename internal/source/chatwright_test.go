package source

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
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
		if r.URL.String() != "/events?events=1" || r.Header.Get("Accept") != "text/event-stream" {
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

// A redemption keeps its reward, so avatars.redemptions can match the title.
// Twitch's built-in rewards have a title and no id.
func TestChatwrightRedemptionReward(t *testing.T) {
	m := newFeedMapper()
	for i, want := range []Reward{{ID: "92af127c", Title: "Hydrate"}, {Title: "Highlight My Message"}} {
		reward, err := json.Marshal(want)
		if err != nil {
			t.Fatal(err)
		}
		evs := m.mapFrame([]byte(`{"type":"event","event":{"platform_id":"r` + strconv.Itoa(i) + `","at":"2026-12-24T20:00:00Z","platform":"twitch","kind":"redemption","user":{"id":"1","login":"viewer"},"reward":` + string(reward) + `}}`))
		if len(evs) != 1 || evs[0].Stream == nil || evs[0].Stream.Reward == nil || *evs[0].Stream.Reward != want {
			t.Errorf("redemption of %+v gave %+v", want, evs)
		}
	}
}

func TestChatwrightStreamEvents(t *testing.T) {
	m := newFeedMapper()
	raid := `{"type":"event","source":"s1","platform":"twitch","line":"tw:r1","event":{"platform_id":"r1","at":"2026-12-24T20:00:00Z","platform":"twitch","kind":"raid","user":{"id":"1234","login":"exampleraider","display":"ExampleRaider"},"amount":{"viewers":42}}}`
	evs := m.mapFrame([]byte(raid))
	if len(evs) != 1 {
		t.Fatalf("events = %+v, want the raid", evs)
	}
	ev := evs[0]
	// Twitch viewers are keyed by login, so the raider's chat and raid are one avatar.
	if ev.Kind != KindStream || ev.Viewer() != "twitch:exampleraider" || ev.Stream.Kind != "raid" ||
		ev.Stream.Amount == nil || ev.Stream.Amount.Viewers != 42 || ev.At.Hour() != 20 {
		t.Errorf("raid = %+v, stream %+v", ev, ev.Stream)
	}
	if evs := m.mapFrame([]byte(raid)); len(evs) != 0 {
		t.Errorf("the same raid again gave %+v", evs)
	}

	// A follow's chat line carries the event too: the line is only chat.
	follow := `{"platform_id":"f1","at":"2026-12-24T20:00:00Z","platform":"twitch","kind":"follow","user":{"login":"newfan"}}`
	line := m.mapFrame([]byte(`{"type":"msg","id":"tw:es:f1","source":"s1","platform":"twitch","kind":"system","author":{"name":"NewFan","key":"newfan"},"system":"NewFan followed!","event":` + follow + `}`))
	note := m.mapFrame([]byte(`{"type":"event","line":"tw:es:f1","event":` + follow + `}`))
	if len(line) != 1 || line[0].Kind != KindChat || len(note) != 1 || note[0].Kind != KindStream {
		t.Errorf("follow line = %+v, note = %+v; want one chat, one stream event", line, note)
	}

	// Without an id there's no telling two apart, so both count.
	cheer := []byte(`{"type":"event","event":{"at":"2026-12-24T20:00:00Z","platform":"twitch","kind":"cheer","user":{"login":"a"},"amount":{"bits":100}}}`)
	if a, b := m.mapFrame(cheer), m.mapFrame(cheer); len(a) != 1 || len(b) != 1 {
		t.Errorf("cheers without ids gave %d and %d events", len(a), len(b))
	}
	for _, bad := range []string{`{"type":"event"}`, `{"type":"event","event":null}`, `{"type":"event","event":{"kind":"raid"}}`} {
		if evs := m.mapFrame([]byte(bad)); len(evs) != 0 {
			t.Errorf("%s gave %+v", bad, evs)
		}
	}
	for i := range recentCap + 10 {
		m.again(&StreamEvent{Platform: "twitch", Kind: "sub", PlatformID: strconv.Itoa(i)})
	}
	if len(m.events) != recentCap || len(m.eventOrder) != recentCap {
		t.Errorf("remembers %d events, want %d", len(m.events), recentCap)
	}
}

func TestChatwrightAsksForEvents(t *testing.T) {
	for in, want := range map[string]string{
		"http://127.0.0.1:3131/events":          "http://127.0.0.1:3131/events?events=1",
		"http://127.0.0.1:3131/events?x=y":      "http://127.0.0.1:3131/events?events=1&x=y",
		"http://127.0.0.1:3131/events?events=0": "http://127.0.0.1:3131/events?events=0", // chat only, on purpose
	} {
		if got := withEvents(in); got != want {
			t.Errorf("withEvents(%s) = %s, want %s", in, got, want)
		}
	}
}
