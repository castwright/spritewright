package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/castwright/spritewright/overlay"
)

// extensionCommand is `spritewright extension`: it writes the zip to upload to
// Twitch, with the viewer panel's page and the relay it talks to.
func extensionCommand(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("spritewright extension", flag.ContinueOnError)
	flags.SetOutput(stderr)
	relay := flags.String("relay", "", "the relay's public address, like https://avatars.example.com")
	out := flags.String("out", "spritewright-extension.zip", "the file to write")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("extension: unexpected %q", flags.Arg(0))
	}
	pages, err := fs.Sub(overlay.Pages(), "extension")
	if err != nil {
		return err
	}
	b, err := extensionZip(pages, *relay)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*out, b, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "wrote %s; docs/viewer-panel.md says what to do with it\n", *out)
	return nil
}

const noRelay = `data-relay=""` // in extension.html, where the address goes

func extensionZip(pages fs.FS, relay string) ([]byte, error) {
	relay = strings.TrimRight(relay, "/")
	u, err := url.Parse(relay)
	// Twitch's page is https, and a browser won't let it talk to anything else.
	// This machine is the exception, for trying it out.
	local := err == nil && u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1")
	if err != nil || (u.Scheme != "https" && !local) || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, errors.New("extension: -relay needs the relay's public_url, like https://avatars.example.com")
	}
	page, err := fs.ReadFile(pages, "extension.html")
	if err != nil {
		return nil, errors.New("built without the extension's page: run `make overlay`, then rebuild")
	}
	if bytes.Count(page, []byte(noRelay)) != 1 {
		return nil, errors.New("extension.html has nowhere to put the relay's address")
	}
	page = bytes.Replace(page, []byte(noRelay), []byte(`data-relay="`+html.EscapeString(relay)+`"`), 1)

	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	err = fs.WalkDir(pages, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b := page
		if name != "extension.html" {
			if b, err = fs.ReadFile(pages, name); err != nil {
				return err
			}
		}
		w, err := z.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write(b)
		return err
	})
	if err != nil {
		return nil, err
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
