// Package emotes is the emote effects behind the /emotes page: which emotes
// to throw (Pool), how many, how big and for how long (Plan), and sending
// that to the page (Show). The page does the drawing.
package emotes

import (
	"regexp"
	"slices"
	"sync"

	"github.com/castwright/spritewright/internal/source"
)

// poolSize is how many emote uses the pool remembers.
const poolSize = 300

// Pool is the emotes seen in chat lately. Moderation empties it the same way
// it empties chat: a deleted message's emotes don't come back in an effect.
type Pool struct {
	mu   sync.Mutex
	uses []use // oldest first
}

type use struct {
	platform, message string
	viewer            source.ViewerID
	url               string
}

// Handle takes note of a chat or moderation event; others do nothing. It
// returns the images moderation took out that nobody else has used.
func (p *Pool) Handle(e source.Event) (gone []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch e.Kind {
	case source.KindChat:
		seen := map[string]bool{}
		for _, part := range e.Parts {
			if part.Type != "emote" || part.URL == "" || seen[part.URL] {
				continue // one message full of one emote counts once
			}
			seen[part.URL] = true
			p.uses = append(p.uses, use{e.Platform, e.MessageID, e.Viewer(), larger(part.URL)})
		}
		if over := len(p.uses) - poolSize; over > 0 {
			p.uses = slices.Delete(p.uses, 0, over)
		}
	case source.KindDelete:
		// The feed can't always say which platform; ids don't clash across them.
		return p.drop(func(u use) bool {
			return (e.Platform == "" || u.platform == e.Platform) && u.message == e.MessageID
		})
	case source.KindDeleteUser:
		return p.drop(func(u use) bool { return u.viewer == e.Viewer() })
	case source.KindClear:
		return p.drop(func(u use) bool { return e.Platform == "" || u.platform == e.Platform })
	case source.KindConnected:
		// Whatever moderators removed while the source was away went unheard.
		p.uses = nil
	}
	return nil
}

func (p *Pool) drop(match func(use) bool) (gone []string) {
	p.uses = slices.DeleteFunc(p.uses, func(u use) bool {
		if !match(u) {
			return false
		}
		if !slices.Contains(gone, u.url) {
			gone = append(gone, u.url)
		}
		return true
	})
	return slices.DeleteFunc(gone, func(url string) bool {
		return slices.ContainsFunc(p.uses, func(u use) bool { return u.url == url })
	})
}

// URLs is up to n different emote images, the latest used first.
func (p *Pool) URLs(n int) []string { return p.urls(n, func(use) bool { return true }) }

// From is URLs for emotes these viewers sent.
func (p *Pool) From(n int, viewers ...source.ViewerID) []string {
	return p.urls(n, func(u use) bool { return slices.Contains(viewers, u.viewer) })
}

func (p *Pool) urls(n int, want func(use) bool) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	var out []string
	for i := len(p.uses) - 1; i >= 0 && len(out) < n; i-- {
		if u := p.uses[i]; want(u) && !slices.Contains(out, u.url) {
			out = append(out, u.url)
		}
	}
	return out
}

// Chat asks for emotes at chat size, 28 to 56 px, which blurs across a whole
// canvas. These hosts keep every emote at a larger size under the same name.
// FFZ doesn't promise one, so its URLs stay as they are.
var sizes = []struct {
	url  *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`^(https://static-cdn\.jtvnw\.net/emoticons/v2/.+/)[12]\.0$`), "${1}3.0"},
	{regexp.MustCompile(`^(https://cdn\.betterttv\.net/emote/[^/]+/)[12]x(\.\w+)?$`), "${1}3x${2}"},
	{regexp.MustCompile(`^(https://cdn\.7tv\.app/emote/[^/]+/)[123]x(\.\w+)?$`), "${1}4x${2}"},
}

func larger(url string) string {
	for _, s := range sizes {
		if s.url.MatchString(url) {
			return s.url.ReplaceAllString(url, s.with)
		}
	}
	return url
}
