package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
)

// Build is a hash of the pages, and of whatever more writes. It's the same
// after a plain restart, and different when there's anything new for an open
// page to load.
func Build(pages fs.FS, more func(io.Writer) error) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(pages, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(pages, name)
		if err == nil {
			fmt.Fprintf(h, "%q %x\n", name, sha256.Sum256(b))
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if err := more(h); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)[:8]), nil
}
