package defaultpack

import (
	"image"
	"image/draw"
	"math"
)

// character is one avatar: how it's drawn, and the colours it comes in. The
// first look is its own; each of the others swaps skin's three shades.
type character struct {
	id, name string
	skin     tone
	head     int                                              // about how wide the head is
	draw     func(c canvas, p pose, skin tone) (x, y float64) // returns the top of the head
	others   []look
}

type look struct {
	id, name string
	skin     tone
}

var characters = []character{
	{"slime", "Slime", shades(0xc9f7a0, 0x74d65a, 0x3f9c48), 16, slime, []look{
		{"orange", "Orange", shades(0xffe0a3, 0xf7a243, 0xc96a24)}, {"purple", "Purple", shades(0xe0c4ff, 0xa87cf0, 0x714ab8)},
	}},
	{"berry", "Berry", shades(0xffb3bd, 0xf0506e, 0xb52c56), 14, berry, []look{
		{"blue", "Blue", shades(0xb3ccff, 0x5f83f2, 0x3b55b5)}, {"gold", "Gold", shades(0xfff0a8, 0xf7c93f, 0xc78f24)},
	}},
	{"frost", "Frost", shades(0xf2fcff, 0xa5e0f7, 0x64acd9), 16, frost, []look{
		{"mint", "Mint", shades(0xeefff6, 0xa2efcb, 0x5cbf98)}, {"rose", "Rose", shades(0xfff0f4, 0xf9b8cb, 0xcf7f9c)},
	}},
	{"bot", "Bot", shades(0xf0f3f7, 0xb9c0cc, 0x7d8696), 16, bot, []look{
		{"gold", "Gold", shades(0xfff1b8, 0xe8bf4f, 0xa97e2c)}, {"dark", "Dark", shades(0x9aa3b8, 0x5c657a, 0x3b4152)},
	}},
	{"ghost", "Ghost", shades(0xffffff, 0xe9ebfa, 0xb4b8de), 14, ghost, []look{
		{"green", "Green", shades(0xf0ffe6, 0xb9f0a4, 0x7abf7d)}, {"pink", "Pink", shades(0xfff0fa, 0xf9bfe3, 0xc984b8)},
	}},
	{"toadstool", "Toadstool", shades(0xff9d8a, 0xe23d3d, 0x9e2440), 16, toadstool, []look{
		{"blue", "Blue", shades(0xa3dcff, 0x3f8fe0, 0x2b57a3)}, {"purple", "Purple", shades(0xdcb0ff, 0x9a55d9, 0x643099)},
	}},
	{"duck", "Duck", shades(0xfff4ad, 0xffd23f, 0xdb9a28), 12, duck, []look{
		{"white", "White", shades(0xfffffe, 0xeeeef2, 0xb7bccb)}, {"brown", "Brown", shades(0xd9b38c, 0xa6764d, 0x6f4a35)},
	}},
	{"frog", "Frog", shades(0xc5f28c, 0x67b847, 0x3b7d3f), 14, frog, []look{
		{"blue", "Blue", shades(0xa8ecff, 0x3fa9d9, 0x2a6b9e)}, {"red", "Red", shades(0xffb494, 0xe05a3a, 0x9c3336)},
	}},
	{"cactus", "Cactus", shades(0xb5e68a, 0x5dab56, 0x35744a), 12, cactus, []look{
		{"teal", "Teal", shades(0xa8f0dc, 0x3fae9c, 0x28716f)}, {"purple", "Purple", shades(0xd9b8f5, 0x9067c2, 0x5c3f8a)},
	}},
	{"pumpkin", "Pumpkin", shades(0xffc27a, 0xf2842c, 0xb8501f), 16, pumpkin, []look{
		{"white", "White", shades(0xfffffb, 0xf0eadb, 0xbfb29c)}, {"green", "Green", shades(0xd3e88a, 0x86a83c, 0x56702d)},
	}},
	{"toast", "Toast", shades(0xf2c27e, 0xcf8a45, 0x935428), 16, toast, []look{
		{"burnt", "Burnt", shades(0x7d6257, 0x503b37, 0x2e2226)}, {"moldy", "Moldy", shades(0xb9cf9a, 0x7f9c6a, 0x4f6b52)},
	}},
	{"penguin", "Penguin", shades(0x7f93c4, 0x46557f, 0x2d3757), 14, penguin, []look{
		{"teal", "Teal", shades(0x8fe3dc, 0x2f9c9c, 0x1f6672)}, {"plum", "Plum", shades(0xd7a3dc, 0x8c4a94, 0x5c2f68)},
	}},
	{"snail", "Snail", shades(0xffc9a0, 0xe0784a, 0xa04a3a), 14, snail, []look{
		{"blue", "Blue", shades(0xb8dcff, 0x5a94e0, 0x3a5fa8)}, {"green", "Green", shades(0xd2f0a0, 0x7cb84a, 0x4a7f3c)},
	}},
	{"octopus", "Octopus", shades(0xf0b8ff, 0xb768dc, 0x7c3fa4), 16, octopus, []look{
		{"orange", "Orange", shades(0xffcf9e, 0xf58a4b, 0xb9532f)}, {"teal", "Teal", shades(0xb0f5e6, 0x45bfae, 0x2b7d7f)},
	}},
	{"coffee", "Coffee", shades(0xc4f0e6, 0x5cb8a8, 0x37807c), 16, coffee, []look{
		{"red", "Red", shades(0xffb0a3, 0xdd4f48, 0x97303f)}, {"white", "White", shades(0xfffffe, 0xecebf0, 0xb3b4c6)},
	}},
	{"crab", "Crab", shades(0xffb48f, 0xf0603c, 0xad3838), 16, crab, []look{
		{"blue", "Blue", shades(0xa8d8ff, 0x4a90dc, 0x2f5c9e)}, {"sand", "Sand", shades(0xfff0c8, 0xe6c088, 0xa8805a)},
	}},
	{"bee", "Bee", shades(0xfff2a0, 0xffc931, 0xd18f24), 12, bee, []look{
		{"pink", "Pink", shades(0xffd6e8, 0xff8fbd, 0xc95a8e)}, {"lime", "Lime", shades(0xf0ffa8, 0xb8dc3c, 0x7f9e2c)},
	}},
	{"cupcake", "Cupcake", shades(0xffe0ee, 0xff9cc6, 0xcf6498), 14, cupcake, []look{
		{"mint", "Mint", shades(0xe0fff0, 0x92e6c0, 0x56aa8c)}, {"chocolate", "Chocolate", shades(0xc49878, 0x86553d, 0x573229)},
	}},
	{"fishbowl", "Fishbowl", shades(0xffd08a, 0xff8a34, 0xcc5426), 16, fishbowl, []look{
		{"red", "Red", shades(0xffa8a8, 0xe84458, 0xa02a4c)}, {"purple", "Purple", shades(0xdcc0ff, 0x9468e0, 0x6040a4)},
	}},
	{"ufo", "UFO", shades(0xf4f0ff, 0xb4a8d8, 0x7468a0), 12, ufo, []look{
		{"gold", "Gold", shades(0xfff4c0, 0xe6b84a, 0xa4762e)}, {"red", "Red", shades(0xffb8b0, 0xe05050, 0x983048)},
	}},
	{"speaker", "Speaker", shades(0xa89cff, 0x6a58e0, 0x43389c), 16, speaker, []look{
		{"black", "Black", shades(0x8a8a9c, 0x4c4c5c, 0x32323f)}, {"orange", "Orange", shades(0xffd0a0, 0xf28c3a, 0xb05a28)},
	}},
}

func slime(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(14, 22)
	h *= 1 - 0.3*p.sit
	base := p.base()
	lift := 0.0
	if p.step != 0 { // no feet: it hops along
		lift = p.raised * 1.5
	}
	top := base - lift - h
	c.solid(middle, top, base-lift, skin, func(v float64) float64 {
		dome := w * math.Pow(max(0, 1-math.Pow(1-v, 2.8)), 0.45)
		if v > 0.86 { // it spreads where it sits
			dome += 1.5
		}
		return dome
	})
	c.box(down(middle-w*0.45), down(top+h*0.3), 2, 3, white)
	c.dot(down(middle-w*0.45)+2, down(top+h*0.3)-1, white)
	c.face(p, middle+3, top+h*0.42, 9)
	if p.hug > 0 { // no arms either, so it makes some
		c.limb(middle+w-2, top+h*0.55, middle+w+4*p.hug, top+h*0.5, skin.mid)
		c.limb(middle+w-2, top+h*0.8, middle+w+4*p.hug, top+h*0.75, skin.dark)
	}
	c.slash(p, top+h*0.5)
	return middle, top
}

func berry(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 23)
	base := c.feet(p, 4, 4, skin.dark, rgb(0x5a3a2e))
	top := base - h
	c.hands(p, w-1, top+h*0.5, skin.dark)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v < 0.36 { // round shoulders, then down to a point
			return w * math.Sqrt(max(0, 1-math.Pow((0.36-v)/0.37, 2.6)))
		}
		return w * math.Sqrt(max(0, 1-math.Pow((v-0.36)/0.65, 2.1)))
	})
	for _, s := range [][2]float64{{-0.62, 0.42}, {-0.35, 0.62}, {-0.1, 0.8}, {-0.72, 0.25}, {0.2, 0.86}, {0.72, 0.62}, {-0.3, 0.3}} {
		c.box(down(middle+s[0]*w), down(top+s[1]*h), 1, 2, rgb(0xffe9a8))
	}
	leaf, leafDark := rgb(0x6cc24a), rgb(0x3f8a3d)
	for i, x := range []float64{-7, -3, 1, 5} {
		c.limb(middle, top, middle+x+1, top+3+float64(i%2), leaf)
	}
	c.box(middle-5, down(top)-1, 11, 2, leaf)
	c.limb(middle, top-1, middle+1+p.sway, top-5, leafDark)
	c.face(p, middle+2, top+h*0.36, 9)
	c.slash(p, top+h*0.5)
	return middle, top
}

func frost(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 22)
	base := c.feet(p, 5, 4, skin.dark, skin.dark)
	top := base - h
	c.hands(p, w-1, top+h*0.55, skin.dark)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v < 0.05 || v > 0.95 {
			return w - 1
		}
		return w
	})
	// A lit top face and a corner, so it's a block and not a square.
	c.box(down(middle-w)+1, down(top), down(2*w)-2, 4, skin.light)
	c.box(down(middle-w)+3, down(top)+8, 2, 5, white)
	c.box(down(middle-w)+3, down(top)+15, 2, 2, white)
	// Snow on top, dripping.
	snow := rgb(0xfffffd)
	c.box(down(middle-w), down(top)-2, down(2*w), 3, snow)
	c.box(down(middle-w)+2, down(top)-3, down(2*w)-5, 1, snow)
	for i, d := range []int{3, 1, 4, 2} {
		c.box(down(middle-w)+2+i*6, down(top), 3, d, snow)
	}
	c.face(p, middle+3, top+h*0.42, 10)
	c.slash(p, top+h*0.5)
	return middle, top - 3
}

func bot(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 18)
	base := c.feet(p, 5, 6, rgb(0x565d6b), rgb(0x3a3f4b))
	top := base - h
	c.hands(p, w-1, top+h*0.7, rgb(0x565d6b))
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v < 0.07 || v > 0.93 {
			return w - 2
		}
		if v < 0.14 || v > 0.86 {
			return w - 1
		}
		return w
	})
	screen, glow := rgb(0x232838), rgb(0x5cf0ff)
	x, y := middle-7, down(top)+4
	c.box(x, y, 17, 10, screen)
	c.box(x+1, y-1, 15, 12, screen)
	switch {
	case p.hug > 0:
		c.happy(x+4, y+2, glow)
		c.happy(x+11, y+2, glow)
		c.box(x+7, y+8, 4, 1, glow)
		c.dot(x+6, y+7, glow)
		c.dot(x+11, y+7, glow)
	case p.blink:
		c.box(x+4, y+4, 3, 1, glow)
		c.box(x+11, y+4, 3, 1, glow)
	case p.shout && p.swipe == 0 && p.lean == 0: // a fall, not a fight
		c.box(x+4, y+1, 3, 4, glow)
		c.box(x+11, y+1, 3, 4, glow)
		c.box(x+7, y+6, 4, 3, glow)
	case p.shout:
		c.box(x+3, y+2, 3, 2, rgb(0xff6a5c))
		c.box(x+5, y+3, 2, 2, rgb(0xff6a5c))
		c.box(x+12, y+2, 3, 2, rgb(0xff6a5c))
		c.box(x+11, y+3, 2, 2, rgb(0xff6a5c))
		c.box(x+6, y+7, 6, 2, rgb(0xff6a5c))
	default:
		c.box(x+4, y+2, 3, 4, glow)
		c.box(x+11, y+2, 3, 4, glow)
		c.box(x+7, y+8, 4, 1, glow)
		c.dot(x+6, y+7, glow)
		c.dot(x+11, y+7, glow)
	}
	c.box(middle-10, down(top)+7, 1, 4, skin.dark)
	tip := round(p.sway * 1.5)
	c.limb(middle-1, top-1, middle-1+float64(tip), top-4, rgb(0x565d6b))
	c.box(middle-2+tip, down(top)-7, 4, 3, rgb(0xff6a5c))
	c.dot(middle-1+tip, down(top)-7, white)
	c.slash(p, top+h*0.5)
	return middle, top
}

func ghost(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(11.5, 28)
	hover := (3 + p.sway) * (1 - p.sit)
	base := p.base() - hover
	top := base - h*(1-0.25*p.sit)
	c.hands(p, w-1, top+h*0.5, skin.mid)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		return w * math.Sqrt(max(0, 1-math.Pow(max(0, 1-v*2.4), 2)))
	})
	// The hem, in points that ripple.
	for i := range 4 {
		x := middle - w + (float64(i)+0.5)*w/2
		cut := 3 + 1.2*math.Sin(p.sway*1.6+float64(i)*1.7)
		c.fill(func(px, py float64) (ink, bool) {
			below := snap(py - (base - cut))
			return ink{}, below > 0 && snap(math.Abs(px-x)) < snap(below*1.1)
		})
	}
	c.face(p, middle+3, top+h*0.3, 9)
	c.box(middle-4, down(top+h*0.3)+4, 2, 1, blush)
	c.box(middle+10, down(top+h*0.3)+4, 2, 1, blush)
	c.slash(p, top+h*0.4)
	return middle, top
}

func toadstool(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(8, 17)
	stem := shades(0xfffaf0, 0xf5e3c8, 0xcfae8e)
	base := c.feet(p, 4, 3, stem.dark, rgb(0x7a4a34))
	top := base - h
	c.hands(p, w-1, top+h*0.55, stem.dark)
	c.solid(middle, top, base, stem, func(v float64) float64 { return w + 1.5*v*v })
	c.face(p, middle+2, top+h*0.4, 8)
	cw, ch := p.stretch(16, 15)
	brim := top + 5
	c.solid(middle+p.sway*0.5, brim-ch, brim, skin, func(v float64) float64 {
		return cw * math.Sqrt(max(0, 1-math.Pow(1-v, 2.4)))
	})
	for _, s := range [][4]float64{{-0.5, 0.62, 3, 2.5}, {0.12, 0.3, 3.4, 2.6}, {0.62, 0.72, 2.4, 2.2}, {-0.12, 0.84, 1.6, 1.3}} {
		c.disc(middle+s[0]*cw, brim-ch+s[1]*ch, s[2], s[3], white)
	}
	c.slash(p, top+h*0.3)
	return middle + p.sway*0.5, brim - ch
}

func duck(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 15)
	beak, beakDark := rgb(0xff9a3c), rgb(0xd9662b)
	base := c.feet(p, 3, 4, beakDark, beak)
	cy := base - h/2
	// A tail that wags, the body, then the head well forward.
	c.limb(middle-w+1, cy-2, middle-w-2, cy-6-p.sway*1.5, skin.mid)
	c.limb(middle-w+2, cy-1, middle-w-1, cy-4-p.sway*1.5, skin.dark)
	c.ball(middle-1, cy, w, h/2+0.5, skin)
	hx, hy := middle+5.0, cy-h/2-5+p.squash
	c.box(down(hx)-5, down(hy)+4, 10, 5, skin.mid)
	c.ball(hx, hy, 8, 7.5, skin)
	c.box(down(hx)+6, down(hy), 6, 2, beak)
	if p.shout {
		c.box(down(hx)+6, down(hy)+2, 4, 2, line)
		c.box(down(hx)+6, down(hy)+4, 5, 1, beakDark)
	} else {
		c.box(down(hx)+6, down(hy)+2, 5, 1, beakDark)
	}
	if p.hug > 0 {
		c.happy(down(hx)+2, down(hy)-2, line)
	} else if p.blink {
		c.box(down(hx)+1, down(hy)-1, 3, 1, line)
	} else {
		c.box(down(hx)+2, down(hy)-3, 2, 4, line)
		c.dot(down(hx)+2, down(hy)-3, white)
	}
	c.limb(hx-2, hy-8, hx-4-p.sway, hy-10, skin.mid)
	// The wing flaps up with the arms.
	c.ball(middle-4+13*p.hug, cy+0.5-4*p.arms-2*p.hug, 6, 3.5+p.arms, tone{skin.mid, skin.dark, skin.dark})
	c.slash(p, cy-2)
	return hx, hy - 7.5
}

func frog(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(13, 17)
	base := c.feet(p, 7, 3*(1+math.Max(0, -p.squash)), skin.dark, skin.mid)
	top := base - h
	c.hands(p, w-2, top+h*0.6, skin.dark)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		return w * math.Sqrt(max(0, 1-math.Pow(math.Abs(v-0.55)/0.62, 2.6)))
	})
	c.disc(middle+1, base-h*0.22, w*0.62, h*0.24, rgb(0xf0f5c0))
	for _, x := range []float64{-5, 8} {
		c.ball(middle+x, top, 4.5, 4.5, skin)
		if p.hug > 0 {
			c.happy(down(middle+x), down(top)-1, line)
			continue
		}
		if p.blink {
			c.box(down(middle+x)-2, down(top), 5, 1, line)
			continue
		}
		c.disc(middle+x+0.5, top-0.5, 3, 3, white)
		c.box(down(middle+x), down(top)-2, 2, 4, line)
	}
	m := down(top + h*0.44)
	if p.shout {
		c.box(middle-4, m, 12, 4, line)
		c.box(middle-1, m+2, 7, 2, blush)
		if p.swipe > 0 { // what a frog attacks with
			reach := float64([]int{8, 11, 5}[p.swipe-1])
			c.limb(middle+5, float64(m)+1, middle+7+reach, float64(m), blush)
			c.disc(middle+8+reach, float64(m)+1, 2.5, 2.5, rgb(0xf06a7d))
		}
		return middle + 1.5, top - 4
	}
	c.box(middle-5, m+1, 14, 1, line)
	c.dot(middle-6, m, line)
	c.dot(middle+9, m, line)
	return middle + 1.5, top - 4
}

func cactus(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(7.5, 19)
	pot := shades(0xf2a27a, 0xc96a4a, 0x8f4238)
	base := c.feet(p, 4, 3, pot.dark, rgb(0x5c2c2c))
	c.solid(middle, base-9, base, pot, func(v float64) float64 {
		if v < 0.36 {
			return 10
		}
		return 9 - 2*v
	})
	bottom := base - 9
	top := bottom - h
	up := 5 + 5*p.arms
	c.limb(middle-w, top+15, middle-w-4, top+15, skin.dark)
	c.limb(middle-w-4, top+15, middle-w-4, top+15-up, skin.mid)
	c.limb(middle-w-5, top+15, middle-w-5, top+15-up, skin.mid)
	reach := 3.0
	if p.swipe > 0 {
		reach = 8
	}
	reach += 4 * p.hug // mind the spines
	c.limb(middle+w-1, top+13, middle+w+reach, top+13, skin.dark)
	c.limb(middle+w+reach, top+13, middle+w+reach, top+13-up, skin.mid)
	c.limb(middle+w+reach+1, top+13, middle+w+reach+1, top+13-up, skin.dark)
	c.solid(middle, top, bottom+1, skin, func(v float64) float64 {
		return w * math.Sqrt(max(0, 1-math.Pow(max(0, 1-v*4), 2)))
	})
	for _, s := range [][2]float64{{-4, 6}, {-5, 13}, {-3, 17}, {4, 16}, {6, 4}} {
		c.dot(down(middle+s[0]), down(top+s[1]), white)
		c.dot(down(middle+s[0])-1, down(top+s[1])+1, white)
	}
	petal := rgb(0xff7fb0)
	fx := middle + p.sway*0.7
	for _, d := range [][2]float64{{-3, 0}, {3, 0}, {0, -3}, {-2, -2}, {2, -2}} {
		c.disc(fx+d[0], top-1+d[1], 1.8, 1.8, petal)
	}
	c.disc(fx, top-1, 1.5, 1.5, rgb(0xffe36e))
	c.face(p, middle+1, top+8, 7)
	c.slash(p, top+10)
	return middle, top
}

func pumpkin(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(14, 20)
	base := c.feet(p, 5, 4, rgb(0x4d6b32), rgb(0x3a4f2a))
	top := base - h
	c.hands(p, w-1, top+h*0.5, rgb(0x4d6b32))
	c.ball(middle, top+h/2, w, h/2, skin)
	for _, r := range []float64{0.32, 0.72} { // ribs
		for a := -1.3; a <= 1.3; a += 0.04 {
			for _, side := range []float64{-1, 1} {
				c.dot(down(middle+side*r*w*math.Cos(a)), down(top+h/2+math.Sin(a)*(h/2-1)), skin.dark)
			}
		}
	}
	c.limb(middle-1, top, middle+p.sway, top-5, rgb(0x5f8a3a))
	c.limb(middle, top, middle+1+p.sway, top-5, rgb(0x4d6b32))
	c.limb(middle+1, top-1, middle+6, top-3+p.sway, rgb(0x7fb04a))
	glow, hot := rgb(0xffe25c), rgb(0xffb52e)
	x, y := middle+2, down(top+h*0.32)
	deep := 2
	if p.shout {
		deep = 5
	}
	// Dark round the holes, so the face shows on any colour.
	c.box(x-7, y+6, 15, deep+2, line)
	if p.hug > 0 {
		c.happy(x-5, y+1, line)
		c.happy(x+5, y+1, line)
	} else if p.blink {
		c.box(x-7, y+2, 5, 1, line)
		c.box(x+3, y+2, 5, 1, line)
	} else {
		for _, ex := range []int{x - 5, x + 5} { // triangles
			c.box(ex, y-1, 2, 1, line)
			for i := range 3 {
				c.box(ex-1-i, y+i, 4+2*i, 1, line)
				c.box(ex-i, y+i, 2+2*i, 1, []ink{glow, glow, hot}[i])
			}
			c.box(ex-2, y+3, 6, 1, line)
		}
	}
	c.box(x-6, y+6, 13, deep, glow)
	c.box(x-5, y+6+deep, 11, 1, hot)
	c.box(x-3, y+6, 2, 1, line)
	c.box(x+3, y+6, 2, 1, line)
	c.box(x, y+5+deep, 2, 1, line)
	c.slash(p, top+h*0.5)
	return middle, top
}

func toast(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 24)
	base := c.feet(p, 5, 4, skin.dark, rgb(0x5a3a2e))
	top := base - h
	c.hands(p, w-2, top+h*0.55, skin.dark)
	slice := func(in float64) func(v float64) float64 {
		return func(v float64) float64 {
			if v < 0.34 { // the crown
				return (w + 1.5 - in) * math.Sqrt(max(0, 1-math.Pow(1-v/0.34, 2.6)))
			}
			if v < 0.4 {
				return w + 1 - in
			}
			return w - 1 - in
		}
	}
	c.solid(middle, top, base, skin, slice(0))
	crumb := shades(0xfff6dc, 0xf7dfae, 0xe8c48a)
	c.solid(middle, top+2, base-2, crumb, slice(2))
	c.box(down(middle-w)+2, down(top)+4, 1, 3, skin.light)
	butter := top + 3 + math.Max(0, p.squash)
	c.box(middle-6, down(butter), 8, 5, rgb(0xffe36e))
	c.box(middle-6, down(butter)+4, 8, 2, rgb(0xf2bf3f))
	c.box(middle-5, down(butter)+6, 2, 2, rgb(0xffe36e))
	c.box(middle-5, down(butter)+1, 3, 1, white)
	c.face(p, middle+1, top+h*0.48, 9)
	c.slash(p, top+h*0.5)
	return middle, top
}

func penguin(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 27)
	orange, orangeDark := rgb(0xffa53c), rgb(0xd9722b)
	base := c.feet(p, 4, 2, orangeDark, orange)
	top := base - h
	c.hands(p, w-2, top+h*0.52, skin.dark)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v < 0.45 {
			return w * 0.82 * math.Sqrt(max(0, 1-math.Pow(1-v/0.45, 2.4)))
		}
		return w * (0.82 + 0.18*math.Sin((v-0.45)/0.55*math.Pi*0.8))
	})
	// A white front, and a mask that comes to a point between the eyes.
	c.disc(middle+2, base-h*0.27, w*0.68, h*0.27, white)
	c.disc(middle, top+h*0.33, 4.5, 4.5, white)
	c.disc(middle+6, top+h*0.33, 4, 4.5, white)
	m, t := c.eyes(p, middle+3.5, top+h*0.24, 8)
	c.box(m, t-1, 4, 2, orange)
	c.box(m+3, t, 2, 1, orange)
	if p.shout {
		c.box(m, t+1, 3, 2, line)
		c.box(m, t+3, 4, 1, orangeDark)
	} else {
		c.box(m, t+1, 3, 1, orangeDark)
	}
	if p.swipe > 0 { // a snowball
		x := float64([]int{37, 39, 40}[p.swipe-1])
		r := []float64{3.5, 4, 2.5}[p.swipe-1]
		c.ball(x, top+h*0.62, r, r, tone{white, white, rgb(0xb9d4ec)})
		if p.swipe == 3 { // splat
			for _, d := range [][2]int{{-5, -5}, {2, -6}, {-4, 5}, {2, 4}} {
				c.box(round(x)+d[0], round(top+h*0.62)+d[1], 2, 2, white)
			}
		}
	}
	return middle, top
}

func snail(c canvas, p pose, skin tone) (float64, float64) {
	body := shades(0xfff0c4, 0xf0cf8e, 0xbf9460)
	base := p.base()
	// It bunches up and stretches out. Sitting down, it's halfway indoors.
	reach := 2*math.Abs(p.step) - 5*p.sit
	if p.swipe > 0 {
		reach = []float64{0, -1, 0}[p.swipe-1]
	}
	reach += p.hug
	left, right := 8.0, 37+reach
	c.fill(func(x, y float64) (ink, bool) {
		k := body.mid
		if y > base-2 {
			k = body.dark
		}
		thick := 5.0
		if x < left+6 { // the tail comes to a point
			thick = snap((x - left) * 0.9)
		}
		return k, x >= left && x <= right && y <= base && snap(base-y) < thick
	})
	hx, hy := 35+reach, base-12+6*p.sit+p.squash
	for i := range 5 {
		c.box(round(hx)-4, min(down(hy)+i*2, down(base)-3), 7, 2, body.mid)
	}
	for i, side := range []float64{-3.5, 4} { // eyes on stalks
		ex, ey := hx+side+p.sway*0.6+p.arms*float64(2*i-1), hy-9-2*p.arms
		c.limb(hx+side*0.4-1, hy-2, ex-0.5, ey+2, body.mid)
		c.ball(ex+0.5, ey, 2.4, 2.4, tone{white, white, white})
		if p.blink || p.hug > 0 {
			c.box(down(ex)-1, down(ey), 4, 1, line)
		} else {
			c.box(down(ex)+1, down(ey)-1, 2, 2, line)
		}
	}
	c.ball(hx, hy+1, 5.5, 5, body)
	if p.shout {
		c.box(down(hx)+1, down(hy)+1, 3, 3, line)
		c.box(down(hx)+1, down(hy)+3, 3, 1, blush)
	} else {
		c.box(down(hx)+1, down(hy)+3, 3, 1, line)
		c.dot(down(hx)+4, down(hy)+2, line)
	}
	c.dot(down(hx)-2, down(hy)+2, blush)
	c.dot(down(hx)-1, down(hy)+2, blush)
	w, h := p.stretch(11, 22)
	cx, cy := 19.0, base-3-h/2
	c.ball(cx, cy, w, h/2, skin)
	for a := 0.0; a < 4.2*math.Pi; a += 0.05 { // the shell winds in
		r := 1 - a/(4.6*math.Pi)
		c.dot(down(cx+0.5+r*(w-3)*math.Cos(a+0.6)), down(cy+0.5+r*(h/2-3)*math.Sin(a+0.6)), skin.dark)
	}
	return cx, cy - h/2
}

func octopus(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 21)
	base := p.base()
	legs := 8 - 4*p.sit
	top := base - legs - h + 3
	for i, x := range []float64{-9, 9, -5.5, 5.5, 0} { // the back ones first
		k := skin.mid
		if i < 2 {
			k = skin.dark
		}
		up := 0.0
		if p.step != 0 && (i%2 == 0) == (p.step > 0) {
			up = p.raised
		}
		curl := x*(1.25+0.25*p.sit) + p.sway*float64(1-2*(i%2))
		if i < 2 && (p.arms > 0.3 || p.hug > 0) && (p.swipe == 0 || i == 0) { // these two do the waving
			side := x / 9
			if p.hug > 0 {
				c.limb(middle+w-4, base-legs-3-3*side, middle+w+5*p.hug, base-legs-5-4*side, k)
				continue
			}
			c.limb(middle+x, base-legs-1, middle+side*(w+3), base-legs-2-5*p.arms, k)
			c.limb(middle+side*(w+3), base-legs-2-5*p.arms, middle+side*(w+1), base-legs-5-6*p.arms, k)
			continue
		}
		c.limb(middle+x-1, base-legs-2, middle+curl-1, base-3-up, k)
		c.limb(middle+x, base-legs-2, middle+curl, base-3-up, k)
		tip := 1.0
		if x < 0 || (x == 0 && p.sway < 0) {
			tip = -1
		}
		c.box(down(middle+curl+tip*2)-1, down(base-3-up), 3, 2, k)
	}
	c.solid(middle, top, base-legs+2, skin, func(v float64) float64 {
		if v < 0.5 {
			return w * math.Sqrt(max(0, 1-math.Pow(1-v/0.5, 2.3)))
		}
		return w * (1 - 0.3*(v-0.5)/0.5)
	})
	for _, s := range [][3]float64{{-0.66, 0.42, 1.6}, {-0.5, 0.62, 1.1}, {0.1, 0.14, 1.3}} {
		c.disc(middle+s[0]*w, top+s[1]*h, s[2], s[2], skin.dark)
	}
	c.face(p, middle+3, top+h*0.42, 9)
	if p.swipe > 0 { // ink
		k := rgb(0x5b4fc4)
		y := top + h*0.42 + 7
		for _, d := range [][][3]float64{
			{{36, 0, 2.5}},
			{{36, 0, 1.8}, {39.5, -1, 3.5}, {38, 4, 1.6}},
			{{38, -4, 1.6}, {41, 1, 2.4}, {38, 5, 1.4}, {42, 7, 1.2}},
		}[p.swipe-1] {
			c.disc(d[0], y+d[1], d[2], d[2], k)
		}
	}
	return middle, top
}

func coffee(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 20)
	base := c.feet(p, 5, 4, skin.dark, rgb(0x5a3a2e))
	top := base - h
	c.hands(p, w-1, top+h*0.6, skin.dark)
	// The handle's at the back.
	c.fill(func(x, y float64) (ink, bool) {
		in := inEllipse(x, y, middle-w, top+h*0.52, 6, 6.5) && !inEllipse(x, y, middle-w, top+h*0.52, 3, 3.5)
		return skin.dark, in && x < middle-w+2
	})
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v > 0.88 {
			return w - 1.5
		}
		return w
	})
	c.disc(middle, top+0.5, w, 3.2, skin.light)
	c.disc(middle, top+0.7, w-2, 2, rgb(0x6b4030))
	c.box(middle-5, down(top), 5, 1, rgb(0xb98560))
	steam := rgb(0xf4f1fa)
	if p.swipe == 0 {
		for i, x := range []float64{-4, 3} {
			s := p.sway * float64(1-2*i)
			c.disc(middle+x+s, top-4, 2, 1.6, steam)
			c.disc(middle+x-s+1.5, top-7, 1.5, 1.2, steam)
		}
	}
	c.face(p, middle+2, top+h*0.36, 9)
	if p.swipe > 0 { // that's hot
		k, foam := rgb(0x7d4b36), rgb(0xb98560)
		for i, d := range [][][3]float64{
			{{33, -3, 3}, {37, -5, 2}},
			{{32, -4, 2}, {36, -3, 3.2}, {38.5, 2, 1.8}},
			{{38, 2, 1.6}, {40, 7, 2.2}, {38, 12, 1.2}},
		}[p.swipe-1] {
			c.disc(d[0], top+d[1], d[2], d[2], []ink{k, k, foam}[i])
		}
	}
	return middle, top - 2
}

func crab(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(13, 17)
	base := p.base()
	legs := 5 * (1 - 0.7*p.sit)
	cy := base - legs - h/2 + 1
	for i := range 3 {
		for _, side := range []float64{-1, 1} {
			x := side * (4 + 4*float64(i))
			up := 0.0
			if p.step != 0 && (i%2 == 0) == (side*p.step > 0) {
				up = p.raised
			}
			c.limb(middle+x*0.8, cy+h/2-3, middle+x*1.15-0.5, base-2-up, skin.dark)
		}
	}
	claw := func(x, y, r, gape float64) {
		c.ball(x, y, r, r, skin)
		c.fill(func(px, py float64) (ink, bool) { // the bite out of it, upwards
			up := snap(y - 0.5 - py)
			return ink{}, up > 0 && snap(math.Abs(px-x-0.5)) < snap(0.4+up*gape) && inEllipse(px, py, x, y, r+0.5, r+0.5)
		})
	}
	open := 0.35 + 0.15*p.sway
	for _, side := range []float64{-1, 1} {
		x, y := middle+side*(w+3), cy-4-6*p.arms
		if side < 0 { // leaning back, there's no room for it
			x -= 0.4 * min(0, p.lean)
		}
		if side < 0 && p.hug > 0 {
			x, y = middle+w+1.5*p.hug, cy+4
		} else if side > 0 && p.hug > 0 {
			x, y = middle+w+p.hug, cy-6
		}
		if side > 0 && p.swipe > 0 { // snip
			continue // that one's in front
		}
		from := side
		if p.hug > 0 {
			from = 1
		}
		c.limb(middle+from*(w-3), cy+1, x-1, y+2, skin.dark)
		claw(x, y, 4.5, open)
	}
	c.solid(middle, cy-h/2, cy+h/2, skin, func(v float64) float64 {
		return w * math.Sqrt(max(0, 1-math.Pow(math.Abs(v-0.48)/0.53, 2.5)))
	})
	c.box(middle-9, down(cy-h*0.2), 2, 1, skin.light)
	c.dot(middle-7, down(cy+h*0.25), skin.dark)
	c.dot(middle-9, down(cy+h*0.1), skin.dark)
	c.dot(middle-5, down(cy+h*0.33), skin.dark)
	c.face(p, middle+2, cy-h*0.22, 9)
	if p.swipe > 0 { // snip
		front := newCanvas()
		c, back := front, c
		c.ball(39, cy+3, 5.5, 5.5, skin)
		gape := []float64{0.9, 0.12, 0.5}[p.swipe-1]
		c.fill(func(x, y float64) (ink, bool) {
			ahead := snap(x - 38.5)
			return ink{}, ahead > 0 && snap(math.Abs(y-cy-3)) < snap(0.4+ahead*gape)
		})
		front = c.outlined()
		draw.Draw(back, back.Rect, front, image.Point{}, draw.Over)
	}
	return middle, cy - h/2
}

func bee(c canvas, p pose, skin tone) (float64, float64) {
	b := c
	if p.swipe > 0 { // it turns round and stings
		b = newCanvas()
	}
	hover := (5 + 1.5*p.sway) * (1 - p.sit)
	base := p.base() - hover
	w, h := p.stretch(10, 16)
	cy := base - 3 - h/2
	wing, wingDark := rgb(0xe8f6ff), rgb(0xa9cfe8)
	flap := 3 * (p.sway + p.step)
	if p.arms > 0.9 {
		flap = 3
	}
	flap *= 1 - p.sit
	b.ball(middle-7, cy-h/2-2-flap*0.6, 3.5, 5.5+flap*0.5, tone{wingDark, wingDark, wingDark})
	b.ball(middle-1, cy-h/2-3-flap*0.6, 4, 6.5+flap*0.5, tone{wing, wing, wingDark})
	for _, x := range []float64{-5, 0} { // feet dangle
		b.limb(middle+x, cy+h/2-2, middle+x+p.sway*0.6, base-2, line)
	}
	long := 0.0
	if p.swipe > 0 {
		long = []float64{2, 4, 3}[p.swipe-1]
	}
	b.limb(middle-3-w, cy, middle-6-w-long, cy+0.5, rgb(0x5c5468))
	b.ball(middle-3, cy, w, h/2, skin)
	b.fill(func(x, y float64) (ink, bool) {
		at := snap(x - (middle - 3))
		return rgb(0x463a48), inEllipse(x, y, middle-3, cy, w, h/2) && ((at > -7 && at < -4) || (at > -1 && at < 2))
	})
	hx, hy := middle+7.0, cy-1.5+p.squash
	for _, x := range []float64{-1, 3} {
		b.limb(hx+x, hy-6, hx+x+1.5+p.sway*0.5, hy-10, line)
		b.box(round(hx+x+1.5+p.sway*0.5), round(hy)-11, 3, 2, skin.dark)
	}
	b.ball(hx, hy, 7.5, 7, skin)
	if p.hug > 0 {
		b.limb(hx+3, cy+4, hx+6+3*p.hug, cy+2, skin.dark)
		b.limb(hx+2, cy+7, hx+5+3*p.hug, cy+7, skin.dark)
	}
	b.face(p, hx+2, hy-3, 6)
	if p.swipe == 0 {
		return hx, hy - 7
	}
	shift := []int{-1, 0, 0}[p.swipe-1]
	for y := range size {
		for x := range size {
			if k := b.NRGBAAt(x, y); k.A > 0 {
				c.dot(size-1-x+shift, y, k)
			}
		}
	}
	return size - hx + float64(shift), hy - 7
}

func cupcake(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(11, 14)
	paper := shades(0xfff8e6, 0xf6dfb4, 0xc99f70)
	base := c.feet(p, 4, 4, paper.dark, rgb(0x7a4a34))
	top := base - h
	c.hands(p, w-2, top+h*0.5, paper.dark)
	c.solid(middle, top, base, paper, func(v float64) float64 { return w - 2.5*v })
	for _, x := range []float64{-0.85, -0.5, 0.95} { // pleats, where there's no face
		c.limb(middle+x*w, top+2, middle+x*(w-2.5), base-2, paper.dark)
	}
	c.face(p, middle+2, top+h*0.28, 8)
	// Three rounds of frosting, each smaller.
	fw, fh := p.stretch(13, 6.6)
	c.ball(middle, top-1, fw, fh*0.6, skin)
	c.ball(middle+p.sway*0.3, top-1-fh*0.65, fw*0.75, fh*0.55, skin)
	peak := top - 1 - fh*1.25
	c.ball(middle+p.sway*0.6, peak, fw*0.45, fh*0.5, skin)
	for i, s := range [][2]float64{{-9, 0}, {-4, 1}, {3, 0}, {8, -1}, {-6, -5}, {1, -4}, {6, -5}, {-1, -8}} {
		c.box(down(middle+s[0]), down(top+s[1]), 2, 1, []ink{rgb(0xffe25c), rgb(0x5cc8f0), white}[i%3])
	}
	cx, cy, r := middle+p.sway*0.6, peak-fh*0.5-1, 2.8
	if p.swipe > 0 { // there goes the cherry
		cx, cy = []float64{32, 34, 38}[p.swipe-1], peak+[]float64{-1, 3, 11}[p.swipe-1]
	}
	c.ball(cx, cy, r, r, shades(0xffb0b0, 0xd92b45, 0x8f1c3c))
	c.limb(cx, cy-3, cx+1.5, cy-5, rgb(0x4d7a35))
	return middle + p.sway*0.6, peak - fh*0.4
}

func fishbowl(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(14, 24)
	glass := shades(0xffffff, 0xd8eef8, 0x9fc4dc)
	base := c.feet(p, 5, 4, glass.dark, rgb(0x5f7f9c))
	top := base - h
	c.hands(p, w-2, top+h*0.6, glass.dark)
	c.ball(middle, top+h/2, w, h/2, glass)
	c.box(down(middle-w*0.68), down(top), down(w*1.36), 3, glass.light) // the rim
	level := top + h*0.3
	water := func(x, y float64) bool { return inEllipse(x, y, middle, top+h/2, w-1.8, h/2-1.8) }
	c.fill(func(x, y float64) (ink, bool) {
		k := rgb(0x6cc4ec)
		tilt := snap(level + p.sway*0.07*(x-middle))
		if y < tilt+1 {
			k = rgb(0xb8e8fa)
		} else if y > base-5 {
			k = rgb(0xe8cf94) // gravel
		}
		return k, y >= tilt && water(x, y)
	})
	// The fish swims about a bit, and faces the way it's going.
	fx, fy := middle+1+p.sway*1.5+2*p.hug, top+h*0.57
	c.fill(func(x, y float64) (ink, bool) {
		back := snap(fx - 5 - x)
		return skin.dark, back > 0 && back < 5 && snap(math.Abs(y-fy-p.sway*0.8)) < snap(1+back*0.8)
	})
	c.ball(fx, fy, 7, 5, skin)
	c.limb(fx-3, fy-5, fx+1, fy-6, skin.dark)
	c.box(down(fx)-2, down(fy)+1, 3, 2, skin.dark) // a fin
	ex, ey := down(fx)+2, down(fy)-3
	switch {
	case p.hug > 0:
		c.happy(ex, ey, line)
	case p.blink:
		c.box(ex, ey+2, 3, 1, line)
	default:
		c.box(ex-1, ey, 4, 4, white)
		c.box(ex+1, ey, 2, 3, line)
	}
	if p.shout {
		c.box(ex+2, ey+5, 3, 2, line)
	} else {
		c.box(ex+3, ey+5, 2, 1, line)
	}
	c.box(down(middle-w*0.72), down(top+h*0.3), 2, 5, white) // a shine
	if p.swipe > 0 {                                         // a jet out of the top
		k, pale := rgb(0x6cc4ec), rgb(0xb8e8fa)
		for i, d := range [][][3]float64{
			{{31, -2, 2.5}, {35, -4, 2}},
			{{29, -3, 1.8}, {33, -5, 2.2}, {37, -2, 2.6}},
			{{36, -4, 1.6}, {39, 1, 2.2}, {41, 7, 1.6}},
		}[p.swipe-1] {
			c.disc(d[0], top+d[1], d[2], d[2], []ink{k, pale, k}[i])
		}
	}
	return middle, top
}

func ufo(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(17, 11)
	hover := (7 + 1.5*p.sway) * (1 - p.sit)
	if p.swipe > 0 {
		hover = 14
	}
	base := p.base() - hover
	cy := base - 3 - h/2
	for _, x := range []float64{-8, 7} { // landing gear, for sitting on
		if p.sit > 0.4 {
			c.limb(middle+x*0.8, cy+2, middle+x, base-2, skin.dark)
		}
	}
	if p.sit < 0.4 { // or what it floats on
		c.disc(middle, cy+h/2+0.5, 6, 2.2, rgb(0x7df0c8))
	}
	if p.swipe > 0 { // beam them up
		from, to := cy+h/2-1, p.base()-1
		c.fill(func(x, y float64) (ink, bool) {
			k := rgb(0xc8ffd8)
			if (down(y)+2*p.swipe)%6 < 3 {
				k = rgb(0x7df0a8)
			}
			wide := 5 + (y-from)*0.55
			return k, y > from && y < to && snap(math.Abs(x-middle)) < snap(wide)
		})
	}
	// Whoever's driving, then the dome round them.
	dw, dh := p.stretch(9.5, 15)
	dome := cy - 1
	glass := rgb(0xbfe6fa)
	c.fill(func(x, y float64) (ink, bool) { return glass, y <= dome && inEllipse(x, y, middle, dome, dw, dh) })
	alien := shades(0xd8ffa8, 0x8fdc5c, 0x56a048)
	ax, ay := middle+0.5+p.hug, dome-5.5+p.squash
	c.ball(ax, ay, 6.5, 5.5, alien)
	c.box(down(ax)-3, down(ay)+5, 7, 3, alien.dark)
	for _, x := range []int{-3, 3} {
		e, t := down(ax)+x, down(ay)-2
		switch {
		case p.hug > 0:
			c.happy(e, t, line)
		case p.blink:
			c.box(e, t+2, 2, 1, line)
		default:
			c.box(e, t, 3, 4, line)
			c.dot(e, t, white)
		}
	}
	if p.shout {
		c.box(down(ax)+1, down(ay)+2, 2, 2, line)
	} else {
		c.box(down(ax), down(ay)+3, 3, 1, line)
	}
	c.box(down(middle-dw)+2, down(dome-dh*0.55), 1, 5, white)
	if p.hug > 0 { // it's got arms for this
		c.limb(middle+w-5, cy-3, middle+w-1, cy-6, alien.dark)
		c.limb(middle+w-5, cy+3, middle+w, cy+4, alien.dark)
	}
	c.solid(middle, cy-h/2+1, cy+h/2, skin, func(v float64) float64 {
		return w * math.Sqrt(max(0, 1-math.Pow(math.Abs(v-0.5)/0.52, 1.6)))
	})
	for i, x := range []float64{-12, -6, 0, 6, 12} { // the lights take turns
		k := rgb(0xffe25c)
		if (i%2 == 0) == (p.sway+p.step > 0) {
			k = rgb(0xff6a5c)
		}
		c.box(down(middle+x)-1, down(cy), 2, 2, k)
	}
	return middle, dome - dh
}

func speaker(c canvas, p pose, skin tone) (float64, float64) {
	w, h := p.stretch(12, 28)
	base := c.feet(p, 5, 3, skin.dark, rgb(0x3a3f4b))
	top := base - h
	c.hands(p, w-1, top+h*0.55, skin.dark)
	c.solid(middle, top, base, skin, func(v float64) float64 {
		if v < 0.05 || v > 0.95 {
			return w - 1
		}
		return w
	})
	c.box(down(middle-w)+2, down(top)+1, down(2*w)-5, 1, skin.light)
	for _, x := range []float64{-w + 2, w - 3} { // screws
		c.dot(down(middle+x), down(top)+3, skin.dark)
		c.dot(down(middle+x), down(base)-3, skin.dark)
	}
	_, _ = c.eyes(p, middle+2, top+h*0.18, 10)
	// The woofer's the mouth, and it thumps.
	thump := 1.2 * max(0, p.squash)
	if p.shout {
		thump = 1.5
	}
	wx, wy := middle+0.5, base-h*0.31
	c.disc(wx, wy, 8.2, 8.2, rgb(0x2a2836))
	c.disc(wx, wy, 6.6, 6.6, rgb(0x6d6a80))
	c.disc(wx, wy, 5.4, 5.4, rgb(0x454256))
	c.disc(wx, wy, 2.4+thump, 2.4+thump, rgb(0xb9b6c8))
	c.dot(down(wx)-1, down(wy)-1, white)
	if p.swipe > 0 { // bass
		for i := range p.swipe {
			r := 4 + 3.5*float64(i)
			for a := -0.8; a <= 0.8; a += 0.03 {
				x, y := down(32.5+r*math.Cos(a)), down(wy+r*1.3*math.Sin(a))
				c.box(x, y, 2, 1, []ink{rgb(0x7df0ff), rgb(0xff9be0), rgb(0xffe25c)}[(p.swipe-1-i)%3])
			}
		}
	}
	return middle, top
}
