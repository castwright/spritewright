// Package importsa turns Stream Avatars sprite sheets into a sprite pack.
//
// It reads what Stream Avatars documents: one PNG per avatar in its
// data/avatars folder, one animation per row, the first five rows always
// idle, run, sit, stand and jump, characters facing right. Frame sizes,
// speeds and the names of later rows live in its settings file, which has no
// public format, so the caller gives those.
// https://docs.streamavatars.com/stream-avatars/content-creating/creating-avatars
package importsa

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/castwright/spritewright/internal/pack"
)

// Placeholders for what only the user knows. LicenseRef- is SPDX's own
// prefix for a license that isn't on its list.
const (
	Author  = "FILL ME IN"
	License = "LicenseRef-FILL-ME-IN"
)

// DefaultFPS is the speed Stream Avatars' own docs show for idle.
const DefaultFPS = 9

// Limits on a source sheet, checked before it's decoded. Stream Avatars
// suggests staying under 2000x2000.
const (
	maxSourceBytes  = 16 << 20
	maxSourceSide   = 8192
	maxSourcePixels = 16 << 20
)

// maxPaddedWidth is how wide a sheet may get from repeating short loops.
// Common GPUs refuse textures wider than this or a small multiple of it.
const maxPaddedWidth = 4096

const schemaURL = "https://raw.githubusercontent.com/castwright/spritewright/main/schemas/pack.schema.json"

// Options say what to import and what the sheets can't say themselves.
type Options struct {
	Source string    // the folder of PNGs; only read
	Dest   string    // the pack folder to make
	Frame  pack.Size // one frame, the same for every sheet
	FPS    int
	// Rows of the custom animations, counting from 1; 0 is none.
	AttackRow, FallRow, DanceRow, HugRow int
}

// Result is what was made and what wasn't.
type Result struct {
	Manifest pack.Manifest
	Notes    []string // what couldn't be carried over
}

// anim is one pack animation and the Stream Avatars row it comes from.
type anim struct {
	name  string
	row   int // from 0
	loop  bool
	asked bool // the user named its row
}

// sheet is a source file that can be converted.
type sheet struct {
	file   string
	avatar pack.Avatar
	frames map[string][]image.Point // each animation's frames: column, row
}

// Import converts the sheets in o.Source into a pack at o.Dest. Dest is
// either finished or not there: it's built in a folder beside it and renamed.
func Import(o Options) (Result, error) {
	var res Result
	anims, err := o.animations()
	if err != nil {
		return res, err
	}
	dest, err := checkDest(o.Source, o.Dest)
	if err != nil {
		return res, err
	}
	// A Root refuses paths and symlinks that lead out of the folder.
	root, err := os.OpenRoot(o.Source)
	if err != nil {
		return res, err
	}
	defer root.Close()

	sheets, skipped, err := findSheets(root, o.Frame, anims)
	if err != nil {
		return res, err
	}
	res.Notes = append(res.Notes, skipped...)
	if len(sheets) == 0 {
		return res, errors.New("nothing to import: no sheet could be used. Stream Avatars keeps them in the avatars folder inside its data folder")
	}
	if len(sheets) > pack.MaxAvatars {
		return res, fmt.Errorf("%d avatars; a pack holds at most %d, so split the folder", len(sheets), pack.MaxAvatars)
	}
	for _, a := range anims {
		if a.asked && !slices.ContainsFunc(sheets, func(s sheet) bool { return len(s.frames[a.name]) > 0 }) {
			return res, fmt.Errorf("no sheet has anything in row %d, given for %s", a.row+1, a.name)
		}
	}

	table, notes := layOut(sheets, anims, o)
	res.Notes = append(res.Notes, notes...)
	res.Manifest = pack.Manifest{
		Schema:     schemaURL,
		Format:     pack.Format,
		Name:       cleanName(filepath.Base(dest)),
		Author:     Author,
		License:    License,
		Frame:      o.Frame,
		Anchor:     pack.Point{X: o.Frame.Width / 2, Y: o.Frame.Height}, // Stream Avatars stands feet on the cell's bottom edge
		Animations: table,
	}
	for _, s := range sheets {
		res.Manifest.Avatars = append(res.Manifest.Avatars, s.avatar)
	}
	return res, write(root, dest, res.Manifest, sheets)
}

// animations checks the options and returns the rows to carry over.
func (o Options) animations() ([]anim, error) {
	if o.Frame.Width < 1 || o.Frame.Height < 1 || o.Frame.Width > pack.MaxFrameSize || o.Frame.Height > pack.MaxFrameSize {
		return nil, fmt.Errorf("frame is %dx%d; each side must be 1 to %d", o.Frame.Width, o.Frame.Height, pack.MaxFrameSize)
	}
	if o.FPS < 1 || o.FPS > pack.MaxFPS {
		return nil, fmt.Errorf("fps is %d; must be 1 to %d", o.FPS, pack.MaxFPS)
	}
	// Stream Avatars doesn't document when sit and stand play. It has a
	// sit_loop animation besides, so sit is taken for the way down, held at
	// the end, and stand for the way up.
	out := []anim{
		{name: "idle", row: 0, loop: true},
		{name: "walk", row: 1, loop: true},
		{name: "jump", row: 4},
		{name: "sit", row: 2},
		{name: "stand", row: 3},
	}
	// What each falls back to is before it: see fallback.
	for _, a := range []anim{
		{name: "fall", row: o.FallRow, loop: true},
		{name: "attack", row: o.AttackRow},
		{name: "dance", row: o.DanceRow, loop: true},
		{name: "hug", row: o.HugRow, loop: true},
	} {
		if a.row < 0 {
			return nil, errors.New("rows count from 1")
		}
		if a.row > 0 {
			a.row--
			a.asked = true
			out = append(out, a)
		}
	}
	return out, nil
}

// checkDest returns dest as an absolute path, if a pack can be made there.
func checkDest(source, dest string) (string, error) {
	dest, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	if id := filepath.Base(dest); !pack.ValidID(id) {
		return "", fmt.Errorf("pack folder %q must be named with lowercase letters, digits and dashes, at most 40", id)
	}
	src, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	if !src.IsDir() {
		return "", fmt.Errorf("%s isn't a folder", source)
	}
	st, err := os.Lstat(dest)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", err
	case !st.IsDir():
		return "", fmt.Errorf("%s already exists and isn't a folder", dest)
	default:
		entries, err := os.ReadDir(dest)
		if err != nil {
			return "", err
		}
		if len(entries) > 0 {
			return "", fmt.Errorf("%s already exists and isn't empty", dest)
		}
	}

	// Follow links in the part of the path that exists, then compare folders
	// rather than spellings: Windows and macOS ignore case.
	at := dest
	for {
		if resolved, err := filepath.EvalSymlinks(at); err == nil {
			at = resolved
			break
		} else if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(at) == at {
			return "", err
		}
		at = filepath.Dir(at)
	}
	for {
		st, err := os.Stat(at)
		if err != nil {
			return "", err
		}
		if os.SameFile(src, st) {
			return "", fmt.Errorf("%s is inside the source folder, which import never writes to", dest)
		}
		if filepath.Dir(at) == at {
			return dest, nil
		}
		at = filepath.Dir(at)
	}
}

// findSheets looks at every PNG directly in the folder. One that can't be
// used is skipped with a note, so a stray file doesn't stop the rest.
func findSheets(root *os.Root, frame pack.Size, anims []anim) (sheets []sheet, notes []string, err error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, nil, err
	}
	ids := map[string]bool{}
	for _, e := range entries {
		file := e.Name()
		if strings.HasPrefix(file, ".") {
			continue
		}
		if e.IsDir() {
			notes = append(notes, fmt.Sprintf("skipped %q: subfolders aren't read", file))
			continue
		}
		if !strings.EqualFold(path.Ext(file), ".png") {
			notes = append(notes, fmt.Sprintf("skipped %q: not a .png", file))
			continue
		}
		img, err := readSheet(root, file)
		if err != nil {
			notes = append(notes, fmt.Sprintf("skipped %q: %v", file, err))
			continue
		}
		frames, gaps, err := findFrames(img, frame, anims)
		if err != nil {
			notes = append(notes, fmt.Sprintf("skipped %q: %v", file, err))
			continue
		}
		for _, name := range gaps {
			notes = append(notes, fmt.Sprintf("%q: left out the blank frames in the middle of %s", file, name))
		}
		base := strings.TrimSuffix(file, path.Ext(file))
		id := uniqueID(base, ids)
		sheets = append(sheets, sheet{
			file:   file,
			avatar: pack.Avatar{ID: id, Name: cleanName(base), Sheet: id + ".png"},
			frames: frames,
		})
	}
	return sheets, notes, nil
}

// readSheet decodes one PNG, after checking it's a sane size.
func readSheet(root *os.Root, file string) (image.Image, error) {
	st, err := root.Stat(file)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	f, err := root.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSourceBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSourceBytes {
		return nil, fmt.Errorf("over %d MiB", maxSourceBytes>>20)
	}
	c, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if c.Width > maxSourceSide || c.Height > maxSourceSide || c.Width*c.Height > maxSourcePixels {
		return nil, fmt.Errorf("%dx%d is too large", c.Width, c.Height)
	}
	return png.Decode(bytes.NewReader(b))
}

// findFrames finds each animation's frames: the cells in its row with
// something in them. Stream Avatars leaves the rest of a short row blank.
// gaps names the animations that had a blank cell before their last frame.
func findFrames(img image.Image, frame pack.Size, anims []anim) (frames map[string][]image.Point, gaps []string, err error) {
	b := img.Bounds()
	if b.Dx()%frame.Width != 0 || b.Dy()%frame.Height != 0 {
		return nil, nil, fmt.Errorf("%dx%d isn't a whole number of %dx%d frames", b.Dx(), b.Dy(), frame.Width, frame.Height)
	}
	cols, rows := b.Dx()/frame.Width, b.Dy()/frame.Height
	frames = map[string][]image.Point{}
	for _, a := range anims {
		if a.row >= rows {
			continue
		}
		var found []image.Point
		for col := range cols {
			if !blank(img, col, a.row, frame) {
				found = append(found, image.Pt(col, a.row))
			}
		}
		if len(found) > pack.MaxFrames {
			return nil, nil, fmt.Errorf("%s has %d frames; at most %d", a.name, len(found), pack.MaxFrames)
		}
		if n := len(found); n > 0 {
			frames[a.name] = found
			if found[n-1].X != n-1 {
				gaps = append(gaps, a.name)
			}
		}
	}
	if len(frames["idle"]) == 0 {
		return nil, nil, errors.New("row 1 (idle) is empty")
	}
	if len(frames["walk"]) == 0 {
		return nil, nil, errors.New("row 2 (run) is empty")
	}
	return frames, gaps, nil
}

func blank(img image.Image, col, row int, frame pack.Size) bool {
	at := img.Bounds().Min.Add(image.Pt(col*frame.Width, row*frame.Height))
	for y := range frame.Height {
		for x := range frame.Width {
			if _, _, _, a := img.At(at.X+x, at.Y+y).RGBA(); a != 0 {
				return false
			}
		}
	}
	return true
}

// layOut makes the pack's animation table. A pack has one table for every
// avatar and no blank frames, but Stream Avatars sheets each have their own
// lengths, so shorter animations are filled out: loops repeat, one-shots
// hold their last frame. It rewrites each sheet's frames to match.
func layOut(sheets []sheet, anims []anim, o Options) (map[string]pack.Animation, []string) {
	var notes []string
	table := map[string]pack.Animation{}
	full := make([]map[string][]image.Point, len(sheets)) // kept apart, so a fallback copies the original
	for i := range full {
		full[i] = map[string][]image.Point{}
	}
	for _, a := range anims {
		longest, even := 0, 1
		for _, s := range sheets {
			n := len(s.frames[a.name])
			longest = max(longest, n)
			if n > 0 && even <= pack.MaxFrames {
				even = lcm(even, n)
			}
		}
		if longest == 0 {
			continue // the overlay has its own fallback
		}
		for _, s := range sheets {
			if len(s.frames[a.name]) > 0 {
				continue
			}
			from := fallback(a.name, table)
			s.frames[a.name] = s.frames[from]
			longest = max(longest, len(s.frames[from]))
			if even <= pack.MaxFrames {
				even = lcm(even, len(s.frames[from]))
			}
			notes = append(notes, fmt.Sprintf("%q: no %s in row %d, so it uses %s", s.file, a.name, a.row+1, from))
		}

		n := longest
		if a.loop && even <= pack.MaxFrames && even*o.Frame.Width <= maxPaddedWidth {
			n = even
		}
		for i, s := range sheets {
			src := s.frames[a.name]
			if a.loop && n%len(src) != 0 {
				notes = append(notes, fmt.Sprintf("%q: %s has %d frames and the pack's has %d, so its loop skips a little", s.file, a.name, len(src), n))
			}
			filled := make([]image.Point, n)
			for f := range filled {
				if a.loop {
					filled[f] = src[f%len(src)]
				} else {
					filled[f] = src[min(f, len(src)-1)]
				}
			}
			full[i][a.name] = filled
		}
		table[a.name] = pack.Animation{Row: len(table), Frames: n, FPS: o.FPS, Loop: a.loop}
	}
	for i := range sheets {
		sheets[i].frames = full[i]
	}
	return table, notes
}

// fallback is the animation a sheet uses for one it hasn't got but others in
// the pack have.
func fallback(name string, table map[string]pack.Animation) string {
	switch name {
	case "fall":
		if _, ok := table["jump"]; ok {
			return "jump"
		}
	case "dance":
		return "walk"
	}
	return "idle"
}

func lcm(a, b int) int {
	x, y := a, b
	for y != 0 {
		x, y = y, x%y
	}
	return a / x * b
}

// write builds the pack beside dest, checks it, and renames it into place.
func write(root *os.Root, dest string, m pack.Manifest, sheets []sheet) (err error) {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	// The leading dot keeps a running spritewright from loading it.
	tmp, err := os.MkdirTemp(parent, ".import-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(tmp)
		}
	}()
	for _, s := range sheets {
		img, err := readSheet(root, s.file)
		if err != nil {
			return fmt.Errorf("%q: %w", s.file, err)
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, redraw(img, s, m)); err != nil {
			return fmt.Errorf("%q: %w", s.file, err)
		}
		if err := os.WriteFile(filepath.Join(tmp, s.avatar.Sheet), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, pack.ManifestName), append(b, '\n'), 0o644); err != nil {
		return err
	}
	if rep := pack.Check(os.DirFS(tmp)); !rep.OK() {
		return fmt.Errorf("the converted pack doesn't pass pack check: %v", rep.Problems)
	}
	if err := os.Chmod(tmp, 0o755); err != nil { // MkdirTemp makes it private
		return err
	}
	// Windows won't rename over a folder, even an empty one. Remove only
	// takes an empty one, so anything put there meanwhile is safe.
	if err := os.Remove(dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(tmp, dest)
}

// redraw copies a sheet's frames into the pack's layout.
func redraw(img image.Image, s sheet, m pack.Manifest) image.Image {
	fw, fh := m.Frame.Width, m.Frame.Height
	cols := 0
	for _, a := range m.Animations {
		cols = max(cols, a.Frames)
	}
	out := image.NewNRGBA(image.Rect(0, 0, cols*fw, len(m.Animations)*fh))
	from := img.Bounds().Min
	for name, a := range m.Animations {
		for i, cell := range s.frames[name] {
			for y := range fh {
				for x := range fw {
					// Converting each pixel keeps see-through colours exact;
					// image/draw rounds them.
					c := color.NRGBAModel.Convert(img.At(from.X+cell.X*fw+x, from.Y+cell.Y*fh+y)).(color.NRGBA)
					out.SetNRGBA(i*fw+x, a.Row*fh+y, c)
				}
			}
		}
	}
	return out
}

// uniqueID makes a pack id out of a file name and adds it to taken.
func uniqueID(name string, taken map[string]bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if s := b.String(); s != "" && !strings.HasSuffix(s, "-") {
			b.WriteByte('-')
		}
	}
	base := b.String()
	base = strings.TrimRight(base[:min(len(base), 36)], "-") // room for a number
	if base == "" {
		base = "avatar"
	}
	id := base
	for n := 2; taken[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	taken[id] = true
	return id
}

// cleanName makes a file name fit to show: printable, at most 100 characters.
func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, name)
	r := []rune(strings.TrimSpace(name))
	if len(r) == 0 {
		return "Avatar"
	}
	return strings.TrimSpace(string(r[:min(len(r), 100)]))
}
