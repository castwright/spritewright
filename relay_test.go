package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelayCommandNeedsItsConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "relay.json")
	run := func() error {
		var out bytes.Buffer
		return run(context.Background(), []string{"relay", "-config", path}, &out, &out)
	}
	if err := run(); err == nil {
		t.Fatal("no file was fine")
	}
	if err := os.WriteFile(path, []byte(`{"public_url":"https://a.example"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(); err == nil || !strings.Contains(err.Error(), "openssl rand") {
		t.Fatalf("no session key: %v", err)
	}
}
