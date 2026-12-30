package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/artpacks"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
)

// defaultFiles is the default pack as it ships. Drawing it again takes seconds.
func defaultFiles(t *testing.T) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	dir := defaultpack.Files()
	names, err := fs.ReadDir(dir, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if out[n.Name()], err = fs.ReadFile(dir, n.Name()); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func copyDefaultPack(t *testing.T, to string) {
	t.Helper()
	files := defaultFiles(t)
	if err := os.MkdirAll(to, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(to, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPackCheckCommand(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	copyDefaultPack(t, good)
	bad := filepath.Join(dir, "bad")
	copyDefaultPack(t, bad)
	if err := os.Remove(filepath.Join(bad, "bot.png")); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := run(context.Background(), []string{"pack", "check", good}, &out, io.Discard); err != nil {
		t.Fatalf("good pack: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "ok — \"Spritewright default\"") {
		t.Errorf("output = %s", out.String())
	}

	out.Reset()
	err := run(context.Background(), []string{"pack", "check", good, bad}, &out, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "1 of 2 packs") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "avatar bot: sheet \"bot.png\"") {
		t.Errorf("output = %s", out.String())
	}

	if err := run(context.Background(), []string{"pack"}, io.Discard, io.Discard); err == nil {
		t.Error("pack with no subcommand should fail")
	}
}

// A pack that passes the check has to load, so its folder's name counts too.
func TestPackCheckFolderName(t *testing.T) {
	dir := t.TempDir()
	good, bad := filepath.Join(dir, "good"), filepath.Join(dir, "My_Pack")
	copyDefaultPack(t, good)
	copyDefaultPack(t, bad)

	var out bytes.Buffer
	err := run(context.Background(), []string{"pack", "check", bad}, &out, io.Discard)
	if err == nil || !strings.Contains(out.String(), `pack folder "My_Pack" must be lowercase letters, digits and dashes`) {
		t.Errorf("err = %v, output = %s", err, out.String())
	}

	t.Chdir(good)
	for _, name := range []string{".", good + string(filepath.Separator)} {
		if err := run(context.Background(), []string{"pack", "check", name}, io.Discard, io.Discard); err != nil {
			t.Errorf("check %s: %v", name, err)
		}
	}
}

func TestRunServesPacks(t *testing.T) {
	dir := t.TempDir()
	copyDefaultPack(t, filepath.Join(dir, "extra"))
	if err := os.MkdirAll(filepath.Join(dir, "broken"), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-addr", "127.0.0.1:0", "-packs", dir, "-chatwright", "http://127.0.0.1:1/events"}, &out, io.Discard)
	}()
	url := waitURL(t, &out)

	for path, want := range map[string]int{
		"packs/default/pack.json": 200,
		"packs/default/slime.png": 200,
		"packs/extra/bot.png":     200,
		"packs/broken/pack.json":  404,
	} {
		resp, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, resp.StatusCode, want)
		}
	}
	if !strings.Contains(out.String(), "pack broken: skipped") || !strings.Contains(out.String(), "pack extra: loaded") {
		t.Errorf("log = %s", out.String())
	}
	cancel()
	<-done
}

func TestHeroLooksAreBuiltInButNotOffered(t *testing.T) {
	reg, err := loadPacks(filepath.Join(t.TempDir(), "none"), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	heroes := reg.Get(heropack.ID)
	if heroes == nil {
		t.Fatal("the questwright pack isn't loaded")
	}
	for _, id := range []string{"adventurer", "bard", "cleric", "fighter", "ranger", "rogue", "wizard"} {
		if heroes.Avatar(id).ID != id {
			t.Errorf("no look for %s", id)
		}
	}
	if got := heroes.Avatar("a-class-from-later").ID; got != "adventurer" {
		t.Errorf("an unknown class looks like %s, want adventurer", got)
	}
	on := newViewerPacks(reg, []string{pack.DefaultID, heropack.ID}, t.Logf)
	choices := on.choices()
	if len(choices) == 0 {
		t.Fatal("!avatar offers nothing")
	}
	for _, c := range choices {
		if c.Pack != pack.DefaultID {
			t.Errorf("!avatar offers %s from %s", c.Sprite, c.Pack)
		}
	}
	for i := range 200 {
		if look := on.choose(source.NewViewerID("twitch", fmt.Sprint(i))); look.Pack != pack.DefaultID {
			t.Fatalf("a new viewer got %+v", look)
		}
	}
}

// addPack adds a pack to reg that's the default one's art under other ids.
func addPack(t *testing.T, reg *pack.Registry, id string, sprites ...string) {
	t.Helper()
	files := defaultFiles(t)
	var m pack.Manifest
	if err := json.Unmarshal(files[pack.ManifestName], &m); err != nil {
		t.Fatal(err)
	}
	sheet := m.Avatars[0].Sheet
	m.Name, m.Avatars = "Pack "+id, nil
	for _, s := range sprites {
		m.Avatars = append(m.Avatars, pack.Avatar{ID: s, Name: s, Sheet: sheet})
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if rep := reg.Add(id, fstest.MapFS{pack.ManifestName: {Data: b}, sheet: {Data: files[sheet]}}); !rep.OK() {
		t.Fatalf("pack %s: %v", id, rep.Problems)
	}
}

func packIDs(packs []*pack.Pack) string {
	var ids []string
	for _, p := range packs {
		ids = append(ids, p.ID)
	}
	return strings.Join(ids, " ")
}

func TestViewerPacks(t *testing.T) {
	reg, err := loadPacks(filepath.Join(t.TempDir(), "none"), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	addPack(t, reg, "zoo", "cat", "dog")
	addPack(t, reg, "arcade", "bot", "ship")
	var logged []string
	logf := func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	on := newViewerPacks(reg, []string{"default"}, logf)

	if got := packIDs(on.offered()); got != "default arcade cats dogs knight mimic monsters zoo" {
		t.Errorf("offered = %s", got)
	}
	if l := on.list(); len(l) != 8 || l[7] != (settings.Pack{ID: "zoo", Name: "Pack zoo"}) {
		t.Errorf("list = %+v", l)
	}
	for _, tc := range []struct{ ids, want string }{
		{"default", "default"},
		{"zoo default", "default zoo"}, // the settings' order doesn't matter
		{"zoo zoo arcade", "arcade zoo"},
		{"gone zoo", "zoo"},
		{"gone", "default"},
		{"questwright", "default"},
		{"", "default"},
	} {
		on.use(strings.Fields(tc.ids))
		if got := packIDs(on.packs()); got != tc.want {
			t.Errorf("%q turns on %q, want %q", tc.ids, got, tc.want)
		}
	}

	logged = nil
	if !on.use([]string{"zoo", "gone"}) || on.use([]string{"zoo", "gone"}) {
		t.Error("use should report a change once")
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "gone") {
		t.Errorf("log = %q; want one line about the missing pack", logged)
	}
}

func TestChooseFromPacks(t *testing.T) {
	reg, err := loadPacks(filepath.Join(t.TempDir(), "none"), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	addPack(t, reg, "zoo", "cat", "dog")
	on := newViewerPacks(reg, []string{"default"}, t.Logf)

	// The default pack alone gives everyone what it always has: the FNV-1a
	// hash of their id, over its avatars in order. Only the colours can differ.
	p := reg.Get("default")
	var def []string
	for _, a := range p.Manifest.Avatars {
		if p.Base(a.ID) == a.ID {
			def = append(def, a.ID)
		}
	}
	worn := map[string]bool{}
	for i := range 100 {
		id := source.NewViewerID("twitch", fmt.Sprint(i))
		h := fnv.New32a()
		_, _ = h.Write([]byte(id))
		want := def[h.Sum32()%uint32(len(def))]
		got := on.choose(id)
		if got.Pack != "default" || p.Base(got.Sprite) != want {
			t.Errorf("%s = %+v, want a %s", id, got, want)
		}
		worn[got.Sprite] = true
	}
	if len(worn) <= len(def) {
		t.Errorf("nobody got a palette: %v", worn)
	}

	on.use([]string{"zoo", "default"})
	seen := map[string]int{}
	for i := range 200 {
		id := source.NewViewerID("twitch", fmt.Sprint(i))
		look := on.choose(id)
		seen[look.Pack]++
		if !on.has(look) || on.choose(id) != look {
			t.Fatalf("%s = %+v", id, look)
		}
	}
	if seen["default"] == 0 || seen["zoo"] == 0 || len(seen) != 2 {
		t.Errorf("avatars came from %v", seen)
	}
}

func TestHeroLook(t *testing.T) {
	reg, err := loadPacks(filepath.Join(t.TempDir(), "none"), t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	look := heroLook(reg)
	for class, want := range map[string]string{"wizard": "wizard", "Bard": "bard", "": "adventurer", "necromancer": "adventurer"} {
		if got := look(class); got.Pack != heropack.ID || got.Sprite != want {
			t.Errorf("%q looks like %+v, want %s", class, got, want)
		}
	}
}

func TestPackImportCommand(t *testing.T) {
	src := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 8, 40))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	var sheet bytes.Buffer
	if err := png.Encode(&sheet, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "Frog.png"), sheet.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "notes.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "mine")

	for _, args := range [][]string{
		{src, dest},
		{"-frame", "8x8", src},
		{"-frame", "8", src, dest},
		{"-frame", "8x8", src, dest, "extra"},
		{"-frame", "8x8", "-fps", "0", src, dest},
	} {
		if err := run(context.Background(), append([]string{"pack", "import"}, args...), io.Discard, io.Discard); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
	if _, err := os.Stat(dest); err == nil {
		t.Fatal("a bad command made the pack")
	}

	var out bytes.Buffer
	if err := run(context.Background(), []string{"pack", "import", src, dest, "-frame", "8x8", "-fps", "12"}, &out, io.Discard); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	for _, want := range []string{"1 avatars", `skipped "notes.txt"`, "Not carried over", "-dance or -hug", "license", "12 fps"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output doesn't say %q:\n%s", want, out.String())
		}
	}
	out.Reset()
	if err := run(context.Background(), []string{"pack", "check", dest}, &out, io.Discard); err != nil || strings.Contains(out.String(), "isn't one spritewright plays") {
		t.Errorf("pack check: %v\n%s", err, out.String())
	}
}

// The built-in art packs are there to tick, off until someone does, and a
// folder of the same name replaces one.
func TestArtPacksAreOfferedButOff(t *testing.T) {
	dir := t.TempDir()
	files := defaultFiles(t)
	if err := os.Mkdir(filepath.Join(dir, "cats"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, "cats", name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg, err := loadPacks(dir, t.Logf)
	if err != nil {
		t.Fatal(err)
	}
	v := newViewerPacks(reg, settings.Defaults().Avatars.Packs, t.Logf)
	for _, c := range v.choices() {
		if c.Pack != pack.DefaultID {
			t.Errorf("%s/%s is on by default", c.Pack, c.Sprite)
		}
	}
	for _, id := range artpacks.IDs {
		if !slices.ContainsFunc(v.list(), func(p settings.Pack) bool { return p.ID == id }) {
			t.Errorf("the settings page doesn't offer %s", id)
		}
	}
	v.use([]string{"mimic"})
	if c := v.choices(); len(c) == 0 || c[0].Sprite != "mimic" || c[len(c)-1].Pack != "mimic" {
		t.Errorf("with mimic on, !avatar offers %v", c)
	}
	if got := reg.Get("cats").Manifest.Name; got == "Pet cats" {
		t.Error("packs/cats didn't replace the built-in one")
	}
}
