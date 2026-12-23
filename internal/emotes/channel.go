package emotes

// The services' endpoints and response shapes here follow Chatwright's
// internal/emotes (MIT; see NOTICE).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// lookupBudget is how long a raid waits for the raider's emotes. A set
	// cut short is still used: 7TV sends big ones slowly.
	lookupBudget = 4 * time.Second
	// keepFor is how long a channel's emotes are remembered.
	keepFor = 10 * time.Minute
	// maxBody is far past any real set; it only stops a runaway response.
	maxBody = 16 << 20
)

// Channels finds the BTTV, FFZ and 7TV emotes a Twitch channel has added.
// None of them needs an account or a token. The channel's own Twitch emotes
// do, so they aren't here.
type Channels struct {
	BTTV, FFZ, SevenTV string // API roots; tests point them at a fake
	Client             *http.Client

	mu      sync.Mutex
	known   map[string]channelSet
	looking map[string]*lookup
}

// lookup is one in progress; urls are there once done is closed.
type lookup struct {
	done chan struct{}
	urls []string
}

type channelSet struct {
	urls []string
	at   time.Time
}

// NewChannels uses the real services.
func NewChannels() *Channels {
	return &Channels{
		BTTV:    "https://api.betterttv.net/3",
		FFZ:     "https://api.frankerfacez.com/v1",
		SevenTV: "https://7tv.io/v3",
	}
}

var twitchID = regexp.MustCompile(`^[0-9]{1,20}$`)

// URLs is the channel's emote images, or as many as arrived before ctx
// ended. An id that isn't a Twitch one has none, and nobody is asked.
func (c *Channels) URLs(ctx context.Context, id string) []string {
	if !twitchID.MatchString(id) {
		return nil
	}
	c.mu.Lock()
	if s, ok := c.known[id]; ok && time.Since(s.at) < keepFor {
		c.mu.Unlock()
		return s.urls
	}
	if l := c.looking[id]; l != nil { // share the answer that's on its way
		c.mu.Unlock()
		select {
		case <-l.done:
			return l.urls
		case <-ctx.Done():
			return nil
		}
	}
	l := &lookup{done: make(chan struct{})}
	if c.looking == nil {
		c.looking = map[string]*lookup{}
	}
	c.looking[id] = l
	c.mu.Unlock()

	urls, whole := c.load(ctx, id)

	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.looking, id)
	l.urls = urls
	close(l.done)
	if whole { // an incomplete answer isn't worth remembering
		for k, s := range c.known {
			if time.Since(s.at) >= keepFor {
				delete(c.known, k)
			}
		}
		if c.known == nil {
			c.known = map[string]channelSet{}
		}
		c.known[id] = channelSet{urls, time.Now()}
	}
	return urls
}

// load asks all three services. whole is false when any of them failed or
// ran out of time.
func (c *Channels) load(ctx context.Context, id string) (urls []string, whole bool) {
	loads := []func(context.Context, string) ([]string, error){c.bttv, c.ffz, c.sevenTV}
	found := make([][]string, len(loads))
	errs := make([]error, len(loads))
	var wg sync.WaitGroup
	for i, load := range loads {
		wg.Go(func() { found[i], errs[i] = load(ctx, id) })
	}
	wg.Wait()

	for _, f := range found {
		urls = append(urls, f...)
	}
	return urls, errors.Join(errs...) == nil
}

// get opens url. A channel the service doesn't know is nil, nil.
func (c *Channels) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "spritewright")
	client := c.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		resp.Body.Close()
		return nil, nil
	case resp.StatusCode != http.StatusOK:
		resp.Body.Close()
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return struct {
		io.Reader
		io.Closer
	}{io.LimitReader(resp.Body, maxBody), resp.Body}, nil
}

func (c *Channels) getJSON(ctx context.Context, url string, v any) error {
	body, err := c.get(ctx, url)
	if err != nil || body == nil {
		return err
	}
	defer body.Close()
	return json.NewDecoder(body).Decode(v)
}

func (c *Channels) bttv(ctx context.Context, id string) ([]string, error) {
	type emote struct {
		ID string `json:"id"`
	}
	var j struct {
		Channel []emote `json:"channelEmotes"`
		Shared  []emote `json:"sharedEmotes"`
	}
	err := c.getJSON(ctx, c.BTTV+"/cached/users/twitch/"+id, &j)
	var out []string
	for _, e := range append(j.Channel, j.Shared...) {
		out = append(out, "https://cdn.betterttv.net/emote/"+e.ID+"/3x")
	}
	return out, err
}

func (c *Channels) ffz(ctx context.Context, id string) ([]string, error) {
	var j struct {
		Sets map[string]struct {
			Emoticons []struct {
				URLs map[string]string `json:"urls"` // by size: 1, and maybe 2 and 4
			} `json:"emoticons"`
		} `json:"sets"`
	}
	err := c.getJSON(ctx, c.FFZ+"/room/id/"+id, &j)
	var out []string
	for _, set := range j.Sets {
		for _, e := range set.Emoticons {
			for _, size := range []string{"4", "2", "1"} {
				u := e.URLs[size]
				if strings.HasPrefix(u, "//") {
					u = "https:" + u
				}
				if strings.HasPrefix(u, "https://") {
					out = append(out, u)
					break
				}
			}
		}
	}
	return out, err
}

// 7TV's emote flags. Anything past the first two is a reason to leave it
// out: zero-width overlays look like nothing alone, and the rest mark
// sexual, flashing, edgy or Twitch-disallowed content.
const sevenTVFine = 1<<0 | 1<<1 // private, authentic

// sevenTV reads the set as it arrives, so running out of time keeps the
// emotes that made it.
func (c *Channels) sevenTV(ctx context.Context, id string) ([]string, error) {
	body, err := c.get(ctx, c.SevenTV+"/users/twitch/"+id)
	if err != nil || body == nil {
		return nil, err
	}
	defer body.Close()
	dec := json.NewDecoder(body)
	if ok, err := enter(dec, '{', "emote_set"); !ok {
		return nil, err
	}
	if ok, err := enter(dec, '{', "emotes"); !ok {
		return nil, err // no set, or an empty one
	}
	if ok, err := enter(dec, '[', ""); !ok {
		return nil, err
	}
	var out []string
	for dec.More() {
		var e struct {
			ID    string `json:"id"`
			Flags int    `json:"flags"`
			Data  struct {
				Flags int `json:"flags"`
			} `json:"data"`
		}
		if err := dec.Decode(&e); err != nil {
			return out, err
		}
		if e.Flags == 0 && e.Data.Flags&^sevenTVFine == 0 {
			out = append(out, "https://cdn.7tv.app/emote/"+e.ID+"/4x.webp")
		}
	}
	return out, nil
}

// enter steps into the next value if it opens with open, then, for an
// object, on to key's value. ok is false when either isn't there.
func enter(dec *json.Decoder, open json.Delim, key string) (ok bool, err error) {
	t, err := dec.Token()
	if err != nil {
		return false, err
	}
	if t != open {
		return false, nil // null, most likely
	}
	if open != '{' {
		return true, nil
	}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			return false, err
		}
		if k == key {
			return true, nil
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return false, err
		}
	}
	return false, nil
}
