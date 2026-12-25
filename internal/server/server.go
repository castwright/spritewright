// Package server serves the overlay pages and their websockets.
package server

import (
	"io/fs"
	"net/http"
)

// notBuilt is what "/" returns when the binary was built without the overlay.
const notBuilt = "spritewright: overlay not built — run `make overlay`, then rebuild\n"

// New returns the HTTP handler for the overlay page in pages, with the
// overlay socket at /ws when hub isn't nil.
func New(pages fs.FS, hub *Hub) http.Handler {
	mux := http.NewServeMux()
	if hub != nil {
		mux.Handle("GET /ws", hub)
	}
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})

	files := http.FileServerFS(pages)
	_, err := fs.Stat(pages, "index.html")
	built := err == nil
	// /emotes and /overlay have no trailing slash, so the pages' relative URLs
	// still work. /overlay is the avatar page under the name Castwright's
	// plugin://spritewright/overlay turns into; / stays for OBS and old scenes.
	page := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !built {
				http.Error(w, notBuilt, http.StatusServiceUnavailable)
				return
			}
			http.ServeFileFS(w, r, pages, name)
		}
	}
	mux.HandleFunc("GET /emotes", page("emotes.html"))
	mux.HandleFunc("GET /overlay", page("index.html"))
	mux.HandleFunc("GET /panel", page("panel.html"))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if !built {
			http.Error(w, notBuilt, http.StatusServiceUnavailable)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}
