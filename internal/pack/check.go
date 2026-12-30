package pack

import (
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Problem is one thing wrong with a pack. Warnings don't stop it loading.
type Problem struct {
	Warning bool
	Msg     string
}

func (p Problem) String() string {
	if p.Warning {
		return "warning: " + p.Msg
	}
	return "error: " + p.Msg
}

// Report is everything Check found.
type Report struct {
	Manifest Manifest
	Problems []Problem
}

// OK reports whether the pack has no errors (warnings are fine).
func (r Report) OK() bool {
	for _, p := range r.Problems {
		if !p.Warning {
			return false
		}
	}
	return true
}

func (r *Report) errorf(format string, a ...any) {
	r.Problems = append(r.Problems, Problem{Msg: fmt.Sprintf(format, a...)})
}

func (r *Report) warnf(format string, a ...any) {
	r.Problems = append(r.Problems, Problem{Warning: true, Msg: fmt.Sprintf(format, a...)})
}

// Limits on a pack.
const (
	MaxFrameSize  = 512
	MaxFrames     = 64
	MaxFPS        = 60
	MaxAvatars    = 200
	MaxSheetBytes = 4 << 20

	// An avatar's scale and speed.
	MinFactor = 0.25
	MaxFactor = 4
)

// Check reads the pack in dir and reports everything wrong with it: the
// manifest, every sheet's size, and every frame having something in it.
func Check(dir fs.FS) Report {
	var r Report
	b, err := fs.ReadFile(dir, ManifestName)
	if err != nil {
		r.errorf("no %s: %v", ManifestName, err)
		return r
	}
	m, err := ParseManifest(b)
	if err != nil {
		r.errorf("%v", err)
		return r
	}
	r.Manifest = m

	if m.Format != Format {
		r.errorf("format is %d; this spritewright reads format %d", m.Format, Format)
		return r
	}
	if strings.TrimSpace(m.Name) == "" {
		r.errorf("name is empty")
	}
	if strings.TrimSpace(m.Author) == "" {
		r.errorf("author is empty")
	}
	if strings.TrimSpace(m.License) == "" {
		r.errorf("license is empty: give an SPDX id such as CC0-1.0 or CC-BY-4.0")
	}

	fw, fh := m.Frame.Width, m.Frame.Height
	if fw < 1 || fh < 1 || fw > MaxFrameSize || fh > MaxFrameSize {
		r.errorf("frame is %dx%d; each side must be 1 to %d", fw, fh, MaxFrameSize)
		return r
	}
	if m.Anchor.X < 0 || m.Anchor.Y < 0 || m.Anchor.X > fw || m.Anchor.Y > fh {
		r.errorf("anchor (%d,%d) is outside the %dx%d frame", m.Anchor.X, m.Anchor.Y, fw, fh)
	}

	rows, cols := checkAnimations(&r, m.Animations)

	if len(m.Avatars) == 0 {
		r.errorf("no avatars")
	}
	count := len(m.Avatars)
	for _, a := range m.Avatars {
		count += len(a.Palettes)
	}
	if count > MaxAvatars {
		r.errorf("%d avatars, counting palettes; at most %d", count, MaxAvatars)
	}
	seen, sheets := map[string]bool{}, map[string]bool{}
	for i, a := range m.Avatars {
		sheets[a.Sheet] = true
		label := fmt.Sprintf("avatar %d", i)
		if a.ID != "" {
			label = "avatar " + a.ID
		}
		if !ValidID(a.ID) {
			r.errorf("%s: id %q must be lowercase letters, digits and dashes", label, a.ID)
		} else if seen[a.ID] {
			r.errorf("%s: id used twice", label)
		}
		seen[a.ID] = true
		if strings.TrimSpace(a.Name) == "" {
			r.errorf("%s: name is empty", label)
		}
		checkFactor(&r, label, "scale", a.Scale)
		checkFactor(&r, label, "speed", a.Speed)
		sheet := checkSheet(&r, dir, label, a.Sheet, m, rows, cols)
		checkPalettes(&r, label, a, sheet)
		checkHead(&r, label, a, m)
	}
	// After every avatar's own id, so the palette gets the blame.
	for _, a := range m.Avatars {
		for _, p := range a.Palettes {
			made := a.recolored(p)
			for _, name := range []string{made.ID, made.Sheet} {
				if seen[name] || sheets[name] {
					r.errorf("avatar %s: palette %s makes %q, which is taken", a.ID, p.ID, name)
				}
			}
			seen[made.ID] = true
		}
	}
	return r
}

func checkFactor(r *Report, label, key string, f *float64) {
	if f != nil && (*f < MinFactor || *f > MaxFactor) {
		r.errorf("%s: %s is %v; must be %v to %v", label, key, *f, MinFactor, MaxFactor)
	}
}

// checkAnimations checks the animation table and returns the rows and
// columns a sheet needs.
func checkAnimations(r *Report, anims map[string]Animation) (rows, cols int) {
	for _, name := range RequiredAnimations {
		if _, ok := anims[name]; !ok {
			r.errorf("animation %q is missing", name)
		}
	}
	for _, name := range OptionalAnimations {
		if _, ok := anims[name]; !ok {
			r.warnf("no %q animation; the overlay uses %s instead", name, fallbackFor(name))
		}
	}
	rowOf := map[int]string{}
	names := make([]string, 0, len(anims))
	for name := range anims {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		a := anims[name]
		if !slices.Contains(slices.Concat(RequiredAnimations, OptionalAnimations, ExtraAnimations), name) {
			r.warnf("animation %q isn't one spritewright plays", name)
		}
		if a.Row < 0 {
			r.errorf("animation %q: row %d is negative", name, a.Row)
			continue
		}
		if other, ok := rowOf[a.Row]; ok {
			r.warnf("animations %q and %q share row %d", other, name, a.Row)
		}
		rowOf[a.Row] = name
		if a.Frames < 1 || a.Frames > MaxFrames {
			r.errorf("animation %q: %d frames; must be 1 to %d", name, a.Frames, MaxFrames)
		}
		if a.FPS < 1 || a.FPS > MaxFPS {
			r.errorf("animation %q: %d fps; must be 1 to %d", name, a.FPS, MaxFPS)
		}
		rows = max(rows, a.Row+1)
		cols = max(cols, a.Frames)
	}
	return rows, cols
}

func fallbackFor(name string) string {
	if name == "fall" {
		return "jump, then idle"
	}
	return "idle"
}

// checkSheet checks one avatar's sprite sheet, and returns it if it's a PNG.
func checkSheet(r *Report, dir fs.FS, label, sheet string, m Manifest, rows, cols int) image.Image {
	if sheet == "" {
		r.errorf("%s: no sheet", label)
		return nil
	}
	clean := path.Clean(sheet)
	if clean != sheet || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || !fs.ValidPath(clean) {
		r.errorf("%s: sheet %q must be a plain path inside the pack", label, sheet)
		return nil
	}
	if !strings.EqualFold(path.Ext(clean), ".png") {
		r.errorf("%s: sheet %q isn't a .png", label, sheet)
		return nil
	}
	st, err := fs.Stat(dir, clean)
	if err != nil {
		r.errorf("%s: sheet %q: %v", label, sheet, err)
		return nil
	}
	if st.Size() > MaxSheetBytes {
		r.errorf("%s: sheet %q is %d bytes; at most %d", label, sheet, st.Size(), MaxSheetBytes)
		return nil
	}
	f, err := dir.Open(clean)
	if err != nil {
		r.errorf("%s: sheet %q: %v", label, sheet, err)
		return nil
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		r.errorf("%s: sheet %q isn't a PNG: %v", label, sheet, err)
		return nil
	}

	fw, fh := m.Frame.Width, m.Frame.Height
	b := img.Bounds()
	if b.Dx() < cols*fw || b.Dy() < rows*fh {
		r.errorf("%s: sheet %q is %dx%d; the animations need at least %dx%d (%d columns × %d rows of %dx%d)",
			label, sheet, b.Dx(), b.Dy(), cols*fw, rows*fh, cols, rows, fw, fh)
		return img
	}
	if b.Dx()%fw != 0 || b.Dy()%fh != 0 {
		r.warnf("%s: sheet %q is %dx%d, not a whole number of %dx%d frames", label, sheet, b.Dx(), b.Dy(), fw, fh)
	}

	names := make([]string, 0, len(m.Animations))
	for name := range m.Animations {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		a := m.Animations[name]
		if a.Row < 0 || a.Frames < 1 || a.Frames > MaxFrames {
			continue // already reported
		}
		for i := range a.Frames {
			rect := image.Rect(b.Min.X+i*fw, b.Min.Y+a.Row*fh, b.Min.X+(i+1)*fw, b.Min.Y+(a.Row+1)*fh)
			if blank(img, rect) {
				r.errorf("%s: %s frame %d (row %d, column %d) is empty", label, name, i+1, a.Row, i)
			}
		}
	}
	return img
}

// blank reports whether every pixel in rect is fully transparent.
func blank(img image.Image, rect image.Rectangle) bool {
	if n, ok := img.(*image.NRGBA); ok { // most sheets, and a lot quicker
		for y := rect.Min.Y; y < rect.Max.Y; y++ {
			row := n.Pix[n.PixOffset(rect.Min.X, y):n.PixOffset(rect.Max.X, y)]
			for i := 3; i < len(row); i += 4 {
				if row[i] != 0 {
					return false
				}
			}
		}
		return true
	}
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a != 0 {
				return false
			}
		}
	}
	return true
}
