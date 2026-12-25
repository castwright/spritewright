package settings

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/emotes"
)

// Service serves the settings API: read them, save them (they apply at
// once), and send test events. Writes only come from this machine, from
// pages this server served.
type Service struct {
	Path string // config.json

	// Check says why valid settings still can't work here, such as a token file
	// that isn't there. Settings it refuses are neither saved nor applied.
	Check func(Settings) error
	// Apply puts settings into effect. It's called with the lock held, after
	// they've been validated and saved.
	Apply func(Settings) error
	// Test sends a fake chat line or stream event: chat, follow, sub, cheer,
	// raid or redemption.
	Test func(kind string) error
	// TestEmotes plays an emote effect on the /emotes page.
	TestEmotes func(emotes.Request) error
	// SourceNote says when flags or the engine decide the source, so the page
	// can say the source settings don't apply; "" when they do.
	SourceNote string
	// Questwright says how reading heroes is going; "" for nothing to say.
	Questwright func() string
	// Panel says how the viewer panel's relay is going; "" for nothing to say.
	Panel func() string
	// Packs is the loaded sprite packs that can be turned on for viewers.
	Packs func() []Pack

	mu      sync.Mutex
	current Settings
}

// NewService serves s, saved at path.
func NewService(path string, s Settings) *Service {
	return &Service{Path: path, current: s}
}

// Current is the settings in effect.
func (sv *Service) Current() Settings {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	return sv.current
}

// TestKinds are what Test accepts.
var TestKinds = []string{"chat", "follow", "sub", "cheer", "raid", "redemption"}

// Pack is a sprite pack the settings page offers.
type Pack struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type view struct {
	Settings     Settings `json:"settings"`
	Effects      []string `json:"effects"`
	Events       []string `json:"events"`
	Levels       []string `json:"levels"`
	Tests        []string `json:"tests"`
	EmotePresets []string `json:"emote_presets"`
	Packs        []Pack   `json:"packs"`
	SourceNote   string   `json:"source_note,omitempty"`

	// The token itself never leaves; this says whether there is one.
	QuestwrightToken  bool   `json:"questwright_token_set"`
	QuestwrightStatus string `json:"questwright_status,omitempty"`
	PanelKey          bool   `json:"panel_key_set"` // the same for the panel's key
	PanelStatus       string `json:"panel_status,omitempty"`
}

// Register adds the API to mux.
func (sv *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", sv.get)
	mux.Handle("PUT /api/settings", gate(http.HandlerFunc(sv.put)))
	mux.Handle("POST /api/test", gate(http.HandlerFunc(sv.test)))
	mux.Handle("POST /api/test/emotes", gate(http.HandlerFunc(sv.testEmotes)))
}

func (sv *Service) view() view {
	effects := slices.Sorted(mapKeys(avatars.DefaultEffects))
	events := slices.Sorted(mapKeys(avatars.DefaultEventEffects))
	s := sv.Current()
	hasToken, status := s.Questwright.Token != "", ""
	s.Questwright.Token = ""
	if sv.Questwright != nil {
		status = sv.Questwright()
	}
	hasKey, panelStatus := s.Panel.Key != "", ""
	s.Panel.Key = ""
	if sv.Panel != nil {
		panelStatus = sv.Panel()
	}
	packs := []Pack{}
	if sv.Packs != nil {
		packs = append(packs, sv.Packs()...)
	}
	return view{
		Settings: s, Effects: effects, Events: events,
		Levels: []string{"everyone", "subscriber", "vip", "moderator", "broadcaster"},
		Tests:  TestKinds, EmotePresets: emotes.Presets, Packs: packs, SourceNote: sv.SourceNote,
		QuestwrightToken: hasToken, QuestwrightStatus: status,
		PanelKey: hasKey, PanelStatus: panelStatus,
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (sv *Service) get(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, sv.view())
}

func (sv *Service) put(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []string{err.Error()}})
		return
	}
	var s Settings
	if err := Decode(b, &s); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []string{err.Error()}})
		return
	}
	sv.mu.Lock()
	defer sv.mu.Unlock()
	// The page can't send back a token it never got, so blank keeps the saved
	// one — for the same world only, or a new address could collect it.
	switch q, old := &s.Questwright, sv.current.Questwright; {
	case q.URL == "":
		q.Token = ""
	case q.Token == "" && q.URL == old.URL:
		q.Token = old.Token
	}
	switch p, old := &s.Panel, sv.current.Panel; {
	case p.URL == "":
		p.Key = ""
	case p.Key == "" && p.URL == old.URL:
		p.Key = old.Key
	}
	if errs := s.Validate(); len(errs) > 0 {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": errs})
		return
	}
	if sv.Check != nil {
		if err := sv.Check(s); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"errors": []string{err.Error()}})
			return
		}
	}
	if err := Save(sv.Path, s); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"errors": []string{"saving: " + err.Error()}})
		return
	}
	sv.current = s
	if sv.Apply != nil {
		if err := sv.Apply(s); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"errors": []string{"applying: " + err.Error()}})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (sv *Service) test(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind string `json:"kind"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil || !slices.Contains(TestKinds, req.Kind) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []string{"kind must be one of " + strings.Join(TestKinds, ", ")}})
		return
	}
	if sv.Test == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"errors": []string{"tests aren't wired"}})
		return
	}
	if err := sv.Test(req.Kind); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"errors": []string{err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (sv *Service) testEmotes(w http.ResponseWriter, r *http.Request) {
	var req emotes.Request
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"errors": []string{err.Error()}})
		return
	}
	if sv.TestEmotes == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"errors": []string{"tests aren't wired"}})
		return
	}
	if err := sv.TestEmotes(req); err != nil {
		code := http.StatusBadRequest
		if errors.Is(err, emotes.ErrNoPage) {
			code = http.StatusConflict
		}
		writeJSON(w, code, map[string]any{"errors": []string{err.Error()}})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Gate is gate, for other things only the streamer may do.
func Gate(next http.Handler) http.Handler { return gate(next) }

// gate lets a request change things only when it comes from this machine,
// names this server by a loopback host (which stops DNS rebinding), comes
// from a page this server served, and carries the header the settings page
// sends (which a cross-site form can't).
func gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if why := refuse(r); why != "" {
			writeJSON(w, http.StatusForbidden, map[string]any{"errors": []string{why}})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func refuse(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return "settings change only from this machine"
	}
	if r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
		return "settings don't change through a proxy"
	}
	if !loopbackHost(r.Host) {
		return "open the settings page at 127.0.0.1 or localhost"
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil || u.Host != r.Host {
			return "settings change only from the settings page"
		}
	}
	if s := r.Header.Get("Sec-Fetch-Site"); s != "" && s != "same-origin" {
		return "settings change only from the settings page"
	}
	if r.Header.Get("X-Spritewright") != "1" {
		return "settings change only from the settings page"
	}
	return ""
}

func loopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
