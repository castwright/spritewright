package server

import (
	"io"
	"net/http"
	"net/http/httptest"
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
	for _, path := range []string{"/overlay", "/overlay?scale=4&ground=40", "/?scale=4"} {
		code, body = get(t, h, path)
		if code != http.StatusOK || !strings.Contains(body, "<title>overlay</title>") {
			t.Fatalf("%s: got %d %q", path, code, body)
		}
	}
	code, body = get(t, h, "/emotes?animate=0")
	if code != http.StatusOK || !strings.Contains(body, "<title>emotes</title>") {
		t.Fatalf("/emotes?animate=0: got %d %q", code, body)
	}
	code, body = get(t, h, "/assets/app.js")
	if code != http.StatusOK || body != "console.log(1)" {
		t.Fatalf("/assets/app.js: got %d %q", code, body)
	}
	if code, _ = get(t, h, "/missing.js"); code != http.StatusNotFound {
		t.Fatalf("/missing.js: got %d, want 404", code)
	}
}

func TestOverlayNotBuilt(t *testing.T) {
	// A fresh clone built without `make overlay` embeds only .gitkeep.
	for _, path := range []string{"/", "/overlay", "/emotes"} {
		code, body := get(t, New(fstest.MapFS{".gitkeep": {}}, nil), path)
		if code != http.StatusServiceUnavailable || !strings.Contains(body, "make overlay") {
			t.Fatalf("%s: got %d %q, want 503 pointing at make overlay", path, code, body)
		}
	}
}

func TestRejectsWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	New(fstest.MapFS{}, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST /: got %d, want 405", rec.Code)
	}
}
