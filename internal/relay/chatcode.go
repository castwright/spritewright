package relay

import (
	"net/http"
	"time"

	"github.com/castwright/spritewright/internal/panel"
)

// Signing in from chat, for platforms with no sign-in here. Spritewright hands
// out a code and hears who types it. The streamer's own machine is saying who
// that was, so the sign-in's good for that streamer's panel and no other.

// waiting is what the page shows until the code's been typed.
type waiting struct {
	SignedIn bool   `json:"signed_in"`
	Type     string `json:"type,omitempty"`
	Level    string `json:"level,omitempty"`
	For      int64  `json:"for,omitempty"` // seconds left
}

func (s *Server) waiting(c chatCode) waiting {
	return waiting{Type: c.Type, Level: c.Level, For: c.Expires - s.now().Unix()}
}

// openCode is the code this browser was given for channel, if it's still good.
func (s *Server) openCode(r *http.Request, channel string) (chatCode, bool) {
	name := codeCookie + channel
	var code chatCode
	c, err := r.Cookie(name)
	if err != nil || !s.open(name, c.Value, &code) || s.now().Unix() >= code.Expires {
		return chatCode{}, false
	}
	return code, true
}

// newCode asks the channel's Spritewright for a code to show.
func (s *Server) newCode(w http.ResponseWriter, r *http.Request) {
	ch := s.channels[r.PathValue("channel")]
	if !ours(r) {
		reply(w, http.StatusForbidden, problem{Error: "Use the panel's own page."})
		return
	}
	if ch == nil {
		reply(w, http.StatusNotFound, problem{Error: "There's no panel at that address."})
		return
	}
	if from := s.client(r); !s.codes.allow(from, s.now()) || !s.blocks.allow(block(from), s.now()) {
		w.Header().Set("Retry-After", "20")
		reply(w, http.StatusTooManyRequests, problem{Error: "That's a lot of codes. Wait half a minute."})
		return
	}
	// Another tab's code does for this one too, unless it's as good as gone.
	if code, ok := s.openCode(r, ch.id); ok && code.Expires-s.now().Unix() > 60 {
		if got, err := s.answer(r, ch, panel.Request{Op: panel.OpWho, Key: code.Key}); err == nil && got.Error == "" && got.Who == nil {
			reply(w, http.StatusOK, s.waiting(code))
			return
		}
	}
	// The viewer's nobody. A Spritewright from before there were codes looks at
	// that first, and with it filled in goes on to say it's too old.
	got, ok := s.askFor(w, r, ch, panel.Request{Op: panel.OpCode, Viewer: panel.Viewer{Platform: "twitch", ID: "-"}})
	if !ok {
		return
	}
	c := got.Code
	if c == nil || c.For <= 0 || c.For > int(signInFor/time.Second) || len(c.Key) > 64 || len(c.Type) > 100 || len(c.Level) > 20 {
		reply(w, http.StatusBadGateway, problem{Error: "The stream didn't send a code. Try again."})
		return
	}
	age := time.Duration(c.For) * time.Second
	code := chatCode{Type: c.Type, Level: c.Level, Key: c.Key, Expires: s.now().Add(age).Unix()}
	s.setCookie(w, codeCookie+ch.id, s.seal(codeCookie+ch.id, code), age)
	reply(w, http.StatusOK, s.waiting(code))
}

// typed signs the viewer in once their code's been typed.
func (s *Server) typed(w http.ResponseWriter, r *http.Request) {
	if !ours(r) {
		reply(w, http.StatusForbidden, problem{Error: "Use the panel's own page."})
		return
	}
	ch := s.channels[r.PathValue("channel")]
	if ch == nil {
		reply(w, http.StatusNotFound, problem{Error: "There's no panel at that address."})
		return
	}
	code, ok := s.openCode(r, ch.id)
	if !ok {
		reply(w, http.StatusGone, problem{Error: "That code ran out. Get a new one."})
		return
	}
	if !s.viewers.allow("code "+code.Key, s.now()) {
		w.Header().Set("Retry-After", "5")
		reply(w, http.StatusTooManyRequests, problem{Error: "Slow down a little."})
		return
	}
	got, err := s.answer(r, ch, panel.Request{Op: panel.OpWho, Key: code.Key})
	if err == nil && got.Error != "" { // it's restarted, and forgotten it
		s.setCookie(w, codeCookie+ch.id, "", 0)
		reply(w, http.StatusGone, problem{Error: got.Error})
		return
	}
	if s.failed(w, got, err) {
		return
	}
	if got.Who == nil {
		reply(w, http.StatusOK, s.waiting(code))
		return
	}
	v, ok := got.Who.Check()
	if !ok {
		reply(w, http.StatusBadGateway, problem{Error: "The stream didn't say who you are. Try again."})
		return
	}
	s.setCookie(w, codeCookie+ch.id, "", 0)
	name := chatCookie + ch.id
	s.setCookie(w, name, s.seal(name, session{Viewer: v, Expires: s.now().Add(sessionFor).Unix()}), sessionFor)
	reply(w, http.StatusOK, waiting{SignedIn: true})
}
