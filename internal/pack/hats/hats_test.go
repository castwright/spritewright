package hats

import (
	"image"
	"image/color"
	"strings"
	"testing"
)

func TestEveryHat(t *testing.T) {
	seen := map[string]bool{}
	for _, h := range All {
		if seen[h.ID] || h.ID != strings.ToLower(h.ID) || strings.ContainsAny(h.ID, " +~/") {
			t.Errorf("id %q is taken, or won't work in a file name", h.ID)
		}
		seen[h.ID] = true
		for _, name := range []string{h.ID, h.Name, strings.ToUpper(h.Name), strings.ReplaceAll(h.ID, "-", " ")} {
			if got, ok := Find(name); !ok || got.ID != h.ID {
				t.Errorf("Find(%q) = %q, %v", name, got.ID, ok)
			}
		}
		big, small := h.picture(16).Bounds().Size(), h.picture(smallHead).Bounds().Size()
		if small.X >= big.X || big.Y-h.sink > Room {
			t.Errorf("%s is %v, and %v for a small head", h.ID, big, small)
		}
		for _, art := range []string{h.big, h.small} {
			for _, c := range strings.NewReplacer(" ", "", "\n", "").Replace(art) {
				if _, ok := paint[byte(c)]; !ok {
					t.Errorf("%s has a %q, which isn't a colour", h.ID, c)
				}
			}
		}
	}
	for _, name := range []string{"", "fez", "crown+"} {
		if h, ok := Find(name); ok {
			t.Errorf("Find(%q) = %s", name, h.ID)
		}
	}
}

func TestWear(t *testing.T) {
	// Two 20×10 frames, all blue. The first one's head is at the very left.
	blue := color.NRGBA{0, 0, 255, 255}
	sheet := image.NewNRGBA(image.Rect(0, 0, 40, 10))
	for y := range 10 {
		for x := range 40 {
			sheet.SetNRGBA(x, y, blue)
		}
	}
	h, _ := Find("top-hat")
	out := h.Wear(sheet, image.Pt(20, 10), Head{Width: 16, Tops: map[string][][2]int{"idle": {{0, 4}, {10, 4}}}}, map[string]Row{"idle": {0, 2}})
	if got := out.Bounds().Size(); got != image.Pt(40, 10+Room) {
		t.Fatalf("the sheet is %v", got)
	}
	if out.NRGBAAt(5, Room+9) != blue || out.NRGBAAt(35, Room+9) != blue {
		t.Error("the avatar moved")
	}
	rim := Room + 4 + h.sink - 1 // the hat's last row, on the head
	if got := out.NRGBAAt(30, rim); got != paint['#'] {
		t.Errorf("no hat on the second frame: %v", got)
	}
	if got := out.NRGBAAt(39, rim); got != blue && got.A != 0 {
		t.Errorf("a frame's hat got into the one before: %v", got)
	}
}
