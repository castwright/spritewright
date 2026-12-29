// Package relay is the public half of the viewer panel. Viewers sign in here
// and press buttons; it passes each press to the streamer's own Spritewright,
// which connected out to it, and passes back the answer.
//
// It keeps nothing. Who's signed in is in their own cookie, and everything
// about avatars stays on the streamer's machine.
//
//	GET  /                        the front page
//	GET  /c/?channel=             to that channel's panel
//	GET  /art/{pack}/{file}       the built-in avatars on those
//	GET  /c/{channel}/            the panel
//	GET  /c/{channel}/api/panel   what it shows
//	POST /c/{channel}/api/panel   a button
//	GET  /c/{channel}/packs/…     avatar pictures
//	POST /c/{channel}/api/code    a code to sign in with from chat
//	GET  /c/{channel}/api/code    whether it's been typed
//	GET  /login?channel=          to Twitch
//	GET  /login/callback          and back
//	POST /logout
//	     /ext/…               the same panel for the Twitch extension
//	GET  /link/{channel}          a Spritewright connecting, with its key
//	GET  /healthz
package relay

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/panel"
	"github.com/coder/websocket"
)

const (
	answerWithin = 8 * time.Second
	sheetWithin  = 40 * time.Second // a big one, over an upload the stream's using
	maxFlights   = 256              // pictures wanted at once, across every channel
	atOnce       = 4                // and asked of one channel
	maxWaiting   = 64               // questions a channel can have open at once
	sheetFor     = 10 * time.Minute
	maxSheets    = 64 << 20 // bytes kept across every channel
)

// Server is a relay.
type Server struct {
	cfg      Config
	pages    fs.FS
	log      func(format string, args ...any)
	channels map[string]*channel
	onTwitch map[string]*channel // by Twitch user id, for the extension
	sheets   sheets
	names    names

	viewers *limiter // reading, by viewer
	presses *limiter // buttons, by viewer
	clients *limiter // signing in, by address
	unknown *limiter // logging a channel that isn't ours, by its Twitch id
	badKeys *limiter // connecting with the wrong key, by address
	codes   *limiter // chat codes, by address
	blocks  *limiter // and by /48 on IPv6, which one customer can have all of

	web                   *http.Client
	twitchAuth, twitchAPI string
	now                   func() time.Time
}

// New returns the relay for a loaded config, with the built overlay's pages.
func New(cfg Config, pages fs.FS, log func(string, ...any)) *Server {
	s := &Server{
		cfg: cfg, pages: pages, log: log, channels: map[string]*channel{}, onTwitch: map[string]*channel{},
		viewers: newLimiter(120, 500*time.Millisecond), // a first visit loads every picture
		presses: newLimiter(10, time.Second),
		clients: newLimiter(20, 3*time.Second),
		unknown: newLimiter(1, time.Hour),
		badKeys: newLimiter(10, 10*time.Second),
		codes:   newLimiter(10, 20*time.Second),
		blocks:  newLimiter(60, time.Second),
		web:     &http.Client{Timeout: 10 * time.Second},

		twitchAuth: "https://id.twitch.tv", twitchAPI: "https://api.twitch.tv",
		now: time.Now,
	}
	for _, c := range cfg.Channels {
		s.channels[c.ID] = &channel{id: c.ID, key: sha256.Sum256([]byte(c.key)), pictures: make(chan struct{}, atOnce)}
		if c.TwitchID != "" {
			s.onTwitch[c.TwitchID] = s.channels[c.ID]
		}
	}
	return s
}

// Handler serves the routes in the package doc.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok\n") })
	mux.HandleFunc("GET /{$}", s.frontPage)
	mux.HandleFunc("GET /assets/{file}", s.asset)
	mux.HandleFunc("GET /art/{pack}/{file}", art)
	mux.HandleFunc("GET /c", s.find)
	mux.HandleFunc("GET /c/{$}", s.find)
	mux.HandleFunc("GET /c/{channel}/{$}", s.panelPage)
	mux.HandleFunc("GET /c/{channel}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/c/"+url.PathEscape(r.PathValue("channel"))+"/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("GET /c/{channel}/assets/{file}", s.asset)
	mux.HandleFunc("GET /c/{channel}/api/panel", s.state(s.who))
	mux.HandleFunc("POST /c/{channel}/api/panel", ownPage(s.press(s.who)))
	mux.HandleFunc("POST /c/{channel}/api/code", s.newCode)
	mux.HandleFunc("GET /c/{channel}/api/code", s.typed)
	mux.HandleFunc("GET /c/{channel}/packs/{pack}/{file...}", s.sheet(s.who))
	mux.HandleFunc("GET /login", s.limited(s.login))
	mux.HandleFunc("GET /login/callback", s.limited(s.callback))
	mux.HandleFunc("POST /logout", ownPage(s.logout))
	if s.cfg.Twitch.extSecret != nil {
		mux.HandleFunc("GET /ext/api/panel", anyOrigin(s.state(s.whoOnTwitch)))
		mux.HandleFunc("POST /ext/api/panel", anyOrigin(s.press(s.whoOnTwitch)))
		mux.HandleFunc("GET /ext/packs/{pack}/{file...}", anyOrigin(s.sheet(s.whoOnTwitch)))
		mux.HandleFunc("OPTIONS /ext/", anyOrigin(preflight))
	}
	mux.HandleFunc("GET /link/{channel}", s.link)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		s.lost(w, http.StatusNotFound, "There's nothing at this address", "")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Security-Policy", "default-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) limited(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.clients.allow(s.client(r), s.now()) {
			w.Header().Set("Retry-After", "30")
			s.lost(w, http.StatusTooManyRequests, "That's a lot of tries. Wait half a minute.", "")
			return
		}
		next(w, r)
	}
}

// page is a line of plain text; none of it comes from a request.
func (s *Server) page(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, text+"\n")
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// problem is what the page shows in place of an answer.
type problem struct {
	Error  string `json:"error"`
	SignIn string `json:"sign_in,omitempty"` // where to go to sign in
	Share  bool   `json:"share,omitempty"`   // they can tell the Twitch extension who they are
}

func (s *Server) panelPage(w http.ResponseWriter, r *http.Request) {
	if s.channels[r.PathValue("channel")] == nil {
		s.lost(w, http.StatusNotFound, noPanel(r.PathValue("channel")), "")
		return
	}
	http.ServeFileFS(w, r, s.pages, "panel.html")
}

func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // the name has a hash of it
	name := "assets/" + r.PathValue("file")
	if _, err := fs.Stat(s.pages, name); err != nil {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	http.ServeFileFS(w, r, s.pages, name)
}

// finder is who, or whoOnTwitch.
type finder func(http.ResponseWriter, *http.Request, *limiter) (*channel, panel.Viewer, bool)

// who is the channel a request is for and the viewer it's from. When either's
// missing it has answered already.
func (s *Server) who(w http.ResponseWriter, r *http.Request, l *limiter) (*channel, panel.Viewer, bool) {
	ch := s.channels[r.PathValue("channel")]
	if ch == nil {
		reply(w, http.StatusNotFound, problem{Error: "There's no panel at that address."})
		return nil, panel.Viewer{}, false
	}
	v, ok := s.viewer(r, ch.id)
	if !ok {
		reply(w, http.StatusUnauthorized, problem{Error: "Sign in to change your avatar.", SignIn: "/login?channel=" + ch.id})
		return nil, v, false
	}
	if !l.allow(ch.id+" "+v.Platform+":"+v.ID, s.now()) {
		w.Header().Set("Retry-After", "5")
		reply(w, http.StatusTooManyRequests, problem{Error: "Slow down a little."})
		return nil, v, false
	}
	return ch, v, true
}

func (s *Server) state(who finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ch, v, ok := who(w, r, s.viewers)
		if !ok {
			return
		}
		got, ok := s.askFor(w, r, ch, panel.Request{Op: panel.OpState, Viewer: v})
		if ok {
			reply(w, http.StatusOK, got.State)
		}
	}
}

// ours reports whether a POST came from the relay's own page. Another site can't
// send the header without asking first, and nothing here says yes.
func ours(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	return r.Header.Get("X-Spritewright") == "1"
}

// ownPage turns away anything that isn't ours.
func ownPage(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ours(r) {
			reply(w, http.StatusForbidden, problem{Error: "Use the panel's own page."})
			return
		}
		next(w, r)
	}
}

func (s *Server) press(who finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ch, v, ok := who(w, r, s.presses)
		if !ok {
			return
		}
		var req struct {
			Command string `json:"command"`
			Arg     string `json:"arg"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
			reply(w, http.StatusBadRequest, problem{Error: "That isn't a panel request."})
			return
		}
		if len(req.Command) > 40 || len(req.Arg) > 200 {
			reply(w, http.StatusBadRequest, problem{Error: "That isn't a panel request."})
			return
		}
		if _, ok := s.askFor(w, r, ch, panel.Request{Op: panel.OpDo, Viewer: v, Command: req.Command, Arg: strings.TrimSpace(req.Arg)}); ok {
			reply(w, http.StatusOK, map[string]bool{"ok": true})
		}
	}
}

func (s *Server) sheet(who finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ch, _, ok := who(w, r, s.viewers)
		if !ok {
			return
		}
		pack, file := r.PathValue("pack"), r.PathValue("file")
		if len(pack) > 40 || len(file) > 255 {
			reply(w, http.StatusNotFound, problem{Error: "There's no such picture."})
			return
		}
		got, err := s.picture(r.Context(), ch, pack, file)
		if s.failed(w, got, err) {
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=600")
		_, _ = w.Write(got.Sheet)
	}
}

// picture is a sheet, kept from last time or asked for. Everyone who wants the
// same one while it's on its way shares the one request.
func (s *Server) picture(ctx context.Context, ch *channel, pack, file string) (panel.Reply, error) {
	key := ch.id + "\x00" + pack + "\x00" + file
	f, b := s.sheets.want(key, s.now(), func(f *flight) {
		defer s.sheets.landed(key, f)
		// Not the viewer's context: others may be waiting too.
		ctx, cancel := context.WithTimeout(context.Background(), sheetWithin)
		defer cancel()
		select {
		case ch.pictures <- struct{}{}:
			defer func() { <-ch.pictures }()
		case <-ctx.Done():
			f.err = ctx.Err()
			return
		}
		f.reply, f.err = ch.ask(ctx, panel.Request{Op: panel.OpSheet, Pack: pack, File: file})
		if f.err == nil && f.reply.Error == "" {
			if http.DetectContentType(f.reply.Sheet) != "image/png" {
				f.reply = panel.Reply{Error: "That isn't a picture."}
				return
			}
			s.sheets.put(key, f.reply.Sheet, s.now())
		}
	})
	if b != nil {
		return panel.Reply{Sheet: b}, nil
	}
	if f == nil {
		return panel.Reply{}, errBusy
	}
	select {
	case <-f.done:
		return f.reply, f.err
	case <-ctx.Done():
		return panel.Reply{}, ctx.Err()
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.signOut(w, r)
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}

// askFor puts req to the channel's Spritewright. When it can't, or the answer's
// no, it has told the viewer already.
func (s *Server) askFor(w http.ResponseWriter, r *http.Request, ch *channel, req panel.Request) (panel.Reply, bool) {
	got, err := s.answer(r, ch, req)
	return got, !s.failed(w, got, err)
}

func (s *Server) answer(r *http.Request, ch *channel, req panel.Request) (panel.Reply, error) {
	ctx, cancel := context.WithTimeout(r.Context(), answerWithin)
	defer cancel()
	return ch.ask(ctx, req)
}

// failed tells the viewer when there's no answer, or it's no.
func (s *Server) failed(w http.ResponseWriter, got panel.Reply, err error) bool {
	switch {
	case errors.Is(err, errAway):
		reply(w, http.StatusServiceUnavailable, problem{Error: "The stream's avatars are off right now."})
	case errors.Is(err, errTooLong):
		reply(w, http.StatusBadRequest, problem{Error: "That isn't a panel request."})
	case err != nil:
		reply(w, http.StatusGatewayTimeout, problem{Error: "The stream didn't answer. Try again."})
	case got.Error != "":
		reply(w, http.StatusConflict, problem{Error: got.Error})
	default:
		return false
	}
	return true
}

// channel is one streamer, and their Spritewright when it's connected.
type channel struct {
	id  string
	key [sha256.Size]byte

	pictures chan struct{} // a slot for each one being asked for

	mu      sync.Mutex
	conn    *websocket.Conn
	next    uint64
	waiting map[uint64]*question
}

// question is one the Spritewright hasn't finished answering.
type question struct {
	answer chan panel.Reply
	sheet  []byte // the parts so far
}

var (
	errAway = errors.New("not connected")
	errBusy = errors.New("too many questions open")

	errTooLong = errors.New("too long to pass on")
)

func (c *channel) ask(ctx context.Context, req panel.Request) (panel.Reply, error) {
	answer := make(chan panel.Reply, 1)
	c.mu.Lock()
	conn, waiting := c.conn, c.waiting
	if conn == nil {
		c.mu.Unlock()
		return panel.Reply{}, errAway
	}
	if len(waiting) >= maxWaiting {
		c.mu.Unlock()
		return panel.Reply{}, errBusy
	}
	c.next++
	req.ID = c.next
	waiting[req.ID] = &question{answer: answer}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(waiting, req.ID)
		c.mu.Unlock()
	}()

	b, err := json.Marshal(req)
	if err != nil {
		return panel.Reply{}, err
	}
	if len(b) > panel.MaxRequest { // it'd close the connection for everyone
		return panel.Reply{}, errTooLong
	}
	// Not ctx: cutting a write off half way closes the connection, and one
	// viewer closing a tab mustn't do that to everyone.
	out, cancel := context.WithTimeout(context.WithoutCancel(ctx), answerWithin)
	defer cancel()
	if err := conn.Write(out, websocket.MessageText, b); err != nil {
		return panel.Reply{}, errAway
	}
	select {
	case r, ok := <-answer:
		if !ok {
			return panel.Reply{}, errAway
		}
		return r, nil
	case <-ctx.Done():
		return panel.Reply{}, ctx.Err()
	}
}

// link is a Spritewright connecting. The newest one wins: after a dropped
// connection the old one can look alive for a while.
func (s *Server) link(w http.ResponseWriter, r *http.Request) {
	ch := s.channels[r.PathValue("channel")]
	key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	sum := sha256.Sum256([]byte(key))
	if ch == nil || subtle.ConstantTimeCompare(sum[:], ch.key[:]) != 1 {
		if !s.badKeys.allow(s.client(r), s.now()) {
			w.Header().Set("Retry-After", "60")
			s.page(w, http.StatusTooManyRequests, "That's a lot of tries. Wait a minute.")
			return
		}
		s.page(w, http.StatusUnauthorized, "No such channel and key.")
		return
	}
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		return
	}
	defer func() { _ = conn.CloseNow() }()
	conn.SetReadLimit(panel.MaxReply)

	waiting := map[uint64]*question{}
	ch.mu.Lock()
	old := ch.conn
	ch.conn, ch.waiting = conn, waiting
	ch.mu.Unlock()
	if old != nil {
		go func() { _ = old.Close(websocket.StatusPolicyViolation, "another one connected") }()
	}
	s.log("%s: connected", ch.id)
	defer func() {
		ch.mu.Lock()
		if ch.conn == conn {
			ch.conn = nil
		}
		for id, q := range waiting {
			close(q.answer)
			delete(waiting, id)
		}
		ch.mu.Unlock()
		s.log("%s: gone", ch.id)
	}()

	ctx, stop := context.WithCancel(context.WithoutCancel(r.Context()))
	defer stop()
	go panel.KeepAlive(ctx, conn)
	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var got panel.Reply
		if json.Unmarshal(b, &got) != nil {
			continue
		}
		ch.mu.Lock()
		if q := waiting[got.ID]; q != nil {
			q.sheet = append(q.sheet, got.Sheet...)
			if got.Sheet = q.sheet; !got.More || len(q.sheet) > panel.MaxSheet {
				q.answer <- got
				delete(waiting, got.ID)
			}
		}
		ch.mu.Unlock()
	}
}

// sheets keeps pictures for a while, so a hundred viewers opening the panel
// cost the streamer's upload one copy.
type sheets struct {
	mu      sync.Mutex
	size    int
	kept    map[string]keptSheet
	flights map[string]*flight
}

// flight is a picture being asked for. reply and err are set before done closes.
type flight struct {
	done  chan struct{}
	reply panel.Reply
	err   error
}

// want is the picture when it's kept, or the flight bringing it, started with
// fetch when there isn't one. Neither means too many are in the air.
func (s *sheets) want(key string, now time.Time, fetch func(*flight)) (*flight, []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.kept[key]; ok && now.Sub(k.at) < sheetFor {
		return nil, k.b
	}
	f := s.flights[key]
	if f == nil {
		if len(s.flights) >= maxFlights {
			return nil, nil
		}
		if s.flights == nil {
			s.flights = map[string]*flight{}
		}
		f = &flight{done: make(chan struct{})}
		s.flights[key] = f
		go fetch(f)
	}
	return f, nil
}

func (s *sheets) landed(key string, f *flight) {
	s.mu.Lock()
	delete(s.flights, key)
	s.mu.Unlock()
	close(f.done)
}

type keptSheet struct {
	b  []byte
	at time.Time
}

func (s *sheets) put(key string, b []byte, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil || s.size+len(b) > maxSheets {
		s.kept, s.size = map[string]keptSheet{}, 0
	}
	s.size += len(b) - len(s.kept[key].b)
	s.kept[key] = keptSheet{b: b, at: now}
}
