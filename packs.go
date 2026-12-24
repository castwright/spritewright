package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/source"
)

// packCommand is `spritewright pack check <dir>...`: it checks each pack
// folder and prints what's wrong. It fails when any pack has an error.
func packCommand(args []string, stdout io.Writer) error {
	if len(args) < 2 || args[0] != "check" {
		return errors.New("usage: spritewright pack check <pack folder> [<pack folder> ...]")
	}
	failed := 0
	for _, dir := range args[1:] {
		abs, err := filepath.Abs(dir) // so "." and "zoo/" have the folder's name
		if err != nil {
			return err
		}
		// As the loader does it, folder name and all.
		rep := pack.NewRegistry().Add(filepath.Base(abs), os.DirFS(dir))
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
		return fmt.Errorf("%d of %d packs have errors", failed, len(args)-1)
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
