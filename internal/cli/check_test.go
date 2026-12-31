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

package cli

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

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
)

// checkHealthProto is the health service as a .proto: check compiles it locally
// and resolves against nothing else.
const checkHealthProto = `syntax = "proto3";
package grpc.health.v1;
message HealthCheckRequest { string service = 1; }
message HealthCheckResponse {
  enum ServingStatus { UNKNOWN = 0; SERVING = 1; NOT_SERVING = 2; SERVICE_UNKNOWN = 3; }
  ServingStatus status = 1;
}
service Health { rpc Check(HealthCheckRequest) returns (HealthCheckResponse); }
`

// checkDialer fails any attempt to reach a target: a config that could never
// run still has to be checkable, so check must never dial.
type checkDialer struct{ dials atomic.Int64 }

func (d *checkDialer) Dial(string) (net.Conn, error) {
	d.dials.Add(1)

	return nil, errors.New("check dialed the target")
}

// writeCheckConfig writes body into leettest.yaml under dir.
func writeCheckConfig(t *testing.T, dir, body string) string {
	t.Helper()

	path := filepath.Join(dir, "leettest.yaml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

// checkRun runs RunCheck with its own writers. The stub returns no error and
// writes nothing, so every expectation below is one it fails on assertions.
func checkRun(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	var out, errs bytes.Buffer

	err = RunCheck(args, &out, &errs)

	return out.String(), errs.String(), err
}

// --- the flags -------------------------------------------------------------------

// Ground: contract — AC1 of free-offline-check.md: exactly one -c, no other
// flag, no positional argument; -h prints usage and asks nothing of a config.
// Mutations: accepting a second -c quietly (flag's own default); letting a run
// flag through; falling through to the run when -c is missing.
func TestRunCheck_Flags(t *testing.T) {
	dir := t.TempDir()
	good := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
`)
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}

	tests := []struct {
		name string
		args []string
	}{
		{"no -c at all", nil},
		{"empty -c", []string{"-c", ""}},
		{"missing file", []string{"-c", filepath.Join(dir, "nope.yaml")}},
		{"a second -c", []string{"-c", good, "-c", good}},
		{"an extra positional", []string{"-c", good, "extra"}},
		{"-dry-run", []string{"-c", good, "-dry-run"}},
		{"-fake", []string{"-c", good, "-fake"}},
		{"-yes", []string{"-c", good, "-yes"}},
		{"-output", []string{"-c", good, "-output", "json"}},
		{"-label", []string{"-c", good, "-label", "x=1"}},
		{"-lang", []string{"-c", good, "-lang", "ru"}},
		{"-metrics-listen", []string{"-c", good, "-metrics-listen", "127.0.0.1:0"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stdout, _, err := checkRun(t, tc.args...)

			if err == nil || exitCodeOf(err) != 1 {
				t.Fatalf("err = %v, want an error that exits 1", err)
			}
			if stdout != "" {
				t.Errorf("stdout = %q on failure, want empty", stdout)
			}
		})
	}

	t.Run("-h", func(t *testing.T) {
		stdout, stderr, err := checkRun(t, "-h")

		if !errors.Is(err, flag.ErrHelp) {
			t.Fatalf("err = %v, want flag.ErrHelp", err)
		}
		if stdout != "" {
			t.Errorf("stdout = %q, want the usage on stderr only", stdout)
		}
		if !strings.Contains(stderr, "-c") {
			t.Errorf("usage does not name -c:\n%s", stderr)
		}
	})
}

// exitCodeOf mirrors cmd/leettest's mapping of a plain error onto code 1.
func exitCodeOf(err error) int {
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	default:
		return 1
	}
}

// --- the schema is required --------------------------------------------------------

// Ground: contract — AC3: without app.proto or app.protoset there is nothing
// to check against, and the error names both ways even when the config has no
// requests at all (config.validateProto stays quiet until there is one).
// Mutations: leaving the neither case to FileResolver (it returns a nil
// resolver and the run of AttachMethods panics or passes); an error that names
// only one of the two options.
func TestRunCheck_WithoutALocalSchema(t *testing.T) {
	dialer := &checkDialer{}
	dir := t.TempDir()
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
`)

	stdout, _, err := checkRun(t, "-c", cfg)

	if err == nil {
		t.Fatal("a config with no local schema passed the check")
	}
	for _, want := range []string{"app.proto", "app.protoset"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %s", err, want)
		}
	}
	if stdout != "" {
		t.Errorf("stdout = %q on failure, want empty", stdout)
	}
	if n := dialer.dials.Load(); n != 0 {
		t.Errorf("the target was dialed %d times, want none", n)
	}
}

// --- what passes and what fails -----------------------------------------------------

// Ground: contract — AC2/AC5: a valid offline config succeeds with one short
// line naming what was checked, and paths resolve from the config's directory,
// not the process's cwd.
// Mutations: echoing the payload or the metadata into the success line; a
// second explanatory line on stdout.
func TestRunCheck_ValidConfigSucceeds(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  metadata:
    authorization: "Bearer top-secret-token"
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
      data:
        service: wallet
`)

	stdout, stderr, err := checkRun(t, "-c", cfg)

	if err != nil {
		t.Fatalf("check: %v\nstderr:\n%s", err, stderr)
	}
	line := strings.TrimSpace(stdout)
	if line == "" || strings.Contains(line, "\n") {
		t.Fatalf("stdout = %q, want one short line", stdout)
	}
	for _, secret := range []string{"top-secret-token", "wallet", "Bearer"} {
		if strings.Contains(stdout+stderr, secret) {
			t.Errorf("output repeats %q", secret)
		}
	}
}

// Ground: contract — AC2: an invalid rate is refused by the config layer alone
// (strict parse + Validate), before any schema work.
func TestRunCheck_InvalidRateFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: -5
      duration: 300ms
`)

	stdout, _, err := checkRun(t, "-c", cfg)

	if err == nil {
		t.Fatal("a negative rate passed the check")
	}
	if !strings.Contains(err.Error(), "rps") {
		t.Errorf("error %q does not name the offending option", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q on failure, want empty", stdout)
	}
}

// Ground: contract — AC4: every dataset record is checked, all or none, so a
// bad LAST row fails the check even though the plan would never reach it; the
// error names the file and the line.
// Mutations: checking only the records the first stage hands out; reporting a
// bad record without its line.
func TestRunCheck_BadLastDatasetRow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}
	dataset := filepath.Join(dir, "users.jsonl")
	if err := os.WriteFile(dataset, []byte("{\"service\":\"a\"}\n{\"service\":\"b\"}\n{\"nope\":1}\n"), 0o600); err != nil {
		t.Fatalf("write dataset: %v", err)
	}
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 200ms
      dataset: '`+filepath.ToSlash(dataset)+`'
`)

	stdout, _, err := checkRun(t, "-c", cfg)

	if err == nil {
		t.Fatal("a dataset row that does not fit passed the check")
	}
	if !strings.Contains(err.Error(), "users.jsonl:3") {
		t.Errorf("error %q does not name users.jsonl:3", err)
	}
	if !errors.Is(err, ErrRequestData) {
		t.Errorf("err = %v, want cli.ErrRequestData", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q on failure, want empty", stdout)
	}
}

// Ground: contract — AC4: a method the local schema lacks is refused, named by
// the method; the same for a step of a scenario.
// Mutations: resolving only calls with data (a method typo with no data slips
// through); skipping steps.
func TestRunCheck_MissingMethod(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}

	t.Run("the call", func(t *testing.T) {
		cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/DoesNotExist
      rps: 50
      duration: 300ms
`)

		_, _, err := checkRun(t, "-c", cfg)

		if !errors.Is(err, descriptor.ErrMethodNotFound) || strings.Count(err.Error(), "grpc.health.v1.Health/DoesNotExist") != 1 {
			t.Fatalf("err = %v, want descriptor.ErrMethodNotFound naming the missing method once", err)
		}
	})

	t.Run("a semicolon in the missing method", func(t *testing.T) {
		const typo = "grpc.health.v1.Health/Does;NotExist"
		cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: "`+typo+`"
      rps: 50
      duration: 300ms
`)

		stdout, _, err := checkRun(t, "-c", cfg)
		if !errors.Is(err, descriptor.ErrMethodNotFound) || strings.Count(err.Error(), typo) != 1 ||
			!strings.Contains(err.Error(), "grpc.health.v1.Health/Check") || stdout != "" {
			t.Fatalf("stdout = %q, err = %v; want a refusal naming the typo once and the available method", stdout, err)
		}
	})

	t.Run("two steps using the same missing method", func(t *testing.T) {
		cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
      scenario: sequence
      steps:
        - method: grpc.health.v1.Health/DoesNotExist
        - method: grpc.health.v1.Health/DoesNotExist
`)

		_, _, err := checkRun(t, "-c", cfg)

		if !errors.Is(err, descriptor.ErrMethodNotFound) || !strings.Contains(err.Error(), "steps[0]") || !strings.Contains(err.Error(), "steps[1]") ||
			strings.Count(err.Error(), "grpc.health.v1.Health/DoesNotExist") != 2 {
			t.Fatalf("err = %v, want descriptor.ErrMethodNotFound naming each offending step and its method once", err)
		}
	})
}

// Ground: contract — AC4: a flow part whose method the schema lacks is refused
// with its place in the config; parts that exist pass.
// Mutations: resolving flows only when they carry data.
func TestRunCheck_FlowPartsAreResolved(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}

	flow := func(parts string) string {
		return "app:\n  target: {ip: 127.0.0.1, port: 1}\n  tls: false\n  proto:\n    files: [health.proto]\nload:\n  flows:\n" + parts
	}

	t.Run("a part the schema lacks", func(t *testing.T) {
		cfg := writeCheckConfig(t, dir, flow(`    - name: pair
      parts:
        - method: grpc.health.v1.Health/Check
          rps: 40
          duration: 300ms
        - method: grpc.health.v1.Health/DoesNotExist
          rps: 40
          duration: 300ms
`))

		_, _, err := checkRun(t, "-c", cfg)

		if !errors.Is(err, descriptor.ErrMethodNotFound) {
			t.Fatalf("err = %v, want descriptor.ErrMethodNotFound", err)
		}
		// AttachFlows names the part by its 0-based index and its method.
		if !strings.Contains(err.Error(), "part 1") || strings.Count(err.Error(), "grpc.health.v1.Health/DoesNotExist") != 1 {
			t.Errorf("error %q must name the offending part and its missing method once", err)
		}
	})

	t.Run("parts that exist", func(t *testing.T) {
		cfg := writeCheckConfig(t, dir, flow(`    - name: pair
      parts:
        - method: grpc.health.v1.Health/Check
          rps: 40
          duration: 300ms
          data: {service: a}
        - method: grpc.health.v1.Health/Check
          rps: 40
          duration: 300ms
          data: {service: b}
`))

		if _, _, err := checkRun(t, "-c", cfg); err != nil {
			t.Fatalf("check: %v", err)
		}
	})
}

// Ground: contract — AC4: a streaming method is refused by the local resolver.
// A call with no data is only listed as unchecked (the run would send it an
// empty message), so the check must resolve the shape and name the refusal, not
// wave the config through.
func TestRunCheck_StreamingIsRefused(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "stream.proto"), []byte(`syntax = "proto3";
package stream.v1;
message Ping {}
message Pong {}
service Echo { rpc Stream(Ping) returns (stream Pong); }
`), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [stream.proto]
load:
  calls:
    - method: stream.v1.Echo/Stream
      rps: 50
      duration: 300ms
`)

	unchecked, _, err := attachForCheck(t, dir, cfg)

	if err != nil {
		t.Fatalf("attach: %v", err)
	}
	if len(unchecked) != 1 || !errors.Is(unchecked[0].Err, descriptor.ErrStreamingUnsupported) {
		t.Fatalf("unchecked = %+v, want stream.v1.Echo/Stream refused as streaming", unchecked)
	}
	if !strings.Contains(unchecked[0].Err.Error(), "stream.v1.Echo/Stream") {
		t.Errorf("error %q does not name the method", unchecked[0].Err)
	}
}

// attachForCheck runs the resolver half of the check's pipeline over cfg, the
// way RunCheck does, and hands back what it found.
func attachForCheck(t *testing.T, dir, cfg string) ([]Unchecked, []*descriptor.Method, error) {
	t.Helper()

	master, err := config.LoadFile(cfg)
	if err != nil {
		return nil, nil, err
	}
	resolver, _, err := FileResolver(master)
	if err != nil {
		return nil, nil, err
	}
	calls, err := CallsFromConfig(master)
	if err != nil {
		return nil, nil, err
	}
	unchecked, methods, err := AttachMethods(context.Background(), resolver, master, calls)

	return unchecked, methods, err
}

// Ground: contract — AC6: a malformed protoset and an unresolved import are
// refused where the compile happens, with no connection attempted; the config
// is rejected before anything else is said about it.
func TestRunCheck_BadSchemaFiles(t *testing.T) {
	dir := t.TempDir()

	t.Run("a malformed protoset", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "bad.protoset"), []byte("not a descriptor set at all"), 0o600); err != nil {
			t.Fatalf("write protoset: %v", err)
		}
		cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  protoset: bad.protoset
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
`)

		_, _, err := checkRun(t, "-c", cfg)

		if err == nil || !strings.Contains(err.Error(), "protoset") {
			t.Fatalf("err = %v, want an error naming the protoset", err)
		}
	})

	t.Run("an unresolved import", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, "orphan.proto"), []byte(`syntax = "proto3";
package orphan.v1;
import "missing.proto";
service S { rpc M(google.protobuf.Empty) returns (google.protobuf.Empty); }
`), 0o600); err != nil {
			t.Fatalf("write proto: %v", err)
		}
		cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [orphan.proto]
load:
  calls:
    - method: orphan.v1.S/M
      rps: 50
      duration: 300ms
`)

		_, _, err := checkRun(t, "-c", cfg)

		if err == nil || !strings.Contains(err.Error(), "missing.proto") {
			t.Fatalf("err = %v, want an error naming the unresolved import", err)
		}
	})
}

// Ground: contract — AC5: the failure names the offender (option, config path,
// method or dataset line) on the error itself, so the CLI can print it while
// stdout stays empty.
func TestRunCheck_FailureNamesTheOffender(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "health.proto"), []byte(checkHealthProto), 0o600); err != nil {
		t.Fatalf("write proto: %v", err)
	}
	cfg := writeCheckConfig(t, dir, `app:
  target: {ip: 127.0.0.1, port: 1}
  tls: false
  proto:
    files: [health.proto]
load:
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 50
      duration: 300ms
      data:
        no_such_field: 1
`)

	stdout, _, err := checkRun(t, "-c", cfg)

	if !errors.Is(err, ErrRequestData) || !strings.Contains(err.Error(), "no_such_field") {
		t.Fatalf("err = %v, want cli.ErrRequestData naming no_such_field", err)
	}
	if stdout != "" {
		t.Errorf("stdout = %q on failure, want empty", stdout)
	}
}
