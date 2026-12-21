package defaultpack

import (
	"embed"
	"io/fs"
)

//go:embed default
var files embed.FS

// Files is the default pack's folder, as committed.
func Files() fs.FS {
	sub, err := fs.Sub(files, "default")
	if err != nil {
		panic(err) // only if the embed directive and this name disagree
	}
	return sub
}
