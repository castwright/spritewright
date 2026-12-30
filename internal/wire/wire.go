// Package wire is what the server sends the overlay over /ws, and the
// emotes page over /ws/emotes: JSON commands, one per WebSocket text
// message. The overlay's copy of these types is overlay/src/wire.ts; change
// both together.
//
// The server owns all state. The overlay draws what it's told and keeps
// nothing it couldn't rebuild from a snapshot, which is the first command
// every connection gets.
package wire

import "github.com/castwright/spritewright/internal/source"

// Command types.
const (
	TypeSnapshot = "snapshot" // every live avatar; sent first on each connection
	TypeSpawn    = "spawn"    // a new avatar
	TypeDespawn  = "despawn"  // an avatar leaves
	TypeMove     = "move"     // an avatar changes state or heads somewhere
	TypeSay      = "say"      // a chat bubble
	TypeUnsay    = "unsay"    // a bubble removed early (a moderator's delete)
	TypeAct      = "act"      // a one-off animation: jump, attack
	TypeEffect   = "effect"   // a visual effect on an avatar (stream events)
	TypeUpdate   = "update"   // an avatar's name, colour or look changed

	// Only ever sent to /emotes pages.
	TypeEmotes     = "emotes"      // an emote effect
	TypeEmotesDrop = "emotes_drop" // a moderator removed emotes: take them out of what's playing
)

// StageWidth is the width positions are given in. The overlay scales them
// to however wide it's drawn.
const StageWidth = 1920

// Avatar states. Walk and jump move the avatar; fall brings it back to the
// ground. Dance, sit and hug happen on the spot, and the overlay draws them
// with the pack's own animations, or from idle and walk when it has none.
const (
	StateIdle = "idle"
	StateWalk = "walk"
	StateJump = "jump"
	StateFall = "fall"

	StateDance = "dance"
	StateSit   = "sit"
	StateHug   = "hug"
)

// Command is one message to the overlay. Only the fields for its Type are
// set.
type Command struct {
	Type string `json:"type"`

	// snapshot; absent when there are none
	Avatars []Avatar `json:"avatars,omitempty"`
	// snapshot: what the page loads from here, by hash. A page that sees it
	// change is out of date and reloads itself.
	Build string `json:"build,omitempty"`
	// spawn, update (update keeps the overlay's position and state)
	Avatar *Avatar `json:"avatar,omitempty"`

	// despawn, move, say, unsay, act, effect
	ID string `json:"id,omitempty"`

	// move: where it's going and how fast, in stage pixels and pixels per
	// second. The overlay tweens; the server already knows when it arrives.
	State string  `json:"state,omitempty"`
	X     float64 `json:"x,omitempty"`
	Speed float64 `json:"speed,omitempty"`

	// say
	MessageID string        `json:"message_id,omitempty"`
	Parts     []source.Part `json:"parts,omitempty"`
	TTLMillis int           `json:"ttl_ms,omitempty"`

	// act, effect
	Name string `json:"name,omitempty"`
	// effect: what to draw. Effects are data, not overlay code, so a
	// streamer can change them in settings.
	Effect *EffectSpec `json:"effect_spec,omitempty"`

	// emotes
	Burst *EmoteBurst `json:"burst,omitempty"`
	// emotes_drop: which images; absent means everything
	URLs []string `json:"urls,omitempty"`
}

// EffectSpec is a particle burst around an avatar.
type EffectSpec struct {
	Particles  int      `json:"particles"` // how many
	Colors     []string `json:"colors"`    // #rrggbb, picked at random per particle
	Shape      string   `json:"shape"`     // square or circle
	Size       float64  `json:"size"`      // px
	Speed      float64  `json:"speed"`     // initial px/s, in a random upward direction
	Gravity    float64  `json:"gravity"`   // px/s², positive pulls down
	LifeMillis int      `json:"life_ms"`   // how long each lasts
}

// EmoteBurst is one emote effect across the whole canvas. Sizes are for a
// StageWidth-wide canvas, like positions.
type EmoteBurst struct {
	Preset       string   `json:"preset"`           // explode, fountain, rain, firework or spell
	URLs         []string `json:"urls,omitempty"`   // the emotes to mix; absent means the page's own shapes
	Count        int      `json:"count,omitempty"`  // how many to throw; spell's comes from its text
	Size         int      `json:"size"`             // px
	SpreadMillis int      `json:"spread_ms"`        // how long they keep coming; for spell, how long the word stays
	Shells       int      `json:"shells,omitempty"` // firework: how many
	Text         string   `json:"text,omitempty"`   // spell: A-Z, 0-9 and a little punctuation
	Land         bool     `json:"land,omitempty"`   // land on the bottom edge and pile up, instead of falling off it
}

// Avatar is one viewer's avatar as the overlay draws it.
type Avatar struct {
	ID     string  `json:"id"`     // the viewer: platform:user id
	Name   string  `json:"name"`   // display name for the name tag
	Color  string  `json:"color"`  // name tag colour, #rrggbb
	Pack   string  `json:"pack"`   // sprite pack
	Sprite string  `json:"sprite"` // avatar within the pack
	X      float64 `json:"x"`      // from the left, in a StageWidth-wide stage
	Facing int     `json:"facing"` // 1 right, -1 left
	State  string  `json:"state"`
	Level  int     `json:"level,omitempty"` // their questwright hero's, for the name tag; absent when it isn't shown
}
