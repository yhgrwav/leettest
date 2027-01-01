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
	"bytes"
	"context"
	"errors"
	"flag"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health/grpc_health_v1"
)

// countingListener counts what reached it: a check that never contacted the
// target leaves both counters at zero, while the same config run with -dry-run
// — the positive control — lights them up, so the assertion could fail.
type countingListener struct {
	net.Listener

	accepts atomic.Int64
}

func (l *countingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	l.accepts.Add(1)

	return conn, nil
}

// countedHealth answers Check and counts the call as it arrives over the
// counting listener.
type countedHealth struct {
	grpc_health_v1.UnimplementedHealthServer

	calls atomic.Int64
}

func (h *countedHealth) Check(context.Context, *grpc_health_v1.HealthCheckRequest) (
	*grpc_health_v1.HealthCheckResponse, error,
) {
	h.calls.Add(1)

	return &grpc_health_v1.HealthCheckResponse{Status: grpc_health_v1.HealthCheckResponse_SERVING}, nil
}

// watchTarget serves the health service on a listener that counts connections
// and calls.
func watchTarget(t *testing.T) (*countingListener, *countedHealth) {
	t.Helper()

	raw, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	lis := &countingListener{Listener: raw}

	srv := grpc.NewServer()
	h := &countedHealth{}
	grpc_health_v1.RegisterHealthServer(srv, h)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})

	return lis, h
}

// checkAppLines is the app section of a checked config: the watched target and
// the local schema. The target is unreachable-by-choice in most cases below;
// here it is real, which is what makes the zero-traffic claim mean something.
func checkApp(addr string) string {
	return checkTarget(addr) + "  proto:\n    files: [health.proto]\n"
}

func checkTarget(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		panic(err)
	}

	return "app:\n  target:\n    ip: " + host + "\n    port: " + port +
		"\n  tls: false\n"
}

// checkBody is one call of the health Check with extra lines after it. Named
// apart from proto_test.go's checkLoad, which takes only the call lines.
func checkBody(callLines string) string {
	return "load:\n  calls:\n    - method: " + checkMethod + "\n      rps: 50\n      duration: 300ms\n" + callLines
}

// checkCLI runs the command the way main does: run's error, when there is one,
// reaches stderr through printError before the exit code is taken from it.
// runCLI alone keeps the error in hand, which would leave every claim about
// what the failing path prints untested.
func checkCLI(ctx context.Context, t *testing.T, limit time.Duration, args ...string) result {
	t.Helper()

	res := runCLI(ctx, t, limit, args...)
	if res.err != nil && !errors.Is(res.err, flag.ErrHelp) {
		var printed bytes.Buffer
		printError(&printed, res.err)
		res.stderr += printed.String()
	}

	return res
}

// Ground: contract — the positive control of AC6: the same config and the same
// watched target move traffic under -dry-run, so the zero counters the check
// tests assert on are a claim about the check, not about a dead listener.
func TestCheck_DryRunReachesTheWatchedTarget(t *testing.T) {
	lis, h := watchTarget(t)
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(cfg, []byte(checkApp(lis.Addr().String())+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "-c", cfg, "-dry-run")

	if res.err != nil {
		t.Fatalf("dry run: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if lis.accepts.Load() == 0 || h.calls.Load() == 0 {
		t.Fatalf("the dry run reached neither the listener (%d accepts) nor the service (%d calls)",
			lis.accepts.Load(), h.calls.Load())
	}
}

// Ground: contract — AC5/AC6 end to end: a valid offline config exits 0 with
// one short line on stdout, nothing on stderr, and no connection, listener or
// report behind it.
// Mutations: printing the line twice, or with the payload echoed; dialing the
// target after the checks pass.
func TestCheck_ValidOfflineConfig(t *testing.T) {
	lis, h := watchTarget(t)
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(cfg, []byte(checkApp(lis.Addr().String())+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

	if res.err != nil {
		t.Fatalf("check: %v\nstderr:\n%s", res.err, res.stderr)
	}
	line := strings.TrimSpace(res.stdout)
	if line == "" || strings.Contains(line, "\n") {
		t.Errorf("stdout = %q, want one short line", res.stdout)
	}
	if strings.Contains(line, "wallet") {
		t.Errorf("stdout repeats the payload: %q", line)
	}
	if res.stderr != "" {
		t.Errorf("stderr = %q, want empty", res.stderr)
	}
	if n := lis.accepts.Load(); n != 0 {
		t.Errorf("the target accepted %d connections, want none", n)
	}
	if n := h.calls.Load(); n != 0 {
		t.Errorf("the target served %d calls, want none", n)
	}
}

// Ground: contract — a reflection-based config is useful to check offline.
// A method and body absent from the watched service pass only as unchecked;
// there must be no traffic, no payload in the output and no claim of a full check.
func TestCheck_WithoutSchemaReportsPartialCheck(t *testing.T) {
	lis, service := watchTarget(t)
	cfg := filepath.Join(t.TempDir(), "leettest.yaml")
	body := strings.Replace(checkBody("      data: {unknown_field: private-marker}\n"), checkMethod, missingMethod, 1)
	if err := os.WriteFile(cfg, []byte(checkTarget(lis.Addr().String())+body), 0o600); err != nil {
		t.Fatal(err)
	}

	res := checkCLI(t.Context(), t, 4*time.Second, "check", "-c", cfg)
	if res.err != nil || res.stderr != "" {
		t.Fatalf("check: %v, stderr: %s", res.err, res.stderr)
	}
	line := strings.TrimSpace(res.stdout)
	for _, want := range []string{"methods", "fields", "not checked"} {
		if !strings.Contains(line, want) {
			t.Errorf("stdout = %q, want it to disclose %q", line, want)
		}
	}
	if strings.Contains(line, "\n") || strings.Contains(line, "private-marker") {
		t.Errorf("stdout = %q, want a single line without request values", line)
	}
	if n := lis.accepts.Load() + service.calls.Load(); n != 0 {
		t.Errorf("the offline check contacted the target: %d connections and calls", n)
	}
}

// Ground: contract — AC1/AC5: every way of misusing the subcommand exits 1
// with an empty stdout and a message naming the offender, and never falls
// through into a run against the watched target.
// Mutations: dispatching check after parseFlags (a run flag then reaches the
// run path); printing usage instead of an error when -c is missing.
func TestCheck_RefusesMisuse(t *testing.T) {
	lis, h := watchTarget(t)
	dir := layout(t, map[string]string{"health.proto": healthProto})
	good := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(good, []byte(checkApp(lis.Addr().String())+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"missing -c", []string{"check"}, "-c"},
		{"empty -c", []string{"check", "-c", ""}, "-c"},
		{"no such file", []string{"check", "-c", filepath.Join(dir, "nope.yaml")}, "nope.yaml"},
		{"duplicate -c", []string{"check", "-c", good, "-c", good}, "-c"},
		{"extra positional", []string{"check", "-c", good, "extra"}, "extra"},
		{"-dry-run", []string{"check", "-c", good, "-dry-run"}, "-dry-run"},
		{"-fake", []string{"check", "-c", good, "-fake"}, "-fake"},
		{"-yes", []string{"check", "-c", good, "-yes"}, "-yes"},
		{"-output", []string{"check", "-c", good, "-output", "json"}, "-output"},
		{"-label", []string{"check", "-c", good, "-label", "x=1"}, "-label"},
		{"-lang", []string{"check", "-c", good, "-lang", "ru"}, "-lang"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := checkCLI(t.Context(), t, 10*time.Second, tc.args...)

			if exitCode(res.err) != 1 {
				t.Fatalf("exit code %d (err %v), want 1", exitCode(res.err), res.err)
			}
			if res.stdout != "" {
				t.Errorf("stdout = %q, want empty", res.stdout)
			}
			if !strings.Contains(res.stderr, tc.want) {
				t.Errorf("stderr does not name %q:\n%s", tc.want, res.stderr)
			}
			if n := lis.accepts.Load(); n != 0 {
				t.Fatalf("the target accepted %d connections, want none", n)
			}
			if n := h.calls.Load(); n != 0 {
				t.Fatalf("the target served %d calls, want none", n)
			}
		})
	}

	t.Run("-h", func(t *testing.T) {
		res := checkCLI(t.Context(), t, 10*time.Second, "check", "-h")

		if exitCode(res.err) != 0 {
			t.Fatalf("exit code %d (err %v), want 0", exitCode(res.err), res.err)
		}
		if !strings.Contains(res.stderr, "-c") && !strings.Contains(res.stdout, "-c") {
			t.Errorf("neither stream shows the usage:\n%s\n%s", res.stdout, res.stderr)
		}
	})
}

// Ground: contract — AC6: the check needs no target at all. An address where
// nothing listens cannot slow it down or change its answer, the way
// TestRun_FilesAreCheckedBeforeTheConnection pins for the run.
func TestCheck_NeverContactsTheTarget(t *testing.T) {
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(cfg, []byte(checkApp(closedPort(t))+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 4*time.Second, "check", "-c", cfg)

	if res.err != nil {
		t.Fatalf("check: %v\nstderr:\n%s", res.err, res.stderr)
	}
}

// Ground: contract — AC6: a real-mode config with export settings and a report
// path gets static validation only: no listener is opened on the occupied port
// (a run would fail there), no output file is created or truncated, and the
// confirmation prompt is never reached.
// Mutations: reusing the run's wiring (openMetricsExport, reserveHistogramsFile)
// before validating; taking the export settings from flags check should refuse.
func TestCheck_StaticOnlyForExportAndReports(t *testing.T) {
	dir := layout(t, map[string]string{"health.proto": healthProto})

	occupied, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer occupied.Close()

	histPath := filepath.Join(dir, "histograms.jsonl")
	const sentinel = "PRE-EXISTING CONTENT"
	if err := os.WriteFile(histPath, []byte(sentinel), 0o600); err != nil {
		t.Fatalf("write histograms: %v", err)
	}
	jsonPath := filepath.Join(dir, "report.json")

	cfg := filepath.Join(dir, "leettest.yaml")
	body := "app:\n  target: {ip: 127.0.0.1, port: 1}\n  tls: false\n  mode: real\n" +
		"  proto:\n    files: [health.proto]\n" +
		"  histograms_file: '" + filepath.ToSlash(histPath) + "'\n" +
		"export:\n  prometheus:\n    listen: " + occupied.Addr().String() + "\n" +
		"load:\n  ramp: 30s\n  stop_on_errors: 5%\n" +
		"  calls:\n    - method: " + checkMethod + "\n      rps: 50\n      duration: 300ms\n" + serviceData
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

	if res.err != nil {
		t.Fatalf("check: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if _, statErr := os.Stat(jsonPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the JSON report file was created: %v", statErr)
	}
	kept, readErr := os.ReadFile(histPath)
	if readErr != nil || string(kept) != sentinel {
		t.Errorf("the histograms file was touched: %q (%v)", kept, readErr)
	}
}

// Ground: contract — AC5: neither the failure nor the success repeats what the
// config carries: a secret marker through ${...} expansion and a payload marker
// stay out of both streams.
// Mutations: printing the resolved config for context; quoting protojson's
// error text, which carries the unknown field's value.
func TestCheck_OutputStaysCleanOfSecrets(t *testing.T) {
	t.Setenv("K64_SECRET_VALUE", "k64-secret-marker")
	dir := layout(t, map[string]string{"health.proto": healthProto})
	dataset := filepath.Join(dir, "users.jsonl")
	if err := os.WriteFile(dataset, []byte("{\"service\":\"a\"}\n{\"payload\":\"k64-dataset-marker\"}\n"), 0o600); err != nil {
		t.Fatalf("write dataset: %v", err)
	}
	cfg := filepath.Join(dir, "leettest.yaml")
	body := "app:\n  target: {ip: 127.0.0.1, port: 1}\n  tls: false\n" +
		"  metadata:\n    authorization: \"Bearer ${K64_SECRET_VALUE}\"\n" +
		"  proto:\n    files: [health.proto]\n" +
		checkBody("      dataset: '"+filepath.ToSlash(dataset)+"'\n")
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

	if exitCode(res.err) != 1 {
		t.Fatalf("exit code %d (err %v), want 1: the last dataset row does not fit", exitCode(res.err), res.err)
	}
	if res.stdout != "" {
		t.Errorf("stdout = %q, want empty", res.stdout)
	}
	for _, marker := range []string{"k64-secret-marker", "k64-dataset-marker"} {
		if strings.Contains(res.stderr, marker) {
			t.Errorf("stderr repeats %q:\n%s", marker, res.stderr)
		}
	}
	if !strings.Contains(res.stderr, "users.jsonl:2") {
		t.Errorf("stderr does not name the offending dataset line:\n%s", res.stderr)
	}
}

// Ground: contract — AC2: paths resolve relative to the config file, so a
// check run from another directory reads the same schema and dataset.
func TestCheck_WorksFromAnotherDirectory(t *testing.T) {
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(cfg, []byte(checkApp("127.0.0.1:1")+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	t.Chdir(t.TempDir())
	defer func() { _ = os.Chdir(cwd) }()

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

	if res.err != nil {
		t.Fatalf("check from another cwd: %v\nstderr:\n%s", res.err, res.stderr)
	}
}

// Ground: contract — AC4 end to end: a mistake past the first call — a later
// step, a flow part — fails the check with the place named, against a watched
// target that stays untouched.
func TestCheck_LaterPlacesAreChecked(t *testing.T) {
	lis, h := watchTarget(t)
	app := checkApp(lis.Addr().String())

	t.Run("a later step", func(t *testing.T) {
		dir := layout(t, map[string]string{"health.proto": healthProto})
		cfg := filepath.Join(dir, "leettest.yaml")
		body := app + checkBody("      scenario: sequence\n      steps:\n        - method: "+checkMethod+
			"\n        - method: "+missingMethod+"\n")
		if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

		if exitCode(res.err) != 1 || !strings.Contains(res.stderr, "steps[1]") {
			t.Fatalf("exit code %d (err %v), stderr:\n%s: want 1 naming steps[1]",
				exitCode(res.err), res.err, res.stderr)
		}
	})

	t.Run("a flow part", func(t *testing.T) {
		dir := layout(t, map[string]string{"health.proto": healthProto})
		cfg := filepath.Join(dir, "leettest.yaml")
		body := app + "load:\n  flows:\n    - name: pair\n      parts:\n        - method: " + checkMethod +
			"\n          rps: 40\n          duration: 300ms\n        - method: " + missingMethod +
			"\n          rps: 40\n          duration: 300ms\n"
		if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

		if exitCode(res.err) != 1 || !strings.Contains(res.stderr, "part 1") {
			t.Fatalf("exit code %d (err %v), stderr:\n%s: want 1 naming the second part (part 1)",
				exitCode(res.err), res.err, res.stderr)
		}
	})

	if n := lis.accepts.Load(); n != 0 {
		t.Errorf("the target accepted %d connections, want none", n)
	}
	if n := h.calls.Load(); n != 0 {
		t.Errorf("the target served %d calls, want none", n)
	}
}

// Ground: contract — AC3: a protoset is a local schema like a .proto: check
// compiles it without protoc and refuses a malformed one by name.
func TestCheck_ProtosetSchema(t *testing.T) {
	lis, h := watchTarget(t)
	host, port, _ := net.SplitHostPort(lis.Addr().String())

	dir := t.TempDir()
	writeHealthProtoset(t, dir)
	cfg := filepath.Join(dir, "leettest.yaml")
	body := "app:\n  target:\n    ip: " + host + "\n    port: " + port +
		"\n  tls: false\n  protoset: api.protoset\n" + checkBody(serviceData)
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := checkCLI(t.Context(), t, 10*time.Second, "check", "-c", cfg)

	if res.err != nil {
		t.Fatalf("check by protoset: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if n := lis.accepts.Load() + h.calls.Load(); n != 0 {
		t.Errorf("the target saw %d contacts, want none", n)
	}
}

// Ground: contract — AC7: the existing invocations are unchanged — a plain run
// still dials the same address and a bare -h still lists the run flags; check
// sits beside them, not inside them.
func TestCheck_RunPathsUnchanged(t *testing.T) {
	target := startTarget(t)
	dir := layout(t, map[string]string{"health.proto": healthProto})
	cfg := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(cfg, []byte(checkApp(target.addr)+checkBody(serviceData)), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	res := runCLI(t.Context(), t, 10*time.Second, "-c", cfg)
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if target.health.calls.Load() == 0 {
		t.Error("the run sent nothing to the target")
	}

	help := runCLI(t.Context(), t, 10*time.Second, "-h")
	if exitCode(help.err) != 0 || !strings.Contains(help.stdout+help.stderr, "-dry-run") {
		t.Errorf("top-level help changed: exit %d, stdout %q, stderr %q", exitCode(help.err), help.stdout, help.stderr)
	}
}
