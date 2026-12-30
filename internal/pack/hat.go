package pack

import (
	"bytes"
	"image"
	"image/png"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/castwright/spritewright/internal/pack/hats"
)

// inHat is what a sheet's called with the hat drawn on. The overlay and the
// panel page work it out the same way.
func inHat(sheet, hat string) string {
	ext := path.Ext(sheet)
	return strings.TrimSuffix(sheet, ext) + "~~" + hat + ext
}

// worn is an avatar and what's on its head.
type worn struct {
	avatar Avatar
	hat    hats.Hat
}

// sheetOf is whose sheet file is. hat is empty without one.
func (p *Pack) sheetOf(file string) (worn, bool) {
	plain, w := file, worn{}
	if i := strings.LastIndex(file, "~~"); i >= 0 {
		ext := path.Ext(file)
		id := strings.TrimSuffix(file[i+2:], ext)
		if h, ok := hats.Find(id); ok && h.ID == id {
			plain, w.hat = file[:i]+ext, h
		}
	}
	for _, a := range p.Manifest.Avatars {
		if a.Sheet == file { // a real one that only looks like it
			return worn{avatar: a}, true
		}
	}
	for _, a := range p.Manifest.Avatars {
		if a.Sheet == plain && w.hat.ID != "" && a.Head != nil {
			w.avatar = a
			return w, true
		}
	}
	return worn{}, false
}

// hatFS is a pack's sheets, plus each of them in every hat, drawn when it's
// first wanted. There can only be as many as avatars times hats.
type hatFS struct {
	fs.FS
	pack *Pack

	mu   sync.Mutex
	made map[string][]byte
}

func (f *hatFS) Open(name string) (fs.File, error) {
	w, ok := f.pack.sheetOf(name)
	if !ok || w.hat.ID == "" {
		return f.FS.Open(name)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.made[name]
	if !ok {
		var err error
		if b, err = f.draw(w); err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
		f.made[name] = b
	}
	return &memFile{Reader: bytes.NewReader(b), name: path.Base(name), size: int64(len(b))}, nil
}

func (f *hatFS) draw(w worn) ([]byte, error) {
	in, err := f.FS.Open(w.avatar.Sheet)
	if err != nil {
		return nil, err
	}
	defer in.Close()
	sheet, err := png.Decode(in)
	if err != nil {
		return nil, err
	}
	m := f.pack.Manifest
	rows := map[string]hats.Row{}
	for name, a := range m.Animations {
		rows[name] = hats.Row{Row: a.Row, Frames: a.Frames}
	}
	var b bytes.Buffer
	err = png.Encode(&b, w.hat.Wear(sheet, image.Pt(m.Frame.Width, m.Frame.Height), *w.avatar.Head, rows))
	return b.Bytes(), err
}

// checkHead checks that there's somewhere for a hat in every frame.
func checkHead(r *Report, label string, a Avatar, m Manifest) {
	if a.Head == nil {
		return
	}
	if a.Head.Width < 1 || a.Head.Width > m.Frame.Width {
		r.errorf("%s: head width is %d; must be 1 to %d", label, a.Head.Width, m.Frame.Width)
	}
	names := make([]string, 0, len(m.Animations))
	for name := range m.Animations {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		tops, frames := a.Head.Tops[name], m.Animations[name].Frames
		if len(tops) != frames {
			r.errorf("%s: head has %d tops for %q, which has %d frames", label, len(tops), name, frames)
		}
		for i, t := range tops {
			if t[0] < 0 || t[1] < 0 || t[0] > m.Frame.Width || t[1] > m.Frame.Height {
				r.errorf("%s: head: %s frame %d is at (%d,%d), outside the frame", label, name, i+1, t[0], t[1])
			}
		}
	}
	for name := range a.Head.Tops {
		if _, ok := m.Animations[name]; !ok {
			r.errorf("%s: head has tops for %q, which isn't an animation here", label, name)
		}
	}
}
