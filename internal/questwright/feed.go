// Package questwright asks a questwright world who's playing, so their
// avatars can be their heroes. See "Heroes for a stream overlay" in
// questwright's docs/live-api.md.
package questwright

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
)

const (
	pollEvery = 10 * time.Second // questwright allows 60 a minute
	grace     = time.Minute      // how long heroes outlive questwright
	timeout   = 8 * time.Second
	maxBody   = 4 << 20
	maxName   = 40 // characters of a hero's name to draw
)

// World is one questwright world: its address, ending in /w/<id>, and its
// stream token. No URL means the feature's off.
type World struct{ URL, Token string }

// Feed polls a world and sends who's online to Out: after every good answer,
// and once with nobody when questwright has been away for a minute, or the
// world changes or goes.
type Feed struct {
	Out chan<- []avatars.Hero
	Log func(format string, args ...any)

	every, grace time.Duration // tests shorten them

	mu      sync.Mutex
	world   World
	status  string
	changed chan struct{}
}

// NewFeed returns a feed of world, which may be empty.
func NewFeed(world World, out chan<- []avatars.Hero, log func(string, ...any)) *Feed {
	return &Feed{Out: out, Log: log, every: pollEvery, grace: grace, world: world, changed: make(chan struct{}, 1)}
}

// Set changes the world. It never blocks.
func (f *Feed) Set(w World) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if w == f.world {
		return
	}
	f.world, f.status = w, ""
	select {
	case f.changed <- struct{}{}:
	default:
	}
}

// Status is how it's going, for the settings page; "" when it's off or
// hasn't heard back yet.
func (f *Feed) Status() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *Feed) current() World {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.world
}

// report records how the last poll of w went.
func (f *Feed) report(w World, status string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if w == f.world {
		f.status = status
	}
}

// Run polls until ctx ends.
func (f *Feed) Run(ctx context.Context) {
	client := &http.Client{
		Timeout: timeout,
		// The token goes to the address the streamer typed and nowhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	for ctx.Err() == nil {
		f.follow(ctx, client, f.current())
	}
}

// follow polls w until it's changed or ctx ends, and leaves nobody on screen.
func (f *Feed) follow(ctx context.Context, client *http.Client, w World) {
	showing := false
	send := func(h []avatars.Hero) {
		select {
		case f.Out <- h:
			showing = h != nil
		case <-ctx.Done():
		}
	}
	defer func() {
		if showing {
			send(nil)
		}
	}()
	if w.URL == "" {
		select {
		case <-ctx.Done():
		case <-f.changed:
		}
		return
	}

	var (
		etag   string
		heroes []avatars.Hero
		lastOK time.Time
		said   string // the last problem logged, so an outage is one line
	)
	for {
		wait := f.every
		got, tag, err := fetch(ctx, client, w, etag)
		if ctx.Err() != nil {
			return
		}
		var limited rateLimited
		if err == nil {
			if got != nil {
				heroes, etag = got, tag
			}
			if said != "" || lastOK.IsZero() {
				f.logf("questwright: connected, %d heroes online", len(heroes))
			}
			said, lastOK = "", time.Now()
			f.report(w, fmt.Sprintf("Connected. Heroes online: %d.", len(heroes)))
			send(heroes)
		} else {
			if errors.As(err, &limited) {
				wait = max(wait, time.Duration(limited))
			}
			if err.Error() != said {
				said = err.Error()
				f.logf("questwright: %s", said)
			}
			f.report(w, "Not working: "+said)
			if showing && time.Since(lastOK) >= f.grace {
				f.logf("questwright: away too long, taking heroes off")
				send(nil)
				etag = ""
			}
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-f.changed:
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func (f *Feed) logf(format string, args ...any) {
	if f.Log != nil {
		f.Log(format, args...)
	}
}

type rateLimited time.Duration

func (rateLimited) Error() string {
	return "asked too often; something else is using this stream token"
}

// fetch asks w who's online. heroes is nil when nothing changed since etag.
func fetch(ctx context.Context, client *http.Client, w World, etag string) (heroes []avatars.Hero, tag string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(w.URL, "/")+"/api/overlay", nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Authorization", "Bearer "+w.Token)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err // without the address, which they know
		}
		return nil, "", fmt.Errorf("can't reach it: %w", err)
	}
	defer resp.Body.Close()
	switch c := resp.StatusCode; {
	case c == http.StatusOK:
	case c == http.StatusNotModified && etag != "":
		return nil, etag, nil
	case c == http.StatusUnauthorized:
		return nil, "", errors.New("it refused the stream token")
	case c == http.StatusNotFound:
		return nil, "", errors.New("no heroes at that address: it should end in /w/<world id>, and the world needs a stream token set")
	case c == http.StatusTooManyRequests:
		s, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return nil, "", rateLimited(time.Duration(min(max(s, 0), 60)) * time.Second)
	case c >= 300 && c < 400:
		return nil, "", errors.New("that address redirects; use the one it leads to")
	default:
		return nil, "", fmt.Errorf("it answered %s", resp.Status)
	}

	var body struct {
		Heroes *[]struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Class string `json:"class"`
			Level int    `json:"level"`
			Chat  []struct {
				Platform string `json:"platform"`
				UserID   string `json:"user_id"`
				Login    string `json:"login"`
			} `json:"chat"`
		} `json:"heroes"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil || body.Heroes == nil {
		return nil, "", errors.New("that address isn't a questwright world")
	}
	heroes = make([]avatars.Hero, 0, len(*body.Heroes))
	for _, h := range *body.Heroes {
		if h.ID == "" {
			continue
		}
		hero := avatars.Hero{ID: h.ID, Name: h.Name, Class: h.Class, Level: h.Level}
		if r := []rune(h.Name); len(r) > maxName {
			hero.Name = string(r[:maxName]) + "…"
		}
		for _, c := range h.Chat {
			if id := avatars.HeroChatter(c.Platform, c.UserID, c.Login); id != "" {
				hero.Chat = append(hero.Chat, id)
			}
		}
		heroes = append(heroes, hero)
	}
	return heroes, resp.Header.Get("ETag"), nil
}
