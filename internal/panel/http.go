package panel

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

// view is the API's answer to a GET.
type view struct {
	State
	// Viewers is who the page can act as. Only this machine's own page gets it;
	// a viewer's page has whoever signed in.
	Viewers []Viewer `json:"viewers"`
	As      Viewer   `json:"as"`
}

// tryViewer is who the page acts as before chat has brought anyone on.
var tryViewer = Viewer{Platform: "test", ID: "panel", Name: "Panel test"}

// Register adds the streamer's own copy of the panel to mux: it acts as anyone
// on screen, so gate has to keep out everything but this machine's own pages.
func (s *Service) Register(mux *http.ServeMux, gate func(http.Handler) http.Handler) {
	mux.Handle("GET /api/panel", gate(http.HandlerFunc(s.get)))
	mux.Handle("POST /api/panel", gate(http.HandlerFunc(s.post)))
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// as is the viewer with key platform:id, or the test one.
func (s *Service) as(key string) Viewer {
	for _, v := range s.OnScreen() {
		if string(v.key()) == key {
			return v
		}
	}
	return tryViewer
}

func (s *Service) get(w http.ResponseWriter, r *http.Request) {
	as := s.as(r.URL.Query().Get("as"))
	viewers := []Viewer{tryViewer}
	for _, v := range s.OnScreen() {
		if v.key() != tryViewer.key() {
			viewers = append(viewers, v)
		}
	}
	reply(w, http.StatusOK, view{State: s.State(as), Viewers: viewers, As: as})
}

func (s *Service) post(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Command string `json:"command"`
		Arg     string `json:"arg"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "that isn't a panel request"})
		return
	}
	as := s.as(r.URL.Query().Get("as"))
	if why := s.Do(r.Context(), as, req.Command, strings.TrimSpace(req.Arg)); why != "" {
		reply(w, http.StatusConflict, map[string]string{"error": Say(why)})
		return
	}
	reply(w, http.StatusOK, map[string]bool{"ok": true})
}
