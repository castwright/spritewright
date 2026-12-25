package relay

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/castwright/spritewright/internal/panel"
)

// A sign-in is a signed cookie and nothing else. The relay keeps no accounts:
// lose the cookie, or change the key, and there's no trace of anyone.
const (
	sessionCookie = "sw_session"
	stateCookie   = "sw_signin"
	// These two are one per channel, with its id on the end.
	chatCookie = "sw_chat_" // a sign-in from its chat
	codeCookie = "sw_code_" // a code waiting to be typed there
	sessionFor = 7 * 24 * time.Hour
	signInFor  = 10 * time.Minute
)

type session struct {
	Viewer  panel.Viewer `json:"v"`
	Expires int64        `json:"e"`
}

// chatCode is a code someone's been shown, and what collects it once it's typed.
type chatCode struct {
	Type    string `json:"t"`
	Level   string `json:"l,omitempty"`
	Key     string `json:"k"`
	Expires int64  `json:"e"`
}

// signIn is one trip to Twitch and back.
type signIn struct {
	State   string `json:"s"`
	Next    string `json:"n"`
	Expires int64  `json:"e"`
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // it never fails; it crashes the program instead
	return base64.RawURLEncoding.EncodeToString(b)
}

// mac signs payload for one use, so a cookie of one kind can't pass as another.
func (s *Server) mac(use, payload string) []byte {
	h := hmac.New(sha256.New, s.cfg.sessionKey)
	h.Write([]byte(use + "\x00" + payload))
	return h.Sum(nil)
}

func (s *Server) seal(use string, v any) string {
	b, _ := json.Marshal(v)
	p := base64.RawURLEncoding.EncodeToString(b)
	return p + "." + base64.RawURLEncoding.EncodeToString(s.mac(use, p))
}

func (s *Server) open(use, sealed string, v any) bool {
	p, sig, ok := strings.Cut(sealed, ".")
	if !ok {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.mac(use, p)) {
		return false
	}
	b, err := base64.RawURLEncoding.DecodeString(p)
	return err == nil && json.Unmarshal(b, v) == nil
}

func (s *Server) setCookie(w http.ResponseWriter, name, value string, age time.Duration) {
	c := &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: int(age.Seconds()),
		HttpOnly: true, Secure: strings.HasPrefix(s.cfg.PublicURL, "https://"), SameSite: http.SameSiteLaxMode,
	}
	if value == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// viewer is who's signed in, as far as channel goes. A sign-in from its own
// chat comes first; one through Twitch is good for every channel.
func (s *Server) viewer(r *http.Request, channel string) (panel.Viewer, bool) {
	for _, name := range []string{chatCookie + channel, sessionCookie} {
		c, err := r.Cookie(name)
		if err != nil {
			continue
		}
		// The name's in the signature, so one channel's is no use at another.
		var got session
		if s.open(name, c.Value, &got) && s.now().Unix() <= got.Expires {
			return got.Viewer, true
		}
	}
	return panel.Viewer{}, false
}

// signOut forgets every sign-in the browser has here.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	s.setCookie(w, sessionCookie, "", 0)
	for _, c := range r.Cookies() {
		if id, ok := strings.CutPrefix(c.Name, chatCookie); ok && s.channels[id] != nil {
			s.setCookie(w, c.Name, "", 0)
		}
	}
}
