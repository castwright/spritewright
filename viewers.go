package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/store"
)

// defaultDBPath is spritewright.db next to the binary.
func defaultDBPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "spritewright.db"
	}
	return filepath.Join(filepath.Dir(exe), "spritewright.db")
}

// savedChooser gives a returning viewer the avatar and colour they chose
// last time, as long as their pack is on and still has that sprite; anyone
// else gets fallback's pick.
func savedChooser(saved *store.Store, packs *viewerPacks, fallback avatars.Chooser, logf func(string, ...any)) avatars.Chooser {
	if saved == nil {
		return fallback
	}
	return func(viewer source.ViewerID) avatars.Look {
		look := fallback(viewer)
		v, ok, err := saved.Get(string(viewer))
		if err != nil {
			logf("reading saved viewer: %v", err)
			return look
		}
		if !ok {
			return look
		}
		if packs.has(avatars.Look{Pack: v.Pack, Sprite: v.Sprite}) {
			look.Pack, look.Sprite, look.Own = v.Pack, v.Sprite, true
		} else if bare, _, hat := strings.Cut(v.Sprite, "+"); hat && packs.has(avatars.Look{Pack: v.Pack, Sprite: bare}) {
			look.Pack, look.Sprite, look.Own = v.Pack, bare, true // the avatar's still here, if the hat isn't
		}
		if v.Show != "" {
			look.Own = v.Show == store.ShowOwn
		}
		look.Color = v.Color
		return look
	}
}

// relook is what a live avatar wears once the packs have changed. A saved pick
// whose pack is on wins. Otherwise they keep what they have, unless its pack
// went off: turning a pack on doesn't swap everyone's avatar mid-stream.
func relook(saved *store.Store, packs *viewerPacks, logf func(string, ...any)) func(source.ViewerID, avatars.Look) avatars.Look {
	return func(viewer source.ViewerID, now avatars.Look) avatars.Look {
		fallback := func(viewer source.ViewerID) avatars.Look {
			if packs.has(now) {
				return now
			}
			return packs.choose(viewer)
		}
		return savedChooser(saved, packs, fallback, logf)(viewer)
	}
}

// viewersCommand is `spritewright viewers export|import [-db path] [file]`:
// every viewer's saved avatar and colour as JSON. export writes to the file
// or stdout; import reads the file or stdin and merges it in.
func viewersCommand(args []string, stdin io.Reader, stdout io.Writer) error {
	usage := errors.New("usage: spritewright viewers export|import [-db path] [file]")
	if len(args) == 0 {
		return usage
	}
	verb := args[0]
	flags := flag.NewFlagSet("viewers "+verb, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	db := flags.String("db", defaultDBPath(), "the database")
	if err := flags.Parse(args[1:]); err != nil {
		return usage
	}
	file := flags.Arg(0)
	if flags.NArg() > 1 {
		return usage
	}

	s, err := store.Open(*db)
	if err != nil {
		return err
	}
	defer s.Close()

	switch verb {
	case "export":
		w := stdout
		if file != "" && file != "-" {
			f, err := os.Create(file)
			if err != nil {
				return err
			}
			defer f.Close()
			w = f
		}
		return s.Export(w)
	case "import":
		r := stdin
		if file != "" && file != "-" {
			f, err := os.Open(file)
			if err != nil {
				return err
			}
			defer f.Close()
			r = f
		}
		n, err := s.Import(r)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "imported %d viewers into %s\n", n, *db)
		return nil
	}
	return usage
}
