package pack

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Palette is an avatar in other colours: every pixel of its sheet that's one
// of Colors' keys gets the value instead. Both are #rrggbb.
type Palette struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	Colors map[string]string `json:"colors"`
}

type rgb [3]uint8

var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func parseHex(s string) (rgb, bool) {
	if !hexColor.MatchString(s) {
		return rgb{}, false
	}
	n, _ := strconv.ParseUint(s[1:], 16, 32)
	return rgb{uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
}

// swaps is p's colours, without any that aren't #rrggbb.
func (p Palette) swaps() map[rgb]rgb {
	out := make(map[rgb]rgb, len(p.Colors))
	for from, to := range p.Colors {
		f, ok := parseHex(from)
		t, ok2 := parseHex(to)
		if ok && ok2 {
			out[f] = t
		}
	}
	return out
}

// recolored is the avatar p makes out of a. The ~ keeps its sheet's name clear
// of real ones; Check catches the pack that has it anyway.
func (a Avatar) recolored(p Palette) Avatar {
	id := a.ID + "-" + p.ID
	return Avatar{ID: id, Name: a.Name + " (" + p.Name + ")", Sheet: a.ID + "~" + p.ID + ".png", Scale: a.Scale, Speed: a.Speed, Head: a.Head}
}

// checkPalettes checks a's palettes against its sheet, which is nil when it
// couldn't be read.
func checkPalettes(r *Report, label string, a Avatar, sheet image.Image) {
	if len(a.Palettes) == 0 {
		return
	}
	var drawn map[rgb]bool
	if sheet != nil {
		drawn = colorsOf(sheet)
	}
	for i, p := range a.Palettes {
		which := p.ID
		if which == "" {
			which = strconv.Itoa(i)
		}
		label := label + ": palette " + which
		if !ValidID(p.ID) {
			r.errorf("%s: id %q must be lowercase letters, digits and dashes", label, p.ID)
		} else if id := a.recolored(p).ID; !ValidID(id) {
			r.errorf("%s: %q is over 40 characters; shorten one of the ids", label, id)
		}
		if strings.TrimSpace(p.Name) == "" {
			r.errorf("%s: name is empty", label)
		}
		if len(p.Colors) == 0 {
			r.errorf("%s: no colors", label)
		}
		froms := make([]string, 0, len(p.Colors))
		for from := range p.Colors {
			froms = append(froms, from)
		}
		slices.Sort(froms)
		seen := map[rgb]bool{}
		for _, from := range froms {
			f, ok := parseHex(from)
			if !ok {
				r.errorf("%s: color %q must be #rrggbb", label, from)
				continue
			}
			if _, ok := parseHex(p.Colors[from]); !ok {
				r.errorf("%s: color %q must be #rrggbb", label, p.Colors[from])
			}
			if seen[f] {
				r.errorf("%s: color %s is there twice", label, strings.ToLower(from))
			}
			seen[f] = true
			if drawn != nil && !drawn[f] {
				r.warnf("%s: nothing on the sheet is %s", label, from)
			}
		}
	}
}

// colorsOf is every colour on img that isn't fully transparent.
func colorsOf(img image.Image) map[rgb]bool {
	out := map[rgb]bool{}
	if n, ok := img.(*image.NRGBA); ok { // most sheets, and a lot quicker
		var last rgb
		for i := 0; i+3 < len(n.Pix); i += 4 {
			if n.Pix[i+3] == 0 {
				continue
			}
			if c := (rgb{n.Pix[i], n.Pix[i+1], n.Pix[i+2]}); c != last || len(out) == 0 {
				out[c], last = true, c
			}
		}
		return out
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA); c.A != 0 {
				out[rgb{c.R, c.G, c.B}] = true
			}
		}
	}
	return out
}

// recolor swaps colours, leaving transparency as it was. A sheet with a colour
// table stays one, so it's no bigger than it was.
func recolor(img image.Image, swaps map[rgb]rgb) image.Image {
	swap := func(c color.NRGBA) color.NRGBA {
		if to, ok := swaps[rgb{c.R, c.G, c.B}]; ok {
			return color.NRGBA{to[0], to[1], to[2], c.A}
		}
		return c
	}
	if p, ok := img.(*image.Paletted); ok {
		out := *p
		out.Palette = make(color.Palette, len(p.Palette))
		for i, c := range p.Palette {
			out.Palette[i] = swap(color.NRGBAModel.Convert(c).(color.NRGBA))
		}
		return &out
	}
	out := image.NewNRGBA(img.Bounds())
	if src, ok := img.(*image.NRGBA); ok {
		copy(out.Pix, src.Pix) // draw would round half-transparent colours
	} else {
		draw.Draw(out, out.Bounds(), img, img.Bounds().Min, draw.Src)
	}
	for i := 0; i < len(out.Pix); i += 4 {
		c := swap(color.NRGBA{out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3]})
		out.Pix[i], out.Pix[i+1], out.Pix[i+2] = c.R, c.G, c.B
	}
	return out
}

// newPack is a checked pack, with each palette made into an avatar right after
// the one it recolours. Nothing past here knows palettes exist, apart from
// Pack.Base.
func newPack(id string, m Manifest, files fs.FS) *Pack {
	p := &Pack{ID: id, Manifest: m, Files: files, bases: map[string]string{}}
	p.Manifest.Avatars = nil
	sheets := map[string]func() ([]byte, error){}
	for _, a := range m.Avatars {
		palettes := a.Palettes
		a.Palettes = nil
		p.Manifest.Avatars = append(p.Manifest.Avatars, a)
		for _, pal := range palettes {
			r := a.recolored(pal)
			p.Manifest.Avatars = append(p.Manifest.Avatars, r)
			p.bases[r.ID] = a.ID
			// Drawn when it's first wanted: most never are.
			sheets[r.Sheet] = sync.OnceValues(func() ([]byte, error) { return recolorFile(files, a.Sheet, pal.swaps()) })
		}
	}
	if len(sheets) > 0 {
		p.Files = recoloredFS{FS: files, sheets: sheets}
	}
	p.Files = &hatFS{FS: p.Files, pack: p, made: map[string][]byte{}}
	return p
}

func recolorFile(files fs.FS, sheet string, swaps map[rgb]rgb) ([]byte, error) {
	f, err := files.Open(sheet)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := png.Encode(&b, recolor(img, swaps)); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// recoloredFS is a pack's folder plus the sheets its palettes make.
type recoloredFS struct {
	fs.FS
	sheets map[string]func() ([]byte, error)
}

func (r recoloredFS) Open(name string) (fs.File, error) {
	draw, ok := r.sheets[name]
	if !ok {
		return r.FS.Open(name)
	}
	b, err := draw()
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &memFile{Reader: bytes.NewReader(b), name: path.Base(name), size: int64(len(b))}, nil
}

// memFile is a file that's only in memory.
type memFile struct {
	*bytes.Reader
	name string
	size int64
}

var _ io.ReadSeeker = (*memFile)(nil) // http.ServeFileFS needs one

func (f *memFile) Stat() (fs.FileInfo, error) { return memInfo{f.name, f.size}, nil }
func (f *memFile) Close() error               { return nil }

type memInfo struct {
	name string
	size int64
}

func (i memInfo) Name() string     { return i.name }
func (i memInfo) Size() int64      { return i.size }
func (memInfo) Mode() fs.FileMode  { return 0o444 }
func (memInfo) ModTime() time.Time { return time.Time{} }
func (memInfo) IsDir() bool        { return false }
func (memInfo) Sys() any           { return nil }
