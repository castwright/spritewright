package emotes

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// ownRefresh is how often the channel's emotes are asked for again, so that
	// signing Chatwright in shows up soon. It and Lookup remember what they were
	// told for ten minutes, so Twitch and the rest aren't asked this often.
	// ownRetry is after not getting an answer: Chatwright may be starting too.
	ownRefresh = time.Minute
	ownRetry   = 15 * time.Second
	// ownBudget is for all of it. Nobody's waiting, so it's longer than a raid's.
	ownBudget = 30 * time.Second
)

// Own keeps the streamer's own emotes at hand, for when chat hasn't used
// enough yet. Chatwright knows the channel and has the Twitch sign-in, so it
// says who the channel is and what its Twitch emotes are; Lookup adds BTTV,
// FFZ and 7TV.
type Own struct {
	Lookup func(ctx context.Context, channel string) []string
	Client *http.Client
	Log    func(format string, args ...any)

	refresh, retry time.Duration // test seams; zero means ownRefresh and ownRetry

	mu            sync.Mutex
	feed          string // Chatwright's /events; "" for off
	twitch, other []string
	changed       chan struct{}
}

// Set changes which Chatwright to ask, by its feed's address. "" turns it
// off and forgets the emotes.
func (o *Own) Set(feed string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if feed == o.feed {
		return
	}
	o.feed, o.twitch, o.other = feed, nil, nil
	select {
	case o.wake() <- struct{}{}:
	default: // Run has yet to hear about the last change; this one's in it too
	}
}

// wake runs with o.mu held.
func (o *Own) wake() chan struct{} {
	if o.changed == nil {
		o.changed = make(chan struct{}, 1)
	}
	return o.changed
}

// Run keeps the emotes current until ctx ends.
func (o *Own) Run(ctx context.Context) {
	said := ""
	for {
		o.mu.Lock()
		feed, changed := o.feed, o.wake()
		o.mu.Unlock()
		var again <-chan time.Time
		if feed != "" {
			wait := cmp.Or(o.refresh, ownRefresh)
			n, err := o.load(ctx, feed)
			say := fmt.Sprintf("the channel's own emotes: %d ready", n)
			if err != nil {
				wait = cmp.Or(o.retry, ownRetry)
				say = fmt.Sprintf("the channel's own emotes: %v", err)
			}
			if ctx.Err() == nil && say != said && o.Log != nil { // once per change, not per try
				o.Log("%s", say)
				said = say
			}
			again = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-again:
		}
	}
}

// load asks once. What was there stays when it fails.
func (o *Own) load(ctx context.Context, feed string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, ownBudget)
	defer cancel()
	channels, err := o.channels(ctx, feed)
	if err != nil {
		return 0, err
	}
	var twitch, other []string
	for _, c := range channels {
		for _, e := range c.Emotes {
			if strings.HasPrefix(e.URL, "https://") {
				twitch = append(twitch, larger(e.URL))
			}
		}
		if o.Lookup != nil {
			other = append(other, o.Lookup(ctx, c.ID)...)
		}
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.feed == feed { // or it's been changed meanwhile
		o.twitch, o.other = twitch, other
	}
	return len(twitch) + len(other), nil
}

type ownChannel struct {
	ID     string `json:"id"`
	Emotes []struct {
		URL string `json:"url"`
	} `json:"emotes"`
}

// channels is Chatwright's GET /api/emotes, next to its feed.
func (o *Own) channels(ctx context.Context, feed string) ([]ownChannel, error) {
	u, err := url.Parse(feed)
	if err != nil {
		return nil, fmt.Errorf("the Chatwright feed's address isn't one")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.ResolveReference(&url.URL{Path: "api/emotes"}).String(), nil)
	if err != nil {
		return nil, fmt.Errorf("the Chatwright feed's address isn't one")
	}
	client := o.Client
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach Chatwright at %s", u.Host)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("the Chatwright at %s doesn't share them; that needs version 2.3 or later", u.Host)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the Chatwright at %s: %s", u.Host, resp.Status)
	}
	var body struct {
		Channels []ownChannel `json:"channels"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&body); err != nil {
		return nil, fmt.Errorf("the Chatwright at %s: an answer that makes no sense", u.Host)
	}
	if len(body.Channels) == 0 {
		return nil, fmt.Errorf("the Chatwright at %s hasn't joined a Twitch channel yet", u.Host)
	}
	return body.Channels, nil
}

// Fill tops urls up to n with the channel's own, picked at random. Twitch and
// the rest take turns, or a big 7TV set would crowd out the sub emotes.
func (o *Own) Fill(urls []string, n int) []string {
	if o == nil || len(urls) >= n {
		return urls
	}
	o.mu.Lock()
	sets := [][]string{slices.Clone(o.twitch), slices.Clone(o.other)}
	o.mu.Unlock()
	for _, s := range sets {
		rand.Shuffle(len(s), func(i, j int) { s[i], s[j] = s[j], s[i] })
	}
	for i := 0; i < max(len(sets[0]), len(sets[1])); i++ {
		for _, s := range sets {
			if i < len(s) && len(urls) < n && !slices.Contains(urls, s[i]) {
				urls = append(urls, s[i])
			}
		}
	}
	return urls
}
