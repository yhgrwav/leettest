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
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

func onsetFixture(values ...time.Duration) BreakpointRun {
	p := breakpoint.Plan{From: 500, To: 500 + 100*(len(values)-1), Step: 100, Hold: 30 * time.Second, Settle: 5 * time.Second}
	run := BreakpointRun{Plan: p, Result: breakpoint.Result{Outcome: breakpoint.HeldThroughout}}
	for i, value := range values {
		rate := p.From + 100*i
		n := rate * 25
		q := metrics.Quantile{Defined: true, Exact: true, Low: value - 10, Value: value}
		r := engine.Report{Sent: n, Scheduled: n, Planned: p.Hold, SendingEnded: p.Hold, Duration: p.Hold + value, Warmup: p.Settle,
			Methods: []engine.MethodReport{{Sent: n, Latencies: n, P99: q, P50: q}}}
		run.Result.Steps = append(run.Result.Steps, breakpoint.Step{RPS: rate, Report: r, Kind: breakpoint.RateStep})
		run.Runs = append(run.Runs, RunReport{Report: r, ClockStep: time.Nanosecond, ClockStepBefore: time.Nanosecond})
	}
	return run
}

// Ground: contract — the profile has a known earliest sustained acceleration;
// a missing or invalid observation cannot be bridged to a later interval.
func TestSearchOnsetKnownProfile(t *testing.T) {
	ms := time.Millisecond
	for _, tc := range []struct {
		name, want string
		values     []time.Duration
		edit       func(*BreakpointRun)
	}{
		{"accelerating", "(600, 700] rps", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, nil},
		{"flat", "not determined", []time.Duration{20 * ms, 20 * ms, 20 * ms, 20 * ms}, nil},
		{"one spike", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 20 * ms}, nil},
		{"first transition already rises", "not determined", []time.Duration{20 * ms, 40 * ms, 80 * ms, 160 * ms}, nil},
		{"too few steps", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms}, nil},
		{"invalid search", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Outcome = breakpoint.Invalid }},
		{"stopped", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Outcome = breakpoint.Stopped }},
		{"missing clock", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Runs[2].ClockStep = 0 }},
		{"missing all CLI evidence", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Runs = nil }},
		{"underload", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Steps[1].Report.Sent-- }},
		{"error", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Steps[1].Report.Failed++ }},
		{"missing bucket bottom", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Steps[1].Report.Methods[0].P99.Low = 0 }},
		{"unknown upper bound", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Steps[2].Report.Methods[0].P99.Exact = false }},
		{"latency expansion overflow", "not determined", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Result.Steps[2].Report.Methods[0].P99.Value = math.MaxInt64 }},
		{"lost early measurement", "not determined", []time.Duration{20 * ms, 20 * ms, 20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) { r.Runs[1].ClockStep = 0 }},
		{"proportional", "not determined", []time.Duration{50 * ms, 60 * ms, 70 * ms, 80 * ms}, nil},
		{"ignore repeat and probe", "(600, 700] rps", []time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}, func(r *BreakpointRun) {
			r.Result.Steps = append(r.Result.Steps[:1], append([]breakpoint.Step{{RPS: 500, Kind: breakpoint.Repeat}, {RPS: 500, Kind: breakpoint.Probe}}, r.Result.Steps[1:]...)...)
			r.Runs = append(r.Runs[:1], append([]RunReport{{}, {}}, r.Runs[1:]...)...)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := onsetFixture(tc.values...)
			if tc.edit != nil {
				tc.edit(&r)
			}
			var out bytes.Buffer
			PrintBreakpoint(&out, r)
			line := ""
			for _, l := range strings.Split(out.String(), "\n") {
				if strings.Contains(l, "p99 growth onset:") {
					line = l
					break
				}
			}
			if !strings.Contains(line, tc.want) {
				t.Fatalf("onset line = %q, want %q", line, tc.want)
			}
			if tc.name == "accelerating" && !strings.Contains(line, "800 rps") {
				t.Fatalf("missing confirmation: %s", line)
			}
		})
	}
}

// Ground: boundary — equality belongs below the 10% margin; an interval
// crossing it is unknown. A large product must not overflow its integer.
func TestSearchOnsetTrendBoundary(t *testing.T) {
	a := onsetPoint{sent: 500, low: 100, high: 100}
	for _, tc := range []struct {
		b    onsetPoint
		want onsetTrend
	}{
		{onsetPoint{sent: 600, low: 132, high: 132}, onsetBelow},
		{onsetPoint{sent: 600, low: 133, high: 133}, onsetAbove},
		{onsetPoint{sent: 600, low: 132, high: 133}, onsetUncertain},
		{onsetPoint{sent: 600, low: 131, high: 132}, onsetBelow},
	} {
		if got := onsetTransition(a, tc.b); got != tc.want {
			t.Errorf("transition %v: got %v want %v", tc.b, got, tc.want)
		}
	}
	a = onsetPoint{sent: 100000, low: math.MaxInt64 / 4, high: math.MaxInt64 / 4}
	b := onsetPoint{sent: 120000, low: math.MaxInt64 / 2, high: math.MaxInt64 / 2}
	if got := onsetTransition(a, b); got != onsetAbove {
		t.Fatalf("overflow in comparison: %v", got)
	}
}

// Ground: contract — counts include neither a warm-up nor the drain;
// 9999 observations are not 10000. Recovery probes cannot repair a gap.
func TestSearchOnsetMeasuredEvidence(t *testing.T) {
	base := onsetFixture(20*time.Millisecond, 20*time.Millisecond, 40*time.Millisecond, 80*time.Millisecond)
	for i := range base.Result.Steps {
		step := &base.Result.Steps[i]
		r := &step.Report
		step.RPS = 400 + i*100
		r.Sent = step.RPS * 25
		r.Scheduled = r.Sent
		m := &r.Methods[0]
		m.Sent, m.Latencies = r.Sent, r.Sent
		r.WarmupSent = step.RPS * 5
		r.WarmupFailed = 10
		r.Duration = r.Planned + time.Second
	}
	base.Plan.From, base.Plan.To = 400, 700
	if line := English.onsetLine(base); !strings.Contains(line, "(500, 600] rps, confirmed at 700 rps") {
		t.Fatal(line)
	}
	base.Plan.Hold -= 2500 * time.Microsecond
	window := base.Plan.Hold - base.Plan.Settle
	for i := range base.Result.Steps {
		step := &base.Result.Steps[i]
		r := &step.Report
		r.Planned, r.SendingEnded = base.Plan.Hold, base.Plan.Hold
		r.Sent = int(time.Duration(step.RPS) * window / time.Second)
		r.Scheduled = r.Sent
		r.Methods[0].Sent, r.Methods[0].Latencies = r.Sent, r.Sent
	}
	if base.Result.Steps[0].Report.Sent != 9999 {
		t.Fatal("wrong fixture")
	}
	if line := English.onsetLine(base); !strings.Contains(line, "fewer than 10000") {
		t.Fatal(line)
	}
	if got := onsetRate(10001, 3*time.Second); got != "10001/3" {
		t.Fatalf("rounded measured rate: %v", got)
	}
}

// Ground: contract — a scenario's whole-iteration p99 is not an individual
// step p99. All iterations must complete, as well as all of their calls.
func TestSearchOnsetScenario(t *testing.T) {
	r := onsetFixture(20*time.Millisecond, 20*time.Millisecond, 40*time.Millisecond, 80*time.Millisecond)
	r.Scenario = "flow"
	for i := range r.Result.Steps {
		report := &r.Result.Steps[i].Report
		n := report.Sent
		head := &report.Methods[0]
		report.Scenarios = []engine.ScenarioReport{{Name: "flow", Iterations: n, Latencies: n, P99: head.P99, ByCategory: map[engine.Category]int{engine.CategorySuccess: n}}}
		head.Scenario, head.Step = "flow", 1
		head.P99 = metrics.Quantile{Defined: true, Exact: true, Low: time.Millisecond, Value: time.Millisecond}
		method := *head
		method.Step = 2
		report.Methods = append(report.Methods, method)
		report.Sent = n * 2
	}
	if line := English.onsetLine(r); !strings.Contains(line, "(600, 700] iterations/s, confirmed at 800 iterations/s") {
		t.Fatal(line)
	}
	r.Result.Steps[1].Report.Scenarios[0].ByCategory[engine.CategorySuccess]--
	if line := English.onsetLine(r); !strings.Contains(line, "not determined") {
		t.Fatal(line)
	}
}

// Ground: contract — ramp and settle are excluded, but a less precise
// scheduling mode does not by itself prove a generator limit. A real missing
// original rate or a generator-determined tail is disqualifying.
func TestSearchOnsetRunLimits(t *testing.T) {
	r := onsetFixture(20*time.Millisecond, 20*time.Millisecond, 40*time.Millisecond, 80*time.Millisecond)
	report := &r.Result.Steps[0].Report
	report.Warmup += 3 * time.Second
	report.Planned += 3 * time.Second
	report.SendingEnded += 3 * time.Second
	report.ScheduleNotExact = []string{"no_precise_sleep"}
	if line := English.onsetLine(r); !strings.Contains(line, "(600, 700] rps") {
		t.Fatal(line)
	}
	r.Result.Steps[1].RPS++
	if line := English.onsetLine(r); !strings.Contains(line, "missing step evidence") {
		t.Fatal(line)
	}
	r.Result.Steps[1].RPS--
	report = &r.Result.Steps[1].Report
	report.GeneratorTailCalls = 120
	report.GeneratorCauseCalls = 150
	report.Methods[0].P99WithoutClientWaits = metrics.Quantile{Value: time.Millisecond, Defined: true, Exact: true}
	if !report.GeneratorDecidedTail() {
		t.Fatal("fixture is not generator-limited")
	}
	if line := English.onsetLine(r); !strings.Contains(line, "limited or invalid") {
		t.Fatal(line)
	}
}
