package emotes

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

const (
	bttvBody = `{"id":"x","channelEmotes":[{"id":"c1","code":"A"}],"sharedEmotes":[{"id":"s1","code":"B"}]}`
	ffzBody  = `{"room":{},"sets":{"10":{"emoticons":[
		{"name":"Big","urls":{"1":"//f/1/1","2":"//f/1/2","4":"//f/1/4"}},
		{"name":"Small","urls":{"1":"https://f/2/1"}},
		{"name":"Plain","urls":{"1":"http://f/3/1"}}]}}}`
	sevenBody = `{"id":"1","platform":"TWITCH","emote_capacity":1000,"emote_set":{"id":"s","tags":[],"emotes":[
		{"id":"ok","name":"A","flags":0,"data":{"id":"ok","flags":0}},
		{"id":"private","name":"B","flags":0,"data":{"flags":1}},
		{"id":"overlay","name":"C","flags":1,"data":{"flags":256}},
		{"id":"adult","name":"D","flags":0,"data":{"flags":65536}}],"emote_count":4},"user":{}}`
)

// services answers for channel 41245072 and knows nobody else.
func services(t *testing.T, seven http.HandlerFunc) (*Channels, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	mux := http.NewServeMux()
	say := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); _, _ = io.WriteString(w, body) }
	}
	mux.HandleFunc("/bttv/cached/users/twitch/41245072", say(bttvBody))
	mux.HandleFunc("/ffz/room/id/41245072", say(ffzBody))
	if seven == nil {
		seven = say(sevenBody)
	}
	mux.HandleFunc("/7tv/users/twitch/41245072", seven)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Channels{BTTV: srv.URL + "/bttv", FFZ: srv.URL + "/ffz", SevenTV: srv.URL + "/7tv"}, &hits
}

func TestChannelEmotes(t *testing.T) {
	c, hits := services(t, nil)
	want := []string{
		"https://cdn.betterttv.net/emote/c1/3x", "https://cdn.betterttv.net/emote/s1/3x",
		"https://f/1/4", "https://f/2/1",
		"https://cdn.7tv.app/emote/ok/4x.webp", "https://cdn.7tv.app/emote/private/4x.webp",
	}
	for range 2 {
		if got := c.URLs(context.Background(), "41245072"); !slices.Equal(got, want) {
			t.Fatalf("got  %v\nwant %v", got, want)
		}
	}
	if n := hits.Load(); n != 3 {
		t.Errorf("%d requests, want 3: the second ask is remembered", n)
	}
	if got := c.URLs(context.Background(), "1"); got != nil {
		t.Errorf("unknown channel = %v", got)
	}
	for _, id := range []string{"", "solder_fumes", "../admin", "1?x=2"} {
		if got := c.URLs(context.Background(), id); got != nil {
			t.Errorf("%q = %v", id, got)
		}
	}
	if n := hits.Load(); n != 3 {
		t.Errorf("an id that isn't one was asked about")
	}
}

// A big 7TV set can take longer than a raid can wait. What came counts, and
// it isn't remembered as the whole set.
func TestChannelEmotesKeepWhatArrived(t *testing.T) {
	c, _ := services(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"id":"1","emote_set":{"emotes":[{"id":"first","data":{"flags":0}},{"id":"sec`)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	got := c.URLs(ctx, "41245072")
	if len(got) != 5 || got[4] != "https://cdn.7tv.app/emote/first/4x.webp" {
		t.Fatalf("got %v", got)
	}
	if len(c.known) != 0 {
		t.Error("a partial set was remembered")
	}
}

func TestChannelEmotesOddAnswers(t *testing.T) {
	for name, body := range map[string]string{
		"no set": `{"emote_set":null}`, "no emotes": `{"emote_set":{"id":"s"}}`, "null emotes": `{"emote_set":{"emotes":null}}`,
		"no key": `{"id":"1"}`, "not an object": `[]`, "junk": `<html>`, "empty": ``,
	} {
		c, _ := services(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, body) })
		if got := c.URLs(context.Background(), "41245072"); len(got) != 4 {
			t.Errorf("%s: got %v, want BTTV and FFZ's four", name, got)
		}
	}
}

// Two raids at once: the same channel shares one lookup, cut short or not,
// and another channel doesn't wait for it.
func TestChannelLookupsDontBlockEachOther(t *testing.T) {
	started, release := make(chan bool), make(chan bool)
	c, hits := services(t, func(_ http.ResponseWriter, r *http.Request) {
		started <- true
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	got := make(chan []string, 2)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		got <- c.URLs(ctx, "41245072")
	}()
	<-started
	if other := c.URLs(context.Background(), "7"); len(other) != 0 { // unknown to all three
		t.Errorf("another channel = %v", other)
	}
	go func() { got <- c.URLs(context.Background(), "41245072") }()
	time.Sleep(20 * time.Millisecond) // let it join
	close(release)
	a, b := <-got, <-got
	if len(a) != 4 || !slices.Equal(a, b) {
		t.Errorf("got %v and %v, want the same four", a, b)
	}
	if n := hits.Load(); n != 2 {
		t.Errorf("%d BTTV and FFZ requests, want 2: one lookup shared", n)
	}
}
