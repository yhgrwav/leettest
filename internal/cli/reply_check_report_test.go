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
	"reflect"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract - distinguish an unconfigured method from a passing check;
// the count is per rule, not extra failed calls.
func TestReplyCheckReportJSON(t *testing.T) {
	r := engine.Report{Sent: 5, Failed: 2, Methods: []engine.MethodReport{
		{Method: "pkg.S/Unchecked", Sent: 1},
		{Method: "pkg.S/Passing", Sent: 1, ExpectFailures: []engine.ExpectFailure{}},
		{Method: "pkg.S/Checked", Sent: 3, Failed: 2, BadResponse: engine.RefusalLatency{Count: 2},
			ExpectFailures: []engine.ExpectFailure{
				{Path: "id", Operator: "not_empty", Count: 2},
				{Path: "status", Operator: "equal", Count: 1},
			}},
	}}
	out := writeJSON(t, jsonRun(r))
	methods := field(t, out, "methods").([]any)
	if _, ok := methods[0].(map[string]any)["expect_failures"]; ok {
		t.Error("unconfigured method included expect_failures")
	}
	if got := field(t, methods[1], "expect_failures"); !reflect.DeepEqual(got, []any{}) {
		t.Errorf("passing checks: got %#v, want []", got)
	}
	want := []any{
		map[string]any{"path": "id", "operator": "not_empty", "count": float64(2)},
		map[string]any{"path": "status", "operator": "equal", "count": float64(1)},
	}
	if got := field(t, methods[2], "expect_failures"); !reflect.DeepEqual(got, want) {
		t.Errorf("expect_failures = %#v, want only the two rule counts in order", got)
	}
	for _, got := range []any{out["failed"], field(t, methods[2], "failed"), field(t, methods[2], "bad_response", "count")} {
		if got != float64(2) {
			t.Errorf("failed count = %v, want 2 replies, not 3 violations", got)
		}
	}
}

// Ground: contract - reasons belong directly under their method's bad response row.
func TestReplyCheckReportText(t *testing.T) {
	r := engine.Report{Methods: []engine.MethodReport{
		{Method: "pkg.S/One", Sent: 3, Failed: 2, BadResponse: engine.RefusalLatency{Count: 2},
			ExpectFailures: []engine.ExpectFailure{
				{Path: "id", Operator: "not_empty", Count: 2}, {Path: "status", Operator: "equal", Count: 1},
			}},
		{Method: "pkg.S/Two", Sent: 1, ExpectFailures: []engine.ExpectFailure{}},
	}}
	var out strings.Builder
	PrintReport(&out, "localhost:50051", RunReport{Report: r})
	lines := strings.Split(out.String(), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "  bad response") {
			continue
		}
		if len(lines) < i+3 || lines[i+1] != "  expect id not_empty 2" || lines[i+2] != "  expect status equal 1" ||
			strings.Count(out.String(), "\n  expect ") != 2 {
			t.Fatalf("misplaced or missing rule counts under bad response:\n%s", out.String())
		}
		return
	}
	t.Fatal("no bad response row")
}

// Ground: contract - when a check rejected content, do not misdiagnose the
// method as a broken compressor or missing extract. Other causes can coexist.
func TestReplyCheckReportInvalidDiagnosis(t *testing.T) {
	m := engine.MethodReport{Method: "pkg.S/One", Sent: 2, Failed: 2, BadResponse: engine.RefusalLatency{Count: 2},
		ExpectFailures: []engine.ExpectFailure{{Path: "id", Operator: "regex", Count: 1}}}
	got := invalidNote(&m, "")
	if !strings.Contains(got, "expect") || strings.Contains(got, "compressed") || strings.Contains(got, "every response failed a check") {
		t.Errorf("wrong diagnosis for a mixture of bad replies: %q", got)
	}
}

// Ground: contract - if decoding or extraction failed first, no expect rule
// failed. The OK status alone does not distinguish these cases.
func TestReplyCheckReportOKBeforeRules(t *testing.T) {
	m := engine.MethodReport{Method: "pkg.S/One", Sent: 2, Failed: 2, BadResponse: engine.RefusalLatency{Count: 2},
		ExpectFailures: []engine.ExpectFailure{},
		FailureCodes:   []engine.CodeCount{{Code: "OK", FromTarget: true, Count: 2}}}
	got := invalidNote(&m, "")
	if !strings.Contains(got, "OK") || !strings.Contains(got, "schema") || strings.Contains(got, "path leads to nothing") {
		t.Errorf("OK without rule failures: unjustified diagnosis: %q", got)
	}
	m.FailureCodes = []engine.CodeCount{{Code: "ResourceExhausted", Count: 2}}
	if got := invalidNote(&m, "12MiB"); !strings.Contains(got, "12MiB") {
		t.Errorf("configured checks hid a known size rejection: %q", got)
	}
}
