package main

import (
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/wire"
	"github.com/coder/websocket"
)

func TestDemoRefusals(t *testing.T) {
	for name, tc := range map[string]struct {
		n    int
		flag string
		env  map[string]string
		want string // "" for fine
	}{
		"one":                {n: 1},
		"the most":           {n: 300},
		"none":               {n: 0, want: "1 to 300"},
		"too many":           {n: 301, want: "1 to 300"},
		"negative":           {n: -1, want: "1 to 300"},
		"with Castwright":    {n: 5, flag: "castwright", want: "-castwright"},
		"with its token":     {n: 5, flag: "castwright-token-file", want: "-castwright-token-file"},
		"with Chatwright":    {n: 5, flag: "chatwright", want: "-chatwright"},
		"with the old flag":  {n: 5, flag: "duplexchat", want: "-duplexchat"},
		"as a plugin":        {n: 5, env: map[string]string{"CASTWRIGHT_API": "http://127.0.0.1:4466"}, want: "plugin"},
		"with other flags":   {n: 5, flag: "db"},
		"as a plugin, token": {n: 5, env: map[string]string{"CASTWRIGHT_PLUGIN_TOKEN_FILE": "tok"}, want: "plugin"},
	} {
		err := checkDemo(tc.n, map[string]bool{"demo": true, tc.flag: true}, env(tc.env))
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	// run checks before it opens anything.
	if err := run(context.Background(), []string{"-demo", "5", "-castwright", "http://127.0.0.1:1"}, io.Discard, io.Discard); err == nil {
		t.Error("run took -demo with -castwright")
	}
}

// Half an hour of a demo, on a clock of its own, under a config.json that
// would send nearly everyone home.
func TestDemoKeepsEveryoneOnScreen(t *testing.T) {
	s := settings.Defaults()
	s.Avatars.MaxAvatars, s.Avatars.IdleMinutes, s.Avatars.Spawn = 5, 1, avatars.SpawnSubscribers
	s.Avatars.RaidParty, s.Avatars.RaidMinutes = 50, 60
	const n = 100
	e := avatars.New(demoAvatars(s.AvatarConfig(), n), nil, rand.New(rand.NewPCG(1, 1)))

	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	clock, ticked := start, start
	d := source.Demo{N: n, Seed: 1, Now: func() time.Time { return clock }}
	d.Sleep = func(_ context.Context, wait time.Duration) bool {
		clock = clock.Add(wait)
		for ; ticked.Before(clock); ticked = ticked.Add(avatars.TickEvery) {
			e.Tick(ticked)
		}
		return clock.Sub(start) < 30*time.Minute
	}
	most := 0
	err := d.Run(context.Background(), func(ev source.Event) {
		e.Handle(ev, clock)
		most = max(most, e.Len())
		if clock.Sub(start) < 3*time.Second {
			return
		}
		here := 0
		for _, a := range e.Snapshot(clock) {
			if strings.HasPrefix(a.ID, "twitch:spritewright-demo-") {
				here++
			}
		}
		if here != n {
			t.Fatalf("%d of %d on screen after %s", here, n, clock.Sub(start))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if most <= n || most > n+50 {
		t.Errorf("at most %d on screen; want the raid parties too, one at a time", most)
	}
}

func TestDemoCommand(t *testing.T) {
	c := commands.Defaults()
	c.Prefix = "?"
	off := c.Commands[commands.Attack]
	off.Enabled = false
	c.Commands[commands.Attack] = off
	for id, want := range map[string]string{commands.Jump: "?jump", commands.Attack: "", "nope": ""} {
		if got := demoCommand(c, id); got != want {
			t.Errorf("%s = %q, want %q", id, got, want)
		}
	}
}

// Every stream event a demo makes sets off an effect Plan accepts, with no
// channel to go and look up.
func TestDemoEffects(t *testing.T) {
	seen := map[string]bool{}
	clock := time.Duration(0)
	d := source.Demo{N: 5, Seed: 1, Sleep: func(_ context.Context, wait time.Duration) bool {
		clock += wait
		return clock < 30*time.Minute
	}}
	_ = d.Run(context.Background(), func(e source.Event) {
		r, ok := demoEffect(e)
		if ok != (e.Kind == source.KindStream) {
			t.Errorf("%s: effect = %v", describe(e), ok)
		}
		if !ok {
			return
		}
		if _, err := emotes.Plan(r); err != nil || r.Channel != "" || r.Login != "" {
			t.Errorf("%s: %+v, %v", describe(e), r, err)
		}
		seen[r.Preset] = true
	})
	for _, p := range emotes.Presets {
		if !seen[p] {
			t.Errorf("no %s", p)
		}
	}
}

// A demo through the real server: everyone turns up despite config.json's
// cap, and neither the database, config.json nor questwright is touched.
func TestDemoRun(t *testing.T) {
	var asked atomic.Int32
	world := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer world.Close()
	dir := t.TempDir()
	config, db := filepath.Join(dir, "config.json"), filepath.Join(dir, "v.db")
	s := settings.Defaults()
	s.Avatars.MaxAvatars = 1
	s.Source.Chatwright = world.URL + "/events"
	s.Questwright.URL, s.Questwright.Token = world.URL+"/w/default", "tok"
	if err := settings.Save(config, s); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(config)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-demo", "4", "-addr", "127.0.0.1:0", "-config", config, "-db", db, "-packs", dir}, &out, io.Discard)
	}()
	url := waitURL(t, &out)

	c, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(url, "http")+"ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.CloseNow() }()
	here := map[string]bool{}
	for len(here) < 4 {
		_, b, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v with %d on screen; log:\n%s", err, len(here), out.String())
		}
		var cmd wire.Command
		if err := json.Unmarshal(b, &cmd); err != nil {
			t.Fatal(err)
		}
		switch cmd.Type {
		case wire.TypeSnapshot:
			for _, a := range cmd.Avatars {
				here[a.ID] = true
			}
		case wire.TypeSpawn:
			here[cmd.Avatar.ID] = true
		case wire.TypeDespawn:
			t.Errorf("%s left", cmd.ID)
		}
	}

	resp, err := http.Get(url + "api/settings")
	if err != nil {
		t.Fatal(err)
	}
	var view struct {
		Settings   settings.Settings `json:"settings"`
		SourceNote string            `json:"source_note"`
	}
	err = json.NewDecoder(resp.Body).Decode(&view)
	resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(view.SourceNote, "demo") || view.Settings.Avatars.MaxAvatars != 1 {
		t.Errorf("settings page: note %q, max %d", view.SourceNote, view.Settings.Avatars.MaxAvatars)
	}

	// Saving settings mid-demo keeps the demo's room, and still asks nobody.
	put, _ := http.NewRequestWithContext(ctx, "PUT", url+"api/settings", strings.NewReader(string(before)))
	put.Header.Set("X-Spritewright", "1")
	resp, err = http.DefaultClient.Do(put)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("saving = %d", resp.StatusCode)
	}

	cancel()
	if err := <-done; err != nil {
		t.Fatalf("run = %v", err)
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Errorf("the viewer database was opened: %v", err)
	}
	if after, err := os.ReadFile(config); err != nil || string(after) != string(before) {
		t.Errorf("config.json changed: %v", err)
	}
	if n := asked.Load(); n != 0 {
		t.Errorf("chatwright or questwright was asked %d times", n)
	}
}
