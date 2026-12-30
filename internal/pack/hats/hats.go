// Package hats is what an avatar can wear on its head. They're drawn below,
// a character to a pixel, so changing one or adding one needs no art program.
// They're CC0, like the default pack.
package hats

import (
	"image"
	"image/color"
	"image/draw"
	"slices"
	"strings"
)

// Room is how much taller than its frame an avatar in a hat is drawn, so a
// tall hat on a tall avatar isn't cut off. overlay/src/hats.ts has the same
// number.
const Room = 24

// Hat is one of them.
type Hat struct {
	ID, Name string
	sink     int // rows that go down over the head
	big      string
	small    string // for heads up to smallHead wide
}

const smallHead = 9

// paint is the colour each character stands for. A space is nothing.
var paint = map[byte]color.NRGBA{
	'#': {0x1c, 0x18, 0x26, 0xff},                                // outline
	'w': {0xfd, 0xfa, 0xf2, 0xff}, 's': {0xc9, 0xc4, 0xd4, 0xff}, // white and its shade
	'y': {0xff, 0xd8, 0x4a, 0xff}, 'o': {0xd9, 0x96, 0x2b, 0xff}, // gold
	'r': {0xe2, 0x3d, 0x3d, 0xff}, 'R': {0x9e, 0x24, 0x40, 0xff}, // red
	'b': {0x4f, 0x86, 0xea, 0xff}, 'B': {0x33, 0x55, 0xa8, 0xff}, // blue
	'g': {0x67, 0xb8, 0x47, 0xff}, 'G': {0x3b, 0x7d, 0x3f, 0xff}, // green
	'p': {0xff, 0x7f, 0xb0, 0xff}, 'P': {0xc0, 0x4a, 0x86, 0xff}, // pink
	'v': {0x8a, 0x5c, 0xd6, 0xff}, 'V': {0x5a, 0x38, 0x9c, 0xff}, // purple
	'k': {0x3d, 0x3a, 0x4c, 0xff}, 'K': {0x6b, 0x68, 0x80, 0xff}, // black and its shine
	'n': {0xb8, 0x7a, 0x45, 0xff}, 'N': {0x7d, 0x4b, 0x2e, 0xff}, // brown
	'c': {0xff, 0x7a, 0x2e, 0xff}, 'C': {0xc4, 0x4f, 0x24, 0xff}, // orange
	'm': {0xb9, 0xc0, 0xcc, 0xff}, 'M': {0x7d, 0x86, 0x96, 0xff}, // metal
}

// All is every hat, in the order viewers see them.
var All = []Hat{
	{"crown", "Crown", 2, `
 #    ##    #
#y#  #yy#  #y#
#yy##yyyy##yy#
#yyyyyyyyyyyy#
#yryyybbyyyry#
#oooooooooooo#
 ############ `, `
#  ##  #
y##yy##y
#yyyyyy#
#oryybo#
 ###### `},
	{"top-hat", "Top hat", 2, `
   ########
  #kKkkkkkk#
  #kKkkkkkk#
  #kKkkkkkk#
  #kKkkkkkk#
  #rrrrrrrr#
  #RRRRRRRR#
###kkkkkkkk###
#kKKkkkkkkkkk#
 ############ `, `
  #####
 #kKkkk#
 #kKkkk#
 #rrrrr#
#kkkkkkk#
 ####### `},
	{"party", "Party hat", 2, `
     ##
    #yy#
    #ww#
    #pp#
   #pppp#
   #yybb#
  #bbyybb#
  #pppppp#
 #ppppyypp#
 #yybbbbyy#
#bbyybbbbbb#
 ########## `, `
  ##
 #yy#
 #pp#
 #by#
#bybb#
#pppp#
 #### `},
	{"wizard", "Wizard hat", 3, `
        ###
      ##vv#
     #vvvV#
    #vvvvV#
    #vyvvV#
   #vvvvvvV#
   #vvvvyvV#
  #vyvvvvvvV#
  #oyyyyyyyo#
###vvvvvvvvV###
#vvvvvvvvvvVVV#
 ############# `, `
    ###
   #vv#
  #vvV#
  #vyV#
 #vvvvV#
 #yyyyy#
#vvvvvVV#
 ####### `},
	{"cowboy", "Cowboy hat", 3, `
    ###  ###
   #nnn##nnN#
   #nnnnnnnN#
  #nnnnnnnnNN#
  #nnnnnnnnnN#
#  #RRRRRRRR#  #
n##nnnnnnnnnN##n
#nnnnnnnnnnnnNN#
 ##NNNNNNNNNN##
   ########## `, `
  ## ##
 #nn#nN#
 #nnnnN#
##RRRRR##
nnnnnnnNN
 ####### `},
	{"beanie", "Beanie", 4, `
     ##
    #ww#
   #wwss#
  ##bbbb##
 #bbbbbbbB#
#bbbbbbbbBB#
#bbbbbbbbbB#
#wwswwswwsw#
#wwswwswwsw#
 ########## `, `
  ##
 #ws#
##bb##
#bbbB#
#wsws#
 #### `},
	{"santa", "Santa hat", 3, `
    #####
  ##rrrrr##
 #rrrrrrrrR#
 #rrrrrrrrrR#
#rrrrrrrrRRR##
#rrrrrrrrR##ww#
#rrrrrrrrRR#ws#
#wwwwwwwwwws##
#wwwwwwwwsss#
 ########### `, `
  ####
 #rrrR#
#rrrrR##
#rrrrR#w#
#wwwwws##
 ###### `},
	{"halo", "Halo", -3, `
   ########
 ##yyyyyyyy##
#yyy######yyy#
#yyo######oyy#
 ##oooooooo##
   ######## `, `
 ######
#yyyyyy#
#yo##oy#
 #oooo#
  #### `},
	{"propeller", "Propeller cap", 3, `
 ####    ####
#rrrr#  #bbbb#
 ####RkkB####
     #yy#
   ##yyyy##
  #rryyyybb#
 #rrryyyybbb#
#Rrrryyyybbbb#
#GgggggggggggG###
#GgggggggggggggG#
 ############### `, `
###  ###
rr#kk#bb
###yy###
 #ryyb#
#rryybb#
#gggggggg#
 ######## `},
	{"hard-hat", "Hard hat", 3, `
     ####
   ##yyyy##
  #ywyyyyyo#
 #ywwyyyyyyo#
 #ywyyyyyyyo#
#yyyyyyyyyyyo#
#yyyyyyyyyyyo##
#ooooooooooooyy#
 ############## `, `
  ####
 #wyyy#
#wyyyyo#
#yyyyyo##
#oooooyy#
 ####### `},
	{"chef", "Chef's hat", 2, `
   ###  ###
 ##www##www##
#wwwwwwwwwwsw#
#wwwwwwwwwwss#
 #wwswwwswsss#
  #wwwwwwwss#
  #wwswwswss#
  #wwwwwwwss#
  #ssssssssM#
   ######## `, `
 ## ##
#wwwws#
#wwwss#
 #wwss#
 #sssM#
  #### `},
	{"viking", "Viking helmet", 4, `
#            #
#w#          #w#
#ww#  ####  #ws#
 #ww##mmmm##wws#
  ###mmmmmM###
   #mwmmmmMM#
  #mmwmmmmmMM#
  #yyyyyyyyyo#
  #yoyyoyyoyo#
   ########## `, `
#      #
w# ## #w
ww#mm#ws
 #mwmM#
 #mmmM#
 #yoyo#
  #### `},
	{"pirate", "Pirate hat", 3, `
      ####
    ##kkkk##
   #kkkkkkkk#
 ##Kkkwwwwkkk##
#Kkkkk#ww#kkkkk#
#kkkkkwwwwkkkkk#
#kkkkkkwwkkkkkk#
 #yyyyyyyyyyyy#
  ############ `, `
   ###
 ##kkk##
#Kkw#wkk#
#kkkwkkk#
 #yyyyy#
  ##### `},
	{"graduation", "Graduation cap", 3, `
       ###
    ###kkk###
 ###kkkkkkkkk###
#kkkkkkkyykkkkkk#
 ###KkkkkkyyK###
   ####KKK##y#
   #kk###kk#y#
   #kkkkkkk#y#
   #KKKKKKK#yy#
    ####### ## `, `
   ###
 ##kkk##
#kkkyykk#
 ##KKK#y#
 #kkkk#y#
  #### # `},
	{"bunny", "Bunny ears", 2, `
  ##
 #ww#   ####
#wpps# #wwww#
#wpps# #wppww#
#wpps# #wps#ws#
#wpps# #wps#ss#
#wpps# #wps###
#wpps# #wps#
 #wps###wps#
 #ppppppppP#
  ######### `, `
 #   ##
#w# #ww#
#p# #p#w#
#p# #p##
#p###p#
#ppppP#
 ##### `},
	{"flowers", "Flower crown", 3, `
  ##   ##   ##
 #pp# #ww# #bb#
#pyyp#wyyw#byyb#
#pyyp#wyyw#byyb#
#gppggGwwGggbbg#
#GggGGggGGggGgG#
 ############## `, `
 ## ##
#pp#ww#
#yp#yw#
#pp#ww#
#gGgGg#
 ##### `},
	{"headphones", "Headphones", 8, `
      ########
    ##KKkkkkkk##
   #Kkkkkkkkkkkk#
  #kkk########kkk#
 #kk##        ##kk#
####            ####
#rr#            #rr#
#rrR#          #rrR#
#rrR#          #rrR#
#rrR#          #rrR#
#rR#            #rR#
 ##              ## `, `
  #####
 #Kkkkk#
#kk###kk#
#r#   #r#
#R#   #R#
 #     # `},
	{"cone", "Traffic cone", 2, `
      ##
     #cc#
     #cc#
    #cccC#
    #wwws#
    #wwws#
   #ccccCC#
   #ccccCC#
  #wwwwwwss#
  #wwwwwwss#
  #ccccccCC#
###ccccccCC###
#ccccccccccCC#
 ############ `, `
   ##
  #cC#
  #ws#
 #cccC#
 #wwws#
##cccC##
#cccccC#
 ###### `},
	{"jester", "Jester hat", 3, `
       ###
      #yyy#
  ###  #g#  ###
 #rrr##ggG##vvv#
#rrrrr#ggG#vvvvv#
#rr#rrrggGvvv#vv#
#rr##rrggGvv##vv#
#yy##rrggGvv##yy#
#yy##ooooooo##yy#
 ##  #######  ## `, `
    ##
 ###yy###
#rr#gg#vv#
#r#rggv#v#
#y#rggv#y#
 # #oo# #
    ## `},
	{"rubber-duck", "Rubber duck", 1, `
      ####
     #wyyy#
     #yy#yy##
     #yyyyccc#
 #   #yyyy##
#y###yyyyy#
#yyyyyyyyyy#
#yyoooyyyyy#
#yyyoooyyyo#
 #oyyyyyoo#
  ######## `, `
   ###
  #yyy#
  #y#ycc
#  yyy#
#yyyyyy#
#yooyyo#
 ###### `},
}

// Find is the hat with an id or a name like that.
func Find(name string) (Hat, bool) {
	name = strings.ReplaceAll(strings.TrimSpace(name), " ", "-")
	i := slices.IndexFunc(All, func(h Hat) bool {
		return strings.EqualFold(h.ID, name) || strings.EqualFold(strings.ReplaceAll(h.Name, " ", "-"), name)
	})
	if i < 0 {
		return Hat{}, false
	}
	return All[i], true
}

// picture is the hat for a head that wide.
func (h Hat) picture(head int) *image.NRGBA {
	art := h.big
	if head <= smallHead {
		art = h.small
	}
	rows := strings.Split(strings.Trim(art, "\n"), "\n")
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, len(rows)))
	for y, r := range rows {
		for x := range len(r) {
			if k, ok := paint[r[x]]; ok {
				img.SetNRGBA(x, y, k)
			}
		}
	}
	return img
}

// Head is where a hat goes, one point for each frame of each animation: the
// middle of the top of the head, in pixels from the frame's top left.
type Head struct {
	Width int                 `json:"width"` // about how wide the head is
	Tops  map[string][][2]int `json:"tops"`
}

// Row is an animation's place on the sheet.
type Row struct{ Row, Frames int }

// Wear draws the hat on every frame of a sheet. The new sheet's frames are
// Room taller than the old one's, all of it at the top.
func (h Hat) Wear(sheet image.Image, frame image.Point, head Head, rows map[string]Row) *image.NRGBA {
	b := sheet.Bounds()
	cols, count := b.Dx()/frame.X, b.Dy()/frame.Y
	out := image.NewNRGBA(image.Rect(0, 0, cols*frame.X, count*(frame.Y+Room)))
	for r := range count {
		to := image.Rect(0, r*(frame.Y+Room)+Room, out.Rect.Dx(), (r+1)*(frame.Y+Room))
		draw.Draw(out, to, sheet, b.Min.Add(image.Pt(0, r*frame.Y)), draw.Src)
	}
	hat := h.picture(head.Width)
	size := hat.Bounds().Size()
	sink := h.sink
	if head.Width <= smallHead {
		if sink > 5 { // it goes round the head, not over it
			sink /= 2
		} else {
			sink = min(sink, 1) // there's not much face to spare
		}
	}
	done := map[image.Point]bool{} // two animations can share a row
	for name, a := range rows {
		for i, top := range head.Tops[name] {
			cell := image.Pt(i, a.Row)
			if i >= a.Frames || done[cell] {
				continue
			}
			done[cell] = true
			box := image.Rect(i*frame.X, a.Row*(frame.Y+Room), (i+1)*frame.X, (a.Row+1)*(frame.Y+Room))
			at := image.Pt(box.Min.X+top[0]-size.X/2, box.Min.Y+Room+top[1]+sink-size.Y)
			put := image.Rectangle{Min: at, Max: at.Add(size)}
			clip := put.Intersect(box) // never into the frame next door
			draw.Draw(out, clip, hat, clip.Min.Sub(at), draw.Over)
		}
	}
	return out
}
