package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/store"
)

func TestViewersExportImport(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.db")
	s, err := store.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetLook("twitch:a", "default", "bot", time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	s.Close()

	var out bytes.Buffer
	if err := run(context.Background(), []string{"viewers", "export", "-db", src}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"twitch:a"`) {
		t.Fatalf("export = %s", out.String())
	}
	file := filepath.Join(dir, "viewers.json")
	if err := os.WriteFile(file, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(dir, "b.db")
	out.Reset()
	if err := run(context.Background(), []string{"viewers", "import", "-db", dst, file}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "imported 1 viewers") {
		t.Fatalf("import said %q", out.String())
	}
	s, err = store.Open(dst)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, ok, _ := s.Get("twitch:a"); !ok || v.Sprite != "bot" {
		t.Fatalf("imported viewer = %+v %v", v, ok)
	}

	for _, bad := range [][]string{{"viewers"}, {"viewers", "dance"}, {"viewers", "export", "a", "b"}} {
		if err := run(context.Background(), bad, io.Discard, io.Discard); err == nil {
			t.Errorf("%v: no error", bad)
		}
	}
}
