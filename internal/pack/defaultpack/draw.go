// Package defaultpack is the pack spritewright ships with: characters drawn
// by code, so they're CC0 by construction and anyone can regenerate them. Run
// `go generate ./internal/pack/defaultpack` after changing the drawing; a test
// fails when the committed files drift.
//
// characters.go is who's in it, poses.go is how they move, and canvas.go is
// what they're drawn with.
package defaultpack

//go:generate go run ./gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"regexp"
	"strings"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/hats"
)

// sheet draws one character's whole sprite sheet, and says where its head is.
func sheet(ch character) (*image.NRGBA, hats.Head) {
	head := hats.Head{Width: ch.head, Tops: map[string][][2]int{}}
	rows, cols := 0, 0
	for _, a := range animations {
		rows, cols = max(rows, a.Row+1), max(cols, a.Frames)
	}
	img := image.NewNRGBA(image.Rect(0, 0, cols*size, rows*size))
	for name, a := range animations {
		for i := range a.Frames {
			p := poseOf(name, i)
			c := newCanvas()
			hx, hy := ch.draw(c, p, ch.skin)
			top := round(hy) - 1 // the outline's on top of it
			head.Tops[name] = append(head.Tops[name], [2]int{round(hx) + leanAt(p.lean, top), max(0, top)})
			at := image.Rect(i*size, a.Row*size, (i+1)*size, (a.Row+1)*size)
			draw.Draw(img, at, c.lean(p.lean).outlined(), image.Point{}, draw.Src)
		}
	}
	return img, head
}

// points is a list of a head's places, which reads better on one line.
var points = regexp.MustCompile(`\[\s*\[[\s\d,\[\]]*\]\s*\]`)

func hex(c ink) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

// manifest is the default pack's pack.json. heads is where each character's is.
func manifest(heads map[string]hats.Head) pack.Manifest {
	m := pack.Manifest{
		Schema:     "../../../../schemas/pack.schema.json",
		Format:     pack.Format,
		Name:       "Spritewright default",
		Author:     "spritewright contributors",
		License:    "CC0-1.0",
		Homepage:   "https://github.com/castwright/spritewright",
		Frame:      pack.Size{Width: size, Height: size},
		Anchor:     pack.Point{X: middle, Y: size - 1},
		Animations: animations,
	}
	for _, ch := range characters {
		head := heads[ch.id]
		a := pack.Avatar{ID: ch.id, Name: ch.name, Sheet: ch.id + ".png", Head: &head}
		for _, o := range ch.others {
			a.Palettes = append(a.Palettes, pack.Palette{ID: o.id, Name: o.name, Colors: map[string]string{
				hex(ch.skin.light): hex(o.skin.light), hex(ch.skin.mid): hex(o.skin.mid), hex(ch.skin.dark): hex(o.skin.dark),
			}})
		}
		m.Avatars = append(m.Avatars, a)
	}
	return m
}

// Generate returns every file of the default pack by name.
func Generate() (map[string][]byte, error) {
	out := map[string][]byte{}
	heads := map[string]hats.Head{}
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	for _, ch := range characters {
		img, head := sheet(ch)
		heads[ch.id] = head
		var buf bytes.Buffer
		if err := enc.Encode(&buf, img); err != nil {
			return nil, err
		}
		out[ch.id+".png"] = buf.Bytes()
	}
	m, err := json.MarshalIndent(manifest(heads), "", "  ")
	if err != nil {
		return nil, err
	}
	out[pack.ManifestName] = append(points.ReplaceAllFunc(m, func(b []byte) []byte {
		return []byte(strings.Join(strings.Fields(string(b)), " "))
	}), '\n')
	return out, nil
}
