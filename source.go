package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/castwright/spritewright/internal/source"
)

// sourceFlags are where events come from. Castwright wins: when it's
// configured, Chatwright's feed isn't read, because under Castwright
// Chatwright's chat already arrives through the engine and reading both
// would show every message twice.
type sourceFlags struct {
	castwright string // attached: the engine's URL
	tokenFile  string // attached: a file holding the plugin token
	chatwright string // standalone: Chatwright's /events feed
	demo       int    // this many made-up chatters, and none of the above; 0 for off
}

// pickSource chooses the source. getenv is os.Getenv outside tests. A
// managed plugin gets CASTWRIGHT_API and CASTWRIGHT_PLUGIN_TOKEN_FILE from
// the engine; an attached one passes -castwright and -castwright-token-file.
func pickSource(f sourceFlags, getenv func(string) string, baseURL string, logf func(string, ...any)) (source.Source, error) {
	if f.demo > 0 {
		// Always the same seed, so two runs can be compared.
		return &source.Demo{N: f.demo, Seed: 1}, nil
	}
	api, tokenFile := f.castwright, f.tokenFile
	if api == "" {
		api = getenv("CASTWRIGHT_API")
	}
	if tokenFile == "" {
		tokenFile = getenv("CASTWRIGHT_PLUGIN_TOKEN_FILE")
	}
	if api == "" {
		return &source.Chatwright{URL: f.chatwright, Log: logf}, nil
	}
	if tokenFile == "" {
		return nil, fmt.Errorf("castwright at %s needs a plugin token: pass -castwright-token-file", api)
	}
	b, err := os.ReadFile(tokenFile)
	if err != nil {
		return nil, fmt.Errorf("plugin token: %w", err)
	}
	token := strings.TrimSpace(string(b))
	if token == "" {
		return nil, fmt.Errorf("plugin token file %s is empty", tokenFile)
	}
	return &source.Castwright{API: api, Token: token, Version: version, BaseURL: baseURL, Log: logf}, nil
}

// describe is a one-line summary of an event for -v.
func describe(e source.Event) string {
	switch e.Kind {
	case source.KindChat:
		return fmt.Sprintf("%s %s (%s): %d parts", e.ChatKind, e.Viewer(), e.User.Display, len(e.Parts))
	case source.KindStream:
		return fmt.Sprintf("stream %s %s", e.Stream.Kind, e.Viewer())
	case source.KindDelete:
		return fmt.Sprintf("delete %s %s", e.Platform, e.MessageID)
	case source.KindDeleteUser:
		return fmt.Sprintf("delete-user %s", e.Viewer())
	case source.KindClear:
		if e.Platform == "" {
			return "clear all"
		}
		return "clear " + e.Platform
	}
	return string(e.Kind)
}
