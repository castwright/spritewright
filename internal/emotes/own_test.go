package emotes

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const ownBody = `{"channels":[{"login":"streamer","id":"11","emotes":[
	{"name":"a","url":"https://static-cdn.jtvnw.net/emoticons/v2/1/default/dark/3.0"},
	{"name":"b","url":"http://plain/2"}]}]}`

const ownTwitch = "https://static-cdn.jtvnw.net/emoticons/v2/1/default/dark/3.0"

// own is an Own that's running against a fake Chatwright.
func own(t *testing.T, h http.HandlerFunc, lookup func(context.Context, string) []string) (*Own, string, chan string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	logs := make(chan string, 100)
	o := &Own{
		Lookup: lookup, refresh: 5 * time.Millisecond, retry: 5 * time.Millisecond,
		Log: func(f string, a ...any) { logs <- fmt.Sprintf(f, a...) },
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { o.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return o, srv.URL + "/events?events=1", logs
}

func until(t *testing.T, logs chan string, want string) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for {
		select {
		case l := <-logs:
			if strings.Contains(l, want) {
				return
			}
		case <-timeout:
			t.Fatalf("never logged %q", want)
		}
	}
}

func TestOwnEmotes(t *testing.T) {
	var state atomic.Int32 // 0: old Chatwright, 1: no channel yet, 2: ready
	o, feed, logs := own(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/emotes" || r.URL.RawQuery != "" {
			t.Errorf("asked for %s", r.URL)
		}
		switch state.Load() {
		case 0:
			http.NotFound(w, r)
		case 1:
			_, _ = io.WriteString(w, `{"channels":[]}`)
		default:
			_, _ = io.WriteString(w, ownBody)
		}
	}, func(_ context.Context, id string) []string { return []string{"7tv-" + id} })
	if got := o.Fill([]string{"chat"}, 5); !slices.Equal(got, []string{"chat"}) {
		t.Errorf("before it's on: %v", got)
	}
	o.Set(feed)
	until(t, logs, "needs version 2.3 or later")
	state.Store(1)
	until(t, logs, "hasn't joined a Twitch channel yet")
	state.Store(2)
	until(t, logs, "2 ready")

	if got, want := o.Fill([]string{"chat"}, 5), []string{"chat", ownTwitch, "7tv-11"}; !slices.Equal(got, want) {
		t.Errorf("fill = %v, want %v", got, want)
	}
	if got := o.Fill([]string{"chat", ownTwitch}, 5); !slices.Equal(got, []string{"chat", ownTwitch, "7tv-11"}) {
		t.Errorf("one chat used already came twice: %v", got)
	}
	if got := o.Fill([]string{"a", "b"}, 2); len(got) != 2 {
		t.Errorf("filled past n: %v", got)
	}

	// Chatwright going away doesn't take them with it; turning it off does.
	state.Store(0)
	until(t, logs, "needs version 2.3 or later")
	if got := o.Fill(nil, 5); len(got) != 2 {
		t.Errorf("Chatwright gone: %v", got)
	}
	o.Set("")
	if got := o.Fill(nil, 5); len(got) != 0 {
		t.Errorf("turned off: %v", got)
	}
}

func TestOwnEmotesTakeTurns(t *testing.T) {
	o := &Own{}
	for i := range 500 {
		o.other = append(o.other, fmt.Sprint("7tv", i))
	}
	o.twitch = []string{"t1", "t2", "t3"}
	got := o.Fill(nil, 24)
	twitch := 0
	for _, u := range got {
		if strings.HasPrefix(u, "t") {
			twitch++
		}
	}
	if len(got) != 24 || twitch != 3 {
		t.Errorf("%d emotes, %d of Twitch's; want 24 with all 3: %v", len(got), twitch, got)
	}
	if o.other[0] != "7tv0" || o.other[499] != "7tv499" {
		t.Error("the remembered set was shuffled")
	}
	var none *Own
	if got := none.Fill([]string{"a"}, 3); !slices.Equal(got, []string{"a"}) {
		t.Errorf("nil Own = %v", got)
	}
}

func TestEffectsFillUpWithTheChannelsOwn(t *testing.T) {
	s, sent := show(func(context.Context, string) []string { return nil })
	s.Own = &Own{twitch: []string{"mine"}}
	for _, r := range []Request{{Preset: Explode}, {Preset: Rain, Channel: "1", Login: "quiet"}} {
		if err := s.Fire(r); err != nil {
			t.Fatal(err)
		}
		if got := (<-sent).Burst.URLs; !slices.Equal(got, []string{"mine"}) {
			t.Errorf("%s in a quiet chat = %v", r.Preset, got)
		}
	}
	s.Pool.Handle(chat("twitch", "a", "1", "https://x/a"))
	if err := s.Fire(Request{Preset: Explode}); err != nil {
		t.Fatal(err)
	}
	if got := (<-sent).Burst.URLs; !slices.Equal(got, []string{"https://x/a", "mine"}) {
		t.Errorf("chat's come first: %v", got)
	}
}
