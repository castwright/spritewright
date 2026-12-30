package pack_test

import (
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/artpacks"
	"github.com/castwright/spritewright/internal/pack/defaultpack"
	"github.com/castwright/spritewright/internal/pack/hats"
)

func TestHatIsPartOfTheAvatar(t *testing.T) {
	reg := pack.NewRegistry()
	reg.Add("default", defaultpack.Files())
	p := reg.Get("default")
	get := func(file string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		reg.ServeHTTP(w, httptest.NewRequest("GET", "/packs/default/"+file, nil))
		return w
	}
	for _, id := range []string{"slime+crown", "slime-orange+top-hat"} { // a recoloured one too
		a := p.Avatar(id)
		if a.ID != id {
			t.Fatalf("Avatar(%s) = %s", id, a.ID)
		}
		w := get(a.Sheet)
		if w.Code != 200 {
			t.Fatalf("%s: %d", a.Sheet, w.Code)
		}
		img, err := png.Decode(w.Body)
		if err != nil {
			t.Fatal(err)
		}
		if want := len(p.Manifest.Animations) * (p.Manifest.Frame.Height + hats.Room); img.Bounds().Dy() != want {
			t.Errorf("%s is %d tall, want %d", a.Sheet, img.Bounds().Dy(), want)
		}
	}
	for id, want := range map[string]string{"slime+fez": "slime", "slime+": "slime", "slime+CROWN": "slime", "nobody+crown": "slime"} {
		if got := p.Avatar(id).ID; got != want {
			t.Errorf("Avatar(%s) = %s, want %s", id, got, want)
		}
	}
	for _, file := range []string{"slime~~fez.png", "slime~~.png", "nobody~~crown.png", "~~crown.png", "slime~~crown~~crown.png", "x/slime~~crown.png"} {
		if w := get(file); w.Code != 404 {
			t.Errorf("%s: %d", file, w.Code)
		}
	}
	if body := get("pack.json").Body.String(); strings.Contains(body, "tops") {
		t.Error("the page gets sent where every head is, and doesn't use it")
	}
}

func TestEveryBuiltInAvatarCanWearOne(t *testing.T) {
	reg := pack.NewRegistry()
	reg.Add("default", defaultpack.Files())
	for _, id := range artpacks.IDs {
		reg.Add(id, artpacks.Files(id))
	}
	for _, id := range reg.IDs() {
		for _, a := range reg.Get(id).Manifest.Avatars {
			if a.Head == nil {
				t.Errorf("%s/%s has no head", id, a.ID)
			}
		}
	}
}

func TestCheckHead(t *testing.T) {
	good := `"idle": [[8,2],[8,2]], "walk": [[8,2],[8,2],[8,2]], "jump": [[8,2]], "fall": [[8,2]], "attack": [[8,2],[8,2]]`
	for name, tc := range map[string]struct{ head, want string }{
		"fine":            {`{"width": 8, "tops": {` + good + `}}`, ""},
		"no width":        {`{"width": 0, "tops": {` + good + `}}`, "head width is 0"},
		"too few":         {`{"width": 8, "tops": {` + strings.Replace(good, "[[8,2],[8,2],[8,2]]", "[[8,2]]", 1) + `}}`, `1 tops for "walk"`},
		"one missing":     {`{"width": 8, "tops": {` + strings.Replace(good, `, "jump": [[8,2]]`, "", 1) + `}}`, `0 tops for "jump"`},
		"outside":         {`{"width": 8, "tops": {` + strings.Replace(good, "[8,2]", "[8,99]", 1) + `}}`, "outside the frame"},
		"not one we have": {`{"width": 8, "tops": {` + good + `, "swim": [[8,2]]}}`, `"swim"`},
	} {
		rep := pack.Check(withPalettes(t, `"head": `+tc.head))
		if got := strings.Join(messages(rep, false), "\n"); rep.OK() != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}
