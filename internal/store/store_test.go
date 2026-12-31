package store

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 20, 21, 0, 0, 0, time.UTC)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestMigratesFromNothing(t *testing.T) {
	s := open(t)
	if v, err := s.Version(); err != nil || v != len(migrations) {
		t.Fatalf("version = %d, %v; want %d", v, err, len(migrations))
	}
}

func TestReopenKeepsDataAndSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spritewright.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetColor("twitch:a", "#ff8800", t0); err != nil {
		t.Fatal(err)
	}
	s.Close()

	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, ok, err := s.Get("twitch:a")
	if err != nil || !ok || v.Color != "#ff8800" {
		t.Fatalf("after reopen: %+v %v %v", v, ok, err)
	}
}

func TestRefusesNewerSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spritewright.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 99`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(path); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("Open = %v, want a newer-schema error", err)
	}
}

func TestSeenAndChoices(t *testing.T) {
	s := open(t)
	if _, ok, _ := s.Get("twitch:a"); ok {
		t.Fatal("unknown viewer found")
	}
	must(t, s.Seen("twitch:a", t0))
	must(t, s.Seen("twitch:a", t0.Add(time.Hour)))
	must(t, s.Seen("twitch:a", t0.Add(time.Minute))) // out of order: last_seen doesn't go back
	must(t, s.SetLook("twitch:a", "default", "bot", t0.Add(2*time.Hour)))
	must(t, s.SetColor("twitch:a", "#5aa0ff", t0.Add(2*time.Hour)))

	v, ok, err := s.Get("twitch:a")
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	want := Viewer{ID: "twitch:a", Pack: "default", Sprite: "bot", Color: "#5aa0ff", FirstSeen: t0, LastSeen: t0.Add(2 * time.Hour)}
	if v != want {
		t.Fatalf("got %+v\nwant %+v", v, want)
	}

	// Choosing a look for someone never seen adds them.
	must(t, s.SetLook("youtube:UCx", "default", "slime", t0))
	if n, _ := s.Count(); n != 2 {
		t.Fatalf("Count = %d", n)
	}
}

// A file from before there was a hero to choose keeps everyone's picks.
func TestUpgradeKeepsPicks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "v.db")
	s, err := Open(path)
	must(t, err)
	must(t, s.SetLook("twitch:a", "default", "bot", t0))
	_, err = s.db.Exec(`ALTER TABLE viewers DROP COLUMN show; PRAGMA user_version = 1`)
	must(t, err)
	must(t, s.Close())
	s, err = Open(path)
	must(t, err)
	defer s.Close()
	if v, ok, err := s.Get("twitch:a"); err != nil || !ok || v.Sprite != "bot" || v.Show != "" {
		t.Fatalf("after the upgrade: %+v, %v, %v", v, ok, err)
	}
}

func TestPickingAnAvatarShowsIt(t *testing.T) {
	s := open(t)
	must(t, s.SetLook("twitch:a", "default", "bot", t0))
	must(t, s.SetShow("twitch:a", ShowHero, t0))
	if v, _, _ := s.Get("twitch:a"); v.Show != ShowHero || v.Sprite != "bot" {
		t.Fatalf("chose the hero: %+v", v)
	}
	must(t, s.SetLook("twitch:a", "default", "slime", t0))
	if v, _, _ := s.Get("twitch:a"); v.Show != "" || v.Sprite != "slime" {
		t.Fatalf("picked another: %+v", v)
	}
}

func TestForget(t *testing.T) {
	s := open(t)
	must(t, s.SetLook("twitch:a", "default", "bot", t0))
	must(t, s.Seen("twitch:b", t0))
	must(t, s.Forget("twitch:a"))
	must(t, s.Forget("twitch:nobody"))
	if _, ok, err := s.Get("twitch:a"); ok || err != nil {
		t.Fatal(ok, err)
	}
	if _, ok, _ := s.Get("twitch:b"); !ok {
		t.Fatal("someone else went too")
	}
}

func TestExportImportRoundTrip(t *testing.T) {
	a := open(t)
	must(t, a.Seen("twitch:a", t0))
	must(t, a.SetLook("twitch:a", "default", "bot", t0.Add(time.Hour)))
	must(t, a.SetColor("youtube:UCx", "#ffcc33", t0.Add(time.Minute)))
	must(t, a.SetShow("twitch:a", ShowHero, t0))

	var buf bytes.Buffer
	must(t, a.Export(&buf))
	if !strings.Contains(buf.String(), `"format": 1`) || !strings.Contains(buf.String(), `"sprite": "bot"`) {
		t.Fatalf("export = %s", buf.String())
	}

	b := open(t)
	must(t, b.Seen("twitch:a", t0.Add(-time.Hour))) // b saw a earlier
	n, err := b.Import(bytes.NewReader(buf.Bytes()))
	if err != nil || n != 2 {
		t.Fatalf("Import = %d, %v", n, err)
	}
	v, _, _ := b.Get("twitch:a")
	if v.Sprite != "bot" || v.Show != ShowHero || !v.FirstSeen.Equal(t0.Add(-time.Hour)) || !v.LastSeen.Equal(t0.Add(time.Hour)) {
		t.Fatalf("merged = %+v", v)
	}
	if v, _, _ := b.Get("youtube:UCx"); v.Color != "#ffcc33" {
		t.Fatalf("imported = %+v", v)
	}
}

func TestImportRejectsBadFiles(t *testing.T) {
	s := open(t)
	for name, in := range map[string]string{
		"not json":       `{`,
		"wrong format":   `{"format": 2, "viewers": []}`,
		"unknown key":    `{"format": 1, "viewers": [], "extra": true}`,
		"viewer no id":   `{"format": 1, "viewers": [{"first_seen": "2026-12-20T21:00:00Z", "last_seen": "2026-12-20T21:00:00Z"}]}`,
		"viewer no time": `{"format": 1, "viewers": [{"id": "twitch:a"}]}`,
	} {
		if _, err := s.Import(strings.NewReader(in)); err == nil {
			t.Errorf("%s: imported", name)
		}
	}
	if n, _ := s.Count(); n != 0 {
		t.Fatalf("a failed import left %d viewers", n)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Deleted means deleted: not in the database file and not in its log, while
// it's open or after.
func TestForgetLeavesNothingInTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "v.db")
	left := func(when string) {
		t.Helper()
		files, err := os.ReadDir(dir)
		must(t, err)
		for _, f := range files {
			b, err := os.ReadFile(filepath.Join(dir, f.Name()))
			must(t, err)
			for _, secret := range []string{"zzsecretviewer", "#a1b2c3"} {
				if bytes.Contains(b, []byte(secret)) {
					t.Errorf("%s: %s still has %s", when, f.Name(), secret)
				}
			}
		}
	}
	now := time.Now()
	fill := func(s *Store) {
		t.Helper()
		for _, id := range []string{"twitch:a", "twitch:zzsecretviewer", "twitch:b"} {
			must(t, s.SetLook(id, "default", "bot", now))
		}
		must(t, s.SetColor("twitch:zzsecretviewer", "#a1b2c3", now))
	}

	s, err := Open(path)
	must(t, err)
	fill(s)
	must(t, s.Forget("twitch:zzsecretviewer"))
	left("still open")
	if n, err := s.Count(); err != nil || n != 2 {
		t.Errorf("%d viewers left, %v", n, err)
	}

	// The way 0.24 and older deleted: the row's gone and its bytes aren't.
	fill(s)
	_, err = s.db.Exec(`PRAGMA secure_delete = 0`)
	must(t, err)
	_, err = s.db.Exec(`DELETE FROM viewers WHERE id = 'twitch:zzsecretviewer'`)
	must(t, err)
	_, err = s.db.Exec(`PRAGMA application_id = 0`)
	must(t, err)
	must(t, s.Close())
	if b, err := os.ReadFile(path); err != nil || !bytes.Contains(b, []byte("zzsecretviewer")) {
		t.Fatalf("this doesn't set up what it's testing: %v", err)
	}
	s, err = Open(path)
	must(t, err)
	left("cleaned up at start")
	if n, err := s.Count(); err != nil || n != 2 {
		t.Errorf("%d viewers left, %v", n, err)
	}
	must(t, s.Close())
	left("closed")
}
