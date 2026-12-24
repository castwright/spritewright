package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, err := io.ReadAll(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	return rec.Code, string(body)
}

func TestHealthz(t *testing.T) {
	code, body := get(t, New(fstest.MapFS{}, nil), "/healthz")
	if code != http.StatusOK || body != "ok\n" {
		t.Fatalf("got %d %q, want 200 \"ok\\n\"", code, body)
	}
}

func TestServesOverlayPage(t *testing.T) {
	pages := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>overlay</title>")},
		"emotes.html":   {Data: []byte("<!doctype html><title>emotes</title>")},
		"assets/app.js": {Data: []byte("console.log(1)")},
	}
	h := New(pages, nil)

	code, body := get(t, h, "/")
	if code != http.StatusOK || !strings.Contains(body, "<title>overlay</title>") {
		t.Fatalf("/: got %d %q", code, body)
	}
	code, body = get(t, h, "/emotes")
	if code != http.StatusOK || !strings.Contains(body, "<title>emotes</title>") {
		t.Fatalf("/emotes: got %d %q", code, body)
	}
	code, body = get(t, h, "/assets/app.js")
	if code != http.StatusOK || body != "console.log(1)" {
		t.Fatalf("/assets/app.js: got %d %q", code, body)
	}
	if code, _ = get(t, h, "/missing.js"); code != http.StatusNotFound {
		t.Fatalf("/missing.js: got %d, want 404", code)
	}
}

// Castwright opens plugin://spritewright/x as /x here, so every one of those
// addresses in the docs has to be a page.
func TestDocumentedPluginAddresses(t *testing.T) {
	h := New(fstest.MapFS{
		"index.html":  {Data: []byte("overlay")},
		"emotes.html": {Data: []byte("emotes")},
	}, nil)
	docs, err := filepath.Glob(filepath.Join("..", "..", "docs", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	address := regexp.MustCompile(`plugin://spritewright(/[a-z?=&0-9]*)`)
	found := 0
	for _, doc := range append(docs, filepath.Join("..", "..", "README.md")) {
		text, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range address.FindAllStringSubmatch(string(text), -1) {
			found++
			want := "overlay"
			if strings.HasPrefix(m[1], "/emotes") {
				want = "emotes"
			}
			if code, body := get(t, h, m[1]); code != http.StatusOK || body != want {
				t.Errorf("%s: %s: got %d %q, want the %s page", doc, m[0], code, body, want)
			}
		}
	}
	if found == 0 {
		t.Error("the docs mention no plugin://spritewright/ address; is this test looking in the right place?")
	}
	if code, body := get(t, h, "/overlay?scale=3"); code != http.StatusOK || body != "overlay" {
		t.Errorf("/overlay?scale=3: got %d %q", code, body)
	}
}

func TestOverlayNotBuilt(t *testing.T) {
	// A fresh clone built without `make overlay` embeds only .gitkeep.
	code, body := get(t, New(fstest.MapFS{".gitkeep": {}}, nil), "/")
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "make overlay") {
		t.Fatalf("got %d %q, want 503 pointing at make overlay", code, body)
	}
}

func TestRejectsWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	New(fstest.MapFS{}, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /: got %d, want 405", rec.Code)
	}
}
