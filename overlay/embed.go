// Package overlay carries the built overlay page (overlay/dist) inside the
// binary. Build it with `make overlay` first; without that, dist holds only
// .gitkeep and the server reports the page as not built.
package overlay

import (
	"embed"
	"io/fs"
)

// all: keeps dist/.gitkeep in the embed, so `go build` works on a fresh
// clone before the overlay has ever been built.
//
//go:embed all:dist
var dist embed.FS

// Pages returns dist with the directory prefix stripped, so the server asks
// for "index.html", not "dist/index.html".
func Pages() fs.FS {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		panic(err) // only if the embed directive and this name disagree
	}
	return sub
}
