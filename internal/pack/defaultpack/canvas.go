package defaultpack

import (
	"image"
	"image/color"
	"math"
)

// Frame size, and the row feet stand on: the outline goes under it. Sheets
// face right; the overlay mirrors them.
const (
	size   = 48
	ground = size - 2
	middle = size / 2
)

type ink = color.NRGBA

func rgb(hex uint32) ink { return ink{R: uint8(hex >> 16), G: uint8(hex >> 8), B: uint8(hex), A: 0xff} }

// tone is one material in three shades.
type tone struct{ light, mid, dark ink }

func shades(light, mid, dark uint32) tone { return tone{rgb(light), rgb(mid), rgb(dark)} }

var (
	line  = rgb(0x1c1826) // outlines, pupils and mouths
	white = rgb(0xfdfaf2)
	blush = rgb(0xff8f8f)
)

// snap drops the last few digits. They differ between processors, and a shape
// whose edge runs right along a pixel would come out different on each.
func snap(f float64) float64 { return math.Round(f*1e6) / 1e6 }

func round(f float64) int { return int(math.Round(snap(f))) }
func down(f float64) int  { return int(snap(f)) }

// canvas is one frame being drawn.
type canvas struct{ *image.NRGBA }

func newCanvas() canvas { return canvas{image.NewNRGBA(image.Rect(0, 0, size, size))} }

func (c canvas) dot(x, y int, k ink) {
	if image.Pt(x, y).In(c.Rect) {
		c.SetNRGBA(x, y, k)
	}
}

func (c canvas) box(x, y, w, h int, k ink) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			c.dot(i, j, k)
		}
	}
}

// fill colours every pixel whose centre shade says yes to.
func (c canvas) fill(shade func(x, y float64) (ink, bool)) {
	for j := range size {
		for i := range size {
			if k, ok := shade(float64(i)+0.5, float64(j)+0.5); ok {
				c.dot(i, j, k)
			}
		}
	}
}

func inEllipse(x, y, cx, cy, rx, ry float64) bool {
	a, b := (x-cx)/rx, (y-cy)/ry
	return snap(a*a+b*b) <= 1
}

func (c canvas) disc(cx, cy, rx, ry float64, k ink) {
	for j := int(cy - ry - 1); j <= int(cy+ry+1); j++ {
		for i := int(cx - rx - 1); i <= int(cx+rx+1); i++ {
			if inEllipse(float64(i)+0.5, float64(j)+0.5, cx, cy, rx, ry) {
				c.dot(i, j, k)
			}
		}
	}
}

// solid is a rounded thing lit from the upper left. half is how far it goes
// either side of cx at each height, from 0 at the top to 1 at the bottom.
func (c canvas) solid(cx, top, bottom float64, t tone, half func(v float64) float64) {
	h := bottom - top
	wide := half(0.5)
	// How far it goes at height y, less than nothing above and below it.
	reach := func(y float64) float64 {
		v := snap((y - top) / h)
		if v < 0 || v > 1 {
			return -1
		}
		return snap(half(v))
	}
	for j := range size {
		y := float64(j) + 0.5
		here, below := reach(y), reach(y+2.5)
		if here < 0 {
			continue
		}
		for i := range size {
			x := float64(i) + 0.5
			switch {
			case snap(math.Abs(x-cx)) > here:
			case snap(math.Abs(x+2-cx)) > below:
				c.dot(i, j, t.dark)
			case inEllipse(x, y, cx-wide*0.45, top+h*0.27, wide*0.3, h*0.13):
				c.dot(i, j, t.light)
			default:
				c.dot(i, j, t.mid)
			}
		}
	}
}

func (c canvas) ball(cx, cy, rx, ry float64, t tone) {
	c.solid(cx, cy-ry, cy+ry, t, func(v float64) float64 {
		return rx * math.Sqrt(max(0, 1-(2*v-1)*(2*v-1)))
	})
}

// limb is a stroke two pixels thick.
func (c canvas) limb(x0, y0, x1, y1 float64, k ink) {
	n := down(max(math.Abs(x1-x0), math.Abs(y1-y0))) + 1
	for i := range n + 1 {
		t := float64(i) / float64(n)
		c.box(round(x0+(x1-x0)*t), round(y0+(y1-y0)*t), 2, 2, k)
	}
}

// leanAt is how far lean moves row y.
func leanAt(px float64, y int) int { return round(px * float64(ground-y) / 30) }

// lean pushes the top over by px pixels and leaves the feet where they are.
func (c canvas) lean(px float64) canvas {
	if px == 0 {
		return c
	}
	out := newCanvas()
	for y := range size {
		by := leanAt(px, y)
		for x := range size {
			if k := c.NRGBAAt(x, y); k.A > 0 {
				out.dot(x+by, y, k)
			}
		}
	}
	return out
}

// outlined is c with a line around everything on it.
func (c canvas) outlined() canvas {
	out := newCanvas()
	copy(out.Pix, c.Pix)
	for y := range size {
		for x := range size {
			if c.NRGBAAt(x, y).A > 0 {
				continue
			}
			for _, d := range []image.Point{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}} {
				if c.NRGBAAt(x+d.X, y+d.Y).A > 0 {
					out.dot(x, y, line)
					break
				}
			}
		}
	}
	return out
}
