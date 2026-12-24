package main

import (
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/pack/importsa"
	"github.com/castwright/spritewright/internal/source"
)

const importUsage = "spritewright pack import -frame <width>x<height> [-fps n] [-attack row] [-fall row] <Stream Avatars avatars folder> <new pack folder>"

// packCommand is `spritewright pack check` and `spritewright pack import`.
func packCommand(args []string, stdout io.Writer) error {
	switch {
	case len(args) >= 2 && args[0] == "check":
		return packCheck(args[1:], stdout)
	case len(args) >= 1 && args[0] == "import":
		return packImport(args[1:], stdout)
	}
	return errors.New("usage: spritewright pack check <pack folder> [<pack folder> ...]\n       " + importUsage)
}

// packImport makes a pack from a folder of Stream Avatars sheets and lists
// what it couldn't bring along.
func packImport(args []string, stdout io.Writer) error {
	flags := flag.NewFlagSet("spritewright pack import", flag.ContinueOnError)
	flags.SetOutput(stdout)
	flags.Usage = func() {
		fmt.Fprintln(stdout, "usage: "+importUsage)
		flags.PrintDefaults()
	}
	var o importsa.Options
	flags.Func("frame", "one frame's size, such as 32x32: Width : Height in Stream Avatars (required)", func(s string) error {
		w, h, ok := strings.Cut(strings.ToLower(s), "x")
		var errW, errH error
		o.Frame.Width, errW = strconv.Atoi(w)
		o.Frame.Height, errH = strconv.Atoi(h)
		if !ok || errW != nil || errH != nil {
			return errors.New("want a width and height such as 32x32")
		}
		return nil
	})
	flags.IntVar(&o.FPS, "fps", importsa.DefaultFPS, "speed of every animation")
	flags.IntVar(&o.AttackRow, "attack", 0, "row of the attack animation, counting from 1; custom rows start at 6")
	flags.IntVar(&o.FallRow, "fall", 0, "row of the fall animation, counting from 1; custom rows start at 6")

	// flag stops at the first folder; keep going so flags work after it too.
	var dirs []string
	for rest := args; ; {
		if err := flags.Parse(rest); errors.Is(err, flag.ErrHelp) {
			return nil
		} else if err != nil {
			return err
		}
		if flags.NArg() == 0 {
			break
		}
		dirs = append(dirs, flags.Arg(0))
		rest = flags.Args()[1:]
	}
	if len(dirs) != 2 || o.Frame == (pack.Size{}) {
		return errors.New("usage: " + importUsage)
	}
	o.Source, o.Dest = dirs[0], dirs[1]

	res, err := importsa.Import(o)
	for _, n := range res.Notes {
		fmt.Fprintln(stdout, n)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, `
Made %s: %d avatars.

Not carried over:
- the sit and stand rows, and custom rows you didn't name with -attack or -fall
- speeds, frame delays and loop counts: everything plays at %d fps, which you can change in pack.json
- gear, color palettes, scale, move speed and collision boxes

Before you use it: open pack.json and fill in "author" and "license". They're placeholders. Only share art you're allowed to share.
`, o.Dest, len(res.Manifest.Avatars), o.FPS)
	return nil
}

// packCheck checks each pack folder and prints what's wrong. It fails when
// any pack has an error.
func packCheck(dirs []string, stdout io.Writer) error {
	failed := 0
	for _, dir := range dirs {
		rep := pack.Check(os.DirFS(dir))
		for _, p := range rep.Problems {
			fmt.Fprintf(stdout, "%s: %s\n", dir, p)
		}
		if rep.OK() {
			m := rep.Manifest
			fmt.Fprintf(stdout, "%s: ok — %q by %s (%s), %d avatars\n", dir, m.Name, m.Author, m.License, len(m.Avatars))
		} else {
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d packs have errors", failed, len(dirs))
	}
	return nil
}

// defaultPacksDir is the packs/ folder next to the binary.
func defaultPacksDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "packs"
	}
	return filepath.Join(filepath.Dir(exe), "packs")
}

// loadPacks builds the registry: the built-in packs, then every pack in dir
// (which may replace them). A missing dir is fine; a bad pack is logged
// and skipped.
func loadPacks(dir string, logf func(string, ...any)) (*pack.Registry, error) {
	reg := pack.NewRegistry()
	for id, files := range map[string]fs.FS{pack.DefaultID: defaultpack.Files(), heropack.ID: heropack.Files()} {
		if rep := reg.Add(id, files); !rep.OK() {
			return nil, fmt.Errorf("built-in pack %s: %v", id, rep.Problems) // a build that ships a broken pack is a bug
		}
	}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return reg, nil
	}
	err := reg.LoadDir(os.DirFS(dir), func(id string, rep pack.Report) {
		for _, p := range rep.Problems {
			logf("pack %s: %s", id, p)
		}
		if rep.OK() {
			logf("pack %s: loaded %q, %d avatars", id, rep.Manifest.Name, len(rep.Manifest.Avatars))
		} else {
			logf("pack %s: skipped (run `spritewright pack check %s`)", id, filepath.Join(dir, id))
		}
	})
	if err != nil {
		return nil, fmt.Errorf("packs folder %s: %w", dir, err)
	}
	return reg, nil
}

// packChooser gives each new viewer an avatar from the default pack, picked
// from their id so they get the same one every time. #8 will remember
// choices made with !avatar.
func packChooser(reg *pack.Registry) avatars.Chooser {
	return func(viewer source.ViewerID) avatars.Look {
		p := reg.Get(pack.DefaultID)
		if p == nil || len(p.Manifest.Avatars) == 0 {
			return avatars.Look{Pack: pack.DefaultID}
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(viewer))
		a := p.Manifest.Avatars[h.Sum32()%uint32(len(p.Manifest.Avatars))]
		return avatars.Look{Pack: p.ID, Sprite: a.ID}
	}
}

// heroLook is the look for a questwright class. One the pack has no art for,
// or a hero who hasn't picked yet, is an adventurer.
func heroLook(reg *pack.Registry) func(class string) avatars.Look {
	return func(class string) avatars.Look {
		p, class := reg.Get(heropack.ID), strings.ToLower(class)
		if p == nil {
			return avatars.Look{Pack: heropack.ID, Sprite: class}
		}
		a := p.Avatar(class)
		if a.ID != class {
			a = p.Avatar("adventurer")
		}
		return avatars.Look{Pack: p.ID, Sprite: a.ID}
	}
}

// packChoices is what !avatar offers: the default pack's avatars, and only
// those. A hero look means that viewer is playing questwright.
func packChoices(reg *pack.Registry) func() []commands.Choice {
	return func() []commands.Choice {
		p := reg.Get(pack.DefaultID)
		if p == nil {
			return nil
		}
		out := make([]commands.Choice, 0, len(p.Manifest.Avatars))
		for _, a := range p.Manifest.Avatars {
			out = append(out, commands.Choice{Pack: p.ID, Sprite: a.ID, Name: a.Name})
		}
		return out
	}
}
