package emotes

import (
	"slices"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

func TestChatTrigger(t *testing.T) {
	var sent []*wire.EmoteBurst
	pages := 1
	s := &Show{Pool: &Pool{}, Pages: func() int { return pages }, Send: func(c wire.Command) { sent = append(sent, c.Burst) }}
	now := time.Unix(1000, 0)
	fires := func(e source.Event) bool {
		before := len(sent)
		s.Chat(e, now)
		return len(sent) > before
	}
	hi := chat("twitch", "a", "1", "x", "y", "x")
	on := ChatConfig{On: true, Cooldown: 10 * time.Second, Ignore: func(e source.Event) bool { return e.User.ID == "bot" }}

	if fires(hi) {
		t.Fatal("fired while off")
	}
	s.SetChat(on)
	pages = 0
	if fires(hi) {
		t.Fatal("fired with no page open")
	}
	pages = 1
	system := hi
	system.ChatKind = "system"
	for name, e := range map[string]source.Event{
		"no emotes": chat("twitch", "a", "2"), "a bot": chat("twitch", "bot", "3", "x"), "a system line": system,
		"a delete": {Kind: source.KindDelete, Platform: "twitch", MessageID: "1"},
	} {
		if fires(e) {
			t.Errorf("%s fired", name)
		}
	}
	// None of those used up the cooldown.
	if !fires(hi) {
		t.Fatal("didn't fire")
	}
	if b := sent[0]; !slices.Equal(b.URLs, []string{"x", "y"}) || b.Count != 10 {
		t.Errorf("burst = %+v", b)
	}
	now = now.Add(9 * time.Second)
	if fires(hi) {
		t.Error("fired inside the cooldown")
	}
	now = now.Add(time.Second)
	if !fires(chat("twitch", "a", "4", slices.Repeat([]string{"x"}, 60)...)) {
		t.Fatal("didn't fire after the cooldown")
	}
	if b := sent[len(sent)-1]; b.Count != 16 {
		t.Errorf("a wall of emotes throws %d, want 16", b.Count)
	}
	s.SetChat(ChatConfig{})
	now = now.Add(time.Hour)
	if fires(hi) {
		t.Error("fired after being turned off")
	}
}
