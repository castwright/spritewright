package main

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"
)

var (
	docLink    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	docHeading = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)
	docFence   = regexp.MustCompile("(?ms)^```.*?^```")
	docMarkup  = regexp.MustCompile("\\[([^\\]]*)\\]\\([^)]*\\)|[`*]")
)

const (
	repoBlob = "https://github.com/castwright/spritewright/blob/main/"
	repoRaw  = "https://raw.githubusercontent.com/castwright/spritewright/main/"
)

// Every link between the docs goes to a file and a heading that exist. Someone
// reading them out of a release archive has only what package.sh copies, so
// what ships links to nothing else.
func TestDocLinks(t *testing.T) {
	script := readDoc(t, "scripts/package.sh")
	for _, line := range []string{
		`cp LICENSE NOTICE README.md "$out/"`,
		`cp docs/*.md "$out/docs/"`,
		`cp docs/images/*.png "$out/docs/images/"`,
	} {
		if !strings.Contains(script, line+"\n") {
			t.Errorf("package.sh lacks %s; if it ships docs another way, update this test", line)
		}
	}
	ships := map[string]bool{"LICENSE": true, "NOTICE": true, "README.md": true}
	for _, pattern := range []string{"docs/*.md", "docs/images/*.png"} {
		found, err := filepath.Glob(filepath.FromSlash(pattern))
		if err != nil || len(found) == 0 {
			t.Fatalf("%s: %v %v", pattern, found, err)
		}
		for _, f := range found {
			ships[filepath.ToSlash(f)] = true
		}
	}

	docs := []string{"CONTRIBUTING.md"}
	for f := range ships {
		if strings.HasSuffix(f, ".md") {
			docs = append(docs, f)
		}
	}
	for _, doc := range docs {
		text := docFence.ReplaceAllString(readDoc(t, doc), "")
		for _, m := range docLink.FindAllStringSubmatch(text, -1) {
			link := m[1]
			target, anchor, _ := strings.Cut(link, "#")
			outside := false
			if rest, ok := strings.CutPrefix(target, repoBlob); ok {
				target, outside = rest, true
			} else if rest, ok := strings.CutPrefix(target, repoRaw); ok {
				target, outside = rest, true
			} else if strings.Contains(target, "://") {
				continue // someone else's site
			} else if target == "" {
				target = doc
			} else {
				target = path.Join(path.Dir(doc), target)
			}
			if _, err := os.Stat(filepath.FromSlash(target)); err != nil {
				t.Errorf("%s: %s goes nowhere: %v", doc, link, err)
				continue
			}
			if ships[doc] && !outside && !ships[target] {
				t.Errorf("%s: %s isn't in the release archive; link to it on GitHub", doc, link)
			}
			if anchor != "" && !anchors(readDoc(t, target))[anchor] {
				t.Errorf("%s: %s: %s has no such heading", doc, link, target)
			}
		}
	}
}

func TestAnchors(t *testing.T) {
	got := anchors("# It's slow\n```\n# not one\n```\n## `a_b`, and [c](d.md)\n## It's slow\n")
	for _, want := range []string{"its-slow", "a_b-and-c", "its-slow-1"} {
		if !got[want] {
			t.Errorf("no %q in %v", want, got)
		}
	}
	if len(got) != 3 {
		t.Errorf("anchors = %v", got)
	}
}

// readDoc reads a file the way it's committed: Windows checks out CRLF.
func readDoc(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.FromSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

// anchors is the #names GitHub gives a page's headings.
func anchors(text string) map[string]bool {
	out := map[string]bool{}
	for _, m := range docHeading.FindAllStringSubmatch(docFence.ReplaceAllString(text, ""), -1) {
		slug := strings.Map(func(r rune) rune {
			switch {
			case r == ' ':
				return '-'
			case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
				return unicode.ToLower(r)
			}
			return -1
		}, docMarkup.ReplaceAllString(m[1], "$1"))
		if out[slug] {
			slug += "-1" // no page here has three the same
		}
		out[slug] = true
	}
	return out
}
