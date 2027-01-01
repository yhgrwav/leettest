// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository
// for the full terms, including the restriction on selling the software.
// You may not use this file except in compliance with those terms.
//
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Command leettest runs a load test described by a YAML config against a
// gRPC target, prints a report and exits non-zero when the run fails.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
)

func TestRecoveryFlagPreflight(t *testing.T) {
	r := &config.Recovery{}
	for _, tc := range []struct {
		flags runFlags
		want  string
	}{
		{flags: runFlags{fake: true}, want: "-fake"},
		{flags: runFlags{dryRun: true}, want: "-dry-run"},
		{flags: runFlags{repeat: 2}, want: "-repeat"},
		{flags: runFlags{repeat: 1}},
		{flags: runFlags{slowestCalls: true}},
	} {
		err := checkRecoveryFlags(r, tc.flags)
		if tc.want == "" && err != nil {
			t.Fatal(err)
		}
		if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Fatalf("want refusal of %s, got %v", tc.want, err)
		}
		if err := checkRecoveryFlags(nil, tc.flags); err != nil {
			t.Fatalf("ordinary flags rejected: %v", err)
		}
	}
}

// Ground: boundary -- the actual CLI rejects incompatible flags before any
// connection to the target. An inert loopback socket records any accept;
// cancelling the run prevents traffic even if the early guard regresses.
func TestRecoveryRunRefusesBeforeDial(t *testing.T) {
	listener, listenErr := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if listenErr != nil {
		t.Fatal(listenErr)
	}
	defer listener.Close()
	path := filepath.Join(t.TempDir(), "recovery.yaml")
	configText := fmt.Sprintf("app:\n  target: {ip: 127.0.0.1, port: %d}\n  tls: false\nload:\n  recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%%}\n  calls:\n    - method: wallet.v1.WalletService/GetBalance\n      timeout: 1s\n      stages:\n        - {duration: 30s, from: 1, to: 1}\n        - {duration: 10s, from: 2, to: 2}\n        - {duration: 40s, from: 1, to: 1}\n", listener.Addr().(*net.TCPAddr).Port)
	if writeErr := os.WriteFile(path, []byte(configText), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	for _, flag := range []string{"-fake", "-dry-run", "-repeat=2"} {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		runErr := run(ctx, nil, nil, []string{"-c", path, flag}, io.Discard, io.Discard)
		if runErr == nil || !strings.Contains(runErr.Error(), "load.recovery") || !strings.Contains(runErr.Error(), strings.Split(flag, "=")[0]) {
			t.Fatalf("expected recovery flag refusal for %s, got %v", flag, runErr)
		}
	}
	if deadlineErr := listener.SetDeadline(time.Now().Add(50 * time.Millisecond)); deadlineErr != nil {
		t.Fatal(deadlineErr)
	}
	conn, err := listener.AcceptTCP()
	if err == nil {
		_ = conn.Close()
		t.Fatal("incompatible flags connected to the target")
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("unexpected listener error: %v", err)
	}
}

// The short test-only stages are valid even though they cannot establish
// recovery. A refusal must be about the method, not unavailable samples.
func recoveryMethodLoad(method string) string {
	return fmt.Sprintf(`  recovery: {call_index: 1, spike_stage: 2, window: 100ms, tolerance_percent: 25%%}
  calls:
    - method: %s
      timeout: 1s
      stages:
        - {duration: 300ms, from: 1, to: 1}
        - {duration: 100ms, from: 2, to: 2}
        - {duration: 200ms, from: 1, to: 1}
`, method)
}

// An inert loopback listener with a non-cancelled run context records a dial
// if the local schema refusal is moved after the connection.
func TestRecoveryRunRejectsStreamingBeforeDial(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	dir := layout(t, map[string]string{"recovery.proto": `syntax = "proto3";
package recovery.v1;
message Ping {}
message Pong {}
service Echo { rpc Stream(Ping) returns (stream Pong); }
`})
	cfg := protoConfig(t, dir, listener.Addr().String(), "  proto:\n    files: [recovery.proto]\n", recoveryMethodLoad("recovery.v1.Echo/Stream"))
	res := runCLI(t.Context(), t, 5*time.Second, "-c", cfg, "-connect-timeout", "200ms", "-output", "json")
	if !errors.Is(res.err, descriptor.ErrStreamingUnsupported) || res.stdout != "" {
		t.Errorf("expected streaming refusal and empty stdout, error=%v stdout=%q", res.err, res.stdout)
	}
	if deadlineErr := listener.SetDeadline(time.Now().Add(50 * time.Millisecond)); deadlineErr != nil {
		t.Fatal(deadlineErr)
	}
	conn, err := listener.AcceptTCP()
	if err == nil {
		_ = conn.Close()
		t.Fatal("local streaming schema still connected to the target")
	}
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("unexpected listener error: %v", err)
	}
}

// Without a local schema the ordinary reflection connection is necessary,
// but if it cannot prove the method unary, no workload calls may be sent.
func TestRecoveryRunRejectsUncheckedBeforeWorkload(t *testing.T) {
	target := startTarget(t) // no reflection registered
	cfg := protoConfig(t, t.TempDir(), target.addr, "", recoveryMethodLoad(checkMethod))
	res := runCLI(t.Context(), t, 10*time.Second, "-c", cfg, "-output", "json")
	if !errors.Is(res.err, descriptor.ErrReflectionUnsupported) || res.stdout != "" {
		t.Errorf("expected reflection refusal and empty stdout, error=%v stdout=%q", res.err, res.stdout)
	}
	if got := target.health.calls.Load(); got != 0 {
		t.Errorf("unchecked recovery sent %d workload calls", got)
	}
}
