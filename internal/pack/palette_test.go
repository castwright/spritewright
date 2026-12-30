package pack_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castwright/spritewright/internal/pack"
)

const redToBlue = `"palettes": [{"id": "blue", "name": "Blue", "colors": {"#FF0000": "#0000ff"}}]`

// withPalettes is goodPack with extra keys on its avatar.
func withPalettes(t *testing.T, keys string) fstest.MapFS {
	f := goodPack(t)
	replace(f, `"sheet": "a.png"`, `"sheet": "a.png", `+keys)
	return f
}

func TestPaletteIsAnAvatar(t *testing.T) {
	reg := pack.NewRegistry()
	if rep := reg.Add("mine", withPalettes(t, `"speed": 2, `+redToBlue)); !rep.OK() {
		t.Fatal(rep.Problems)
	}
	p := reg.Get("mine")
	a := p.Avatar("a-blue")
	if len(p.Manifest.Avatars) != 2 || a.ID != "a-blue" || a.Name != "A (Blue)" || reg.Speed("mine", "a-blue") != 2 {
		t.Fatalf("avatars = %+v", p.Manifest.Avatars)
	}
	if p.Base("a-blue") != "a" || p.Base("a") != "a" {
		t.Errorf("bases: %s, %s", p.Base("a-blue"), p.Base("a"))
	}

	// The relay's link reads sheets this way.
	info, err := fs.Stat(p.Files, a.Sheet)
	b, err2 := fs.ReadFile(p.Files, a.Sheet)
	if err != nil || err2 != nil || info.Size() != int64(len(b)) {
		t.Fatalf("%v, %v, %d bytes", err, err2, len(b))
	}

	get := func(file string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		reg.ServeHTTP(w, httptest.NewRequest("GET", "/packs/mine/"+file, nil))
		return w
	}
	var served pack.Manifest
	w := get("pack.json")
	if err := json.Unmarshal(w.Body.Bytes(), &served); err != nil || len(served.Avatars) != 2 || strings.Contains(w.Body.String(), "palettes") {
		t.Errorf("pack.json: %v, %s", err, w.Body)
	}
	w = get(a.Sheet)
	if ct := w.Header().Get("Content-Type"); w.Code != 200 || ct != "image/png" {
		t.Fatalf("sheet: %d %s", w.Code, ct)
	}
	img, err := png.Decode(w.Body)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(8, 8)); got != (color.NRGBA{0, 0, 255, 255}) {
		t.Errorf("recoloured pixel = %v", got)
	}
	if _, _, _, alpha := img.At(0, 0).RGBA(); alpha != 0 {
		t.Error("the background isn't clear any more")
	}
	if w := get("a~green.png"); w.Code != 404 {
		t.Errorf("a palette that isn't there: %d", w.Code)
	}
}

// Whatever kind of PNG it is, matching colours change, others don't, and
// see-through ones stay as see-through as they were.
func TestPaletteOnEveryKindOfPNG(t *testing.T) {
	from, other := color.NRGBA{200, 40, 10, 90}, color.NRGBA{9, 8, 7, 255}
	paint := func(img interface {
		image.Image
		Set(x, y int, c color.Color)
	}) []byte {
		b := img.Bounds()
		for y := range b.Dy() {
			for x := range b.Dx() {
				img.Set(x, y, other)
			}
		}
		img.Set(0, 0, from)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	r := image.Rect(0, 0, 48, 64)
	for kind, b := range map[string][]byte{
		"truecolor":   paint(image.NewNRGBA(r)),
		"color table": paint(image.NewPaletted(r, color.Palette{color.NRGBA{}, from, other})),
		"16-bit":      paint(image.NewNRGBA64(r)),
	} {
		f := withPalettes(t, `"palettes": [{"id": "x", "name": "X", "colors": {"#c8280a": "#010203"}}]`)
		f["a.png"] = &fstest.MapFile{Data: b}
		reg := pack.NewRegistry()
		if rep := reg.Add("mine", f); !rep.OK() {
			t.Errorf("%s: %v", kind, rep.Problems)
			continue
		}
		p := reg.Get("mine")
		file, err := p.Files.Open(p.Avatar("a-x").Sheet)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(file)
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{1, 2, 3, 90}) {
			t.Errorf("%s: swapped = %v", kind, got)
		}
		if got := color.NRGBAModel.Convert(img.At(1, 0)); got != other {
			t.Errorf("%s: left alone = %v", kind, got)
		}
	}
}

func TestCheckPalettes(t *testing.T) {
	one := func(id, name, colors string) string {
		return `"palettes": [{"id": "` + id + `", "name": "` + name + `", "colors": {` + colors + `}}]`
	}
	for _, tc := range []struct {
		name, keys, want string
		warning          bool
	}{
		{"bad id", one("Blue!", "B", `"#ff0000": "#0000ff"`), "lowercase", false},
		{"long id", one(strings.Repeat("b", 39), "B", `"#ff0000": "#0000ff"`), "over 40", false},
		{"no name", one("b", " ", `"#ff0000": "#0000ff"`), "name is empty", false},
		{"no colors", one("b", "B", ""), "no colors", false},
		{"bad from", one("b", "B", `"red": "#0000ff"`), `"red" must be #rrggbb`, false},
		{"bad to", one("b", "B", `"#ff0000": "#00f"`), `"#00f" must be #rrggbb`, false},
		{"twice", one("b", "B", `"#ff0000": "#0000ff", "#FF0000": "#00ff00"`), "there twice", false},
		{"not on the sheet", one("b", "B", `"#ff0000": "#0000ff", "#123456": "#00ff00"`), "nothing on the sheet is #123456", true},
		{"same id twice", `"palettes": [{"id": "b", "name": "B", "colors": {"#ff0000": "#0000ff"}}, {"id": "b", "name": "B", "colors": {"#ff0000": "#0000ff"}}]`, "taken", false},
		{"another avatar's id", redToBlue + `}, {"id": "a-blue", "name": "A", "sheet": "a.png"`, "taken", false},
		{"another sheet's name", redToBlue + `}, {"id": "b", "name": "B", "sheet": "a~blue.png"`, "taken", false},
	} {
		rep := pack.Check(withPalettes(t, tc.keys))
		if got := strings.Join(messages(rep, tc.warning), "\n"); rep.OK() != tc.warning || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %v", tc.name, rep.Problems)
		}
	}
}

// What an open overlay page watches: it changes with anything that's served,
// a palette's colours included, and with nothing else.
func TestHashes(t *testing.T) {
	hashes := func(f fstest.MapFS) string {
		t.Helper()
		reg := pack.NewRegistry()
		if rep := reg.Add("mine", f); !rep.OK() {
			t.Fatal(rep.Problems)
		}
		var b strings.Builder
		if err := reg.WriteHashes(&b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	base := hashes(withPalettes(t, redToBlue))
	extra := withPalettes(t, redToBlue)
	extra["art.psd"] = &fstest.MapFile{Data: []byte("big")}
	if hashes(extra) != base {
		t.Error("a file nobody loads changed them")
	}
	if hashes(withPalettes(t, strings.Replace(redToBlue, "#0000ff", "#0000fe", 1))) == base {
		t.Error("a palette's new colour didn't change them")
	}
	sheet := withPalettes(t, redToBlue)
	sheet["a.png"] = &fstest.MapFile{Data: sheetPNG(t, 4, 4, 16, 16)}
	if hashes(sheet) == base {
		t.Error("a new sheet didn't change them")
	}
}
