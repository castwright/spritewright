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

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/source"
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

func TestSavedChooser(t *testing.T) {
	reg, err := loadPacks(t.TempDir(), func(string, ...any) {})
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.SetLook("twitch:a", "default", "bot", now))
	must(s.SetColor("twitch:a", "#ffcc33", now))
	must(s.SetLook("twitch:gone", "retired-pack", "knight", now))
	must(s.SetColor("twitch:gone", "#5aa0ff", now))

	on := newViewerPacks(reg, []string{"default"}, t.Logf)
	fallback := func(source.ViewerID) avatars.Look { return avatars.Look{Pack: "default", Sprite: "slime"} }
	choose := savedChooser(s, on, fallback, func(string, ...any) {})

	if l := choose("twitch:a"); l != (avatars.Look{Pack: "default", Sprite: "bot", Color: "#ffcc33", Own: true}) {
		t.Errorf("saved viewer = %+v", l)
	}
	// Showing the hero keeps the pick for later, and a new pick shows again.
	must(s.SetShow("twitch:a", store.ShowHero, now))
	if l := choose("twitch:a"); l.Own || l.Sprite != "bot" {
		t.Errorf("chose their hero = %+v", l)
	}
	must(s.SetLook("twitch:a", "default", "slime", now))
	if l := choose("twitch:a"); !l.Own || l.Sprite != "slime" {
		t.Errorf("picked again = %+v", l)
	}
	must(s.SetShow("twitch:own", store.ShowOwn, now)) // without ever picking one
	if l := choose("twitch:own"); !l.Own || l.Sprite != "slime" {
		t.Errorf("chose their own = %+v", l)
	}
	if l := choose("twitch:new"); l != (avatars.Look{Pack: "default", Sprite: "slime"}) {
		t.Errorf("new viewer = %+v", l)
	}
	// Their pack is gone: fall back for the look, keep the colour.
	if l := choose("twitch:gone"); l != (avatars.Look{Pack: "default", Sprite: "slime", Color: "#5aa0ff"}) {
		t.Errorf("viewer with a missing pack = %+v", l)
	}
	if l := savedChooser(nil, on, fallback, nil)("twitch:a"); l.Sprite != "slime" {
		t.Errorf("no store = %+v", l)
	}
}

func TestPackOffAndOnAgain(t *testing.T) {
	reg, err := loadPacks(filepath.Join(t.TempDir(), "none"), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	addPack(t, reg, "zoo", "cat", "dog")
	addPack(t, reg, "arcade", "ship")
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)
	if err := s.SetLook("twitch:a", "zoo", "cat", now); err != nil {
		t.Fatal(err)
	}
	// An import can hold anything; a hero look still isn't a viewer's to have.
	if err := s.SetLook("twitch:fake", "questwright", "wizard", now); err != nil {
		t.Fatal(err)
	}

	on := newViewerPacks(reg, []string{"default", "zoo"}, t.Logf)
	choose, again := savedChooser(s, on, on.choose, t.Logf), relook(s, on, t.Logf)
	cat, dog := avatars.Look{Pack: "zoo", Sprite: "cat", Own: true}, avatars.Look{Pack: "zoo", Sprite: "dog"}
	if l := choose("twitch:a"); l != cat {
		t.Fatalf("saved pick = %+v", l)
	}
	if l := choose("twitch:fake"); l.Pack == "questwright" {
		t.Errorf("a saved hero look showed: %+v", l)
	}

	on.use([]string{"default"})
	for _, l := range []avatars.Look{choose("twitch:a"), again("twitch:a", cat), again("twitch:b", dog)} {
		if l.Pack != "default" {
			t.Errorf("with the pack off = %+v", l)
		}
	}
	if v, _, _ := s.Get("twitch:a"); v.Pack != "zoo" || v.Sprite != "cat" {
		t.Errorf("the saved pick is now %+v", v)
	}

	on.use([]string{"default", "zoo", "arcade"})
	if l := again("twitch:a", avatars.Look{Pack: "default", Sprite: "bot"}); l != cat {
		t.Errorf("back on = %+v, want the saved pick", l)
	}
	for _, sprite := range []string{"bot", "slime"} {
		was := avatars.Look{Pack: "default", Sprite: sprite}
		if l := again("twitch:b", was); l != was {
			t.Errorf("turning packs on changed %+v to %+v", was, l)
		}
	}
}
