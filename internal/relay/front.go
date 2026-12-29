package relay

import (
	"html"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/artpacks"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
)

// filled is a built page with its gaps filled. Everything in fill that didn't
// come from here has to be escaped already.
func (s *Server) filled(name string, fill ...string) (string, bool) {
	b, err := fs.ReadFile(s.pages, name)
	if err != nil {
		return "", false
	}
	// These pages are served at any depth, so their files can't be relative.
	return strings.NewReplacer(append(fill, `"./assets/`, `"/assets/`)...).Replace(string(b)), true
}

func write(w http.ResponseWriter, status int, page string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, page)
}

func button(href, text string) string {
	return `<a class="button" href="` + html.EscapeString(href) + `">` + html.EscapeString(text) + `</a>`
}

// frontPage says what this is and how to get to a panel. The only channels on it
// are the ones the config lists.
func (s *Server) frontPage(w http.ResponseWriter, _ *http.Request) {
	var listed string
	for _, c := range s.cfg.Channels {
		if c.ListAs != "" {
			listed += button("/c/"+c.ID+"/", "Open "+c.ListAs+"'s panel")
		}
	}
	if listed != "" {
		listed = `<div class="listed">` + listed + `</div>`
	}
	page, ok := s.filled("front.html", "<!--listed-->", listed)
	if !ok {
		s.page(w, http.StatusOK, "Spritewright's viewer panel. Use the link from the stream.")
		return
	}
	write(w, http.StatusOK, page)
}

// find takes a channel name typed on the front page to its panel.
func (s *Server) find(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(strings.TrimSpace(r.URL.Query().Get("channel")), "@")
	if name == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	id := strings.ToLower(name)
	if s.channels[id] == nil {
		s.lost(w, http.StatusNotFound, noPanel(name), "")
		return
	}
	http.Redirect(w, r, "/c/"+url.PathEscape(id)+"/", http.StatusSeeOther)
}

func noPanel(channel string) string {
	if channel == "" {
		return "There's no panel at this address"
	}
	if r := []rune(channel); len(r) > 40 {
		channel = string(r[:40]) + "…"
	}
	return "There's no panel here for “" + channel + "”"
}

// lost is an error page with a way back: to a panel when back is one, or to the
// front page.
func (s *Server) lost(w http.ResponseWriter, status int, why, back string) {
	way := button("/", "Go to the front page")
	if back != "" {
		way = button(back, "Back to the panel")
	}
	page, ok := s.filled("lost.html", "<!--why-->", html.EscapeString(why), "<!--back-->", way)
	if !ok {
		s.page(w, status, why)
		return
	}
	write(w, status, page)
}

// art serves the built-in packs' pictures. They're ours or CC0, and nothing a
// streamer added can get in here.
func art(w http.ResponseWriter, r *http.Request) {
	id, file := r.PathValue("pack"), r.PathValue("file")
	var files fs.FS
	switch {
	case !strings.HasSuffix(file, ".png"):
	case id == pack.DefaultID:
		files = defaultpack.Files()
	case slices.Contains(artpacks.IDs, id):
		files = artpacks.Files(id)
	}
	if files == nil {
		http.NotFound(w, r)
		return
	}
	if _, err := fs.Stat(files, file); err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	http.ServeFileFS(w, r, files, file)
}
