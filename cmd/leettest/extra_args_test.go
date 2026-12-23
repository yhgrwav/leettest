package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ground: contract — a word the flag parser stops at must not turn a dry run into a load.
func TestAWordAfterTheFlagsIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.yaml")
	body := "app: {target: {ip: 127.0.0.1, port: 1}, tls: false}\nload: {calls: [{method: a.B/C, rps: 10, duration: 1s}]}\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, args := range [][]string{
		{"-c", path, "-fake", "staging", "-dry-run"},
		{"init", "-o", filepath.Join(t.TempDir(), "x.yaml"), "staging"},
	} {
		var out, errOut strings.Builder
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err := run(ctx, make(chan struct{}), make(chan struct{}), args, &out, &errOut)
		cancel()
		if err == nil || !strings.Contains(err.Error(), "staging") {
			t.Errorf("%v: err = %v, want a refusal that names %q", args, err, "staging")
		}
	}
}

// Ground: contract — the proxy the environment puts in the way is named, without its login.
func TestProxyNoteNamesTheProxyWithoutItsPassword(t *testing.T) {
	for _, k := range []string{"HTTPS_PROXY", "https_proxy"} {
		t.Setenv(k, "http://user:secret@proxy.example:3128")
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	note := proxyNote("service.example:443")
	if !strings.Contains(note, "proxy.example:3128") || strings.Contains(note, "secret") || strings.Contains(note, "user") {
		t.Errorf("note = %q", note)
	}
	if got := proxyNote("127.0.0.1:50051"); got != "" {
		t.Errorf("a local address goes direct, note = %q", got)
	}
}
