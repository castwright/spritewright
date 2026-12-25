package panel

import (
	"crypto/rand"
	"encoding/base64"
	"math/big"
	"strconv"
	"sync"
	"time"

	"github.com/castwright/spritewright/internal/commands"
)

// Signing in from chat: the panel shows a code, and whoever types it in chat is
// who that panel's for. It works on any platform chat comes from, with nothing
// to register there.

const (
	codeFor  = 5 * time.Minute
	maxCodes = 5000 // waiting at once, out of 900,000: a typo shouldn't hit someone else's
)

// Codes are the ones waiting to be typed. The zero value is ready to use.
type Codes struct {
	mu     sync.Mutex
	byCode map[string]*claim
	byKey  map[string]*claim
	open   int              // how many nobody's typed yet
	now    func() time.Time // time.Now outside tests
}

// claim is one panel waiting to hear who it's for. Everyone in chat sees the
// code, so it's the key, which only that panel's browser has, that collects.
type claim struct {
	code, key string
	expires   time.Time
	viewer    *Viewer // once someone's typed it
}

func (c *Codes) tidy() time.Time {
	now := time.Now()
	if c.now != nil {
		now = c.now()
	}
	for key, one := range c.byKey {
		if !now.Before(one.expires) {
			delete(c.byKey, key)
			delete(c.byCode, one.code)
			if one.viewer == nil {
				c.open--
			}
		}
	}
	return now
}

// Open makes a code to type and the key that collects it, or says no when too
// many are waiting.
func (c *Codes) Open() (code, key string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.tidy()
	if c.open >= maxCodes {
		return "", "", false
	}
	if c.byKey == nil {
		c.byCode, c.byKey = map[string]*claim{}, map[string]*claim{}
	}
	for code == "" || c.byCode[code] != nil {
		n, _ := rand.Int(rand.Reader, big.NewInt(900_000)) // it never fails; it crashes the program instead
		code = strconv.FormatInt(n.Int64()+100_000, 10)
	}
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	key = base64.RawURLEncoding.EncodeToString(b)
	one := &claim{code: code, key: key, expires: now.Add(codeFor)}
	c.byCode[code], c.byKey[key] = one, one
	c.open++
	return code, key, true
}

// Typed is v typing code in chat. The first to type one gets it.
func (c *Codes) Typed(v Viewer, code string) bool {
	v, ok := v.Check()
	if !ok {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tidy()
	one := c.byCode[code]
	if one == nil || one.viewer != nil {
		return false
	}
	one.viewer = &v
	c.open--
	return true
}

// Collect is who typed the code key came with: nil while nobody has. ok is
// false once it's run out.
func (c *Codes) Collect(key string) (v *Viewer, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.tidy()
	one := c.byKey[key]
	if one == nil {
		return nil, false
	}
	return one.viewer, true
}

// Code is a new code, for the page to show.
type Code struct {
	Type  string `json:"type"`  // what to type in chat, like "!panel 482163"
	Level string `json:"level"` // the lowest role it works for
	Key   string `json:"key"`
	For   int    `json:"for"` // seconds it lasts
}

// open answers OpCode.
func (s *Service) open() (*Code, string) {
	cfg := s.Config()
	spec := cfg.Commands[commands.Panel]
	if s.Codes == nil || !spec.Enabled {
		return nil, "Signing in from chat is turned off here."
	}
	code, key, ok := s.Codes.Open()
	if !ok {
		return nil, "A lot of people are signing in. Try again in a minute."
	}
	return &Code{Type: cfg.Prefix + spec.Word + " " + code, Level: spec.Level, Key: key, For: int(codeFor / time.Second)}, ""
}
