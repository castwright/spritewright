package pack_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/artpacks"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
)

// sheetPNG draws a sheet of cols × rows frames of w × h, every frame with
// one opaque pixel except those listed in blank ("row,col").
func sheetPNG(t *testing.T, cols, rows, w, h int, blank ...string) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, cols*w, rows*h))
	skip := map[string]bool{}
	for _, b := range blank {
		skip[b] = true
	}
	for r := range rows {
		for c := range cols {
			if !skip[string(rune('0'+r))+","+string(rune('0'+c))] {
				img.SetNRGBA(c*w+w/2, r*h+h/2, color.NRGBA{255, 0, 0, 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const goodManifest = `{
  "format": 0,
  "name": "Test",
  "author": "Someone",
  "license": "CC0-1.0",
  "frame": {"width": 16, "height": 16},
  "anchor": {"x": 8, "y": 15},
  "animations": {
    "idle": {"row": 0, "frames": 2, "fps": 4, "loop": true},
    "walk": {"row": 1, "frames": 3, "fps": 8, "loop": true},
    "jump": {"row": 2, "frames": 1, "fps": 8},
    "fall": {"row": 2, "frames": 1, "fps": 8},
    "attack": {"row": 3, "frames": 2, "fps": 12}
  },
  "avatars": [{"id": "a", "name": "A", "sheet": "a.png"}]
}`

func goodPack(t *testing.T) fstest.MapFS {
	return fstest.MapFS{
		"pack.json": {Data: []byte(goodManifest)},
		"a.png":     {Data: sheetPNG(t, 3, 4, 16, 16)},
	}
}

func messages(r pack.Report, warnings bool) []string {
	var out []string
	for _, p := range r.Problems {
		if p.Warning == warnings {
			out = append(out, p.Msg)
		}
	}
	return out
}

func TestCheckGoodPack(t *testing.T) {
	r := pack.Check(goodPack(t))
	if !r.OK() {
		t.Fatalf("errors: %v", messages(r, false))
	}
	// fall and jump share a row on purpose: that's a warning, not an error
	if w := messages(r, true); len(w) != 1 || !strings.Contains(w[0], "share row 2") {
		t.Fatalf("warnings = %v", w)
	}
}

func TestCheckBadPacks(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(fstest.MapFS)
		want string
	}{
		"no manifest":     {func(f fstest.MapFS) { delete(f, "pack.json") }, "no pack.json"},
		"not json":        {func(f fstest.MapFS) { f["pack.json"] = &fstest.MapFile{Data: []byte("{")} }, "pack.json"},
		"typo key":        {func(f fstest.MapFS) { replace(f, `"author"`, `"authour"`) }, `unknown field "authour"`},
		"future format":   {func(f fstest.MapFS) { replace(f, `"format": 0`, `"format": 1`) }, "format is 1"},
		"no license":      {func(f fstest.MapFS) { replace(f, `"CC0-1.0"`, `""`) }, "license is empty"},
		"no author":       {func(f fstest.MapFS) { replace(f, `"Someone"`, `" "`) }, "author is empty"},
		"huge frame":      {func(f fstest.MapFS) { replace(f, `"width": 16`, `"width": 9999`) }, "frame is 9999x16"},
		"anchor outside":  {func(f fstest.MapFS) { replace(f, `"x": 8`, `"x": 40`) }, "anchor (40,15)"},
		"no idle":         {func(f fstest.MapFS) { replace(f, `"idle":`, `"sleep":`) }, `animation "idle" is missing`},
		"zero frames":     {func(f fstest.MapFS) { replace(f, `"frames": 3`, `"frames": 0`) }, `"walk": 0 frames`},
		"silly fps":       {func(f fstest.MapFS) { replace(f, `"fps": 12`, `"fps": 240`) }, "240 fps"},
		"no avatars":      {func(f fstest.MapFS) { replace(f, `[{"id": "a", "name": "A", "sheet": "a.png"}]`, `[]`) }, "no avatars"},
		"bad avatar id":   {func(f fstest.MapFS) { replace(f, `"id": "a"`, `"id": "A B"`) }, "lowercase"},
		"missing sheet":   {func(f fstest.MapFS) { delete(f, "a.png") }, `sheet "a.png"`},
		"sheet escapes":   {func(f fstest.MapFS) { replace(f, `"a.png"`, `"../a.png"`) }, "plain path inside the pack"},
		"not a png name":  {func(f fstest.MapFS) { replace(f, `"a.png"`, `"a.gif"`) }, "isn't a .png"},
		"not a png":       {func(f fstest.MapFS) { f["a.png"] = &fstest.MapFile{Data: []byte("GIF89a")} }, "isn't a PNG"},
		"sheet too small": {func(f fstest.MapFS) { f["a.png"] = &fstest.MapFile{Data: sheetPNG(t, 2, 4, 16, 16)} }, "need at least 48x64"},
		"empty frame":     {func(f fstest.MapFS) { f["a.png"] = &fstest.MapFile{Data: sheetPNG(t, 3, 4, 16, 16, "1,2")} }, "walk frame 3 (row 1, column 2) is empty"},
		"zero scale":      {func(f fstest.MapFS) { replace(f, `"a.png"}`, `"a.png", "scale": 0}`) }, "avatar a: scale is 0; must be 0.25 to 4"},
		"silly speed":     {func(f fstest.MapFS) { replace(f, `"a.png"}`, `"a.png", "speed": 4.5}`) }, "avatar a: speed is 4.5"},
		"duplicate avatar": {func(f fstest.MapFS) {
			replace(f, `"sheet": "a.png"}]`, `"sheet": "a.png"}, {"id": "a", "name": "A2", "sheet": "a.png"}]`)
		}, "id used twice"},
	} {
		f := goodPack(t)
		tc.edit(f)
		r := pack.Check(f)
		if r.OK() {
			t.Errorf("%s: passed", name)
			continue
		}
		if errs := strings.Join(messages(r, false), "\n"); !strings.Contains(errs, tc.want) {
			t.Errorf("%s: errors %q lack %q", name, errs, tc.want)
		}
	}
}

func replace(f fstest.MapFS, old, repl string) {
	s := string(f["pack.json"].Data)
	if !strings.Contains(s, old) {
		panic("fixture lacks " + old)
	}
	f["pack.json"] = &fstest.MapFile{Data: []byte(strings.Replace(s, old, repl, 1))}
}

func TestSpeed(t *testing.T) {
	f := goodPack(t)
	replace(f, `"a.png"}]`, `"a.png", "scale": 0.25, "speed": 4}, {"id": "b", "name": "B", "sheet": "a.png"}]`)
	r := pack.NewRegistry()
	if rep := r.Add("mine", f); !rep.OK() {
		t.Fatal(rep.Problems)
	}
	for _, tc := range []struct {
		pack, sprite string
		want         float64
	}{{"mine", "a", 4}, {"mine", "b", 1}, {"gone", "a", 1}} {
		if got := r.Speed(tc.pack, tc.sprite); got != tc.want {
			t.Errorf("%s/%s: %v, want %v", tc.pack, tc.sprite, got, tc.want)
		}
	}
}

func TestCheckWarnsOnUnevenSheet(t *testing.T) {
	f := goodPack(t)
	img := image.NewNRGBA(image.Rect(0, 0, 50, 64))
	for y := 0; y < 64; y += 16 {
		for x := 0; x < 48; x += 16 {
			img.SetNRGBA(x+8, y+8, color.NRGBA{0, 0, 0, 255})
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	f["a.png"] = &fstest.MapFile{Data: buf.Bytes()}
	r := pack.Check(f)
	if !r.OK() || !strings.Contains(strings.Join(messages(r, true), "\n"), "not a whole number") {
		t.Fatalf("problems = %v", r.Problems)
	}
}

func TestDefaultPackPasses(t *testing.T) {
	r := pack.Check(defaultpack.Files())
	if !r.OK() || len(r.Problems) != 0 {
		t.Fatalf("default pack: %v", r.Problems)
	}
	if r.Manifest.License != "CC0-1.0" || len(r.Manifest.Avatars) < 3 {
		t.Fatalf("manifest = %+v", r.Manifest)
	}
}

func TestHeroPackPasses(t *testing.T) {
	r := pack.Check(heropack.Files())
	// Warnings are expected: there's no jump, fall or attack art yet, and idle
	// is the walk's first frame.
	if !r.OK() || r.Manifest.License != "CC0-1.0" {
		t.Fatalf("hero pack: %v, license %q", r.Problems, r.Manifest.License)
	}
}

func TestArtPacksPass(t *testing.T) {
	for _, id := range artpacks.IDs {
		r := pack.Check(artpacks.Files(id))
		if !r.OK() {
			t.Errorf("%s: %v", id, r.Problems)
			continue
		}
		for _, p := range messages(r, true) { // no jump or fall art is fine
			if strings.Contains(p, "whole number") {
				t.Errorf("%s: %s", id, p)
			}
		}
		if m := r.Manifest; m.License != "CC0-1.0" || m.Author != "LuizMelo" || !strings.HasPrefix(m.Homepage, "https://luizmelo.itch.io/") {
			t.Errorf("%s: license %q, author %q, homepage %q", id, m.License, m.Author, m.Homepage)
		}
	}
}

// The committed files are exactly what the generator draws: change the
// drawing, run go generate, commit both.
func TestDefaultPackIsGenerated(t *testing.T) {
	want, err := defaultpack.Generate()
	if err != nil {
		t.Fatal(err)
	}
	committed := defaultpack.Files()
	for name, b := range want {
		got, err := fs.ReadFile(committed, name)
		if err != nil || !bytes.Equal(got, b) {
			t.Errorf("%s differs from the generator: run go generate ./internal/pack/defaultpack", name)
		}
	}
}

func TestRegistryAndHTTP(t *testing.T) {
	reg := pack.NewRegistry()
	if rep := reg.Add(pack.DefaultID, defaultpack.Files()); !rep.OK() {
		t.Fatal(rep.Problems)
	}
	f := goodPack(t)
	f["secret.txt"] = &fstest.MapFile{Data: []byte("not for the overlay")}
	if rep := reg.Add("mine", f); !rep.OK() {
		t.Fatal(rep.Problems)
	}
	if rep := reg.Add("Bad Name", goodPack(t)); rep.OK() {
		t.Fatal("a pack with a bad folder name was added")
	}
	bad := goodPack(t)
	delete(bad, "a.png")
	if rep := reg.Add("broken", bad); rep.OK() || reg.Get("broken") != nil {
		t.Fatal("a broken pack was added")
	}
	if ids := reg.IDs(); len(ids) != 2 || ids[0] != "default" || ids[1] != "mine" {
		t.Fatalf("IDs = %v", ids)
	}

	srv := httptest.NewServer(reg)
	defer srv.Close()
	for path, want := range map[string]int{
		"/packs/mine/pack.json":     200,
		"/packs/mine/a.png":         200,
		"/packs/default/slime.png":  200,
		"/packs/mine/secret.txt":    404,
		"/packs/nope/pack.json":     404,
		"/packs/mine":               404,
		"/packs/mine/../mine/a.png": 404,
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, want)
		}
		if want == 200 && strings.HasSuffix(path, ".png") && !bytes.HasPrefix(body, []byte("\x89PNG")) {
			t.Errorf("GET %s isn't a PNG", path)
		}
	}
}

func TestLoadDir(t *testing.T) {
	dir := fstest.MapFS{}
	for name, f := range goodPack(t) {
		dir["one/"+name] = f
	}
	dir["two/pack.json"] = &fstest.MapFile{Data: []byte("{")}
	dir[".hidden/pack.json"] = &fstest.MapFile{Data: []byte("{")}
	dir["README.txt"] = &fstest.MapFile{Data: []byte("packs go in folders")}

	reg := pack.NewRegistry()
	tried := map[string]bool{}
	if err := reg.LoadDir(dir, func(id string, rep pack.Report) { tried[id] = rep.OK() }); err != nil {
		t.Fatal(err)
	}
	if len(tried) != 2 || !tried["one"] || tried["two"] {
		t.Fatalf("tried = %v", tried)
	}
	if reg.Get("one") == nil || reg.Get("two") != nil {
		t.Fatal("wrong packs loaded")
	}
}
