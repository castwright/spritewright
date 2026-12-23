package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/source"
)

// The release workflow stamps the manifest's version with sed; this is the
// line it looks for. The manifest's id and source must match what the
// plugin says in plugin.hello.
func TestPluginManifest(t *testing.T) {
	b, err := os.ReadFile("castwright/castwright-plugin.toml")
	if err != nil {
		t.Fatal(err)
	}
	m := strings.ReplaceAll(string(b), "\r\n", "\n") // Windows checkouts
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^version = "0\.0\.0-dev"$`),
		regexp.MustCompile(`(?m)^id = "` + source.PluginID + `"$`),
		regexp.MustCompile(`(?m)^api = "1"$`),
		regexp.MustCompile(`(?m)^health = "/healthz"$`),
		regexp.MustCompile(`id = "overlay"`),
		regexp.MustCompile(`id = "emotes"`),
	} {
		if !want.MatchString(m) {
			t.Errorf("manifest lacks %s", want)
		}
	}
	// Every action it offers is declared, with a params schema that's there.
	declared := regexp.MustCompile(`id = "(emotes\.[a-z]+)".*params = "(schemas/[a-z-]+\.json)"`).FindAllStringSubmatch(m, -1)
	var ids []string
	for _, d := range declared {
		ids = append(ids, d[1])
		if b, err := os.ReadFile("castwright/" + d[2]); err != nil || !json.Valid(b) {
			t.Errorf("%s's schema %s: %v", d[1], d[2], err)
		}
	}
	if !slices.Equal(ids, emotes.Actions()) {
		t.Errorf("manifest declares %v, spritewright offers %v", ids, emotes.Actions())
	}
	// Exactly the scopes it uses: chat and events in, sources and actions out.
	for _, scope := range []string{"chat:read", "events:read", "sources:provide", "actions:provide"} {
		if !strings.Contains(m, `"`+scope+`"`) {
			t.Errorf("manifest doesn't ask for %s", scope)
		}
	}
	for _, scope := range []string{"chat:publish", "live:control", "admin"} {
		if strings.Contains(m, `"`+scope+`"`) {
			t.Errorf("manifest asks for %s, which spritewright doesn't need", scope)
		}
	}
}

func TestSystemdUnit(t *testing.T) {
	b, err := os.ReadFile("packaging/linux/spritewright.service")
	if err != nil {
		t.Fatal(err)
	}
	b = []byte(strings.ReplaceAll(string(b), "\r\n", "\n"))
	for _, want := range []string{"[Service]", "ExecStart=%h/.local/share/spritewright/spritewright", "Restart=on-failure", "WantedBy=default.target"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("unit lacks %q", want)
		}
	}
}
