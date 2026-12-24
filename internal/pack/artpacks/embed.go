// Package artpacks is the built-in packs made from other people's CC0 art.
// They're off until the settings page turns them on.
//
// The art is LuizMelo's (https://luizmelo.itch.io), cut from one strip per
// animation into our sheets. Each pack.json's homepage is where it came from.
// Where a pack's characters had different frame counts, short clips repeat
// frames and long ones skip some, because a pack shares one count.
package artpacks

import (
	"embed"
	"io/fs"
)

// IDs is every pack here. A folder in packs/ with the same name replaces it.
var IDs = []string{"cats", "dogs", "knight", "mimic", "monsters"}

//go:embed cats dogs knight mimic monsters
var files embed.FS

// Files is the folder of the pack called id, one of IDs.
func Files(id string) fs.FS {
	sub, err := fs.Sub(files, id)
	if err != nil {
		panic(err) // only if id isn't a valid path
	}
	return sub
}
