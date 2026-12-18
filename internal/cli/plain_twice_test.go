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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/compare"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// One method as two plain calls (reviews/one-method-twice.md): the report
// tells the rows apart by the key "<method> (call <k>)" the engine hands out;
// the first plain call stays bare. The reports here are built by hand, as in
// scenario_rowkeys_test.go; what the engine counts is the engine's tests.

const (
	ptGet       = "/pay.v1.Wallet/GetBalance"
	ptGetSecond = ptGet + " (call 2)"
)

// ptRun is a run of two plain calls of one method: the first at 40/s, the
// second at 10/s, each with its own plan.
func ptRun() RunReport {
	plan := 10 * time.Second

	return RunReport{Report: engine.Report{
		Duration: plan, Planned: plan, Sent: 500, Scheduled: 500,
		Methods: []engine.MethodReport{
			{Method: ptGet, GRPCMethod: ptGet, Sent: 400, RPS: 40, RPSLow: 40, RPSHigh: 40, PlannedDuration: plan},
			{Method: ptGetSecond, GRPCMethod: ptGet, Sent: 100, RPS: 10, RPSLow: 10, RPSHigh: 10, PlannedDuration: plan},
		},
	}}
}

// Ground: contract — assertion 2: methods[].method is the row key, the first
// plain call bare and the next "(call 2)", grpc_method the same path for both,
// scenario and step null for both; each row keeps its own numbers. The text
// prints both rows, each with its own plan line.
func TestReport_TwoPlainCallsAreTwoRowsWithTheirOwnNumbers(t *testing.T) {
	run := ptRun()

	rows := rkMethodRows(t, run)
	if len(rows) != 2 {
		t.Fatalf("len(methods) = %d, want 2", len(rows))
	}
	for i, w := range []struct {
		key  string
		sent float64
		rps  float64
	}{
		{ptGet, 400, 40},
		{ptGetSecond, 100, 10},
	} {
		row := rows[i]
		if row["method"] != w.key {
			t.Errorf("methods[%d].method = %v, want the key %q", i, row["method"], w.key)
		}
		if row["grpc_method"] != ptGet {
			t.Errorf("methods[%d].grpc_method = %v, want %q", i, row["grpc_method"], ptGet)
		}
		if row["scenario"] != nil || row["step"] != nil {
			t.Errorf("methods[%d] (a plain call): scenario %v, step %v, want null and null", i, row["scenario"], row["step"])
		}
		if row["sent"] != w.sent || row["rps"] != w.rps {
			t.Errorf("methods[%d]: sent %v, rps %v, want %v and %v: the row keeps its own numbers", i, row["sent"], row["rps"], w.sent, w.rps)
		}
	}

	text := strings.Join(echoLines(run), "\n")
	// The bare name stands in both rows' lines (the second key carries it as
	// its prefix): a first row renamed to "(call 1)" would leave one.
	if n := strings.Count(text, strings.TrimPrefix(ptGet, "/")); n != 2 {
		t.Errorf("the bare method is printed %d times, want 2 (one per row):\n%s", n, text)
	}
	if n := strings.Count(text, strings.TrimPrefix(ptGetSecond, "/")); n != 1 {
		t.Errorf("the key %q is printed %d times, want 1:\n%s", ptGetSecond, n, text)
	}
	if got := strings.Count(text, "plan: "); got != 2 {
		t.Errorf("%d plan lines, want 2 (one per plain call):\n%s", got, text)
	}
}

// Ground: contract — assertion 3: an old report with the bare method only
// loads and compares unchanged: the bare row pairs with the bare row, the
// "(call 2)" row is a new row, not merged into it. With both keys on both
// sides each pair is judged on its own numbers.
func TestCompareRuns_APlainDuplicatePairsTheBareRow(t *testing.T) {
	base, nw := crBase(), crNew()
	base.methods = []crMethod{crCall("pkg.Svc/Get", crExact(crMillis(100)), 10)}
	nw.methods = []crMethod{
		crCall("pkg.Svc/Get", crExact(crMillis(100)), 10),
		crCall("pkg.Svc/Get (call 2)", crExact(crMillis(900)), 10),
	}

	out, got := crCompare(t, base, nw, "", "")

	want := []string{"differs: methods: pkg.Svc/Get -> pkg.Svc/Get, pkg.Svc/Get (call 2)"}
	if diffs := crDiffs(out); !slices.Equal(diffs, want) {
		t.Errorf("difference lines %q, want %q\n%s", diffs, want, out)
	}
	crWantResult(t, got, Comparison{})
	// The bare row's numbers are the bare row's, not the duplicate's.
	if line := crLine(t, out, "pkg.Svc/Get: p99"); !strings.Contains(line, "100ms -> 100ms") {
		t.Errorf("the bare row paired with the wrong numbers: %q", line)
	}

	// Both sides have the two keys: each row is judged against its own pair.
	base.methods = append(base.methods, crCall("pkg.Svc/Get (call 2)", crExact(crMillis(100)), 10))

	out, got = crCompare(t, base, nw, "20%", "")

	crWantResult(t, got, Comparison{Comparable: true, Judged: true, Verdict: compare.Fail})
	if line := crLine(t, out, "pkg.Svc/Get: p99"); !strings.Contains(line, "100ms -> 100ms") || !strings.Contains(line, "pass") {
		t.Errorf("the bare row's check: %q, want its own unchanged p99, pass", line)
	}
	if line := crLine(t, out, "pkg.Svc/Get (call 2): p99"); !strings.Contains(line, "100ms -> 900ms") || !strings.Contains(line, "FAIL") {
		t.Errorf("the (call 2) row's check: %q, want its own risen p99, FAIL", line)
	}
}

// Ground: contract — edge: the descriptor check is per gRPC method: two plain
// calls of one method are named once in unchecked[], not once per call.
func TestAttachMethods_UncheckedNamesAPlainDuplicateOnce(t *testing.T) {
	cfg := &config.MasterConfig{Load: config.Load{Calls: []config.Call{
		{Method: wsSecond, RPS: 20, Duration: 10 * time.Second, Timeout: time.Second},
		{Method: wsSecond, RPS: 5, Duration: 10 * time.Second, Timeout: time.Second},
	}}}
	calls, err := CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}

	unchecked, _, err := AttachMethods(t.Context(), &fakeResolver{err: descriptor.ErrReflectionUnsupported}, cfg, calls)
	if err != nil {
		t.Fatalf("AttachMethods() = %v, want no error", err)
	}
	if len(unchecked) != 1 || unchecked[0].Method != wsSecond {
		t.Errorf("unchecked = %v, want one entry for %s", unchecked, wsSecond)
	}
}
