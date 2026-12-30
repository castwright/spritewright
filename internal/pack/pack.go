// Package pack reads and checks sprite packs: a folder with a pack.json
// manifest and one PNG sprite sheet per avatar. The format is documented in
// docs/sprite-packs.md and schemas/pack.schema.json.
package pack

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/castwright/spritewright/internal/pack/hats"
)

// Format is the pack format this build reads.
const Format = 0

// ManifestName is the manifest's file name in a pack folder.
const ManifestName = "pack.json"

// Animations a pack must have, and ones it may leave out. Without an optional
// one the overlay falls back to idle (fall reuses jump). Without an extra one
// it draws the move itself from idle and walk, so there's nothing to warn of.
var (
	RequiredAnimations = []string{"idle", "walk"}
	OptionalAnimations = []string{"jump", "fall", "attack"}
	ExtraAnimations    = []string{"sit", "stand", "dance", "hug"}
)

// Manifest is pack.json.
type Manifest struct {
	Schema     string               `json:"$schema,omitempty"`
	Format     int                  `json:"format"`
	Name       string               `json:"name"`
	Author     string               `json:"author"`
	License    string               `json:"license"`
	Homepage   string               `json:"homepage,omitempty"`
	Frame      Size                 `json:"frame"`
	Anchor     Point                `json:"anchor"`
	Animations map[string]Animation `json:"animations"`
	Avatars    []Avatar             `json:"avatars"`
}

// Size is a frame's size in pixels.
type Size struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Point is a pixel in a frame: the anchor is where the avatar's feet touch
// the ground.
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Animation is one row of every avatar's sheet.
type Animation struct {
	Row    int  `json:"row"`
	Frames int  `json:"frames"`
	FPS    int  `json:"fps"`
	Loop   bool `json:"loop"`
}

// Avatar is one character a viewer can be.
type Avatar struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Sheet string `json:"sheet"`
	// How big it's drawn and how fast it walks, times everyone else's; nil is 1.
	Scale *float64 `json:"scale,omitempty"`
	Speed *float64 `json:"speed,omitempty"`
	// The same sheet in other colours. A loaded Pack has none: each is an
	// avatar of its own by then.
	Palettes []Palette `json:"palettes,omitempty"`
	// Where a hat goes. Nil can't wear one.
	Head *hats.Head `json:"head,omitempty"`
}

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// ValidID reports whether s works as a pack or avatar id: lowercase
// letters, digits and dashes, at most 40.
func ValidID(s string) bool { return idPattern.MatchString(s) }

// ParseManifest reads pack.json strictly: an unknown key is an error, which
// catches typos.
func ParseManifest(b []byte) (Manifest, error) {
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, fmt.Errorf("%s: %w", ManifestName, err)
	}
	if dec.More() {
		return Manifest{}, fmt.Errorf("%s: more than one JSON value", ManifestName)
	}
	return m, nil
}

// Pack is a loaded pack.
type Pack struct {
	ID       string // the folder's name
	Manifest Manifest
	Files    fs.FS // the folder

	bases map[string]string // the avatar each recoloured one is made from
}

// Base is the avatar that id is a recolouring of, or id itself.
func (p *Pack) Base(id string) string {
	if b, ok := p.bases[id]; ok {
		return b
	}
	return id
}

// Avatar returns the avatar with id, or the pack's first. One in a hat is
// <avatar>+<hat>: it isn't in the manifest, which would get long.
func (p *Pack) Avatar(id string) Avatar {
	bare, hat, _ := strings.Cut(id, "+")
	for _, a := range p.Manifest.Avatars {
		if a.ID != bare {
			continue
		}
		if h, ok := hats.Find(hat); ok && h.ID == hat && a.Head != nil {
			a.ID, a.Sheet = id, inHat(a.Sheet, hat)
		}
		return a
	}
	return p.Manifest.Avatars[0]
}

// Speed is how fast the avatar called sprite walks, times everyone else's.
func (r *Registry) Speed(id, sprite string) float64 {
	p := r.Get(id)
	if p == nil {
		return 1
	}
	if s := p.Avatar(sprite).Speed; s != nil {
		return *s
	}
	return 1
}
