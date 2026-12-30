package importsa

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/pack"
)

var frame = pack.Size{Width: 4, Height: 6}

// cell is the colour of a drawn frame, different for each one and
// see-through, so a test can tell which frame went where and that colours
// survive exactly.
func cell(col, row int) color.NRGBA {
	return color.NRGBA{uint8(10 + col), uint8(20 + row), 201, 77}
}

// draw makes a sheet in Stream Avatars' layout. Each row is a string with a
// character per frame; a space is a blank frame.
func draw(t *testing.T, rows ...string) []byte {
	t.Helper()
	cols := 0
	for _, r := range rows {
		cols = max(cols, len(r))
	}
	img := image.NewNRGBA(image.Rect(0, 0, cols*frame.Width, len(rows)*frame.Height))
	for row, r := range rows {
		for col, ch := range r {
			if ch != ' ' {
				img.SetNRGBA(col*frame.Width+1, row*frame.Height+2, cell(col, row))
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func source(t *testing.T, files map[string][]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "avatars")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func options(t *testing.T, src string) Options {
	t.Helper()
	return Options{Source: src, Dest: filepath.Join(t.TempDir(), "mine"), Frame: frame, FPS: DefaultFPS}
}

func mustImport(t *testing.T, o Options) Result {
	t.Helper()
	res, err := Import(o)
	if err != nil {
		t.Fatalf("Import: %v (notes %q)", err, res.Notes)
	}
	if rep := pack.Check(os.DirFS(o.Dest)); !rep.OK() {
		t.Fatalf("pack check: %v", rep.Problems)
	}
	return res
}

// wantFrames checks which source cells one animation's frames came from.
func wantFrames(t *testing.T, dest string, res Result, avatar, name string, want ...image.Point) {
	t.Helper()
	f, err := os.Open(filepath.Join(dest, avatar+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	a := res.Manifest.Animations[name]
	if a.Frames != len(want) {
		t.Fatalf("%s %s has %d frames, want %d", avatar, name, a.Frames, len(want))
	}
	for i, p := range want {
		got := color.NRGBAModel.Convert(img.At(i*frame.Width+1, a.Row*frame.Height+2))
		if got != cell(p.X, p.Y) {
			t.Errorf("%s %s frame %d is %v, want source column %d row %d", avatar, name, i, got, p.X, p.Y)
		}
	}
}

func hasNote(res Result, parts ...string) bool {
	for _, n := range res.Notes {
		all := true
		for _, p := range parts {
			all = all && strings.Contains(n, p)
		}
		if all {
			return true
		}
	}
	return false
}

func nothingLeft(t *testing.T, o Options) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Dir(o.Dest))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		t.Errorf("left %s behind", e.Name())
	}
}

func TestImport(t *testing.T) {
	o := options(t, source(t, map[string][]byte{
		"Blue_Frog.PNG": draw(t, "x", "xxxx", "xxx", "xx", "xx", "xxxxxx", "xxx", "xx", "x"),
	}))
	o.AttackRow, o.FallRow, o.DanceRow, o.HugRow = 7, 6, 8, 9
	res := mustImport(t, o)

	m := res.Manifest
	if len(m.Avatars) != 1 || !reflect.DeepEqual(m.Avatars[0], pack.Avatar{ID: "blue-frog", Name: "Blue_Frog", Sheet: "blue-frog.png"}) {
		t.Errorf("avatars = %+v", m.Avatars)
	}
	if m.Name != "mine" || m.Author != Author || m.License != License {
		t.Errorf("name %q, author %q, license %q", m.Name, m.Author, m.License)
	}
	if m.Anchor != (pack.Point{X: 2, Y: 6}) {
		t.Errorf("anchor = %+v", m.Anchor)
	}
	for name, loop := range map[string]bool{"idle": true, "walk": true, "jump": false, "fall": true, "attack": false, "sit": false, "stand": false, "dance": true, "hug": true} {
		if a, ok := m.Animations[name]; !ok || a.Loop != loop || a.FPS != DefaultFPS {
			t.Errorf("%s = %+v, %v", name, a, ok)
		}
	}
	wantFrames(t, o.Dest, res, "blue-frog", "idle", image.Pt(0, 0))
	wantFrames(t, o.Dest, res, "blue-frog", "walk", image.Pt(0, 1), image.Pt(1, 1), image.Pt(2, 1), image.Pt(3, 1))
	wantFrames(t, o.Dest, res, "blue-frog", "jump", image.Pt(0, 4), image.Pt(1, 4))
	wantFrames(t, o.Dest, res, "blue-frog", "sit", image.Pt(0, 2), image.Pt(1, 2), image.Pt(2, 2))
	wantFrames(t, o.Dest, res, "blue-frog", "stand", image.Pt(0, 3), image.Pt(1, 3))
	wantFrames(t, o.Dest, res, "blue-frog", "dance", image.Pt(0, 7), image.Pt(1, 7))
	wantFrames(t, o.Dest, res, "blue-frog", "hug", image.Pt(0, 8))
	wantFrames(t, o.Dest, res, "blue-frog", "attack", image.Pt(0, 6), image.Pt(1, 6), image.Pt(2, 6))
	if a := m.Animations["fall"]; a.Frames != 6 {
		t.Errorf("fall = %+v", a)
	}
}

func TestShorterAnimationsAreFilledOut(t *testing.T) {
	o := options(t, source(t, map[string][]byte{
		"a.png": draw(t, "xx", "x", "x", "x", "xxx"),
		"b.png": draw(t, "xxx", "x", "x", "x", "x"),
		"c.png": draw(t, "x", "x"), // no jump row at all
	}))
	res := mustImport(t, o)
	idle := func(cols ...int) (out []image.Point) {
		for _, c := range cols {
			out = append(out, image.Pt(c, 0))
		}
		return out
	}
	wantFrames(t, o.Dest, res, "a", "idle", idle(0, 1, 0, 1, 0, 1)...)
	wantFrames(t, o.Dest, res, "b", "idle", idle(0, 1, 2, 0, 1, 2)...)
	wantFrames(t, o.Dest, res, "b", "jump", image.Pt(0, 4), image.Pt(0, 4), image.Pt(0, 4))
	if !hasNote(res, "c.png", "no jump", "idle") {
		t.Errorf("notes = %q", res.Notes)
	}
}

// An empty sit row leaves the overlay to draw sitting its own way.
func TestNoSitRow(t *testing.T) {
	o := options(t, source(t, map[string][]byte{"a.png": draw(t, "x", "x", "", "", "x")}))
	res := mustImport(t, o)
	for _, name := range []string{"sit", "stand", "dance", "hug"} {
		if a, ok := res.Manifest.Animations[name]; ok {
			t.Errorf("%s = %+v, want none", name, a)
		}
	}
}

func TestDanceFallsBackToWalking(t *testing.T) {
	o := options(t, source(t, map[string][]byte{
		"a.png": draw(t, "x", "xx", "x", "x", "x", "xx"),
		"b.png": draw(t, "x", "xx"),
	}))
	o.DanceRow = 6
	res := mustImport(t, o)
	wantFrames(t, o.Dest, res, "b", "dance", image.Pt(0, 1), image.Pt(1, 1))
	if !hasNote(res, "b.png", "no dance", "walk") {
		t.Errorf("notes = %q", res.Notes)
	}
}

func TestLoopsThatCannotLineUp(t *testing.T) {
	o := options(t, source(t, map[string][]byte{
		"a.png": draw(t, "xxxxxxxxxxx", "x"),   // 11
		"b.png": draw(t, "xxxxxxxxxxxxx", "x"), // 13: 143 together, over the limit
	}))
	res := mustImport(t, o)
	if got := res.Manifest.Animations["idle"].Frames; got != 13 {
		t.Errorf("idle has %d frames, want 13", got)
	}
	if !hasNote(res, "a.png", "loop skips") || hasNote(res, "b.png") {
		t.Errorf("notes = %q", res.Notes)
	}
	if _, ok := res.Manifest.Animations["jump"]; ok {
		t.Error("made a jump no sheet has")
	}
}

func TestBlankFramesInTheMiddleAreLeftOut(t *testing.T) {
	o := options(t, source(t, map[string][]byte{"a.png": draw(t, "x x", "x")}))
	res := mustImport(t, o)
	wantFrames(t, o.Dest, res, "a", "idle", image.Pt(0, 0), image.Pt(2, 0))
	if !hasNote(res, "a.png", "blank", "idle") {
		t.Errorf("notes = %q", res.Notes)
	}
}

// hugePNG is a header that claims w × h and has no pixels behind it.
func hugePNG(w, h uint32) []byte {
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, w)
	ihdr = binary.BigEndian.AppendUint32(ihdr, h)
	ihdr = append(ihdr, 8, 6, 0, 0, 0)
	b := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\x0d")
	b = append(b, ihdr...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(ihdr))
}

func TestUnusableFilesAreSkippedAndListed(t *testing.T) {
	src := source(t, map[string][]byte{
		"good.png":     draw(t, "x", "x"),
		"huge.png":     hugePNG(1<<20, 1<<20),
		"area.png":     hugePNG(8000, 8000),
		"text.png":     []byte("hello"),
		"heavy.png":    make([]byte, maxSourceBytes+1),
		"norun.png":    draw(t, "x", " ", "x"),
		"noidle.png":   draw(t, " ", "x"),
		"long.png":     draw(t, strings.Repeat("x", pack.MaxFrames+1), "x"),
		"settings.txt": []byte("{}"),
		".hidden":      nil,
	})
	var odd bytes.Buffer
	if err := png.Encode(&odd, image.NewNRGBA(image.Rect(0, 0, 5, 6))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "odd.png"), odd.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(src, "folder.png"), 0o755); err != nil {
		t.Fatal(err)
	}
	res := mustImport(t, options(t, src))
	if len(res.Manifest.Avatars) != 1 {
		t.Errorf("avatars = %+v", res.Manifest.Avatars)
	}
	for file, why := range map[string]string{
		"huge.png": "too large", "area.png": "too large", "text.png": "png", "heavy.png": "over 16 MiB",
		"norun.png": "row 2 (run) is empty", "noidle.png": "row 1 (idle) is empty", "long.png": "65 frames",
		"settings.txt": "not a .png", "odd.png": "whole number", "folder.png": "subfolders",
	} {
		if !hasNote(res, "skipped", file, why) {
			t.Errorf("no note that %s was skipped for %q: %q", file, why, res.Notes)
		}
	}
	if hasNote(res, ".hidden") {
		t.Error("listed a hidden file")
	}
}

func TestSymlinks(t *testing.T) {
	outside := source(t, map[string][]byte{"secret.png": draw(t, "x", "x")})
	src := source(t, map[string][]byte{"good.png": draw(t, "x", "x")})
	if err := os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(src, "link.png")); err != nil {
		t.Skip("can't make symlinks here:", err)
	}
	res := mustImport(t, options(t, src))
	if len(res.Manifest.Avatars) != 1 || !hasNote(res, "skipped", "link.png") {
		t.Errorf("avatars = %+v, notes = %q", res.Manifest.Avatars, res.Notes)
	}

	// A link that leads back into the source folder is still inside it.
	back := filepath.Join(t.TempDir(), "back")
	if err := os.Symlink(src, back); err != nil {
		t.Fatal(err)
	}
	o := options(t, src)
	o.Dest = filepath.Join(back, "mine")
	if _, err := Import(o); err == nil || !strings.Contains(err.Error(), "inside the source folder") {
		t.Errorf("err = %v", err)
	}
}

func TestDestination(t *testing.T) {
	sheet := map[string][]byte{"a.png": draw(t, "x", "x")}

	t.Run("an empty folder is fine", func(t *testing.T) {
		o := options(t, source(t, sheet))
		if err := os.Mkdir(o.Dest, 0o755); err != nil {
			t.Fatal(err)
		}
		mustImport(t, o)
	})
	t.Run("a missing parent is made", func(t *testing.T) {
		o := options(t, source(t, sheet))
		o.Dest = filepath.Join(filepath.Dir(o.Dest), "packs", "mine")
		mustImport(t, o)
	})
	t.Run("a second import is refused and changes nothing", func(t *testing.T) {
		o := options(t, source(t, sheet))
		mustImport(t, o)
		if err := os.WriteFile(filepath.Join(o.Dest, "mine.txt"), []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Import(o); err == nil || !strings.Contains(err.Error(), "isn't empty") {
			t.Fatalf("err = %v", err)
		}
		if b, err := os.ReadFile(filepath.Join(o.Dest, "mine.txt")); err != nil || string(b) != "keep" {
			t.Errorf("mine.txt = %q, %v", b, err)
		}
	})
	t.Run("a file is refused", func(t *testing.T) {
		o := options(t, source(t, sheet))
		if err := os.WriteFile(o.Dest, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Import(o); err == nil {
			t.Error("no error")
		}
	})
	t.Run("a name that isn't a pack id is refused", func(t *testing.T) {
		o := options(t, source(t, sheet))
		o.Dest = filepath.Join(filepath.Dir(o.Dest), "My Pack")
		if _, err := Import(o); err == nil || !strings.Contains(err.Error(), "lowercase") {
			t.Errorf("err = %v", err)
		}
		nothingLeft(t, o)
	})
	t.Run("the source folder is never written to", func(t *testing.T) {
		src := source(t, sheet)
		for _, dest := range []string{src, filepath.Join(src, "mine"), filepath.Join(src, "deep", "mine")} {
			o := options(t, src)
			o.Dest = dest
			if _, err := Import(o); err == nil {
				t.Errorf("%s: no error", dest)
			}
		}
		entries, err := os.ReadDir(src)
		if err != nil || len(entries) != 1 {
			t.Errorf("source has %v, %v", entries, err)
		}
	})
}

func TestFailuresLeaveNothing(t *testing.T) {
	good := map[string][]byte{"a.png": draw(t, "x", "x")}
	for name, tc := range map[string]struct {
		files map[string][]byte
		edit  func(*Options)
		want  string
	}{
		"empty folder":   {nil, func(*Options) {}, "nothing to import"},
		"no frame":       {good, func(o *Options) { o.Frame = pack.Size{} }, "frame is 0x0"},
		"huge frame":     {good, func(o *Options) { o.Frame.Width = 513 }, "frame is 513x6"},
		"fps":            {good, func(o *Options) { o.FPS = 61 }, "fps is 61"},
		"negative row":   {good, func(o *Options) { o.FallRow = -1 }, "count from 1"},
		"no such attack": {good, func(o *Options) { o.AttackRow = 1 << 40 }, "given for attack"},
		"no source":      {good, func(o *Options) { o.Source += "-gone" }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			o := options(t, source(t, tc.files))
			tc.edit(&o)
			_, err := Import(o)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
			nothingLeft(t, o)
		})
	}
}

// A sheet of noise is too big once it's written, which only shows when the
// pack is nearly finished.
func TestLateFailureLeavesNothing(t *testing.T) {
	const w, h = 512, 512
	img := image.NewNRGBA(image.Rect(0, 0, 3*w, 2*h))
	seed := uint32(1)
	for i := range img.Pix {
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		img.Pix[i] = uint8(seed)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	o := options(t, source(t, map[string][]byte{"noise.png": buf.Bytes()}))
	o.Frame = pack.Size{Width: w, Height: h}
	if _, err := Import(o); err == nil || !strings.Contains(err.Error(), "at most 4194304") {
		t.Errorf("err = %v", err)
	}
	nothingLeft(t, o)
}

func TestNames(t *testing.T) {
	taken := map[string]bool{}
	for _, tc := range []struct{ in, want string }{
		{"Blue Frog!", "blue-frog"},
		{"blue_frog", "blue-frog-2"},
		{"blue-frog-2", "blue-frog-2-2"},
		{"うさぎ", "avatar"},
		{"..", "avatar-2"},
		{strings.Repeat("a", 60), strings.Repeat("a", 36)},
		{strings.Repeat("a", 61), strings.Repeat("a", 36) + "-2"},
	} {
		got := uniqueID(tc.in, taken)
		if got != tc.want || !pack.ValidID(got) {
			t.Errorf("uniqueID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for in, want := range map[string]string{
		"うさぎ":                    "うさぎ",
		"a\x1b[31m\x00b":         "a[31mb",
		"\xff":                   "Avatar",
		"  ":                     "Avatar",
		strings.Repeat("é", 150): strings.Repeat("é", 100),
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}
