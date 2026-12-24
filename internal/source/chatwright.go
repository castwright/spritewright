package source

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// DefaultChatwrightURL is Chatwright's feed on its default port.
const DefaultChatwrightURL = "http://127.0.0.1:3131/events"

// Chatwright reads chat from a standalone Chatwright's /events feed
// (server-sent events). It's the source when spritewright runs next to OBS
// without Castwright. It asks for stream events too (?events=1); a Chatwright
// from before it had them ignores that and sends chat alone.
type Chatwright struct {
	URL    string // the feed, e.g. DefaultChatwrightURL
	Client *http.Client
	Log    func(format string, args ...any)

	// Test seam; zero means Backoff.
	Backoff func(attempt int) time.Duration
}

// Name implements Source.
func (c *Chatwright) Name() string { return "chatwright" }

// Run implements Source.
func (c *Chatwright) Run(ctx context.Context, emit func(Event)) error {
	backoff := c.Backoff
	if backoff == nil {
		backoff = Backoff
	}
	attempt := 0
	for {
		greeted, err := c.session(ctx, emit)
		if ctx.Err() != nil {
			return nil
		}
		if greeted {
			attempt = 0
		}
		wait := backoff(attempt)
		attempt++
		c.logf("chatwright: %v; retrying in %s", err, wait)
		if !sleep(ctx, wait) {
			return nil
		}
	}
}

func (c *Chatwright) logf(format string, args ...any) {
	if c.Log != nil {
		c.Log(format, args...)
	}
}

// session reads one connection to the feed until it ends. greeted reports
// whether the feed's hello arrived.
func (c *Chatwright) session(ctx context.Context, emit func(Event)) (greeted bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, withEvents(c.URL), nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("Accept", "text/event-stream")
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, fmt.Errorf("connect: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("connect: %s", resp.Status)
	}

	m := newFeedMapper()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	var data bytes.Buffer
	for sc.Scan() {
		line := sc.Bytes()
		switch {
		case len(line) == 0: // end of one SSE event
			if data.Len() > 0 {
				if m.hello(data.Bytes()) {
					if !greeted {
						c.logf("chatwright: connected to %s", c.URL)
						emit(Event{Kind: KindConnected, At: time.Now()})
					}
					greeted = true
				} else {
					for _, ev := range m.mapFrame(data.Bytes()) {
						emit(ev)
					}
				}
				data.Reset()
			}
		case bytes.HasPrefix(line, []byte("data:")):
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.Write(bytes.TrimPrefix(bytes.TrimPrefix(line, []byte("data:")), []byte(" ")))
		}
		// Comments (the heartbeat) and other fields are ignored.
	}
	if err := sc.Err(); err != nil {
		return greeted, fmt.Errorf("read: %w", err)
	}
	return greeted, fmt.Errorf("feed closed")
}

// withEvents asks the feed for typed stream events, unless the URL already
// says either way.
func withEvents(feed string) string {
	u, err := url.Parse(feed)
	if err != nil {
		return feed // the request will say what's wrong with it
	}
	q := u.Query()
	if q.Has("events") {
		return feed
	}
	q.Set("events", "1")
	u.RawQuery = q.Encode()
	return u.String()
}

// feedFrame is one frame of Chatwright's feed (its hub and app.BuildMsg).
type feedFrame struct {
	Type     string      `json:"type"`
	ID       string      `json:"id"`
	Source   string      `json:"source"`
	Key      string      `json:"key"`
	Platform string      `json:"platform"`
	TS       *float64    `json:"ts"`
	Kind     string      `json:"kind"`
	Author   *feedAuthor `json:"author"`
	Parts    []feedPart  `json:"parts"`
	System   string      `json:"system"`
	Sources  []feedSrc   `json:"sources"`
	History  []feedFrame `json:"history"`
	// On an "event" frame, in Castwright's shape. Some chat lines carry one
	// too, which comes again as a frame of its own.
	Event json.RawMessage `json:"event"`
}

type feedAuthor struct {
	Name  string   `json:"name"`
	Color *string  `json:"color"`
	Roles []string `json:"roles"`
	Key   *string  `json:"key"`
}

type feedPart struct {
	T   string `json:"t"`
	V   string `json:"v"`
	URL string `json:"url"`
	Alt string `json:"alt"`
}

type feedSrc struct {
	ID       string `json:"id"`
	Platform string `json:"platform"`
}

// feedRoles maps Chatwright's role names to Castwright's, as Chatwright's
// own Castwright adapter does.
var feedRoles = map[string]string{
	"owner": "broadcaster", "mod": "moderator", "vip": "vip", "sub": "subscriber",
	"member": "member", "verified": "verified",
}

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// feedMapper turns feed frames into Events. The feed's removals name a
// message id or a source, so it remembers which platform each belongs to.
type feedMapper struct {
	sources map[string]string // source id → platform
	recent  map[string]string // message id → platform
	order   []string

	events     map[string]bool // stream events already passed on
	eventOrder []string
}

const recentCap = 500

func newFeedMapper() *feedMapper {
	return &feedMapper{sources: map[string]string{}, recent: map[string]string{}, events: map[string]bool{}}
}

func knownPlatform(p string) bool { return p == "twitch" || p == "youtube" }

func (m *feedMapper) remember(id, platform string) {
	if _, ok := m.recent[id]; ok || id == "" {
		return
	}
	m.recent[id] = platform
	m.order = append(m.order, id)
	if len(m.order) > recentCap {
		delete(m.recent, m.order[0])
		m.order = m.order[1:]
	}
}

func (m *feedMapper) learn(f feedFrame) {
	for _, s := range f.Sources {
		if s.ID != "" && knownPlatform(s.Platform) {
			m.sources[s.ID] = s.Platform
		}
	}
	if f.Type == "msg" && knownPlatform(f.Platform) {
		if f.Source != "" {
			m.sources[f.Source] = f.Platform
		}
		m.remember(f.ID, f.Platform)
	}
}

// hello handles the frame a new connection starts with: the chat history
// and the sources. History isn't replayed — old messages don't spawn
// avatars — but it's learned, so a delete of an old message still works.
func (m *feedMapper) hello(raw []byte) bool {
	var f feedFrame
	if json.Unmarshal(raw, &f) != nil || f.Type != "hello" {
		return false
	}
	m.learn(f)
	for _, h := range f.History {
		m.learn(h)
	}
	return true
}

// mapFrame maps one frame to zero or one Events.
func (m *feedMapper) mapFrame(raw []byte) []Event {
	var f feedFrame
	if json.Unmarshal(raw, &f) != nil {
		return nil
	}
	m.learn(f)
	now := time.Now()
	switch f.Type {
	case "msg":
		if ev, ok := feedChat(f); ok {
			return []Event{ev}
		}
	case "event":
		if ev, ok := castwrightEvent("stream.event", f.Event); ok && !m.again(ev.Stream) {
			return []Event{ev}
		}
	case "remove":
		// One from before this connection, or long ago, has no platform here.
		if f.ID != "" {
			return []Event{{Kind: KindDelete, Platform: m.recent[f.ID], MessageID: f.ID, At: now}}
		}
	case "removeAuthor":
		if p := m.sources[f.Source]; p != "" && f.Key != "" {
			return []Event{{Kind: KindDeleteUser, Platform: p, User: User{ID: f.Key}, At: now}}
		}
	case "clear":
		if f.Source == "" {
			return []Event{{Kind: KindClear, At: now}}
		}
		if p := m.sources[f.Source]; p != "" {
			return []Event{{Kind: KindClear, Platform: p, At: now}}
		}
	}
	return nil
}

// feedChat maps one feed message. ok is false when there's no id, no known
// platform or nobody who sent it.
func feedChat(f feedFrame) (Event, bool) {
	if f.ID == "" || !knownPlatform(f.Platform) || f.Author == nil {
		return Event{}, false
	}
	u := User{Display: strings.TrimSpace(f.Author.Name)}
	if f.Author.Key != nil {
		u.ID = *f.Author.Key
	}
	if u.ID == "" {
		u.ID = u.Display
	}
	if u.ID == "" {
		return Event{}, false
	}
	if u.Display == "" {
		u.Display = u.ID
	}
	if f.Platform == "twitch" {
		u.Login = u.ID // the Twitch reader keys authors by login
	}
	if f.Author.Color != nil && hexColor.MatchString(*f.Author.Color) {
		u.Color = *f.Author.Color
	}
	seen := map[string]bool{}
	for _, r := range f.Author.Roles {
		if r2 := feedRoles[r]; r2 != "" && !seen[r2] {
			seen[r2] = true
			u.Roles = append(u.Roles, r2)
		}
	}

	kind := "chat"
	switch f.Kind {
	case "system":
		kind = "system"
	case "super", "member":
		kind = "highlight"
	}

	var parts []Part
	if f.System != "" {
		parts = append(parts, Part{Type: "text", Text: f.System})
	}
	for _, p := range f.Parts {
		switch p.T {
		case "text":
			if p.V != "" {
				parts = append(parts, Part{Type: "text", Text: p.V})
			}
		case "emote":
			if strings.HasPrefix(p.URL, "https://") && p.Alt != "" {
				parts = append(parts, Part{Type: "emote", URL: p.URL, Alt: p.Alt})
			} else if p.Alt != "" {
				parts = append(parts, Part{Type: "text", Text: p.Alt})
			}
		}
	}

	at := time.Now()
	if f.TS != nil {
		at = time.UnixMilli(int64(*f.TS))
	}
	return Event{
		Kind: KindChat, Platform: f.Platform, At: at,
		MessageID: f.ID, User: u, Parts: parts, ChatKind: kind,
	}, true
}

// again reports whether an event has come before: from two sources on one
// channel, or a redelivery. Castwright's engine drops those itself.
func (m *feedMapper) again(s *StreamEvent) bool {
	if s.PlatformID == "" {
		return false
	}
	key := s.Platform + "\x00" + s.Kind + "\x00" + s.PlatformID
	if m.events[key] {
		return true
	}
	m.events[key] = true
	m.eventOrder = append(m.eventOrder, key)
	if len(m.eventOrder) > recentCap {
		delete(m.events, m.eventOrder[0])
		m.eventOrder = m.eventOrder[1:]
	}
	return false
}
