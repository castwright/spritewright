package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/source"
)

func copyDefaultPack(t *testing.T, to string) {
	t.Helper()
	files, err := defaultpack.Generate()
	if err != nil {
		t.Fatal(err)
	}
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
	choices := packChoices(reg)()
	if len(choices) == 0 {
		t.Fatal("!avatar offers nothing")
	}
	for _, c := range choices {
		if c.Pack != pack.DefaultID {
			t.Errorf("!avatar offers %s from %s", c.Sprite, c.Pack)
		}
	}
	choose := packChooser(reg)
	for i := range 200 {
		if look := choose(source.NewViewerID("twitch", fmt.Sprint(i))); look.Pack != pack.DefaultID {
			t.Fatalf("a new viewer got %+v", look)
		}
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
	for _, want := range []string{"1 avatars", `skipped "notes.txt"`, "Not carried over", "sit and stand", "license", "12 fps"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output doesn't say %q:\n%s", want, out.String())
		}
	}
	if err := run(context.Background(), []string{"pack", "check", dest}, &out, io.Discard); err != nil {
		t.Errorf("pack check: %v\n%s", err, out.String())
	}
}
