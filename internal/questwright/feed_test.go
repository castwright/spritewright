package questwright

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
)

const answer = `{"heroes":[{"id":"9f2c","name":"bob","class":"wizard","race":"elf","level":12,"hp":80,"max_hp":95,
"chat":[{"platform":"twitch","user_id":"1234","login":"Bob_TV"},{"platform":"youtube","user_id":"UCx","login":""},{"platform":"twitch","user_id":"5","login":""}]}]}`

func start(t *testing.T, w World) (*Feed, chan []avatars.Hero) {
	t.Helper()
	out := make(chan []avatars.Hero)
	f := NewFeed(w, out, t.Logf)
	f.every, f.grace = 5*time.Millisecond, 60*time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return f, out
}

func next(t *testing.T, out chan []avatars.Hero) []avatars.Hero {
	t.Helper()
	select {
	case h := <-out:
		return h
	case <-time.After(5 * time.Second):
		t.Fatal("nothing from the feed")
		return nil
	}
}

func untilNobody(t *testing.T, out chan []avatars.Hero) {
	t.Helper()
	for h := next(t, out); h != nil; {
		h = next(t, out)
	}
}

func TestFeed(t *testing.T) {
	var fresh, unchanged atomic.Int32
	var down atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case down.Load():
			w.WriteHeader(http.StatusBadGateway)
		case r.URL.Path != "/w/default/api/overlay" || r.URL.RawQuery != "" || r.Header.Get("Authorization") != "Bearer sekrit":
			t.Errorf("asked %s with %q", r.URL, r.Header.Get("Authorization"))
		case r.Header.Get("If-None-Match") == `"v1"`:
			unchanged.Add(1)
			w.WriteHeader(http.StatusNotModified)
		default:
			fresh.Add(1)
			w.Header().Set("ETag", `"v1"`)
			fmt.Fprint(w, answer)
		}
	}))
	defer srv.Close()
	f, out := start(t, World{srv.URL + "/w/default/", "sekrit"})

	for range 3 { // a 304 still says who's here
		h := next(t, out)
		if len(h) != 1 || h[0].ID != "9f2c" || h[0].Name != "bob" || h[0].Class != "wizard" || h[0].Level != 12 ||
			fmt.Sprint(h[0].Chat) != "[twitch:bob_tv youtube:UCx]" {
			t.Fatalf("heroes = %+v", h)
		}
	}
	if fresh.Load() != 1 || unchanged.Load() < 2 {
		t.Fatalf("%d full answers, %d unchanged", fresh.Load(), unchanged.Load())
	}
	if !strings.HasPrefix(f.Status(), "Connected") {
		t.Fatalf("status = %q", f.Status())
	}

	// Away: they stay for a while, leave once, and come back when it does.
	down.Store(true)
	went := time.Now()
	untilNobody(t, out)
	if d := time.Since(went); d < 40*time.Millisecond {
		t.Fatalf("heroes left after %s", d)
	}
	if !strings.Contains(f.Status(), "502") {
		t.Fatalf("status = %q", f.Status())
	}
	select {
	case h := <-out:
		t.Fatalf("still sending while it's away: %v", h)
	case <-time.After(30 * time.Millisecond):
	}
	down.Store(false)
	if h := next(t, out); len(h) != 1 {
		t.Fatalf("back with %v", h)
	}

	// Turning it off clears them.
	f.Set(World{})
	untilNobody(t, out)
	if f.Status() != "" {
		t.Fatalf("status when off = %q", f.Status())
	}
}

func TestFeedExplainsProblems(t *testing.T) {
	leaked := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("followed a redirect with the token") }))
	defer leaked.Close()
	for want, h := range map[string]http.HandlerFunc{
		"refused the stream token":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(401) },
		"/w/<world id>":             func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(404) },
		"redirects":                 func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, leaked.URL, http.StatusFound) },
		"asked too often":           func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Retry-After", "30"); w.WriteHeader(429) },
		"isn't a questwright world": func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") },
	} {
		srv := httptest.NewServer(h)
		f, _ := start(t, World{srv.URL, "sekrit-token"})
		deadline := time.Now().Add(5 * time.Second)
		for f.Status() == "" && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if s := f.Status(); !strings.Contains(s, want) || strings.Contains(s, "sekrit") {
			t.Errorf("status = %q, want %q", s, want)
		}
		srv.Close()
	}
}

func TestFeedCantReachIt(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	url := srv.URL
	srv.Close()
	if _, _, err := fetch(context.Background(), http.DefaultClient, World{url, "sekrit"}, ""); err == nil || !strings.HasPrefix(err.Error(), "can't reach it: ") || strings.Contains(err.Error(), url+"/api") {
		t.Fatalf("err = %v", err)
	}
}
