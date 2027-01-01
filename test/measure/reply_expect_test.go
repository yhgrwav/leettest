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

package measure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/test/stand"
)

const oracleMethod = "reply.v1.ReplyService/Echo"

// Ground: contract - count the calls outside the generator, and classify the
// exact protobuf messages the stand returned through the public CLI.
func TestUnaryReplyExpectations(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "leettest")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false", "-o", bin, "../../cmd/leettest")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	for _, tc := range []struct {
		name, data, expect, size string
		bad                      bool
		failures                 []oracleFailure
	}{
		{"pass", "{id: ok-4, label: present, tags: [one], state: READY}", "{id: {regex: '^ok-'}, label: {not_empty: true}, tags: {not_empty: true}, state: READY}", "", false, nil},
		{"enum number", "{state: READY}", "{state: 1}", "", false, nil},
		{"scalar mismatch", "{id: junk}", "{id: ok}", "", true, []oracleFailure{{"id", "equal", 1}}},
		{"regex mismatch", "{id: OK}", "{id: {regex: '^ok$'}}", "", true, []oracleFailure{{"id", "regex", 1}}},
		{"missing optional differs from empty", "{}", "{label: ''}", "", true, []oracleFailure{{"label", "equal", 1}}},
		{"present empty optional equals empty", "{label: ''}", "{label: ''}", "", false, nil},
		{"empty wire message", "{}", "{id: '', state: UNKNOWN}", "", false, nil},
		{"empty string and collection count once", "{}", "{id: {not_empty: true}, tags: {not_empty: true}}", "", true, []oracleFailure{{"id", "not_empty", 1}, {"tags", "not_empty", 1}}},
		{"exact size limit", "{id: abcd}", "{id: abcd}", "6B", false, nil},
		{"mismatch at the limit", "{id: abcd}", "{id: wrong}", "6B", true, []oracleFailure{{"id", "equal", 1}}},
		{"one byte over the limit", "{id: abcd}", "{id: wrong}", "5B", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// One tick starts at zero; a second tick at one second is outside the plan.
			call := fmt.Sprintf("      data: %s\n      expect: %s\n", tc.data, tc.expect)
			report, arrivals := runOracle(t, bin, tc.size, "", "1", "250ms", call)
			if arrivals != 1 || report.Sent != 1 || len(report.Methods) != 1 || report.StopReason != nil {
				t.Fatalf("one call, no retry and no early stop: arrivals=%d, report=%+v", arrivals, report)
			}
			bad := 0
			if tc.bad {
				bad = 1
			}
			m := report.Methods[0]
			if m.Sent != 1 || m.BadResponse.Count != bad || m.Failed != bad || report.Failed != bad {
				t.Errorf("one gRPC OK with this payload: sent=%d failed=%d (total %d) bad_response=%d; want 1,%d,%d,%d",
					m.Sent, m.Failed, report.Failed, m.BadResponse.Count, bad, bad, bad)
			}
			if m.ExpectFailures == nil || !slices.Equal(m.ExpectFailures, tc.failures) {
				t.Errorf("expect_failures = %+v, want explicit array with %+v", m.ExpectFailures, tc.failures)
			}
			if tc.size == "5B" {
				if len(m.FailureCodes) != 1 || m.FailureCodes[0].Code != "RESOURCE_EXHAUSTED" || m.FailureCodes[0].Count != 1 || m.FailureCodes[0].FromTarget {
					t.Errorf("failure codes for a rejected oversized reply = %+v, want one local RESOURCE_EXHAUSTED", m.FailureCodes)
				}
			} else if len(m.FailureCodes) != 0 {
				t.Errorf("successful transport has failure codes: %+v", m.FailureCodes)
			}
		})
	}

	t.Run("steps", func(t *testing.T) {
		// An absent optional stops extraction before expect. When extraction
		// succeeds but expect fails, its value cannot reach the following step.
		for _, tc := range []struct {
			name, data, wantID string
			sent, reasons      int
		}{
			{"extract fails first", "{id: wrong}", "right", 2, 0},
			{"expect fails second", "{id: wrong, label: value}", "right", 2, 1},
			{"both pass", "{id: right, label: value}", "right", 3, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				call := fmt.Sprintf(`      scenario: chain
      templates: true
      steps:
        - method: %s
          data: %s
          extract: {saved: label}
          expect: {id: %s}
        - method: grpc.health.v1.Health/Check
          templates: true
          data: {service: "{{extract.saved}}"}
`, oracleMethod, tc.data, tc.wantID)
				report, arrivals := runOracle(t, bin, "", "", "1", "250ms", call)
				if arrivals != tc.sent || report.Sent != tc.sent {
					t.Fatalf("stand saw %d, report sent %d; want %d", arrivals, report.Sent, tc.sent)
				}
				for _, m := range report.Methods {
					if m.Step == nil || *m.Step != 2 {
						continue
					}
					bad := 0
					if tc.sent == 2 {
						bad = 1
					}
					if m.Sent != 1 || m.BadResponse.Count != bad || report.Failed != bad || len(m.ExpectFailures) != tc.reasons {
						t.Fatalf("step 2: %+v, total failed %d; want %d bad response and %d expect reasons", m, report.Failed, bad, tc.reasons)
					}
					return
				}
				t.Fatal("no report row for the second step")
			})
		}
	})

	t.Run("without stop on errors", func(t *testing.T) {
		const call = "      expect: {id: missing}\n"
		report, arrivals := runOracle(t, bin, "", "", "2", "1250ms", call)
		if arrivals != 3 || report.Sent != 3 || report.Failed != 3 || report.StopReason != nil {
			t.Fatalf("all three bad replies should be counted without an early stop: arrivals=%d report=%+v", arrivals, report)
		}
	})

	t.Run("stop on errors", func(t *testing.T) {
		const call = "      expect: {id: missing}\n"
		report, arrivals := runOracle(t, bin, "", "  stop_on_errors: 1%\n", "2", "15s", call)
		if report.StopReason == nil || *report.StopReason != "error_spike" ||
			arrivals < 2 || arrivals >= 30 || arrivals != report.Sent || report.Failed != arrivals {
			t.Fatalf("a 2/s plan with failing checks must stop on errors before 30 calls: arrivals=%d report=%+v", arrivals, report)
		}
	})
}

type oracleFailure struct {
	Path, Operator string
	Count          int
}

type oracleMethodReport struct {
	Step         *int
	Sent, Failed int
	BadResponse  struct{ Count int } `json:"bad_response"`
	FailureCodes []struct {
		Code       string
		Count      int
		FromTarget bool `json:"from_target"`
	} `json:"failure_codes"`
	ExpectFailures []oracleFailure `json:"expect_failures"`
}

type oracleReport struct {
	Sent, Failed int
	Methods      []oracleMethodReport
	StopReason   *string `json:"stop_reason"`
}

func runOracle(t *testing.T, bin, size, loadOptions, rate, duration, callOptions string) (report oracleReport, arrivals int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := stand.StartOn(listener, nil)
	t.Cleanup(s.Stop)
	_, port, err := net.SplitHostPort(s.Target())
	if err != nil {
		t.Fatal(err)
	}
	var limit string
	if size != "" {
		limit = "  max_response_size: " + size + "\n"
	}
	cfg := fmt.Sprintf(`app:
  target: {ip: 127.0.0.1, port: %s}
  tls: false
%sload:
%s  calls:
    - method: %s
      rps: %s
      duration: %s
%s`, port, limit, loadOptions, oracleMethod, rate, duration, callOptions)
	path := filepath.Join(t.TempDir(), "call.yaml")
	if err = os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, "-c", path, "-output", "json")
	var diag bytes.Buffer
	cmd.Stderr = &diag
	out, err := cmd.Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || (exit.ExitCode() != 2 && exit.ExitCode() != 3)) {
		t.Fatalf("expected a measurable response, got %v; stand arrivals=%d\n%s", err, len(s.Arrivals()), diag.String())
	}
	if err = json.Unmarshal(out, &report); err != nil {
		t.Fatalf("read JSON report: %v\n%s", err, out)
	}
	return report, len(s.Arrivals())
}
