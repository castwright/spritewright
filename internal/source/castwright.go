package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// ErrShutdown is what Castwright.Run returns when the engine sends
// plugin.shutdown: the engine wants spritewright to exit.
var ErrShutdown = errors.New("castwright asked spritewright to shut down")

// PluginID is spritewright's id in its Castwright manifest.
const PluginID = "spritewright"

// Castwright reads chat and stream events from the Castwright engine as a
// plugin (plugin API v1): /ws with the plugin's token, plugin.hello first.
type Castwright struct {
	API     string // the engine's base URL, e.g. http://127.0.0.1:4466
	Token   string // the plugin token; never logged
	Version string // spritewright's version, as in its manifest
	BaseURL string // where spritewright serves its overlay, http://127.0.0.1:<port>
	Log     func(format string, args ...any)

	// Actions are what the engine may ask for, by the manifest's ids, and Act
	// does one, quickly: the engine waits 5 s and events queue behind it. An
	// *ActionError sets the code the caller sees. With no Act, spritewright
	// offers its avatars only.
	Actions []string
	Act     func(action string, params json.RawMessage) (any, error)

	// Test seam; zero means Backoff.
	Backoff func(attempt int) time.Duration
}

// Name implements Source.
func (c *Castwright) Name() string { return "castwright" }

// Run implements Source. It returns ErrShutdown when the engine says to stop.
func (c *Castwright) Run(ctx context.Context, emit func(Event)) error {
	attempt := 0
	for {
		hello, err := c.session(ctx, emit)
		if errors.Is(err, ErrShutdown) {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		if hello {
			attempt = 0 // it worked for a while; start the backoff over
		}
		wait := c.wait(attempt)
		attempt++
		c.logf("castwright: %v; retrying in %s", err, wait)
		if !sleep(ctx, wait) {
			return nil
		}
	}
}

func (c *Castwright) wait(attempt int) time.Duration {
	if c.Backoff != nil {
		return c.Backoff(attempt)
	}
	return Backoff(attempt)
}

func (c *Castwright) logf(format string, args ...any) {
	if c.Log != nil {
		c.Log(format, args...)
	}
}

// wsURL is <API>/ws, asking for viewers' message text on stream events.
func (c *Castwright) wsURL() (string, error) {
	u, err := url.Parse(strings.TrimRight(c.API, "/") + "/ws")
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	case "ws", "wss":
	default:
		return "", fmt.Errorf("castwright API %q isn't an http URL", c.API)
	}
	u.RawQuery = "messages=1"
	return u.String(), nil
}

// frame is anything the engine sends: a result, an error or an event.
type frame struct {
	ID     *int64          `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// session is one connection. hello reports whether plugin.hello succeeded.
func (c *Castwright) session(ctx context.Context, emit func(Event)) (hello bool, err error) {
	conn, err := c.open(ctx, c.Act != nil)
	// The engine refuses the whole hello when it offers something that wasn't
	// approved, or that an older manifest doesn't list. It also does while it
	// still holds our last connection, which passes, so ask twice. Then,
	// avatars shouldn't go down over the effects: say it without them.
	conflict := func() bool {
		var refused *helloRefused
		return c.Act != nil && errors.As(err, &refused) && refused.code == http.StatusConflict
	}
	if conflict() && sleep(ctx, c.wait(0)) {
		conn, err = c.open(ctx, true)
	}
	if conflict() {
		if plain, plainErr := c.open(ctx, false); plainErr == nil {
			c.logf("castwright: emote effects are off, avatars still work: %v", err)
			conn, err = plain, nil
		}
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = conn.CloseNow() }()
	c.logf("castwright: connected to %s", c.API)
	emit(Event{Kind: KindConnected, At: time.Now()})

	for {
		_, b, err := conn.Read(ctx)
		if err != nil {
			return true, fmt.Errorf("read: %w", err)
		}
		var f frame
		if err := json.Unmarshal(b, &f); err != nil || f.Event == "" {
			continue // a result we didn't ask for, or junk
		}
		switch f.Event {
		case "plugin.shutdown":
			conn.Close(websocket.StatusNormalClosure, "shutting down")
			return true, ErrShutdown
		case "plugin.action":
			if err := c.answer(ctx, conn, f.Data); err != nil {
				return true, err
			}
			continue
		}
		if ev, ok := castwrightEvent(f.Event, f.Data); ok {
			emit(ev)
		}
	}
}

// ActionError is an action that didn't work, with an HTTP-style code. The
// caller gets both.
type ActionError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *ActionError) Error() string { return e.Message }

// answer does one plugin.action and sends its plugin.action.result.
func (c *Castwright) answer(ctx context.Context, conn *websocket.Conn, data json.RawMessage) error {
	var call struct {
		CallID string          `json:"call_id"`
		Action string          `json:"action"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(data, &call) != nil || call.CallID == "" {
		return nil // nobody to answer
	}
	out := map[string]any{"call_id": call.CallID}
	result, err := any(nil), error(&ActionError{Code: http.StatusNotFound, Message: "no action called " + call.Action})
	if c.Act != nil {
		result, err = c.Act(call.Action, call.Params)
	}
	if err != nil {
		var ae *ActionError
		if !errors.As(err, &ae) {
			ae = &ActionError{Code: http.StatusInternalServerError, Message: err.Error()}
		}
		out["error"] = ae
	} else {
		out["result"] = result
	}
	b, err := json.Marshal(map[string]any{"id": 2, "method": "plugin.action.result", "params": out})
	if err != nil {
		return err
	}
	wctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := conn.Write(wctx, websocket.MessageText, b); err != nil {
		return fmt.Errorf("answering an action: %w", err)
	}
	return nil
}

// open connects and says hello, offering the emote effects too when all is set.
func (c *Castwright) open(ctx context.Context, all bool) (*websocket.Conn, error) {
	u, err := c.wsURL()
	if err != nil {
		return nil, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, _, err := websocket.Dial(dialCtx, u, &websocket.DialOptions{
		HTTPHeader: http.Header{"Authorization": {"Bearer " + c.Token}},
	})
	cancel()
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}
	conn.SetReadLimit(1 << 20)

	if err := c.hello(ctx, conn, all); err != nil {
		_ = conn.CloseNow()
		return nil, err
	}
	return conn, nil
}

// helloRefused is the engine's no to plugin.hello.
type helloRefused struct {
	code    int
	message string
}

func (e *helloRefused) Error() string {
	return fmt.Sprintf("hello refused (%d): %s", e.code, e.message)
}

type helloParams struct {
	ID       string        `json:"id"`
	Version  string        `json:"version"`
	API      string        `json:"api"`
	BaseURL  string        `json:"base_url,omitempty"`
	Provides helloProvides `json:"provides"`
}

type helloProvides struct {
	Sources []string `json:"sources,omitempty"`
	Actions []string `json:"actions,omitempty"`
}

// hello sends plugin.hello and waits for its answer.
func (c *Castwright) hello(ctx context.Context, conn *websocket.Conn, all bool) error {
	p := helloParams{ID: PluginID, Version: c.Version, API: "1", BaseURL: c.BaseURL}
	if c.BaseURL != "" {
		p.Provides.Sources = []string{"overlay"}
		if all {
			p.Provides.Sources = append(p.Provides.Sources, "emotes")
		}
	}
	if all {
		p.Provides.Actions = c.Actions
	}
	req, err := json.Marshal(map[string]any{"id": 1, "method": "plugin.hello", "params": p})
	if err != nil {
		return err
	}
	if err := conn.Write(ctx, websocket.MessageText, req); err != nil {
		return fmt.Errorf("hello: %w", err)
	}
	helloCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		_, b, err := conn.Read(helloCtx)
		if err != nil {
			return fmt.Errorf("hello: %w", err)
		}
		var f frame
		if json.Unmarshal(b, &f) != nil || f.ID == nil || *f.ID != 1 {
			continue
		}
		if f.Error != nil {
			return &helloRefused{f.Error.Code, f.Error.Message}
		}
		return nil
	}
}

// castwrightEvent maps one engine event. ok is false for events
// spritewright has no use for.
func castwrightEvent(name string, data json.RawMessage) (Event, bool) {
	switch name {
	case "chat.message":
		var m struct {
			ID       string `json:"id"`
			At       string `json:"at"`
			Platform string `json:"platform"`
			User     User   `json:"user"`
			Parts    []Part `json:"parts"`
			Kind     string `json:"kind"`
		}
		if json.Unmarshal(data, &m) != nil || m.ID == "" || m.Platform == "" || m.User.ID == "" {
			return Event{}, false
		}
		if m.User.Display == "" {
			m.User.Display = m.User.ID
		}
		if m.Kind == "" {
			m.Kind = "chat"
		}
		return Event{
			Kind: KindChat, Platform: m.Platform, At: parseTime(m.At),
			MessageID: m.ID, User: m.User, Parts: m.Parts, ChatKind: m.Kind,
		}, true

	case "chat.delete":
		var d struct {
			Platform string `json:"platform"`
			ID       string `json:"id"`
		}
		if json.Unmarshal(data, &d) != nil || d.ID == "" {
			return Event{}, false
		}
		return Event{Kind: KindDelete, Platform: d.Platform, MessageID: d.ID, At: time.Now()}, true

	case "chat.delete-user":
		var d struct {
			Platform string `json:"platform"`
			User     User   `json:"user"`
		}
		if json.Unmarshal(data, &d) != nil || d.User.ID == "" {
			return Event{}, false
		}
		return Event{Kind: KindDeleteUser, Platform: d.Platform, User: d.User, At: time.Now()}, true

	case "chat.clear":
		var d struct {
			Platform string `json:"platform"`
		}
		_ = json.Unmarshal(data, &d)
		return Event{Kind: KindClear, Platform: d.Platform, At: time.Now()}, true

	case "stream.event":
		var s StreamEvent
		if json.Unmarshal(data, &s) != nil || s.Kind == "" || s.Platform == "" {
			return Event{}, false
		}
		return Event{
			Kind: KindStream, Platform: s.Platform, At: parseTime(s.At),
			User: streamUser(s.Platform, s.User), Stream: &s,
		}, true
	}
	return Event{}, false
}

// streamUser is the viewer a stream event is about. On Twitch, chat through
// Chatwright is keyed by login, so a stream event's user is too: the
// subscriber's avatar is the one their chat spawned.
func streamUser(platform string, u StreamUser) User {
	id := u.ID
	if platform == "twitch" && u.Login != "" {
		id = u.Login
	}
	display := u.Display
	if display == "" {
		display = u.Login
	}
	return User{ID: id, Login: u.Login, Display: display}
}

// parseTime reads an RFC 3339 time, or now when it can't.
func parseTime(s string) time.Time {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t
	}
	return time.Now()
}
