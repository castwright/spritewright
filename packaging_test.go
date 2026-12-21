package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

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
	} {
		if !want.MatchString(m) {
			t.Errorf("manifest lacks %s", want)
		}
	}
	// Exactly the scopes it uses: chat and events in, a source out.
	for _, scope := range []string{"chat:read", "events:read", "sources:provide"} {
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
