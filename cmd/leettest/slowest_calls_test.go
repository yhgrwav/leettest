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
	"encoding/json"
	"io"
	"math"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	testgrpc "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/reflection"
)

// Ground: contract - an explicit flag enables sampling, and nonsensical
// combinations fail as config errors before a sender is built. False is off.
func TestSlowestCallsFlags(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{name: "enabled", args: []string{"-slowest-calls"}},
		{name: "fake", args: []string{"-slowest-calls", "-fake"}, want: "-fake"},
		{name: "dry", args: []string{"-slowest-calls", "-dry-run"}, want: "-dry-run"},
		{name: "repeated text", args: []string{"-slowest-calls", "-repeat", "2"}, want: "-repeat"},
		{name: "repeated json", args: []string{"-slowest-calls", "-repeat", "2", "-output", "json"}, want: "-repeat"},
		{name: "one run", args: []string{"-slowest-calls", "-repeat", "1", "-output", "json"}},
		{name: "false is off", args: []string{"-slowest-calls=false", "-fake", "-repeat", "2", "-output", "json"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-c", "plan.yaml"}, tc.args...)
			_, done, err := parseFlags(args, false, io.Discard, io.Discard)
			if tc.want == "" {
				if err != nil || done {
					t.Fatalf("unexpected refusal: done=%t, err=%v", done, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "-slowest-calls") || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want explicit -slowest-calls refusal with %s, got %v", tc.want, err)
			}
		})
	}
}

// Ground: contract - identity must be explicitly enabled, even if a static
// x-request-id was configured. Neither a connection nor report is attempted.
func TestSlowestCallsRequiresGeneratedID(t *testing.T) {
	cfg := writeConfig(t, closedPort(t), checkMethod, plaintext+"\n  metadata:\n    x-request-id: fixture\n")
	var stdout, stderr bytes.Buffer
	err := run(t.Context(), nil, nil, []string{"-c", cfg, "-slowest-calls"}, &stdout, &stderr)
	if exitCode(err) != 1 || err == nil || !strings.Contains(err.Error(), "app.request_id: true") {
		t.Fatalf("want request-ID setting refusal, got %v", err)
	}
	if stdout.Len() != 0 || strings.Contains(stderr.String(), "connecting") {
		t.Fatalf("refusal must precede dialing or printing a report")
	}
}

// Ground: contract - old readers ignore the new optional fields, including
// their IDs; adding evidence to the same saved report changes no answer of the
// existing summary, HTML or compare commands.
func TestSlowestCallsSavedReadersIgnoreSamples(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const secret = "fixture-secret"
	valid := []any{map[string]any{
		"sent_at": "2027-01-01T10:00:00.123456789Z", "latency_ns": 123456789,
		"category": "success", "request_id": id, "unused": "<script>" + secret + "</script>",
	}}
	malformed := []any{map[string]any{
		"sent_at": map[string]any{"unexpected": secret}, "latency_ns": secret,
		"category": []string{secret}, "request_id": []string{secret},
	}}
	for _, fixture := range []string{"run-complete", "breakpoint"} {
		t.Run(fixture, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("testdata", "reports-v1.0.0", fixture+".json"))
			if err != nil {
				t.Fatal(err)
			}
			d := json.NewDecoder(bytes.NewReader(raw))
			d.UseNumber()
			var report map[string]any
			if decodeErr := d.Decode(&report); decodeErr != nil {
				t.Fatal(decodeErr)
			}
			runFields := report
			if fixture == "breakpoint" {
				runFields = report["breakpoint"].(map[string]any)["runs"].([]any)[0].(map[string]any)["report"].(map[string]any)
			}
			method := runFields["methods"].([]any)[0].(map[string]any)
			path := filepath.Join(t.TempDir(), "report.json")
			write := func(t *testing.T) {
				t.Helper()
				data, marshalErr := json.Marshal(report)
				if marshalErr != nil {
					t.Fatal(marshalErr)
				}
				if writeErr := os.WriteFile(path, data, 0o600); writeErr != nil {
					t.Fatal(writeErr)
				}
			}
			type answer struct{ out, err string }
			commands := [][]string{
				{"summary", path},
				{"summary", "-method-names", path},
				{"-report-html", path},
				{"compare", "-output", "json", path, path},
			}
			read := func(t *testing.T, args []string) (answer, error) {
				t.Helper()
				var stdout, stderr bytes.Buffer
				runErr := run(t.Context(), nil, nil, args, &stdout, &stderr)
				return answer{stdout.String(), stderr.String()}, runErr
			}
			write(t)
			before := make([]answer, len(commands))
			for i, args := range commands {
				got, readErr := read(t, args)
				if readErr != nil {
					t.Fatalf("old reader %q: %v", args[0], readErr)
				}
				before[i] = got
			}
			for _, tc := range []struct {
				name, key string
				value     any
			}{
				{"valid", "slowest_calls", valid},
				{"malformed items", "slowest_calls", malformed},
				{"not an array", "slowest_calls", secret},
				{"object", "slowest_calls", map[string]any{"ignored": secret}},
				{"case variant", "SLOWEST_CALLS", secret},
				{"null", "slowest_calls", nil},
			} {
				t.Run(tc.name, func(t *testing.T) {
					method[tc.key] = tc.value
					defer delete(method, tc.key)
					write(t)
					for i, args := range commands {
						after, readErr := read(t, args)
						if readErr != nil || after != before[i] || strings.Contains(after.out+after.err, id) || strings.Contains(after.out+after.err, secret) {
							t.Errorf("reader %q changed its answer or consumed ignored evidence: %v", args[0], readErr)
						}
					}
				})
			}
		})
	}
}

// Ground: contract - the real CLI option must reach both the sender and the
// engine. Cross-check each reported ID with the IDs actually seen by an
// isolated loopback service; never infer arrival or duration from a report.
func TestRun_SlowestCallsIncludeObservedIDs(t *testing.T) {
	lis, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := &requestIDEchoTarget{}
	srv := grpc.NewServer(grpc.WaitForHandlers(true))
	testgrpc.RegisterTestServiceServer(srv, target)
	reflection.Register(srv)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	cfg := writeConfig(t, lis.Addr().String(), unaryCallMethod, plaintext+"\n  request_id: true")
	res := runCLI(t.Context(), t, 10*time.Second, "-c", cfg, "-slowest-calls", "-output", "json")
	if code := exitCode(res.err); code != 0 && code != 2 {
		t.Fatalf("run did not produce a completed or invalid report: %v", res.err)
	}
	out := decodeOnly(t, res.stdout)
	methods, ok := out["methods"].([]any)
	if !ok || len(methods) != 1 {
		t.Fatal("wanted one method report")
	}
	row := methods[0].(map[string]any)
	samples, ok := row["slowest_calls"].([]any)
	if !ok || len(samples) == 0 || len(samples) > 10 {
		t.Fatalf("wanted 1 to 10 observed samples, got %d", len(samples))
	}
	target.mu.Lock()
	ids := append([]string(nil), target.ids...)
	target.mu.Unlock()
	last := math.Inf(1)
	for _, raw := range samples {
		sample := raw.(map[string]any)
		id, _ := sample["request_id"].(string)
		if len(id) != 32 || !slices.Contains(ids, id) {
			t.Fatal("reported a request ID the service did not see")
		}
		ns, ok := sample["latency_ns"].(float64)
		if !ok || ns < 0 || ns > last || sample["category"] != "success" {
			t.Fatal("invalid duration, order or category in completed sample")
		}
		last = ns
		sent, _ := sample["sent_at"].(string)
		if _, parseErr := time.Parse(time.RFC3339Nano, sent); parseErr != nil || !strings.HasSuffix(sent, "Z") {
			t.Fatal("invalid UTC send timestamp")
		}
	}
	if strings.Contains(res.stdout, "useful reply") {
		t.Error("report included the reply body")
	}
}
