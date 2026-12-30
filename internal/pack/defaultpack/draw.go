// Package defaultpack is the pack spritewright ships with: a few small
// characters drawn by code, so they're CC0 by construction and anyone can
// regenerate them. Run `go generate ./internal/pack/defaultpack` after
// changing the drawing; a test fails when the committed files drift.
//
// They're placeholders until an artist makes a real pack (#14).
package defaultpack

//go:generate go run ./gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"

	"github.com/castwright/spritewright/internal/pack"
)

// Frame size and layout. Sheets face right; the overlay mirrors them.
const (
	frameW = 32
	frameH = 32
)

var animations = map[string]pack.Animation{
	"idle":   {Row: 0, Frames: 4, FPS: 4, Loop: true},
	"walk":   {Row: 1, Frames: 6, FPS: 10, Loop: true},
	"jump":   {Row: 2, Frames: 4, FPS: 10},
	"fall":   {Row: 3, Frames: 2, FPS: 6, Loop: true},
	"attack": {Row: 4, Frames: 4, FPS: 12},
}

// palette is one character's colours.
type palette struct {
	body, shade, outline, eye, extra color.NRGBA
}

type character struct {
	id, name string
	shape    string // slime or bot
	pal      palette
	others   []recolor // the palettes it also comes in
}

// recolor is the body in another colour; the eyes and extras stay.
type recolor struct {
	id, name             string
	body, shade, outline uint32
}

func rgb(hex uint32) color.NRGBA {
	return color.NRGBA{uint8(hex >> 16), uint8(hex >> 8), uint8(hex), 0xff}
}

func hex(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }

var characters = []character{
	{"slime", "Slime", "slime", palette{rgb(0x6ad15a), rgb(0x3f9b3a), rgb(0x1d3b1a), rgb(0x10140f), rgb(0xd8f7c8)}, []recolor{
		{"orange", "Orange", 0xf59a3c, 0xbd6420, 0x4a230a}, {"purple", "Purple", 0xa77bf0, 0x7349b8, 0x2b1750},
	}},
	{"berry", "Berry", "slime", palette{rgb(0xf06aa8), rgb(0xb8437c), rgb(0x4a1730), rgb(0x1a0c12), rgb(0x5ac24a)}, []recolor{
		{"blue", "Blue", 0x5f83f2, 0x3b57b8, 0x15204f}, {"gold", "Gold", 0xf7cf4a, 0xc2952a, 0x4d370c},
	}},
	{"frost", "Frost", "slime", palette{rgb(0x7fd0f5), rgb(0x4a96c4), rgb(0x173a52), rgb(0x0d1a24), rgb(0xffffff)}, []recolor{
		{"mint", "Mint", 0x9af0cf, 0x56b894, 0x174a38}, {"rose", "Rose", 0xf9b3c4, 0xc97a90, 0x542636},
	}},
	{"bot", "Bot", "bot", palette{rgb(0xb7bcc6), rgb(0x7c828f), rgb(0x2b2e35), rgb(0x40e0ff), rgb(0xff5a4a)}, []recolor{
		{"gold", "Gold", 0xe8c35a, 0xad8430, 0x3d2c0c}, {"dark", "Dark", 0x5c6273, 0x3c4150, 0x14161c},
	}},
}

// pose is one frame's shape: how tall and wide the body is, how high it
// floats, and what the extras are doing.
type pose struct {
	w, h   float64 // body radii
	lift   int     // pixels off the ground
	lean   float64 // forward offset of the body
	blink  bool
	step   int // walking: -1, 0 or 1 for which foot is forward
	swipe  int // attack: 0 none, 1..3 swipe frames
	squint bool
}

func poses(anim string) []pose {
	switch anim {
	case "idle":
		return []pose{{w: 10, h: 9}, {w: 10.5, h: 8.5}, {w: 10, h: 9, blink: true}, {w: 9.5, h: 9.5}}
	case "walk":
		return []pose{
			{w: 10, h: 9, step: 1}, {w: 9.5, h: 9.5, lift: 1, step: 0}, {w: 10, h: 9, step: -1},
			{w: 10, h: 9, step: -1}, {w: 9.5, h: 9.5, lift: 1, step: 0}, {w: 10, h: 9, step: 1},
		}
	case "jump":
		return []pose{{w: 11.5, h: 7, squint: true}, {w: 8.5, h: 11, lift: 4}, {w: 9, h: 10, lift: 9}, {w: 9.5, h: 9.5, lift: 12}}
	case "fall":
		return []pose{{w: 10.5, h: 9, lift: 8}, {w: 10, h: 9.5, lift: 6}}
	case "attack":
		return []pose{{w: 9.5, h: 9.5, lean: -2, squint: true}, {w: 10, h: 9, lean: 3, swipe: 1}, {w: 10, h: 9, lean: 3, swipe: 2}, {w: 10, h: 9, lean: 1, swipe: 3}}
	}
	return nil
}

// drawFrame draws one character in one pose into img at (ox, oy).
func drawFrame(img *image.NRGBA, ox, oy int, c character, p pose) {
	set := func(x, y int, col color.NRGBA) {
		if x >= 0 && x < frameW && y >= 0 && y < frameH {
			img.SetNRGBA(ox+x, oy+y, col)
		}
	}
	groundY := 31  // anchor row
	const legs = 2 // feet show below the body
	cx := 16.0 + p.lean
	cy := float64(groundY-p.lift-legs) - p.h

	inside := func(x, y float64) bool {
		if c.shape == "bot" {
			dx := math.Abs(x-cx) / p.w
			dy := math.Abs(y-cy) / p.h
			return math.Pow(dx, 4)+math.Pow(dy, 4) <= 1 // a rounded box
		}
		dx := (x - cx) / p.w
		dy := (y - cy) / p.h
		return dx*dx+dy*dy <= 1
	}

	// Feet first, so the body covers their tops. Walking moves one forward
	// and the other back.
	for _, f := range []struct{ x, fwd int }{{-4, -1}, {4, 1}} {
		fx := int(cx) + f.x + 2*p.step*f.fwd
		fy := groundY - p.lift
		for dx := -1; dx <= 1; dx++ {
			set(fx+dx, fy, c.pal.outline)
			set(fx+dx, fy-1, c.pal.shade)
			set(fx+dx, fy-2, c.pal.shade)
		}
		set(fx-2, fy, c.pal.outline)
		set(fx+2, fy, c.pal.outline)
		set(fx-2, fy-1, c.pal.outline)
		set(fx+2, fy-1, c.pal.outline)
	}

	// Body with a one-pixel outline and a shaded lower half.
	for y := 0; y < frameH; y++ {
		for x := 0; x < frameW; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if !inside(fx, fy) {
				continue
			}
			edge := !inside(fx-1, fy) || !inside(fx+1, fy) || !inside(fx, fy-1) || !inside(fx, fy+1)
			switch {
			case edge:
				set(x, y, c.pal.outline)
			case fy > cy+p.h*0.35:
				set(x, y, c.pal.shade)
			default:
				set(x, y, c.pal.body)
			}
		}
	}

	// A highlight on the upper back.
	hi := lighten(c.pal.body)
	hx, hy := int(cx-p.w*0.45), int(cy-p.h*0.45)
	set(hx, hy, hi)
	set(hx+1, hy, hi)
	set(hx, hy+1, hi)

	// Eyes, toward the front (right).
	ex, ey := int(cx+p.w*0.25), int(cy-p.h*0.1)
	for _, x := range []int{ex, ex + 4} {
		switch {
		case p.blink:
			set(x, ey+1, c.pal.eye)
			set(x+1, ey+1, c.pal.eye)
		case p.squint:
			set(x, ey, c.pal.eye)
			set(x+1, ey+1, c.pal.eye)
		default:
			set(x, ey, c.pal.eye)
			set(x, ey+1, c.pal.eye)
		}
	}

	// Extras: a bot's antenna, a berry's leaf.
	top := int(cy - p.h)
	switch c.id {
	case "bot":
		for y := top - 3; y < top; y++ {
			set(int(cx), y, c.pal.outline)
		}
		set(int(cx), top-4, c.pal.extra)
		set(int(cx)+1, top-4, c.pal.extra)
		set(int(cx), top-5, c.pal.extra)
	case "berry":
		set(int(cx)-1, top, c.pal.extra)
		set(int(cx), top-1, c.pal.extra)
		set(int(cx)+1, top-1, c.pal.extra)
		set(int(cx)+2, top-2, c.pal.extra)
	}

	// Attack: a swipe arc in front, growing then fading.
	if p.swipe > 0 {
		col := color.NRGBA{0xff, 0xff, 0xff, uint8(255 - 60*(p.swipe-1))}
		r := 5.0 + float64(p.swipe)
		sx, sy := cx+p.w-3, cy
		for a := -1.1; a <= 1.1; a += 0.05 {
			for _, rr := range []float64{r, r + 1} {
				set(int(sx+rr*math.Cos(a)), int(sy+rr*math.Sin(a)), col)
			}
		}
	}
}

// lighten mixes col halfway to white.
func lighten(col color.NRGBA) color.NRGBA {
	return color.NRGBA{col.R/2 + 128, col.G/2 + 128, col.B/2 + 128, 0xff}
}

// sheet draws one character's whole sprite sheet.
func sheet(c character) *image.NRGBA {
	rows, cols := 0, 0
	for _, a := range animations {
		rows = max(rows, a.Row+1)
		cols = max(cols, a.Frames)
	}
	img := image.NewNRGBA(image.Rect(0, 0, cols*frameW, rows*frameH))
	for name, a := range animations {
		for i, p := range poses(name)[:a.Frames] {
			drawFrame(img, i*frameW, a.Row*frameH, c, p)
		}
	}
	return img
}

// Manifest is the default pack's pack.json.
func Manifest() pack.Manifest {
	m := pack.Manifest{
		Schema:     "../../../../schemas/pack.schema.json",
		Format:     pack.Format,
		Name:       "Spritewright default",
		Author:     "spritewright contributors",
		License:    "CC0-1.0",
		Homepage:   "https://github.com/castwright/spritewright",
		Frame:      pack.Size{Width: frameW, Height: frameH},
		Anchor:     pack.Point{X: 16, Y: 31},
		Animations: animations,
	}
	for _, c := range characters {
		a := pack.Avatar{ID: c.id, Name: c.name, Sheet: c.id + ".png"}
		for _, o := range c.others {
			a.Palettes = append(a.Palettes, pack.Palette{ID: o.id, Name: o.name, Colors: map[string]string{
				hex(c.pal.body): hex(rgb(o.body)), hex(c.pal.shade): hex(rgb(o.shade)), hex(c.pal.outline): hex(rgb(o.outline)),
				hex(lighten(c.pal.body)): hex(lighten(rgb(o.body))),
			}})
		}
		m.Avatars = append(m.Avatars, a)
	}
	return m
}

// Generate returns every file of the default pack by name.
func Generate() (map[string][]byte, error) {
	out := map[string][]byte{}
	m, err := json.MarshalIndent(Manifest(), "", "  ")
	if err != nil {
		return nil, err
	}
	out[pack.ManifestName] = append(m, '\n')
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	for _, c := range characters {
		var buf bytes.Buffer
		if err := enc.Encode(&buf, sheet(c)); err != nil {
			return nil, err
		}
		out[c.id+".png"] = buf.Bytes()
	}
	return out, nil
}
