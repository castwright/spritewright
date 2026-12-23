// Package heropack is the looks for viewers who play questwright: one avatar
// per class, plus adventurer for a hero whose class has no look of its own.
//
// The art is questwright's own CC0 placeholder set, cut from its sprite sheet
// (internal/play/static/sprites/placeholder.png) with every pixel doubled: at
// 16x20 a hero all but vanished beside the default avatars. Better art can
// replace the files as long as the ids stay.
package heropack

import (
	"embed"
	"io/fs"
)

// ID is the pack's id. A packs/questwright folder replaces it.
const ID = "questwright"

//go:embed questwright
var files embed.FS

// Files is the pack's folder, as committed.
func Files() fs.FS {
	sub, err := fs.Sub(files, ID)
	if err != nil {
		panic(err) // only if the embed directive and ID disagree
	}
	return sub
}
