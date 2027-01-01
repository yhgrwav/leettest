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

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	testgrpc "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/config"
)

// The three sources of a binary header's value carry three different printable
// secrets (spec Приёмка): each is Base64 in the config and text once decoded, and
// finding either form in the output can only be a leak.
const (
	binLiteralSecret = "lit-secret-7"
	binEnvSecret     = "env-secret-9"
	binFileSecret    = "file-secret-5"
)

var (
	binLiteral = base64.StdEncoding.EncodeToString([]byte(binLiteralSecret))
	binEnv     = base64.StdEncoding.EncodeToString([]byte(binEnvSecret))
	binFile    = base64.StdEncoding.EncodeToString([]byte(binFileSecret))
)

// binEcho gives the decoded binary headers back, as bytes read and as Base64: in
// a reply field from UnaryCall, in the message of the error from EmptyCall.
type binEcho struct {
	testgrpc.UnimplementedTestServiceServer
}

func (binEcho) headers(ctx context.Context) string {
	md, _ := metadata.FromIncomingContext(ctx)

	var b strings.Builder

	for _, key := range []string{"x-trace-bin", "x-env-bin", "x-file-bin"} {
		for _, v := range md.Get(key) {
			b.WriteString(v + " " + base64.StdEncoding.EncodeToString([]byte(v)) + " " +
				base64.RawStdEncoding.EncodeToString([]byte(v)) + ";")
		}
	}

	return b.String()
}

func (e binEcho) UnaryCall(ctx context.Context, _ *testgrpc.SimpleRequest) (*testgrpc.SimpleResponse, error) {
	return &testgrpc.SimpleResponse{Username: e.headers(ctx)}, nil
}

func (e binEcho) EmptyCall(ctx context.Context, _ *testgrpc.Empty) (*testgrpc.Empty, error) {
	return nil, status.Errorf(codes.Unauthenticated, "got %s", e.headers(ctx))
}

// binTarget is a plaintext target that keeps every x-trace-bin it received, as
// bytes, next to the authorization of the same call.
type binTarget struct {
	addr string

	mu     sync.Mutex
	pairs  []binPair
	callsn int
}

type binPair struct {
	trace string // the raw bytes of x-trace-bin, joined as one string
	auth  string
	n     int
}

func startBinTarget(t *testing.T) *binTarget {
	t.Helper()

	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	target := &binTarget{addr: lis.Addr().String()}

	srv := grpc.NewServer(grpc.UnaryInterceptor(
		func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, h grpc.UnaryHandler) (any, error) {
			md, _ := metadata.FromIncomingContext(ctx)
			values := md.Get("x-trace-bin")

			target.mu.Lock()
			target.callsn++
			n := target.callsn
			for range values {
				target.pairs = append(target.pairs, binPair{
					trace: strings.Join(values, ""), auth: strings.Join(md.Get("authorization"), ","), n: n,
				})
			}
			target.mu.Unlock()

			return h(ctx, req)
		}))
	// The answer is held back: on a bare loopback the generator's own lag decides
	// p99 on Windows, and the run is reported invalid.
	grpc_health_v1.RegisterHealthServer(srv, &health{delay: 20 * time.Millisecond})
	testgrpc.RegisterTestServiceServer(srv, &testgrpc.UnimplementedTestServiceServer{})
	reflection.Register(srv)

	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	return target
}

// sequence is what the target saw, in the order the calls arrived.
func (b *binTarget) sequence() []binPair {
	b.mu.Lock()
	defer b.mu.Unlock()

	return append([]binPair(nil), b.pairs...)
}

// calls is how many RPCs reached the target.
func (b *binTarget) calls() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.callsn
}

// binApp is the app.metadata of a run with a binary header and an ordinary one
// beside it, so that a change to one rule cannot hide the other.
const binApp = "  tls: false\n  metadata:\n    x-trace-bin: \"AP+A\"\n    x-tenant: acme\n"

// Ground: contract (spec §1, §5) — the decoded bytes reach the target under the
// lowercased name, exactly: "AP+A" is the three bytes 00 ff 80, and an ordinary
// header goes out unchanged in the same call. No per-call re-encoding happens:
// every call carries the same bytes.
func TestRun_ABinaryHeaderReachesTheTargetAsBytes(t *testing.T) {
	dir := t.TempDir()
	target := startBinTarget(t)

	res := runCLIUnlessStarved(t.Context(), t, 10*time.Second, "-c", guardedConfig(t, dir, target.addr, binApp, ""))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	got := target.sequence()
	if len(got) == 0 {
		t.Fatal("the target received no call")
	}
	for i, p := range got {
		if p.trace != "\x00\xff\x80" {
			t.Fatalf("call %d carried x-trace-bin %v, want the bytes [00 ff 80]", i, []byte(p.trace))
		}
	}
	if got[0].auth != "" {
		t.Errorf("call 0 carried authorization %q, want none", got[0].auth)
	}
}

// Ground: contract (spec §3, §6) — a -bin value that is not canonical Base64 is
// a config error before connecting: exit 1, ErrInvalidMetadata, nothing about a
// connection on stderr, and no RPC; the key stays named, the value never.
func TestRun_BadBinaryValueFailsBeforeConnecting(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"leftover bits", "AR=="},
		{"no padding", "AQ"},
		{"url alphabet", "_w=="},
		{"a space inside", "AP A"},
		{"a letter outside the alphabet", binLiteral + "!"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			res := runCLI(t.Context(), t, 5*time.Second, "-c",
				guardedConfig(t, dir, closedPort(t), "  tls: false\n  metadata:\n    x-trace-bin: \""+tc.value+"\"\n", ""))
			if res.err == nil {
				t.Fatal("run succeeded")
			}
			if code := exitCode(res.err); code != 1 {
				t.Errorf("exit code %d, want 1", code)
			}
			if !errors.Is(res.err, config.ErrInvalidMetadata) {
				t.Errorf("err = %v, want ErrInvalidMetadata", res.err)
			}
			if strings.Contains(res.stderr, "connecting to") {
				t.Errorf("it tried to connect first:\n%s", res.stderr)
			}
			if strings.Contains(res.stdout+res.stderr+res.err.Error(), binLiteral) {
				t.Errorf("the value is in the output:\n%s", res.stderr)
			}
			if !strings.Contains(res.err.Error(), "x-trace-bin") {
				t.Errorf("the error does not name the key: %v", res.err)
			}
		})
	}
}

// Ground: contract (spec §3) — an empty value is zero bytes and the key is kept:
// the target sees the header present and empty, not missing.
func TestRun_AnEmptyBinaryHeaderIsSentPresent(t *testing.T) {
	dir := t.TempDir()
	target := startBinTarget(t)

	res := runCLIUnlessStarved(t.Context(), t, 10*time.Second, "-c",
		guardedConfig(t, dir, target.addr, "  tls: false\n  metadata:\n    x-trace-bin: \"\"\n", ""))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	got := target.sequence()
	if len(got) == 0 {
		t.Fatal("the target received no call: an empty binary header was dropped")
	}
	for i, p := range got {
		if p.trace != "" {
			t.Fatalf("call %d carried x-trace-bin %q, want the key present and empty", i, p.trace)
		}
	}
}

// Ground: contract (spec §4, Приёмка) — the file sequence AQ== → Ag== → ! with a
// second header changing at the same time reaches the target only in whole
// pairs: every call carries one of the two good states, never a mix of an old
// byte with a new tenant; the invalid file at the end is never sent.
func TestRun_ABinaryFileSequenceReachesTheTargetInWholePairs(t *testing.T) {
	dir := mrDir(t, "AQ==\n")
	if err := os.WriteFile(filepath.Join(dir, "tenant.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	app := "  metadata_refresh: 1s\n  metadata:\n    x-trace-bin: '${file:token.txt}'\n    authorization: '${file:tenant.txt}'\n"
	target := startBinTarget(t)
	// This is a metadata test, not a throughput or tail-latency test. Keep
	// the generator's job small and give the refreshes time to be observed.
	cfgPath := mrConfigAtRate(t, dir, target.addr, app, "6s", "", 5)

	token := filepath.Join(dir, "token.txt")
	tenant := filepath.Join(dir, "tenant.txt")
	// Advance only when the target has actually seen the preceding state.
	// In particular the good pair must have been published before we try
	// an invalid read. Renaming each file in one ordered writer avoids
	// independently scheduled timers racing the next refresh.
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	finished := make(chan struct{})
	defer func() {
		cancel()
		<-finished
	}()
	var callsBeforeBad int
	waitForPair := func(trace, auth string) error {
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			for _, p := range target.sequence() {
				if p.trace == trace && p.auth == auth {
					return nil
				}
			}
			select {
			case <-ctx.Done():
				return fmt.Errorf("target did not observe pair (%v, %q): %w", []byte(trace), auth, ctx.Err())
			case <-tick.C:
			}
		}
	}
	go func() {
		defer close(finished)
		if err := waitForPair("\x01", "one"); err != nil {
			done <- err
			return
		}
		<-mrReplace(t, token, 0, "Ag==\n")
		<-mrReplace(t, tenant, 0, "two\n")
		if err := waitForPair("\x02", "two"); err != nil {
			done <- err
			return
		}
		<-mrReplace(t, token, 0, "!")
		<-mrReplace(t, tenant, 0, "three\n")
		callsBeforeBad = target.calls()
		done <- nil
	}()

	res := runCLI(t.Context(), t, 15*time.Second, "-output", "json", "-c", cfgPath)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	skipIfStarved(t, res.err, []byte(res.stdout))
	if res.err != nil {
		// Include the report's actual invalid_reasons instead of hiding
		// them in a temporary report file.
		t.Fatalf("run: %v\nstdout:\n%s\nstderr:\n%s", res.err, res.stdout, res.stderr)
	}

	var doc struct {
		Outcome         string   `json:"outcome"`
		InvalidReasons  []string `json:"invalid_reasons"`
		MetadataRefresh struct {
			Changed      int  `json:"changed"`
			Failures     int  `json:"failures"`
			FailingAtEnd bool `json:"failing_at_end"`
		} `json:"metadata_refresh"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Outcome != "complete" || doc.InvalidReasons == nil || len(doc.InvalidReasons) != 0 {
		t.Fatalf("want a valid completed report, got outcome %q and reasons %v", doc.Outcome, doc.InvalidReasons)
	}
	facts := doc.MetadataRefresh
	if facts.Changed < 1 || facts.Failures < 1 || !facts.FailingAtEnd {
		t.Fatalf("want good refresh followed by failed refresh, got %+v", facts)
	}

	whole := map[string]string{"\x01": "one", "\x02": "two"}
	states := map[string]bool{}

	got := target.sequence()
	if len(got) != target.calls() {
		t.Fatalf("target saw %d pairs in %d calls: missing or repeated binary header", len(got), target.calls())
	}
	if len(got) <= callsBeforeBad {
		t.Fatal("no calls were observed after the invalid file was written")
	}

	for i, p := range got {
		if p.n != i+1 {
			t.Fatalf("binary metadata did not occur exactly once for call %d", i+1)
		}
		wantAuth, known := whole[p.trace]
		if !known {
			t.Fatalf("the target saw x-trace-bin %v with authorization %q: not a whole state", []byte(p.trace), p.auth)
		}
		if p.auth != wantAuth {
			t.Fatalf("the target saw the pair (%v, %q): a half-replaced set went out", []byte(p.trace), p.auth)
		}
		states[p.trace] = true
	}

	if !states["\x01"] || !states["\x02"] {
		t.Errorf("the target saw only %v, want both complete pairs of the sequence", states)
	}
}

// Ground: contract (spec §4) — a refresh that fails on a bad -bin file keeps the
// last good pair entirely and counts as reads in the report; the broken content
// never reaches the target.
func TestMetadataRefresh_ABadBinaryFileKeepsTheLastGoodPair(t *testing.T) {
	dir := mrDir(t, "AQ==\n")
	if err := os.WriteFile(filepath.Join(dir, "tenant.txt"), []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	app := "  metadata_refresh: 1s\n  metadata:\n    x-trace-bin: '${file:token.txt}'\n    authorization: '${file:tenant.txt}'\n"
	target := startBinTarget(t)
	cfgPath := mrConfig(t, dir, target.addr, app, "2s")

	done := mrReplace(t, filepath.Join(dir, "token.txt"), 500*time.Millisecond, "!")

	res := runCLI(t.Context(), t, 15*time.Second, "-output", "json", "-c", cfgPath)
	<-done
	skipIfStarved(t, res.err, []byte(res.stdout))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	var doc struct {
		MetadataRefresh map[string]any `json:"metadata_refresh"`
	}
	if err := json.Unmarshal([]byte(res.stdout), &doc); err != nil {
		t.Fatalf("stdout is not one JSON document: %v\n%s", err, res.stdout)
	}
	if doc.MetadataRefresh == nil {
		t.Fatal("the report has no metadata_refresh block")
	}
	if failed, ok := doc.MetadataRefresh["failures"].(float64); !ok || failed < 1 {
		t.Errorf("metadata_refresh = %v, want at least one failed read", doc.MetadataRefresh)
	}

	for i, p := range target.sequence() {
		if p.trace != "\x01" || p.auth != "one" {
			t.Fatalf("call %d carried (%v, %q), want the last good pair (01, one)", i, []byte(p.trace), p.auth)
		}
	}
}

// Ground: contract (spec §4) — an invalid file at the start is a config error:
// exit 1, ErrInvalidMetadata naming the key and the file, and no RPC at all.
func TestRun_AnInvalidBinaryFileAtTheStartSendsNothing(t *testing.T) {
	dir := mrDir(t, "!")
	target := startBinTarget(t)

	res := runCLI(t.Context(), t, 5*time.Second, "-c",
		mrConfig(t, dir, target.addr, "  metadata:\n    x-trace-bin: '${file:token.txt}'\n", "300ms"))
	if res.err == nil {
		t.Fatal("run succeeded")
	}
	if code := exitCode(res.err); code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if !errors.Is(res.err, config.ErrInvalidMetadata) {
		t.Errorf("err = %v, want ErrInvalidMetadata", res.err)
	}
	if !strings.Contains(res.err.Error(), `key "x-trace-bin": file token.txt:`) {
		t.Errorf("error %q does not name the key and the file", res.err)
	}
	if strings.Contains(res.stderr, "connecting to") {
		t.Errorf("it tried to connect first:\n%s", res.stderr)
	}
	if n := target.calls(); n != 0 {
		t.Errorf("target received %d calls, want none", n)
	}
}

// Ground: contract (spec §6, Приёмка) — none of the three sources' secrets, as
// written or decoded, appears on the screen, including what the target echoes
// back in a reply and in an error; a failing value names the key only.
func TestRun_ABinaryValueIsNeverPrinted(t *testing.T) {
	t.Setenv("LEETTEST_BIN_CONTEXT", binEnv)

	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer()
	testgrpc.RegisterTestServiceServer(srv, binEcho{})
	reflection.Register(srv)

	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	app := "  metadata:\n    x-trace-bin: '" + binLiteral + "'\n    x-env-bin: '${LEETTEST_BIN_CONTEXT}'\n" +
		"    x-file-bin: '${file:token.txt}'\n"
	cfg := dryConfig(t, lis.Addr().String(), app, dryCall(unaryCallMethod, "")+dryCall(emptyCallMethod, ""))
	if err = os.WriteFile(filepath.Join(filepath.Dir(cfg), "token.txt"), []byte(binFile+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := runCLI(t.Context(), t, 10*time.Second, "-dry-run", "-c", cfg)
	if res.err == nil {
		t.Fatal("dry run succeeded, want EmptyCall refused")
	}

	all := res.stdout + res.stderr + res.err.Error()
	for _, want := range []string{"response: ", "message: got "} {
		if !strings.Contains(all, want) {
			t.Fatalf("the target's echo %q is not on the screen:\n%s", want, all)
		}
	}

	for _, secret := range []string{binLiteralSecret, binEnvSecret, binFileSecret} {
		raw := base64.RawStdEncoding.EncodeToString([]byte(secret))
		for _, mark := range []string{secret, raw} {
			if strings.Contains(all, mark) {
				t.Errorf("the marker %s is in the dry-run output:\n%s", mark, all)
			}
		}
	}

	resBad := runCLI(t.Context(), t, 5*time.Second, "-c",
		guardedConfig(t, t.TempDir(), closedPort(t), "  tls: false\n  metadata:\n    x-trace-bin: '"+binLiteral+"!'\n", ""))
	if resBad.err == nil {
		t.Fatal("run succeeded with a value that is not base64")
	}
	all = resBad.stdout + resBad.stderr + resBad.err.Error()
	for _, mark := range []string{binLiteralSecret, binLiteral} {
		if strings.Contains(all, mark) {
			t.Errorf("the marker %s is in the output of a failing run:\n%s", mark, all)
		}
	}
	if !strings.Contains(resBad.err.Error(), "x-trace-bin") {
		t.Errorf("the error lost the name of the key: %v", resBad.err)
	}
}

// Ground: contract (spec §6) — the metadata line of a dry run masks a binary
// header even when its value is a literal, and prints the text headers as
// written; the echoed reply holds no decoded secret either.
func TestRun_DryRunMasksABinaryHeader(t *testing.T) {
	echoAddr, _ := startEchoTarget(t, "")

	cfg := dryConfig(t, echoAddr,
		"  metadata:\n    x-trace-bin: '"+binLiteral+"'\n    x-tenant: acme\n", dryCall(unaryCallMethod, ""))
	res := runCLI(t.Context(), t, 10*time.Second, "-dry-run", "-c", cfg)
	if res.err != nil {
		t.Fatalf("dry run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	line := ""
	for l := range strings.Lines(res.stdout) {
		if strings.HasPrefix(l, "metadata:") {
			line = strings.TrimSpace(l)
		}
	}
	if line == "" {
		t.Fatalf("no metadata line on screen:\n%s", res.stdout)
	}
	if !strings.Contains(line, "x-trace-bin") {
		t.Errorf("the line %q lost the name of the binary key", line)
	}
	if strings.Contains(line, binLiteral) {
		t.Errorf("the line %q prints the value", line)
	}
	if !strings.Contains(line, "x-tenant: acme") {
		t.Errorf("the line %q lost the text header", line)
	}
}

// Ground: boundary — a byte sequence that is not valid UTF-8 travels unchanged:
// /w== is the single byte ff, and the header the target reads is that byte.
func TestRun_ABinaryHeaderCarriesNonUTF8Bytes(t *testing.T) {
	dir := t.TempDir()
	target := startBinTarget(t)

	res := runCLIUnlessStarved(t.Context(), t, 10*time.Second, "-c",
		guardedConfig(t, dir, target.addr, "  tls: false\n  metadata:\n    x-trace-bin: \"/w==\"\n", ""))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	got := target.sequence()
	if len(got) == 0 {
		t.Fatal("the target received no call")
	}
	if []byte(got[0].trace) == nil || got[0].trace != "\xff" {
		t.Errorf("x-trace-bin = %v, want the single byte ff", []byte(got[0].trace))
	}
}

// Ground: contract (spec §2) — ${NAME} inside a -bin value is filled from the
// environment and the whole string is decoded once: the target sees the byte 01.
func TestRun_ABinaryHeaderFromTheEnvironment(t *testing.T) {
	t.Setenv("LEETTEST_TRACE_CONTEXT", "AQ==")
	dir := t.TempDir()
	target := startBinTarget(t)

	res := runCLIUnlessStarved(t.Context(), t, 10*time.Second, "-c",
		guardedConfig(t, dir, target.addr,
			"  tls: false\n  metadata:\n    x-trace-bin: '${LEETTEST_TRACE_CONTEXT}'\n", ""))
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	got := target.sequence()
	if len(got) == 0 {
		t.Fatal("the target received no call")
	}
	if got[0].trace != "\x01" {
		t.Errorf("x-trace-bin = %v, want the byte 01", []byte(got[0].trace))
	}
}

// Ground: contract — the library surface passes the decoded bytes through
// unchanged (spec §5): what senderOptions hands grpcsender.Options.Metadata is
// the string of those bytes, and pkg/grpcsender needs no change for it.
func TestSenderOptions_CarriesDecodedBytes(t *testing.T) {
	mrWorkDir(t, "AP+A\n")

	cfg, err := config.Parse([]byte("app:\n  target:\n    ip: localhost\n    port: 50051\n" +
		"  tls: false\n  metadata:\n    x-trace-bin: '${file:token.txt}'\n    x-tenant: acme\n" +
		"load:\n  calls:\n    - method: a.B/C\n      rps: 1\n      duration: 1s\n"))
	if err != nil {
		t.Fatal(err)
	}

	opts, _, err := senderOptions(&cfg.App, false)
	if err != nil {
		t.Fatalf("senderOptions: %v", err)
	}
	if opts.Metadata["x-trace-bin"] != "\x00\xff\x80" {
		t.Errorf("Options.Metadata[x-trace-bin] = %q, want the three bytes 00 ff 80", opts.Metadata["x-trace-bin"])
	}
	if opts.Metadata["x-tenant"] != "acme" {
		t.Errorf("Options.Metadata[x-tenant] = %q, want acme", opts.Metadata["x-tenant"])
	}
	// What the wire encoder of grpc-go does with it is its own; the reference
	// here is only that the string is the decoded bytes.
	if enc := base64.StdEncoding.EncodeToString([]byte(opts.Metadata["x-trace-bin"])); enc != "AP+A" {
		t.Errorf("re-encoded = %s, want AP+A", enc)
	}
}
