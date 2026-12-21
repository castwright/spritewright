package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/pack"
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
// last time, as long as their pack and sprite still exist; anyone else gets
// fallback's pick.
func savedChooser(saved *store.Store, reg *pack.Registry, fallback avatars.Chooser, logf func(string, ...any)) avatars.Chooser {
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
		if p := reg.Get(v.Pack); p != nil && v.Sprite != "" && p.Avatar(v.Sprite).ID == v.Sprite {
			look.Pack, look.Sprite = v.Pack, v.Sprite
		}
		look.Color = v.Color
		return look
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
