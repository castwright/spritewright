package pack_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/hats"
)

// The schema and the Go types describe the same keys. Without a JSON
// Schema library this checks the shape, not every constraint; Check is the
// real validator.
func TestSchemaMatchesManifest(t *testing.T) {
	b, err := os.ReadFile("../../schemas/pack.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Properties map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
			Items      struct {
				Properties map[string]json.RawMessage `json:"properties"`
			} `json:"items"`
		} `json:"properties"`
		Defs map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}

	same := func(what string, schema map[string]json.RawMessage, typ any) {
		t.Helper()
		var got []string
		for k := range schema {
			got = append(got, k)
		}
		want := jsonKeys(reflect.TypeOf(typ))
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: schema has %v, Go has %v", what, got, want)
		}
	}
	top := map[string]json.RawMessage{}
	for k := range s.Properties {
		top[k] = nil
	}
	same("manifest", top, pack.Manifest{})
	same("frame", s.Properties["frame"].Properties, pack.Size{})
	same("anchor", s.Properties["anchor"].Properties, pack.Point{})
	same("avatar", s.Properties["avatars"].Items.Properties, pack.Avatar{})
	same("head", s.Defs["head"].Properties, hats.Head{})
	same("palette", s.Defs["palette"].Properties, pack.Palette{})
	same("animation", s.Defs["animation"].Properties, pack.Animation{})

	var names []string
	for k := range s.Properties["animations"].Properties {
		names = append(names, k)
	}
	slices.Sort(names)
	want := slices.Concat(pack.RequiredAnimations, pack.OptionalAnimations, pack.ExtraAnimations)
	slices.Sort(want)
	if !slices.Equal(names, want) {
		t.Errorf("animations: schema has %v, Go has %v", names, want)
	}
}

func jsonKeys(t reflect.Type) []string {
	var keys []string
	for f := range t.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		keys = append(keys, name)
	}
	return keys
}
