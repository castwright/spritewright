package server

import (
	"errors"
	"io"
	"testing"
	"testing/fstest"
)

func TestBuildChangesWithWhatAPageLoads(t *testing.T) {
	build := func(more string, files ...string) string {
		t.Helper()
		m := fstest.MapFS{}
		for i := 0; i < len(files); i += 2 {
			m[files[i]] = &fstest.MapFile{Data: []byte(files[i+1])}
		}
		b, err := Build(m, func(w io.Writer) error { _, err := io.WriteString(w, more); return err })
		if err != nil || b == "" {
			t.Fatalf("Build = %q, %v", b, err)
		}
		return b
	}
	base := build("packs", "index.html", "a", "assets/x.js", "b")
	if again := build("packs", "assets/x.js", "b", "index.html", "a"); again != base {
		t.Errorf("the same files gave %s, then %s", base, again)
	}
	for what, other := range map[string]string{
		"an edited page": build("packs", "index.html", "A", "assets/x.js", "b"),
		"a renamed file": build("packs", "index.html", "a", "assets/y.js", "b"),
		"other packs":    build("more packs", "index.html", "a", "assets/x.js", "b"),
	} {
		if other == base {
			t.Errorf("%s didn't change it", what)
		}
	}
	if _, err := Build(fstest.MapFS{}, func(io.Writer) error { return errors.New("no") }); err == nil {
		t.Error("an error reading the packs got lost")
	}
}
