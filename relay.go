package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"time"

	"github.com/castwright/spritewright/internal/relay"
	"github.com/castwright/spritewright/overlay"
)

// relayCommand is `spritewright relay`: the viewer panel's public half, for a
// server viewers can reach. It serves until ctx ends.
func relayCommand(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("spritewright relay", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "relay.json", "the relay's settings; see docs/viewer-panel.md")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cfg, err := relay.LoadConfig(*path, getenv)
	if err != nil {
		return err
	}
	pages := overlay.Pages()
	if _, err := fs.Stat(pages, "panel.html"); err != nil {
		return errors.New("built without the panel page: run `make overlay`, then rebuild")
	}
	logf := func(format string, a ...any) { fmt.Fprintf(stdout, "spritewright relay: "+format+"\n", a...) }
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           relay.New(cfg, pages, logf).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      time.Minute, // neither counts once a Spritewright's link is up
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    16 << 10,
	}
	logf("listening on %s", ln.Addr())
	for _, c := range cfg.Channels {
		logf("%s's panel is at %s/c/%s/", c.ID, cfg.PublicURL, c.ID)
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	// Nothing to save: a viewer mid-click gets told to try again.
	stop, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err = srv.Shutdown(stop)
	if errors.Is(err, context.DeadlineExceeded) {
		return srv.Close()
	}
	return err
}
