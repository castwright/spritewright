package defaultpack

import "math"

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
	if p.blink {
		c.box(down(hx)+1, down(hy)-1, 3, 1, line)
	} else {
		c.box(down(hx)+2, down(hy)-3, 2, 4, line)
		c.dot(down(hx)+2, down(hy)-3, white)
	}
	c.limb(hx-2, hy-8, hx-4-p.sway, hy-10, skin.mid)
	// The wing flaps up with the arms.
	c.ball(middle-4, cy+0.5-4*p.arms, 6, 3.5+p.arms, tone{skin.mid, skin.dark, skin.dark})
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
	if p.blink {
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
