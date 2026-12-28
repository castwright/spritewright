package relay

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/panel"
)

// The Twitch extension is the same panel in Twitch's frame. Nobody signs in
// there: Twitch gives the page a token it has signed, saying which channel it's
// on and, once the viewer agrees, who they are.
//
//	GET  /ext/api/panel   as under /c/{channel}, for the token's channel
//	POST /ext/api/panel
//	GET  /ext/packs/…
//
// The token goes in a header the page has to add itself. No browser sends it
// for another site, so any origin may ask.

const (
	nameFor  = time.Hour // a rename takes this long to reach the panel
	maxNames = 20_000
)

// extToken is what's in Twitch's token that matters here.
type extToken struct {
	Expires int64  `json:"exp"`
	Channel string `json:"channel_id"`
	Role    string `json:"role"`
	Opaque  string `json:"opaque_user_id"` // A… for someone who isn't logged in
	User    string `json:"user_id"`        // empty until they share it
}

// openToken checks a token's signature and time.
func openToken(token string, secret []byte, now time.Time) (extToken, bool) {
	var got extToken
	signed, sig, ok := cutLast(token, ".")
	if !ok {
		return got, false
	}
	head, body, ok := strings.Cut(signed, ".")
	if !ok || strings.Contains(body, ".") {
		return got, false
	}
	var how struct {
		Alg string `json:"alg"`
	}
	if !part(head, &how) || how.Alg != "HS256" {
		return got, false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(signed))
	given, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(given, mac.Sum(nil)) {
		return got, false
	}
	// "external" is for tokens an extension's own server makes, not a viewer's.
	if !part(body, &got) || now.Unix() >= got.Expires || got.Role == "external" {
		return extToken{}, false
	}
	return got, true
}

func cutLast(s, sep string) (before, after string, ok bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

func part(s string, into any) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && json.Unmarshal(b, into) == nil
}

// anyOrigin lets the page read the answers from Twitch's frame.
func anyOrigin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		next(w, r)
	}
}

func preflight(w http.ResponseWriter, _ *http.Request) {
	h := w.Header()
	h.Set("Access-Control-Allow-Methods", "GET, POST")
	h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Spritewright")
	h.Set("Access-Control-Max-Age", "7200")
	w.WriteHeader(http.StatusNoContent)
}

// whoOnTwitch is who for a request from the extension.
func (s *Server) whoOnTwitch(w http.ResponseWriter, r *http.Request, l *limiter) (*channel, panel.Viewer, bool) {
	no := func(status int, p problem) (*channel, panel.Viewer, bool) {
		reply(w, status, p)
		return nil, panel.Viewer{}, false
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	got, ok := openToken(token, s.cfg.Twitch.extSecret, s.now())
	if !ok {
		return no(http.StatusUnauthorized, problem{Error: "Twitch didn't say who you are. Reload the page."})
	}
	ch := s.onTwitch[got.Channel]
	if ch == nil {
		// How a streamer finds out their number. It's Twitch's word, so it's safe to print.
		if s.unknown.allow(got.Channel, s.now()) {
			s.log("extension: opened on Twitch channel %q, and no channel here has that twitch_id", got.Channel)
		}
		return no(http.StatusNotFound, problem{Error: "This channel's avatars aren't set up here yet."})
	}
	if got.User == "" {
		if !strings.HasPrefix(got.Opaque, "U") {
			return no(http.StatusUnauthorized, problem{Error: "Log in to Twitch to change your avatar."})
		}
		return no(http.StatusUnauthorized, problem{Error: "Your avatar goes by your Twitch name, so this needs to know it.", Share: true})
	}
	if !l.allow(ch.id+" twitch#"+got.User, s.now()) {
		w.Header().Set("Retry-After", "5")
		return no(http.StatusTooManyRequests, problem{Error: "Slow down a little."})
	}
	v, err := s.named(r.Context(), got.User)
	if err != nil {
		s.log("extension: who a viewer is: %v", err)
		return no(http.StatusBadGateway, problem{Error: "Twitch didn't say who you are. Try again."})
	}
	return ch, v, true
}

// names remembers the logins behind Twitch's user ids, and the relay's own
// token for asking.
type names struct {
	mu    sync.Mutex
	known map[string]knownName
	token string
}

type knownName struct {
	v  panel.Viewer
	at time.Time
}

// named is the viewer with a Twitch user id. The token only has the number, and
// chat knows them by login.
func (s *Server) named(ctx context.Context, id string) (panel.Viewer, error) {
	s.names.mu.Lock()
	k, ok := s.names.known[id]
	token := s.names.token
	s.names.mu.Unlock()
	if ok && s.now().Sub(k.at) < nameFor {
		return k.v, nil
	}
	ctx, cancel := context.WithTimeout(ctx, answerWithin)
	defer cancel()
	err := errToken
	var v panel.Viewer
	if token != "" {
		v, err = s.lookUp(ctx, token, url.Values{"id": {id}})
	}
	if errors.Is(err, errToken) { // there wasn't one, or it's run out
		if token, err = s.ownToken(ctx); err != nil {
			return v, err
		}
		v, err = s.lookUp(ctx, token, url.Values{"id": {id}})
	}
	if err != nil {
		return v, err
	}
	s.names.mu.Lock()
	defer s.names.mu.Unlock()
	if s.names.known == nil || len(s.names.known) >= maxNames {
		s.names.known = map[string]knownName{}
	}
	s.names.known[id] = knownName{v: v, at: s.now()}
	return v, nil
}

// ownToken gets the relay a token of its own, which can only read what's public.
func (s *Server) ownToken(ctx context.Context) (string, error) {
	token, err := s.token(ctx, url.Values{"grant_type": {"client_credentials"}})
	if err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	s.names.mu.Lock()
	s.names.token = token
	s.names.mu.Unlock()
	return token, nil
}
