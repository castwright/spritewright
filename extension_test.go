package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"testing/fstest"
)

func TestExtensionZip(t *testing.T) {
	pages := fstest.MapFS{
		"extension.html":     {Data: []byte(`<main data-relay=""></main>`)},
		"assets/panel-1.js":  {Data: []byte("js")},
		"assets/panel-1.css": {Data: []byte("css")},
	}
	b, err := extensionZip(pages, "https://avatars.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		c, _ := io.ReadAll(r)
		got[f.Name] = string(c)
	}
	if len(got) != 3 || got["assets/panel-1.js"] != "js" || got["extension.html"] != `<main data-relay="https://avatars.example.com"></main>` {
		t.Errorf("%v", got)
	}

	for _, relay := range []string{"", "avatars.example.com", "http://avatars.example.com", "https://a.example/c/ann", "https://me:pw@a.example", "https://a.example?x=1"} {
		if _, err := extensionZip(pages, relay); err == nil || !strings.Contains(err.Error(), "public_url") {
			t.Errorf("%q: %v", relay, err)
		}
	}
	if _, err := extensionZip(pages, "http://localhost:8080"); err != nil {
		t.Errorf("trying it out on this machine: %v", err)
	}
	if _, err := extensionZip(fstest.MapFS{}, "https://a.example"); err == nil || !strings.Contains(err.Error(), "make overlay") {
		t.Errorf("no page built: %v", err)
	}
}
