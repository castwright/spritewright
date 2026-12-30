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
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/artpacks"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/pack/importsa"
	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
)

const importUsage = "spritewright pack import -frame <width>x<height> [-fps n] [-attack row] [-fall row] [-dance row] [-hug row] <Stream Avatars avatars folder> <new pack folder>"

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
	flags.IntVar(&o.DanceRow, "dance", 0, "row of the dance animation, counting from 1; custom rows start at 6")
	flags.IntVar(&o.HugRow, "hug", 0, "row of the hug animation, counting from 1; custom rows start at 6")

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
- custom rows you didn't name with -attack, -fall, -dance or -hug
- speeds, frame delays and loop counts: everything plays at %d fps, which you can change in pack.json
- scale and move speed: set "scale" and "speed" on an avatar in pack.json
- color palettes: list them under "palettes" on an avatar in pack.json
- gear and collision boxes

Before you use it: open pack.json and fill in "author" and "license". They're placeholders. Only share art you're allowed to share.
Then put the folder in packs/ if it isn't there, restart spritewright and tick it under Sprite packs on the settings page.
`, o.Dest, len(res.Manifest.Avatars), o.FPS)
	return nil
}

// packCheck checks each pack folder and prints what's wrong. It fails when
// any pack has an error.
func packCheck(dirs []string, stdout io.Writer) error {
	failed := 0
	for _, dir := range dirs {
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
	builtin := map[string]fs.FS{pack.DefaultID: defaultpack.Files(), heropack.ID: heropack.Files()}
	for _, id := range artpacks.IDs {
		builtin[id] = artpacks.Files(id)
	}
	for id, files := range builtin {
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

// viewerPacks is the packs viewers can get an avatar from: the loaded ones
// the settings turn on. The settings page changes them while the engine and
// the commands read them.
type viewerPacks struct {
	reg  *pack.Registry
	logf func(string, ...any)

	mu     sync.Mutex
	wanted []string
	on     []*pack.Pack
}

// newViewerPacks turns on the packs called ids.
func newViewerPacks(reg *pack.Registry, ids []string, logf func(string, ...any)) *viewerPacks {
	v := &viewerPacks{reg: reg, logf: logf}
	v.use(ids)
	return v
}

// offered is every loaded pack viewers could get: the default first, then by
// id. The questwright one isn't, because a hero look means that viewer is
// playing.
func (v *viewerPacks) offered() []*pack.Pack {
	var out []*pack.Pack
	if p := v.reg.Get(pack.DefaultID); p != nil {
		out = append(out, p)
	}
	for _, id := range v.reg.IDs() {
		if id != pack.DefaultID && id != heropack.ID {
			out = append(out, v.reg.Get(id))
		}
	}
	return out
}

// use turns on the packs called ids, and only those. It reports whether
// that's a change. One that isn't loaded is skipped; with none left, it's the
// default pack.
func (v *viewerPacks) use(ids []string) bool {
	offered := v.offered()
	var on []*pack.Pack
	for _, p := range offered {
		if slices.Contains(ids, p.ID) {
			on = append(on, p)
		}
	}
	if p := v.reg.Get(pack.DefaultID); len(on) == 0 && p != nil {
		on = append(on, p)
	}

	v.mu.Lock()
	changed := !slices.Equal(v.wanted, ids)
	v.wanted, v.on = slices.Clone(ids), on
	v.mu.Unlock()
	if changed {
		for _, id := range ids {
			if !slices.ContainsFunc(offered, func(p *pack.Pack) bool { return p.ID == id }) {
				v.logf("pack %s: on in the settings, but viewers can't get it: it isn't loaded", id)
			}
		}
	}
	return changed
}

// packs is the ones that are on, in offered's order.
func (v *viewerPacks) packs() []*pack.Pack {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.on // use replaces it, never edits it
}

// has reports whether look is an avatar from a pack that's on.
func (v *viewerPacks) has(look avatars.Look) bool {
	for _, p := range v.packs() {
		if p.ID == look.Pack {
			return look.Sprite != "" && p.Avatar(look.Sprite).ID == look.Sprite
		}
	}
	return false
}

// canWear reports whether an avatar has somewhere for a hat.
func (v *viewerPacks) canWear(id, sprite string) bool {
	for _, p := range v.packs() {
		if p.ID == id {
			a := p.Avatar(sprite)
			return a.ID == sprite && a.Head != nil
		}
	}
	return false
}

// choose gives each new viewer an avatar from the packs that are on, picked
// from their id so they get the same one every time.
func (v *viewerPacks) choose(viewer source.ViewerID) avatars.Look {
	all := v.choices()
	if len(all) == 0 {
		return avatars.Look{Pack: pack.DefaultID}
	}
	// The avatar first, then its colours, so one with a lot of palettes doesn't
	// turn up more than the rest.
	var bases []int
	for i, c := range all {
		if c.Palette == "" {
			bases = append(bases, i)
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(viewer))
	n, k := h.Sum32(), uint32(len(bases))
	i := bases[n%k]
	end := i + 1
	for end < len(all) && all[end].Palette != "" {
		end++
	}
	c := all[i+int(n/k%uint32(end-i))]
	return avatars.Look{Pack: c.Pack, Sprite: c.Sprite}
}

// choices is what !avatar offers: every avatar in the packs that are on.
func (v *viewerPacks) choices() []commands.Choice {
	var out []commands.Choice
	for _, p := range v.packs() {
		for _, a := range p.Manifest.Avatars {
			c := commands.Choice{Pack: p.ID, Sprite: a.ID, Name: a.Name}
			if base := p.Base(a.ID); base != a.ID {
				c.Palette = strings.TrimPrefix(a.ID, base+"-")
			}
			out = append(out, c)
		}
	}
	return out
}

// list is the packs the settings page offers.
func (v *viewerPacks) list() []settings.Pack {
	var out []settings.Pack
	for _, p := range v.offered() {
		out = append(out, settings.Pack{ID: p.ID, Name: p.Manifest.Name})
	}
	return out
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
