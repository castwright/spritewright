// Package source reads chat and stream events from Castwright or Chatwright
// and turns them into one Event type. Spritewright never talks to Twitch or
// YouTube itself.
package source

import (
	"context"
	"time"
)

// Kind says what an Event is.
type Kind string

// The kinds of Event.
const (
	KindChat       Kind = "chat"        // a chat message
	KindDelete     Kind = "delete"      // a moderator removed one message
	KindDeleteUser Kind = "delete_user" // a ban or timeout: everything from one user
	KindClear      Kind = "clear"       // chat cleared, on one platform or all
	KindStream     Kind = "stream"      // a follow, sub, raid, …: see Stream
	KindConnected  Kind = "connected"   // the source is (back) on: anything before it may have been missed
)

// Event is one thing that happened in chat or on the stream, from either
// source.
type Event struct {
	Kind     Kind
	Platform string // twitch, youtube or external; "" on a clear of every platform
	At       time.Time

	// KindChat and KindDelete.
	MessageID string
	// KindChat and KindDeleteUser.
	User User
	// KindChat.
	Parts    []Part
	ChatKind string // chat, system or highlight
	Ask      *Ask   // a click on the viewer panel instead of a message; nil on real chat

	// KindStream.
	Stream *StreamEvent
}

// Ask is a command from the viewer panel. It takes the path a typed one does,
// so the same roles, cooldowns and ignore list apply.
type Ask struct {
	Command string   // the command's id, not the word it's typed as
	Args    []string // what would come after the word
	// Answer is called once with how it went: "" for done, or why not. It must
	// not block.
	Answer func(why string)
}

// Viewer is who an Event is about: platform + user id, never display name.
func (e Event) Viewer() ViewerID { return NewViewerID(e.Platform, e.User.ID) }

// ViewerID identifies one viewer across every message they send.
type ViewerID string

// NewViewerID builds the id for a user on a platform.
func NewViewerID(platform, userID string) ViewerID {
	return ViewerID(platform + ":" + userID)
}

// User is who sent a message. ID and Display are always set on chat.
// Twitch IDs are logins when the chat comes through Chatwright, in both
// modes, so a viewer keeps one ID whichever source is running.
type User struct {
	ID      string   `json:"id"`
	Login   string   `json:"login,omitempty"`
	Display string   `json:"display,omitempty"`
	Color   string   `json:"color,omitempty"`
	Roles   []string `json:"roles,omitempty"` // broadcaster, moderator, vip, subscriber, member, verified
}

// Part is a run of text or one emote, in message order.
type Part struct {
	Type string `json:"type"` // text or emote
	Text string `json:"text,omitempty"`
	URL  string `json:"url,omitempty"` // emote image, https
	Alt  string `json:"alt,omitempty"`
}

// StreamEvent is Castwright's StreamEvent (plugin API §9), the fields
// spritewright uses.
type StreamEvent struct {
	ID         int64         `json:"id,omitempty"`
	PlatformID string        `json:"platform_id,omitempty"`
	At         string        `json:"at"`
	Platform   string        `json:"platform"`
	Kind       string        `json:"kind"` // follow, sub, resub, gift, cheer, super_chat, raid, redemption, …
	User       StreamUser    `json:"user"`
	Amount     *StreamAmount `json:"amount,omitempty"`
	USDCents   int64         `json:"usd_cents,omitempty"`
	Message    string        `json:"message,omitempty"`
	Gifted     bool          `json:"gifted,omitempty"`
	Reward     *Reward       `json:"reward,omitempty"`
	Test       bool          `json:"test,omitempty"`
}

// StreamUser is who a stream event is from.
type StreamUser struct {
	ID        string `json:"id,omitempty"`
	Login     string `json:"login,omitempty"`
	Display   string `json:"display,omitempty"`
	Anonymous bool   `json:"anonymous,omitempty"`
}

// StreamAmount is any of the amount shapes: money, bits, subs, viewers or a
// hype train. Only the fields for its shape are set.
type StreamAmount struct {
	Micros   int64  `json:"micros,omitempty"`
	Currency string `json:"currency,omitempty"`
	Bits     int64  `json:"bits,omitempty"`
	Count    int64  `json:"count,omitempty"`
	Tier     string `json:"tier,omitempty"`
	Viewers  int64  `json:"viewers,omitempty"`
	Level    int64  `json:"level,omitempty"`
	Total    int64  `json:"total,omitempty"`
}

// Reward is a channel-points reward on a redemption.
type Reward struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title,omitempty"`
}

// Source is somewhere events come from. Run reads until ctx ends,
// reconnecting on its own, and calls emit for each event from one goroutine.
// It returns nil when ctx ends.
type Source interface {
	Name() string
	Run(ctx context.Context, emit func(Event)) error
}

// Backoff is how long to wait before reconnect attempt n (0 is the first
// retry): 1 s, doubling, at most 30 s — the same as Chatwright.
func Backoff(attempt int) time.Duration {
	d := time.Second
	for i := 0; i < attempt && d < 30*time.Second; i++ {
		d *= 2
	}
	return min(d, 30*time.Second)
}

// sleep waits d or until ctx ends; it reports whether ctx is still live.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
