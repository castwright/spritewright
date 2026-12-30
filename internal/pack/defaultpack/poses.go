package defaultpack

import (
	"math"

	"github.com/castwright/spritewright/internal/pack"
)

var animations = map[string]pack.Animation{
	"idle":   {Row: 0, Frames: 6, FPS: 5, Loop: true},
	"walk":   {Row: 1, Frames: 6, FPS: 10, Loop: true},
	"jump":   {Row: 2, Frames: 4, FPS: 10},
	"fall":   {Row: 3, Frames: 2, FPS: 6, Loop: true},
	"attack": {Row: 4, Frames: 6, FPS: 12},
	"sit":    {Row: 5, Frames: 4, FPS: 10},
	"stand":  {Row: 6, Frames: 4, FPS: 12},
	"dance":  {Row: 7, Frames: 6, FPS: 7, Loop: true},
	"hug":    {Row: 8, Frames: 6, FPS: 5, Loop: true},
}

// pose is what a character's doing in one frame.
type pose struct {
	squash float64 // 1 is flat and wide, -1 tall and thin
	lift   float64 // pixels off the ground
	step   float64 // walking: 1 has the front foot forward, -1 the back one
	raised float64 // how high the foot that's coming forward is
	lean   float64 // pixels the head's ahead of the feet
	sit    float64 // 0 standing, 1 down
	arms   float64 // 0 hanging, 1 up
	sway   float64 // -1 to 1, for whatever dangles
	blink  bool
	shout  bool
	hug    float64 // how far the arms go round someone in front, 0 to 1
	swipe  int     // the attack's arc: 1 to 3, and 0 for none
}

func poseOf(anim string, i int) pose {
	turn := math.Sin(2 * math.Pi * float64(i) / 6)
	switch anim {
	case "idle":
		return pose{squash: []float64{0, 0.15, 0.3, 0.3, 0.15, 0}[i], sway: turn, blink: i == 4}
	case "walk":
		return pose{
			step: []float64{1, 0.4, -0.4, -1, -0.4, 0.4}[i], raised: []float64{0, 2, 2, 0, 2, 2}[i],
			lift: []float64{0, 1, 1, 0, 1, 1}[i], squash: []float64{0.25, -0.15, -0.1, 0.25, -0.15, -0.1}[i],
			lean: 1, sway: turn, arms: 0.2 + 0.2*turn,
		}
	case "jump":
		return pose{
			lift: []float64{0, 3, 6, 8}[i], squash: []float64{0.8, -0.7, -0.4, -0.1}[i],
			arms: []float64{0, 0.7, 1, 1}[i], sway: -1,
		}
	case "fall":
		return pose{lift: []float64{6, 4}[i], squash: -0.25, arms: 1, sway: 1, shout: true}
	case "attack":
		return pose{
			lean: []float64{-3, -5, 5, 6, 4, 1}[i], squash: []float64{0.3, 0.5, -0.3, -0.2, 0, 0}[i],
			arms: []float64{0.4, 0.8, 0.5, 0.4, 0.2, 0}[i], swipe: []int{0, 0, 1, 2, 3, 0}[i], shout: i > 0 && i < 5,
		}
	case "sit":
		return pose{sit: float64(i+1) / 4, squash: float64(i+1) * 0.1}
	case "stand":
		return pose{sit: float64(3-i) / 4, squash: float64(3-i) * 0.1}
	case "dance":
		return pose{
			lean: []float64{-4, 0, 4, 4, 0, -4}[i], lift: []float64{0, 3, 0, 0, 3, 0}[i], squash: []float64{0.4, -0.4, 0.4, 0.4, -0.4, 0.4}[i],
			step: []float64{0.6, 0, -0.6, -0.6, 0, 0.6}[i], arms: []float64{1, 0.5, 0, 0, 0.5, 1}[i], sway: []float64{1, 0, -1, -1, 0, 1}[i],
		}
	case "hug": // two squeezes and a rock
		return pose{
			lean: []float64{2, 3, 4, 4, 4, 3}[i], squash: []float64{0, 0.15, 0.35, 0.15, 0.35, 0.15}[i],
			hug: []float64{0.7, 0.9, 1, 0.9, 1, 0.9}[i], sway: turn,
		}
	}
	return pose{}
}

// base is where the character stands in this pose.
func (p pose) base() float64 { return ground + 1 - p.lift }

// stretch is a w × h body squashed: what it loses in height it gains in width.
func (p pose) stretch(w, h float64) (float64, float64) {
	return w * (1 + 0.14*p.squash), h * (1 - 0.14*p.squash)
}

// feet draws two, gap apart on legs that tall, and returns where the body
// rests. Sitting down, they stick out in front.
func (c canvas) feet(p pose, gap, legs float64, leg, foot ink) float64 {
	base := p.base()
	legs *= 1 - p.sit
	for _, side := range []float64{-1, 1} {
		x := middle + side*gap - 1
		fx, fy := x+p.step*side*3, base-2
		if p.step*side > 0 || (p.step != 0 && math.Abs(p.step) < 1 && side > 0) {
			fy -= p.raised
		}
		if p.sit > 0.5 {
			c.box(down(x+3), down(base)-2, 5, 2, foot)
			c.box(down(x+6), down(base)-3, 2, 1, foot)
			continue
		}
		if legs > 1 {
			c.limb(x, base-legs-2, fx, fy, leg)
		}
		c.box(round(fx)-1, down(fy), 5, 2, foot)
	}
	return base - 1 - legs
}

// eyes draws a pair looking right, y at their top, and says where the mouth
// under them goes.
func (c canvas) eyes(p pose, x, y, gap float64) (int, int) {
	l, r, t := round(x-gap/2)-1, round(x+gap/2)-1, round(y)
	for _, e := range []int{l, r} {
		if p.hug > 0 {
			c.happy(e, t, line)
			continue
		}
		if p.blink {
			c.box(e, t+2, 3, 1, line)
			continue
		}
		c.box(e, t, 2, 4, line)
		c.dot(e, t, white)
	}
	if p.shout && (p.swipe > 0 || p.lean < 0) { // cross about it
		c.dot(l-1, t-2, line)
		c.dot(l, t-2, line)
		c.dot(l+1, t-1, line)
		c.dot(r+2, t-2, line)
		c.dot(r+1, t-2, line)
		c.dot(r, t-1, line)
	}
	return (l + r) / 2, t + 4
}

// happy is an eye shut in a smile.
func (c canvas) happy(x, y int, k ink) {
	c.box(x-1, y+1, 1, 2, k)
	c.box(x, y, 2, 1, k)
	c.box(x+2, y+1, 1, 2, k)
}

// face draws eyes and a mouth, looking right. y is the eyes' top.
func (c canvas) face(p pose, x, y, gap float64) {
	m, t := c.eyes(p, x, y, gap)
	if p.shout {
		c.box(m, t+1, 3, 3, line)
		c.box(m, t+3, 3, 1, blush)
		return
	}
	c.dot(m-1, t, line)
	c.box(m, t+1, 3, 1, line)
	c.dot(m+3, t, line)
}

// hands draws a pair of arms from the shoulders, w either side at height y.
func (c canvas) hands(p pose, w, y float64, k ink) {
	if p.hug > 0 { // both of them round whoever's in front
		c.limb(middle+w-3, y-1, middle+w+5*p.hug, y-3, k)
		c.limb(middle+w-3, y+3, middle+w+4*p.hug, y+3, k)
		return
	}
	for _, side := range []float64{-1, 1} {
		x := middle + side*w - 1
		up := p.arms
		if p.swipe > 0 && side > 0 {
			c.limb(x, y, x+5, y-1, k)
			continue
		}
		c.limb(x, y, x+side*(3+up), y+4-9*up, k)
	}
}

// slash is the attack's arc in front, fading as it goes.
func (c canvas) slash(p pose, y float64) {
	if p.swipe == 0 {
		return
	}
	k := white
	k.A = []uint8{255, 200, 120}[p.swipe-1]
	r := 8 + float64(p.swipe)
	from, to := -1.2, []float64{0.2, 1.1, 1.3}[p.swipe-1]
	if p.swipe == 3 {
		from = 0
	}
	for a := from; a <= to; a += 0.03 {
		thick := 2.5 * math.Cos(a)
		for d := 0.0; d < thick; d += 0.5 {
			x, y := down(33+(r-d)*math.Cos(a)), down(y+(r-d)*1.2*math.Sin(a))
			if x < size && y >= 0 && y < size && c.NRGBAAt(x, y).A == 0 {
				c.dot(x, y, k)
			}
		}
	}
}
