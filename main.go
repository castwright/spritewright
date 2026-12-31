// Command spritewright serves a chat avatars overlay for streams.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/castwright/spritewright/internal/avatars"
	"github.com/castwright/spritewright/internal/bus"
	"github.com/castwright/spritewright/internal/commands"
	"github.com/castwright/spritewright/internal/emotes"
	"github.com/castwright/spritewright/internal/pack"
	"github.com/castwright/spritewright/internal/pack/heropack"
	"github.com/castwright/spritewright/internal/panel"
	"github.com/castwright/spritewright/internal/questwright"
	"github.com/castwright/spritewright/internal/server"
	"github.com/castwright/spritewright/internal/settings"
	"github.com/castwright/spritewright/internal/source"
	"github.com/castwright/spritewright/internal/store"
	"github.com/castwright/spritewright/internal/wire"
	"github.com/castwright/spritewright/overlay"
)

// defaultAddr is loopback-only on purpose: the overlay is for the machine
// running OBS or Castwright, not the network.
const defaultAddr = "127.0.0.1:3232"

// version is spritewright's version; release builds set it with -ldflags.
var version = "0.0.0-dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "spritewright:", err)
		os.Exit(1)
	}
}

// run parses flags, serves until ctx ends, then shuts down cleanly.
// `spritewright pack ...` runs the pack tools instead, and `spritewright relay`
// the viewer panel's public half.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "pack" {
		return packCommand(args[1:], stdout)
	}
	if len(args) > 0 && args[0] == "viewers" {
		return viewersCommand(args[1:], os.Stdin, stdout)
	}
	if len(args) > 0 && args[0] == "relay" {
		return relayCommand(ctx, args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "extension" {
		return extensionCommand(args[1:], stdout, stderr)
	}
	flags := flag.NewFlagSet("spritewright", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addr := flags.String("addr", defaultAddr, "address to serve the overlay on")
	public := flags.String("public-url", "", "address other machines reach this on, like https://avatars.example.com; left out, it's the one it listens on")
	packsDir := flags.String("packs", defaultPacksDir(), "folder of sprite packs, one per subfolder")
	dbPath := flags.String("db", defaultDBPath(), "where viewers' avatar choices are saved")
	configPath := flags.String("config", defaultConfigPath(), "settings file; the settings page edits it")
	var sf sourceFlags
	flags.StringVar(&sf.castwright, "castwright", "", "Castwright engine URL, to attach as a plugin (managed plugins get it from the engine)")
	flags.StringVar(&sf.tokenFile, "castwright-token-file", "", "file holding the plugin token for -castwright")
	flags.StringVar(&sf.chatwright, "chatwright", source.DefaultChatwrightURL, "Chatwright's /events feed, used when Castwright isn't")
	flags.IntVar(&sf.demo, "demo", 0, fmt.Sprintf("run with this many made-up chatters, 1 to %d: no chat is read, and -db is left alone", source.MaxDemo))
	oldFeed := flags.String("duplexchat", "", "deprecated: use -chatwright")
	verbose := flags.Bool("v", false, "log every event")
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *showVersion {
		fmt.Fprintf(stdout, "spritewright %s\n", version)
		return nil
	}
	publicURL, err := parsePublicURL(*public)
	if err != nil {
		return err
	}
	logf := func(format string, a ...any) { fmt.Fprintf(stdout, "spritewright: "+format+"\n", a...) }
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["demo"] {
		if err := checkDemo(sf.demo, set, getenv); err != nil {
			return err
		}
	}
	if set["duplexchat"] {
		logf("-duplexchat is deprecated and will go away; use -chatwright")
		if !set["chatwright"] {
			sf.chatwright = *oldFeed
		}
	}
	conf, err := settings.Load(*configPath)
	if err != nil {
		logf("settings: %v; using defaults until the settings page saves new ones", err)
	}
	sf, sourceNote := sourceFromSettings(sf, getenv, conf.Source, set["chatwright"] || set["duplexchat"])
	avatarConfig, world, panelAddress := settings.Settings.AvatarConfig, settings.Settings.QuestwrightWorld, settings.Settings.PanelAddress
	if sf.demo > 0 {
		avatarConfig = func(s settings.Settings) avatars.Config { return demoAvatars(s.AvatarConfig(), sf.demo) }
		world = func(settings.Settings) questwright.World { return questwright.World{} }
		panelAddress = func(settings.Settings) panel.Address { return panel.Address{} } // it isn't a show for real viewers
	}
	packs, err := loadPacks(*packsDir, logf)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	events := bus.New[source.Event]()
	defer events.Close()
	var saved *store.Store // stays nil in a demo: its viewers aren't real
	if sf.demo == 0 {
		saved, err = store.Open(*dbPath)
		if err != nil {
			logf("viewer choices won't be saved: %v", err)
			saved = nil
		} else {
			defer saved.Close()
		}
	}
	forViewers := newViewerPacks(packs, conf.Avatars.Packs, logf)
	engine := avatars.New(avatarConfig(conf), savedChooser(saved, forViewers, forViewers.choose, logf), nil)
	cmds := &commands.Handler{
		Config:    conf.CommandConfig(),
		Cooldowns: commands.NewCooldowns(),
		Engine:    engine,
		Choices:   forViewers.choices,
		CanWear:   forViewers.canWear,
	}
	if saved != nil {
		cmds.Saved = saved
	}
	if *verbose {
		cmds.Log = logf
	}
	engine.Commands = cmds.Hook
	heroes := make(chan []avatars.Hero)
	engine.Heroes, engine.HeroLook, engine.Speed = heroes, heroLook(packs), packs.Speed
	heroFeed := questwright.NewFeed(world(conf), heroes, logf)
	hub := server.NewHub(func() []wire.Avatar { return engine.Snapshot(time.Now()) })
	// Emote effects have their own socket, so they never reach the avatar page
	// and avatar commands never reach /emotes.
	emoteHub := server.NewHub(nil)
	show := &emotes.Show{Pool: &emotes.Pool{}, Pages: emoteHub.Clients, Send: emoteHub.Broadcast, Lookup: emotes.NewChannels().URLs}
	// The channel's own emotes come by way of Chatwright, whichever source
	// chat is read from: a Castwright plugin runs beside it.
	ownFeed := func(s settings.Settings) string {
		if !s.Emotes.Channel {
			return ""
		}
		if set["chatwright"] || set["duplexchat"] {
			return sf.chatwright
		}
		return cmp.Or(s.Source.Chatwright, source.DefaultChatwrightURL)
	}
	if sf.demo > 0 {
		show.Lookup = nil // a demo asks nobody anything
	} else {
		show.Own = &emotes.Own{Lookup: show.Lookup, Log: logf}
		show.Own.Set(ownFeed(conf))
	}
	build, err := server.Build(overlay.Pages(), packs.WriteHashes)
	if err != nil {
		logf("open overlay pages won't notice an update: %v", err)
	}
	hub.Build, emoteHub.Build = build, build
	mux := http.NewServeMux()
	show.SetChat(conf.EmoteChatConfig())
	show.SetLand(conf.Emotes.Land)
	mux.Handle("GET /ws/emotes", emoteHub)
	mux.Handle("GET /packs/", packs)
	mux.Handle("GET /settings", http.RedirectHandler("/settings.html", http.StatusFound))
	settingsAPI := settings.NewService(*configPath, conf)
	settingsAPI.SourceNote = sourceNote
	settingsAPI.Questwright = heroFeed.Status
	settingsAPI.Packs = forViewers.list
	settingsAPI.Register(mux)
	viewerPanel := &panel.Service{
		Engine: engine, Config: cmds.Current, Roles: cmds.Roles,
		Packs: forViewers.packs, Look: savedChooser(saved, forViewers, forViewers.choose, logf), Publish: events.Publish,
		Heroes: func() *pack.Pack { return packs.Get(heropack.ID) },
		Codes:  &panel.Codes{},
	}
	if saved != nil {
		viewerPanel.Saved = func(id source.ViewerID) bool {
			_, ok, err := saved.Get(string(id))
			return ok || err != nil // when in doubt, let them ask
		}
	}
	cmds.SignIn = func(platform string, who source.User, code string) {
		viewerPanel.Codes.Typed(panel.Viewer{Platform: platform, ID: who.ID, Name: cmp.Or(who.Display, who.Login)}, code)
	}
	viewerPanel.Register(mux, settings.Gate)
	panelLink := panel.NewLink(viewerPanel, panelAddress(conf), logf)
	settingsAPI.Panel = panelLink.Status
	mux.Handle("/", server.New(overlay.Pages(), hub))
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	localURL := localAddress(ln.Addr())
	baseURL := cmp.Or(publicURL, localURL)
	// newSource is pickSource, with the emote effects on offer when it's
	// Castwright, and the commands and avatars to use when it's a demo.
	newSource := func(f sourceFlags, getenv func(string) string) (source.Source, error) {
		src, err := pickSource(f, getenv, baseURL, logf)
		switch src := src.(type) {
		case *source.Castwright:
			src.Actions, src.Act = emotes.Actions(), show.Act
		case *source.Demo:
			src.Command = func(id string) string { return demoCommand(settingsAPI.Current().CommandConfig(), id) }
			for _, c := range forViewers.choices() {
				src.Avatars = append(src.Avatars, c.Sprite)
			}
		}
		return src, err
	}
	src, err := newSource(sf, getenv)
	if err != nil && sourceNote == "" {
		// config.json's source, not a flag's: stay up, or the settings page
		// that could fix it is out of reach.
		logf("%v; fix it at %s/settings. Reading Chatwright until then", err, localURL)
		conf.Source = settings.Source{Chatwright: cmp.Or(conf.Source.Chatwright, source.DefaultChatwrightURL)}
		src, err = newSource(configSource(conf.Source), getenv)
	}
	if err != nil {
		ln.Close()
		return err
	}
	logf("overlay at %s/", baseURL)
	logf("emote effects at %s/emotes", baseURL)
	logf("settings at %s/settings", localURL) // they only change from this machine
	logf("reading events from %s", src.Name())

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	engineEvents, stopEngine := events.Subscribe(1024)
	defer stopEngine()
	go engine.Run(ctx, engineEvents, hub.Broadcast, nil)
	go heroFeed.Run(ctx)
	go panelLink.Run(ctx)
	if show.Own != nil {
		go show.Own.Run(ctx)
	}
	emit := func(e source.Event) {
		if *verbose {
			logf("%s", describe(e))
		}
		if saved != nil && e.Kind == source.KindChat {
			if err := saved.Seen(string(e.Viewer()), e.At); err != nil {
				logf("saving viewer: %v", err)
			}
		}
		show.Handle(e, time.Now())
		show.Chat(e, time.Now())
		if sf.demo > 0 {
			if r, ok := demoEffect(e); ok {
				_ = show.Fire(r) // it only fails when no /emotes page is open
			}
		}
		events.Publish(e)
	}
	nextSource := make(chan source.Source, 1)
	noEnv := func(string) string { return "" }
	settingsAPI.Check = func(s settings.Settings) error {
		if sourceNote != "" || s.Source == conf.Source {
			return nil
		}
		_, err := newSource(configSource(s.Source), noEnv)
		return err
	}
	settingsAPI.Apply = func(s settings.Settings) error {
		engine.SetConfig(avatarConfig(s))
		if forViewers.use(s.Avatars.Packs) {
			engine.Relook(relook(saved, forViewers, logf))
		}
		cmds.SetConfig(s.CommandConfig())
		show.SetChat(s.EmoteChatConfig())
		show.SetLand(s.Emotes.Land)
		if show.Own != nil {
			show.Own.Set(ownFeed(s))
		}
		heroFeed.Set(world(s))
		panelLink.Set(panelAddress(s))
		if sourceNote != "" || s.Source == conf.Source {
			return nil
		}
		next, err := newSource(configSource(s.Source), noEnv)
		if err != nil {
			return err
		}
		conf.Source = s.Source
		select {
		case <-nextSource: // a switch nobody picked up yet: this one replaces it
		default:
		}
		nextSource <- next
		return nil
	}
	settingsAPI.Test = func(kind string) error {
		events.Publish(testEvent(kind, settingsAPI.Current(), time.Now()))
		return nil
	}
	settingsAPI.TestEmotes = show.Fire
	// Only now: a request must not find the settings API half set up.
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	srcErr := make(chan error, 1)
	go func() { srcErr <- runSources(ctx, src, nextSource, emit, logf) }()

	var stopErr error
	srcStopped := false
	select {
	case err := <-errc:
		return err
	case err := <-srcErr:
		srcStopped = true
		if !errors.Is(err, source.ErrShutdown) {
			stopErr = err
		}
	case <-ctx.Done():
	}
	cancel()
	// Every request here is quick. What's still open after a second is a
	// connection nobody used, like a browser's spare, so close it and go.
	shutdown, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); errors.Is(err, context.DeadlineExceeded) {
		_ = srv.Close()
	} else if err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if !srcStopped {
		select {
		case err := <-srcErr: // nil once ctx is cancelled
			if err != nil && !errors.Is(err, source.ErrShutdown) {
				stopErr = err
			}
		case <-time.After(5 * time.Second):
		}
	}
	return stopErr
}

// getenv is os.Getenv; tests replace it.
var getenv = os.Getenv
