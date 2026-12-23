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
	// /emotes has no trailing slash, so the page's relative URLs still work.
	mux.HandleFunc("GET /emotes", func(w http.ResponseWriter, r *http.Request) {
		if !built {
			http.Error(w, notBuilt, http.StatusServiceUnavailable)
			return
		}
		http.ServeFileFS(w, r, pages, "emotes.html")
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		if !built {
			http.Error(w, notBuilt, http.StatusServiceUnavailable)
			return
		}
		files.ServeHTTP(w, r)
	})
	return mux
}
