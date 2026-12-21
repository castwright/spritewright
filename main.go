// Command spritewright serves a chat avatars overlay for streams.
package main

import (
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

	"github.com/castwright/spritewright/internal/server"
	"github.com/castwright/spritewright/overlay"
)

// defaultAddr is loopback-only on purpose: the overlay is for the machine
// running OBS or Castwright, not the network.
const defaultAddr = "127.0.0.1:3232"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "spritewright:", err)
		os.Exit(1)
	}
}

// run parses flags, serves until ctx ends, then shuts down cleanly.
// `spritewright pack ...` runs the pack tools instead.
func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "pack" {
		return packCommand(args[1:], stdout)
	}
	flags := flag.NewFlagSet("spritewright", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addr := flags.String("addr", defaultAddr, "address to serve the overlay on")
	packsDir := flags.String("packs", defaultPacksDir(), "folder of sprite packs, one per subfolder")
	if err := flags.Parse(args); err != nil {
		return err
	}
	logf := func(format string, a ...any) { fmt.Fprintf(stdout, "spritewright: "+format+"\n", a...) }
	packs, err := loadPacks(*packsDir, logf)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("GET /packs/", packs)
	mux.Handle("/", server.New(overlay.Pages()))
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Fprintf(stdout, "spritewright: overlay at http://%s/\n", ln.Addr())

	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if err := <-errc; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
