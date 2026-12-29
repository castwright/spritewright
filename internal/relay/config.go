package relay

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Config is the relay's file. It holds no secrets: each *_env names an
// environment variable that does.
type Config struct {
	Addr           string    `json:"addr"`            // default :8080
	PublicURL      string    `json:"public_url"`      // https://avatars.example.com
	TrustForwarded bool      `json:"trust_forwarded"` // behind a proxy that sets X-Forwarded-For
	SessionKeyEnv  string    `json:"session_key_env"` // signs viewers' sign-ins; default SPRITEWRIGHT_SESSION_KEY
	Channels       []Channel `json:"channels"`
	Twitch         Twitch    `json:"twitch"`

	sessionKey []byte
}

// Channel is one streamer whose Spritewright may connect.
type Channel struct {
	ID     string `json:"id"` // in the panel's address: /c/<id>
	KeyEnv string `json:"key_env"`
	// What to call them on the front page, with a button to their panel. Empty
	// leaves them off it.
	ListAs string `json:"list_as"`
	// Their Twitch user id, a number. Only the Twitch extension needs it.
	TwitchID string `json:"twitch_id"`
	key      string
}

// Twitch is the Twitch app viewers sign in through.
type Twitch struct {
	ClientID  string `json:"client_id"`
	SecretEnv string `json:"client_secret_env"`
	// The extension's own secret, which isn't the app's. Empty for no extension.
	ExtensionSecretEnv string `json:"extension_secret_env"`

	secret    string
	extSecret []byte
}

var (
	channelID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)
	twitchID  = regexp.MustCompile(`^[0-9]{1,20}$`)
)

const minKey = 32 // characters, for any key someone could guess at

// LoadConfig reads and checks the file at path, with its secrets from getenv.
func LoadConfig(path string, getenv func(string) string) (Config, error) {
	c := Config{Addr: ":8080", SessionKeyEnv: "SPRITEWRIGHT_SESSION_KEY"}
	b, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if err := c.finish(getenv); err != nil {
		return c, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func (c *Config) finish(getenv func(string) string) error {
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")
	u, err := url.Parse(c.PublicURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.Path != "" || u.RawQuery != "" {
		return errors.New("public_url: use the address viewers open, like https://avatars.example.com")
	}
	key := func(name, env string) (string, error) {
		if env == "" {
			return "", fmt.Errorf("%s isn't set", name)
		}
		v := strings.TrimSpace(getenv(env))
		if len(v) < minKey {
			return "", fmt.Errorf("%s: %s needs at least %d characters in it; `openssl rand -hex 32` makes one", name, env, minKey)
		}
		return v, nil
	}
	session, err := key("session_key_env", c.SessionKeyEnv)
	if err != nil {
		return err
	}
	c.sessionKey = []byte(session)
	if len(c.Channels) == 0 {
		return errors.New("channels: list at least one")
	}
	ids, keys := map[string]bool{}, map[string]bool{session: true}
	onTwitch := map[string]bool{}
	for i := range c.Channels {
		ch := &c.Channels[i]
		if !channelID.MatchString(ch.ID) || ids[ch.ID] {
			return fmt.Errorf("channels: %q: each needs its own id of lowercase letters, digits, - and _", ch.ID)
		}
		if ch.key, err = key("channels."+ch.ID+".key_env", ch.KeyEnv); err != nil {
			return err
		}
		if keys[ch.key] {
			return fmt.Errorf("channels.%s.key_env: every key has to be different", ch.ID)
		}
		ids[ch.ID], keys[ch.key] = true, true
		if ch.ListAs = strings.TrimSpace(ch.ListAs); utf8.RuneCountInString(ch.ListAs) > 40 {
			return fmt.Errorf("channels.%s.list_as: keep it to 40 characters", ch.ID)
		}
		if ch.TwitchID == "" {
			continue
		}
		if !twitchID.MatchString(ch.TwitchID) || onTwitch[ch.TwitchID] {
			return fmt.Errorf("channels.%s.twitch_id: each needs its own, and it's the number Twitch gives the account, not its name", ch.ID)
		}
		onTwitch[ch.TwitchID] = true
	}
	c.Twitch.secret = strings.TrimSpace(getenv(c.Twitch.SecretEnv))
	if c.Twitch.ClientID == "" || c.Twitch.secret == "" {
		return errors.New("twitch: client_id and client_secret_env are both needed, or nobody can sign in")
	}
	if env := c.Twitch.ExtensionSecretEnv; env != "" {
		c.Twitch.extSecret, err = base64.StdEncoding.DecodeString(strings.TrimSpace(getenv(env)))
		if err != nil || len(c.Twitch.extSecret) < 16 {
			return fmt.Errorf("twitch.extension_secret_env: %s needs the extension secret in it, copied whole from the Twitch console", env)
		}
		if len(onTwitch) == 0 {
			return errors.New("channels: the extension needs a twitch_id on at least one")
		}
	}
	return nil
}
