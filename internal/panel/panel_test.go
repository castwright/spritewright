package panel

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
)

// running is a service on a live engine, stopped with the test.
func running(t *testing.T) *Service {
	t.Helper()
	p := &pack.Pack{ID: "zoo", Files: fstest.MapFS{}, Manifest: pack.Manifest{
		Name: "Zoo", Frame: pack.Size{Width: 32, Height: 32},
		Animations: map[string]pack.Animation{"idle": {Row: 1, Frames: 2, FPS: 4}},
		Avatars:    []pack.Avatar{{ID: "cat", Name: "Cat", Sheet: "cat.png"}, {ID: "dog", Name: "Dog", Sheet: "dog.png"}},
	}}
	cat := func(source.ViewerID) avatars.Look { return avatars.Look{Pack: "zoo", Sprite: "cat"} }
	e := avatars.New(avatars.Config{}, cat, nil)
	h := &commands.Handler{
		Config: commands.Defaults(), Cooldowns: commands.NewCooldowns(), Engine: e,
		Choices: func() []commands.Choice {
			return []commands.Choice{{Pack: "zoo", Sprite: "cat"}, {Pack: "zoo", Sprite: "dog"}}
		},
	}
	e.Commands = h.Hook
	events := make(chan source.Event, 16)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); e.Run(ctx, events, func(wire.Command) {}, nil) }()
	t.Cleanup(func() { cancel(); <-done })
	return &Service{
		Engine: e, Config: h.Current, Roles: h.Roles, Look: cat,
		Packs:   func() []*pack.Pack { return []*pack.Pack{p} },
		Publish: func(ev source.Event) { events <- ev },
	}
}

var ann = Viewer{Platform: "twitch", ID: "ann", Name: "Ann"}

func TestDoShowsInState(t *testing.T) {
	s := running(t)
	if st := s.State(ann); st.You.OnScreen || st.You.Name != "Ann" || st.You.Sprite != "cat" {
		t.Fatalf("before: %+v", st.You)
	}
	if why := s.Do(t.Context(), ann, commands.Avatar, "zoo/dog"); why != "" {
		t.Fatal(why)
	}
	if why := s.Do(t.Context(), Viewer{"twitch", "bob", "Bob"}, commands.Jump, ""); why != "" {
		t.Fatal(why)
	}
	if why := s.Do(t.Context(), Viewer{"youtube", "UC1", "Cat"}, commands.Jump, ""); why != "" {
		t.Fatal(why)
	}
	st := s.State(ann)
	if !st.You.OnScreen || st.You.Sprite != "dog" {
		t.Errorf("you = %+v", st.You)
	}
	if len(st.People) != 1 || st.People[0].ID != "bob" { // not herself, not another platform
		t.Errorf("people = %+v", st.People)
	}
	if len(st.Packs) != 1 || st.Packs[0].Idle.Row != 1 || len(st.Packs[0].Avatars) != 2 {
		t.Errorf("packs = %+v", st.Packs)
	}
}

func TestHeroOrOwnAvatar(t *testing.T) {
	s := running(t)
	files := fstest.MapFS{"bard.png": {Data: []byte("a picture")}}
	heroes := &pack.Pack{ID: "questwright", Files: files, Manifest: pack.Manifest{
		Avatars: []pack.Avatar{{ID: "wizard", Sheet: "wizard.png"}, {ID: "bard", Sheet: "bard.png"}},
	}}
	s.Heroes = func() *pack.Pack { return heroes }
	if why := s.Do(t.Context(), ann, commands.Jump, ""); why != "" {
		t.Fatal(why)
	}
	if st := s.State(ann); st.Hero != nil || st.You.Hero {
		t.Fatalf("a hero, with nobody playing: %+v", st)
	}
	if why := s.Do(t.Context(), ann, commands.Avatar, "hero"); why != commands.BadChoice {
		t.Errorf("without a hero to show: %q", why)
	}

	s.Engine.SetHeroes([]avatars.Hero{{ID: "h", Name: "Secret", Class: "bard", Chat: []source.ViewerID{"twitch:ann"}}}, time.Now())
	st := s.State(ann)
	if !st.You.Hero || st.You.Sprite != "cat" || st.Hero == nil || len(st.Hero.Avatars) != 1 || st.Hero.Avatars[0].ID != "bard" {
		t.Fatalf("as the hero: %+v, hero %+v", st.You, st.Hero)
	}
	if b, ok := s.sheet("questwright", "bard.png"); !ok || string(b) != "a picture" {
		t.Error("the panel can't draw the hero")
	}
	if why := s.Do(t.Context(), ann, commands.Avatar, "zoo/dog"); why != "" {
		t.Fatal(why)
	}
	if st := s.State(ann); st.You.Hero || st.You.Sprite != "dog" || st.Hero == nil {
		t.Errorf("after a pick: %+v, hero %+v", st.You, st.Hero)
	}
	if st := s.State(Viewer{"twitch", "bob", "Bob"}); st.Hero != nil {
		t.Error("someone else got her hero")
	}
}

func TestAHeroOutThereAlone(t *testing.T) {
	s := running(t)
	s.Heroes = func() *pack.Pack {
		return &pack.Pack{ID: "questwright", Manifest: pack.Manifest{Avatars: []pack.Avatar{{ID: "bard", Sheet: "bard.png"}}}}
	}
	// She picked her own avatar once, and hasn't chatted today.
	s.Look = func(source.ViewerID) avatars.Look { return avatars.Look{Pack: "zoo", Sprite: "cat", Own: true} }
	online := []avatars.Hero{{ID: "h", Name: "Secret", Class: "bard", Chat: []source.ViewerID{"twitch:ann"}}}

	// No hero avatars here: the switch is there, and says what would walk on.
	s.Engine.SetHeroes(online, time.Now())
	if st := s.State(ann); st.Hero == nil || st.You.Hero || st.You.OnScreen {
		t.Errorf("with the hero off screen: %+v, hero %+v", st.You, st.Hero)
	}
	s.Engine.SetConfig(avatars.Config{Heroes: 30})
	s.Engine.SetHeroes(online, time.Now())
	if st := s.State(ann); st.Hero == nil || !st.You.Hero || !st.You.OnScreen || st.You.Name != "Ann" || st.You.Sprite != "cat" {
		t.Fatalf("with the hero out: %+v, hero %+v", st.You, st.Hero)
	}
	if st := s.State(Viewer{"twitch", "bob", "Bob"}); st.Hero != nil || st.You.OnScreen {
		t.Errorf("someone else got her hero: %+v", st.You)
	}
	if why := s.Do(t.Context(), ann, commands.Avatar, "own"); why != "" {
		t.Fatal(why)
	}
	if st := s.State(ann); st.You.Hero || !st.You.OnScreen || st.Hero == nil || s.Engine.Len() != 1 {
		t.Errorf("after the switch: %+v, %d on stage", st.You, s.Engine.Len())
	}
}

func TestStateSaysWhetherAnythingIsSaved(t *testing.T) {
	s := running(t)
	if s.State(ann).You.Saved {
		t.Error("nothing is ever saved here")
	}
	s.Saved = func(id source.ViewerID) bool { return id == "twitch:ann" }
	if !s.State(ann).You.Saved || s.State(Viewer{"twitch", "bob", "Bob"}).You.Saved {
		t.Error("it's not theirs it looked at")
	}
}

func TestStateLeavesOutWhatTheyCannotUse(t *testing.T) {
	s := running(t)
	cfg := commands.Defaults()
	for id, spec := range cfg.Commands {
		switch id {
		case commands.Jump:
			spec.Enabled = false
		case commands.Dance:
			spec.Level = commands.Moderator
		}
		cfg.Commands[id] = spec
	}
	s.Config = func() commands.Config { return cfg }
	var ids []string
	for _, c := range s.State(ann).Commands {
		ids = append(ids, c.ID)
	}
	if got := strings.Join(ids, " "); got != "avatar hat color sit hug attack" {
		t.Errorf("commands = %s", got)
	}
}

func TestDoGivesUp(t *testing.T) {
	s := &Service{Publish: func(source.Event) {}} // the event got dropped
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if why := s.Do(ctx, ann, commands.Jump, ""); why != Busy {
		t.Fatalf("why = %q", why)
	}
}

func TestEveryReasonHasWords(t *testing.T) {
	busy := Say(Busy)
	for _, why := range []string{commands.Off, commands.NotAllowed, commands.UserCooling, commands.GlobalCooled, commands.BadChoice, commands.NoTarget, commands.NoAvatar, commands.NotSaved} {
		if got := Say(why); got == "" || got == busy {
			t.Errorf("%s: %q", why, got)
		}
	}
}

func TestLocalAPI(t *testing.T) {
	s := running(t)
	open := func(h http.Handler) http.Handler { return h }
	mux := http.NewServeMux()
	s.Register(mux, open)
	do := func(method, url, body string) (int, string) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	if code, body := do("POST", "/api/panel", `{"command":"avatar","arg":"zoo/dog"}`); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if why := s.Do(t.Context(), ann, commands.Jump, ""); why != "" {
		t.Fatal(why)
	}
	_, body := do("GET", "/api/panel?as=twitch:ann", "")
	var v view
	if err := json.Unmarshal([]byte(body), &v); err != nil || v.As != ann || len(v.Viewers) != 2 {
		t.Errorf("%v %+v %+v", err, v.As, v.Viewers)
	}
	if code, body := do("POST", "/api/panel?as=twitch:ann", `{"command":"jump"}`); code != 409 || !strings.Contains(body, "few seconds") {
		t.Errorf("cooling: %d %s", code, body)
	}
	if code, _ := do("POST", "/api/panel", `nope`); code != 400 {
		t.Errorf("junk: %d", code)
	}

	shut := http.NewServeMux()
	s.Register(shut, func(http.Handler) http.Handler { return http.NotFoundHandler() })
	for _, m := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		shut.ServeHTTP(w, httptest.NewRequest(m, "/api/panel", nil))
		if w.Code != 404 {
			t.Errorf("%s isn't behind the gate: %d", m, w.Code)
		}
	}
}
