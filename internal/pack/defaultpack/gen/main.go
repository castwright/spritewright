// Command gen writes the default pack into ../default. Run it with
// `go generate ./internal/pack/defaultpack`.
package main

import (
	"log"
	"os"
	"path/filepath"

	"github.com/castwright/spritewright/internal/pack/defaultpack"
)

func main() {
	files, err := defaultpack.Generate()
	if err != nil {
		log.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join("default", name), b, 0o644); err != nil {
			log.Fatal(err)
		}
	}
}
