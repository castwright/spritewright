package panel

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
)

// What a relay can ask for over the link.
const (
	OpState = "state" // the panel as Viewer sees it
	OpDo    = "do"    // run Command with Arg for Viewer
	OpSheet = "sheet" // the picture File in Pack
	OpCode  = "code"  // a code for someone to type in chat
	OpWho   = "who"   // who typed the one Key came with
)

// Request is a relay asking, on behalf of a viewer it has signed in, or one
// who's signing in from chat.
type Request struct {
	ID      uint64 `json:"id"`
	Op      string `json:"op"`
	Viewer  Viewer `json:"viewer"`
	Command string `json:"command,omitempty"`
	Arg     string `json:"arg,omitempty"`
	Pack    string `json:"pack,omitempty"`
	File    string `json:"file,omitempty"`
	Key     string `json:"key,omitempty"`
}

// Reply answers the Request with the same ID.
type Reply struct {
	ID    uint64          `json:"id"`
	Error string          `json:"error,omitempty"` // in words, for the viewer
	State json.RawMessage `json:"state,omitempty"`
	Sheet []byte          `json:"sheet,omitempty"` // part of a PNG
	Code  *Code           `json:"code,omitempty"`
	Who   *Viewer         `json:"who,omitempty"`  // unset while nobody's typed it
	More  bool            `json:"more,omitempty"` // the next part follows, under the same ID
}

// Limits both ends have to agree on. Going over one closes the connection, for
// every viewer, so whoever's sending has to check first.
const (
	MaxRequest = 16 << 10
	MaxReply   = 1 << 20
	MaxSheet   = 2 << 20
)

const (
	sheetPart = 32 << 10 // small enough that pings and other answers get in between
	atOnce    = 128      // requests being answered; more than a relay has open at once
	writeWait = 20 * time.Second
	pingEvery = 25 * time.Second
	pingWait  = 15 * time.Second
)

const (
	maxID   = 64 // of a viewer's id
	maxName = 40
)

var errReplaced = errors.New("another Spritewright connected with the same key, so this one stopped. Restart it to take the panel back")

// platforms are where a relay can say a viewer is from: the ones chat has. The
// test viewer and heroes aren't people who sign in.
var platforms = []string{"twitch", "youtube", "kick"}

// Address is a panel's public address, like https://avatars.example.com/c/me,
// and the channel's key.
type Address struct{ URL, Key string }

// linkURL is where on the relay Spritewright connects for address a.
func linkURL(address string) (string, error) {
	u, err := url.Parse(strings.TrimRight(address, "/"))
	if err != nil {
		return "", errors.New("it isn't a web address")
	}
	base, channel, ok := strings.Cut(u.Path, "/c/")
	if !ok || channel == "" || strings.Contains(channel, "/") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("use the panel's address, like https://avatars.example.com/c/yourchannel")
	}
	switch {
	case u.Scheme == "https":
	case u.Scheme == "http" && loopback(u.Hostname()):
	default: // the key would cross the network for anyone to read
		return "", errors.New("it has to start with https://")
	}
	u.Path = base + "/link/" + channel
	return u.String(), nil
}

func loopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// CheckAddress says what's wrong with a, nil for nothing. None at all is fine:
// the panel's off.
func CheckAddress(a Address) error {
	if a.URL == "" {
		return nil
	}
	if _, err := linkURL(a.URL); err != nil {
		return err
	}
	if a.Key == "" {
		return errors.New("enter the channel key from the relay")
	}
	if strings.ContainsFunc(a.Key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return errors.New("the key can't have spaces or special characters in it")
	}
	return nil
}

// Link keeps a connection open to a relay and answers what it asks. Spritewright
// does the connecting, so nothing at the streamer's end has to be reachable.
type Link struct {
	Service *Service
	Log     func(format string, args ...any)

	retry time.Duration // tests shorten it

	mu      sync.Mutex
	address Address
	status  string
	changed chan struct{}
}

// NewLink returns a link to a, which may be empty.
func NewLink(s *Service, a Address, log func(string, ...any)) *Link {
	return &Link{Service: s, Log: log, retry: 2 * time.Second, address: a, changed: make(chan struct{}, 1)}
}

// Set changes the relay. It never blocks.
func (l *Link) Set(a Address) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a == l.address {
		return
	}
	l.address, l.status = a, ""
	select {
	case l.changed <- struct{}{}:
	default:
	}
}

// Status is how it's going, for the settings page; "" when it's off.
func (l *Link) Status() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

// report sets the status, and logs it when it's news.
func (l *Link) report(a Address, status string) {
	l.mu.Lock()
	news := a == l.address && status != l.status
	if news {
		l.status = status
	}
	l.mu.Unlock()
	if news && l.Log != nil {
		l.Log("viewer panel: %s", status)
	}
}

// Run stays connected until ctx ends.
func (l *Link) Run(ctx context.Context) {
	for ctx.Err() == nil {
		l.mu.Lock()
		a := l.address
		l.mu.Unlock()

		one, stop := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			if a.URL != "" {
				l.keep(one, a)
			}
		}()
		select {
		case <-ctx.Done():
		case <-l.changed:
		}
		stop()
		<-done
	}
}

// keep reconnects to a until ctx ends.
func (l *Link) keep(ctx context.Context, a Address) {
	for wait := l.retry; ctx.Err() == nil; {
		start := time.Now()
		err := l.once(ctx, a)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errReplaced) { // trying again would only throw the other one off
			l.report(a, "off: "+err.Error())
			return
		}
		l.report(a, fmt.Sprintf("not connected: %v. Trying again; chat commands still work", err))
		if time.Since(start) > time.Minute {
			wait = l.retry
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
		wait = min(2*wait, 30*time.Second)
	}
}

func (l *Link) once(ctx context.Context, a Address) error {
	at, err := linkURL(a.URL)
	if err != nil {
		return err
	}
	dial, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, res, err := websocket.Dial(dial, at, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + a.Key}},
		// One viewer's panel is nearly the same JSON as the next one's. Keeping
		// the window between messages makes the repeats almost free, on an
		// upload the stream needs.
		CompressionMode: websocket.CompressionContextTakeover,
		// A redirect would take the key along.
		HTTPClient: &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	})
	if err != nil {
		switch {
		case res == nil:
			return errors.New("the relay can't be reached")
		case res.StatusCode == http.StatusUnauthorized:
			return errors.New("the relay doesn't know this channel and key")
		}
		return fmt.Errorf("the relay answered %d", res.StatusCode)
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(MaxRequest)
	l.report(a, "connected. Viewers can open "+a.URL)

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go KeepAlive(ctx, conn)
	out := &sender{conn: conn}
	slots := make(chan struct{}, atOnce)
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			if websocket.CloseStatus(err) == websocket.StatusPolicyViolation {
				return errReplaced
			}
			return errors.New("the connection dropped")
		}
		var req Request
		if json.Unmarshal(b, &req) != nil {
			continue
		}
		select {
		case slots <- struct{}{}:
		default: // Reading has to go on, or pings go unanswered. The relay gives up on this one.
			continue
		}
		go func() {
			defer func() { <-slots }()
			out.send(ctx, l.Service.Answer(ctx, req))
		}()
	}
}

// sender writes answers one message at a time. A big picture goes in parts, one
// picture at a time, so it doesn't hold up anyone's button.
type sender struct {
	conn     *websocket.Conn
	pictures sync.Mutex
	writing  sync.Mutex
}

func (s *sender) send(ctx context.Context, r Reply) {
	if len(r.Sheet) <= sheetPart {
		s.write(ctx, r)
		return
	}
	s.pictures.Lock()
	defer s.pictures.Unlock()
	for rest := r.Sheet; len(rest) > 0; {
		n := min(len(rest), sheetPart)
		part := Reply{ID: r.ID, Sheet: rest[:n], More: n < len(rest)}
		if rest = rest[n:]; !s.write(ctx, part) {
			return
		}
	}
}

// write reports whether r went out. Its time starts once it's r's turn.
func (s *sender) write(ctx context.Context, r Reply) bool {
	b, err := json.Marshal(r)
	if err != nil || len(b) > MaxReply {
		b, _ = json.Marshal(Reply{ID: r.ID, Error: "There's too much here to show. The streamer can turn some sprite packs off."})
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	w, cancel := context.WithTimeout(ctx, writeWait)
	defer cancel()
	return s.conn.Write(w, websocket.MessageText, b) == nil
}

// KeepAlive pings conn until ctx ends, and closes it when nobody answers. A
// proxy drops a quiet connection, and a dead one can look open for minutes.
func KeepAlive(ctx context.Context, conn *websocket.Conn) {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			p, cancel := context.WithTimeout(ctx, pingWait)
			err := conn.Ping(p)
			cancel()
			if err != nil {
				_ = conn.CloseNow()
				return
			}
		}
	}
}

// Answer does what a relay asked.
func (s *Service) Answer(ctx context.Context, req Request) Reply {
	r := Reply{ID: req.ID}
	switch req.Op {
	case OpCode:
		r.Code, r.Error = s.open()
		return r
	case OpWho:
		if s.Codes != nil {
			if who, ok := s.Codes.Collect(req.Key); ok {
				r.Who = who
				return r
			}
		}
		r.Error = "That code ran out. Get a new one."
		return r
	case OpSheet:
		var ok bool
		if r.Sheet, ok = s.sheet(req.Pack, req.File); !ok {
			r.Error = "There's no such picture."
		}
		return r
	}
	v, ok := req.Viewer.Check()
	if !ok {
		r.Error = "Sign in again."
		return r
	}
	switch req.Op {
	case OpState:
		r.State, _ = json.Marshal(s.State(v))
	case OpDo:
		r.Error = Say(s.Do(ctx, v, req.Command, req.Arg))
	default:
		r.Error = "This Spritewright is too old for that. The streamer can update it."
	}
	return r
}

// Check is v with its name tidied, and whether it's someone who could be
// signed in.
func (v Viewer) Check() (Viewer, bool) {
	if !slices.Contains(platforms, v.Platform) || v.ID == "" || len(v.ID) > maxID {
		return Viewer{}, false
	}
	v.Name = clip(cmp.Or(v.Name, v.ID), maxName)
	return v, true
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// sheet is a picture a viewer could be wearing: only from the packs that are
// on, and the questwright looks.
func (s *Service) sheet(id, file string) ([]byte, bool) {
	packs := s.Packs()
	if p := s.heroes(); p != nil {
		packs = append(slices.Clone(packs), p)
	}
	for _, p := range packs {
		if p.ID != id {
			continue
		}
		if !p.HasSheet(file) {
			return nil, false
		}
		info, err := fs.Stat(p.Files, file)
		if err != nil || info.Size() > MaxSheet {
			return nil, false
		}
		b, err := fs.ReadFile(p.Files, file)
		return b, err == nil
	}
	return nil, false
}
