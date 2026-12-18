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

package engine

import (
	"testing"
	"time"
)

// iterStats records iteration results into a two-step scenario "flow" and
// returns the stats, so a test can read either the report or the tally's
// snapshot. The steps are declared but never sent: an iteration result is
// filed under the scenario, not as a call.
func iterStats(t *testing.T, results []Result, start time.Time, warmup time.Duration) *Stats {
	t.Helper()

	s := NewStats()
	s.setScenario("flow", []string{"a/One", "a/Two"})
	s.Start(start, warmup)

	end := start
	for i := range results {
		s.Record(results[i])
		end = maxTime(end, results[i].DoneAt)
	}
	s.EndSending(end)
	s.Finish(end)

	return s
}

// iterSuccess is a measured iteration of latency d ending at the last step.
func iterSuccess(tick time.Time, d time.Duration) Result {
	return Result{
		Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
		Deadline: tick.Add(300 * time.Millisecond),
		Outcome:  Outcome{Category: CategorySuccess, SentAt: tick, DoneAt: tick.Add(d)},
	}
}

// Ground: contract — a report number: an iteration whose later step never went out lasted at
// least until that step gave up, so it is a lower bound in the scenario latency, not a hole.
// 98 fast iterations must not print an exact p99 while 2 ran to 120ms (audit F2).
func TestIterationLatency_ANotSentLaterStepIsALowerBound(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond

	var results []Result
	for i := range 98 {
		results = append(results, iterSuccess(start.Add(time.Duration(i)*ms), 30*ms))
	}
	for i := 98; i < 100; i++ {
		tick := start.Add(time.Duration(i) * ms)
		results = append(results, Result{
			Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
			Deadline: tick.Add(120 * ms),
			Outcome: Outcome{
				Category: CategoryTimeout, NotSent: true, NotSentOn: BlockedOnStream,
				SentAt: tick, DoneAt: tick.Add(120 * ms),
			},
		})
	}

	sc := scenarioOf(t, iterStats(t, results, start, 0).Report(), "flow")
	if sc.Latencies != 100 || sc.Censored != 2 {
		t.Errorf("observations %d, censored %d; want 100 and 2: the two not-sent iterations are lower bounds", sc.Latencies, sc.Censored)
	}
	if !sc.P99.Defined || sc.P99.Exact {
		t.Errorf("p99 %+v; want a defined lower bound, not exact", sc.P99)
	}
	if sc.P99.Floor() < 120*ms {
		t.Errorf("p99 floor %v; want at least the 120ms the two iterations ran to", sc.P99.Floor())
	}
}

// Ground: contract — the inverse: an iteration whose FIRST step never went out tells nothing of
// the target (it never went out), so it stays out of the latency. Guards the step>0 boundary.
func TestIterationLatency_ANotSentFirstStepIsNotTimed(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond

	var results []Result
	for i := range 98 {
		results = append(results, iterSuccess(start.Add(time.Duration(i)*ms), 30*ms))
	}
	for i := 98; i < 100; i++ {
		tick := start.Add(time.Duration(i) * ms)
		results = append(results, Result{
			Method: "flow", Iteration: true, IterationStep: 0, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
			Deadline: tick.Add(120 * ms),
			Outcome: Outcome{
				Category: CategoryTimeout, NotSent: true, NotSentOn: BlockedOnConnection,
				SentAt: tick, DoneAt: tick.Add(120 * ms),
			},
		})
	}

	sc := scenarioOf(t, iterStats(t, results, start, 0).Report(), "flow")
	if sc.Latencies != 98 || sc.Censored != 0 {
		t.Errorf("observations %d, censored %d; want 98 and 0: a not-sent first step is not timed", sc.Latencies, sc.Censored)
	}
}

// Ground: contract — the bound of a not-sent later step is clamped to the moment it gave up, as
// an abort's is: a connection error before the deadline must not claim the whole budget. A
// single censored observation, read from the tally's snapshot (p99 needs 100).
func TestIterationLatency_ANotSentLaterStepIsClampedToItsEnd(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond
	tick := start

	results := []Result{{
		Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
		Deadline: tick.Add(120 * ms),
		Outcome: Outcome{
			Category: CategoryUnreachable, NotSent: true, NotSentOn: BlockedOnConnection,
			SentAt: tick, DoneAt: tick.Add(25 * ms),
		},
	}}

	snap := iterStats(t, results, start, 0).scenarios["flow"].latency.Snapshot()
	if snap.Count() != 1 || snap.CensoredCount() != 1 {
		t.Fatalf("observations %d, censored %d; want 1 and 1", snap.Count(), snap.CensoredCount())
	}
	if n := snap.CountAtOrAbove(120 * ms); n != 0 {
		t.Errorf("%d observations at or above the 120ms budget; want 0: the bound is the 25ms end, not the budget", n)
	}
	if n := snap.CountAtOrAbove(25 * ms); n != 1 {
		t.Errorf("%d observations at or above 25ms; want 1: the bound is the moment the step gave up", n)
	}
	if n := snap.CountAtOrAbove(26 * ms); n != 0 {
		t.Errorf("%d observations at or above 26ms; want 0: the bound is the 25ms end, not the end plus a margin", n)
	}
}

// Ground: contract — an early DEADLINE_EXCEEDED from the target on the last step is the target's
// own answer at a known moment: measured, not a bound, by the same rule as a call (#501). The
// budget is the last step's own (SentAt tick+20ms, deadline tick+1020ms), the answer at tick+70ms.
func TestIterationLatency_AnEarlyDeadlineAnswerIsMeasured(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond

	var results []Result
	for i := range 98 {
		results = append(results, iterSuccess(start.Add(time.Duration(i)*ms), 30*ms))
	}
	for i := 98; i < 100; i++ {
		tick := start.Add(time.Duration(i) * ms)
		results = append(results, Result{
			Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
			Deadline: tick.Add(1020 * ms),
			Outcome: Outcome{
				Category: CategoryTimeout, CodeFromTarget: true, Code: "DeadlineExceeded",
				SentAt: tick.Add(20 * ms), DoneAt: tick.Add(70 * ms),
			},
		})
	}

	sc := scenarioOf(t, iterStats(t, results, start, 0).Report(), "flow")
	if sc.Latencies != 100 || sc.Censored != 0 {
		t.Errorf("observations %d, censored %d; want 100 and 0: the early answers are measured", sc.Latencies, sc.Censored)
	}
	if !sc.P99.Defined || !sc.P99.Exact {
		t.Errorf("p99 %+v; want defined and exact", sc.P99)
	}
	if sc.P99.Floor() > 70*ms {
		t.Errorf("p99 floor %v; want at most the 70ms the early answers took", sc.P99.Floor())
	}
}

// Ground: contract — the inverse of the early answer: a DEADLINE_EXCEEDED at or after 90% of the
// last step's budget is the target's copy of our deadline, still a lower bound at the deadline.
func TestIterationLatency_ALateDeadlineAnswerStaysABound(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond

	var results []Result
	for i := range 98 {
		results = append(results, iterSuccess(start.Add(time.Duration(i)*ms), 30*ms))
	}
	for i := 98; i < 100; i++ {
		tick := start.Add(time.Duration(i) * ms)
		results = append(results, Result{
			Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
			Deadline: tick.Add(1020 * ms),
			Outcome: Outcome{
				Category: CategoryTimeout, CodeFromTarget: true, Code: "DeadlineExceeded",
				SentAt: tick.Add(20 * ms), DoneAt: tick.Add(1010 * ms),
			},
		})
	}

	sc := scenarioOf(t, iterStats(t, results, start, 0).Report(), "flow")
	if sc.Latencies != 100 || sc.Censored != 2 {
		t.Errorf("observations %d, censored %d; want 100 and 2: the late answers are bounds", sc.Latencies, sc.Censored)
	}
	if !sc.P99.Defined || sc.P99.Exact {
		t.Errorf("p99 %+v; want a defined lower bound, not exact", sc.P99)
	}
	if sc.P99.Floor() < 1020*ms {
		t.Errorf("p99 floor %v; want at least the 1020ms deadline", sc.P99.Floor())
	}
}

// Ground: contract — a not-sent later step with no deadline is bounded by its own end:
// CensorThreshold already returns the latency when the deadline is zero.
func TestIterationLatency_ANotSentLaterStepWithNoDeadlineIsBoundedByItsEnd(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond
	tick := start

	results := []Result{{
		Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
		Outcome: Outcome{
			Category: CategoryTimeout, NotSent: true, NotSentOn: BlockedOnStream,
			SentAt: tick, DoneAt: tick.Add(40 * ms),
		},
	}}

	snap := iterStats(t, results, start, 0).scenarios["flow"].latency.Snapshot()
	if snap.Count() != 1 || snap.CensoredCount() != 1 {
		t.Fatalf("observations %d, censored %d; want 1 and 1", snap.Count(), snap.CensoredCount())
	}
	if n := snap.CountAtOrAbove(40 * ms); n != 1 {
		t.Errorf("%d observations at or above 40ms; want 1: the bound is the 40ms end", n)
	}
	if n := snap.CountAtOrAbove(41 * ms); n != 0 {
		t.Errorf("%d observations at or above 41ms; want 0: the bound is the 40ms end, not the end plus a margin", n)
	}
}

// Ground: contract — a warm-up iteration is out of the measured numbers entirely, a not-sent
// later step included: nothing is recorded, neither latency nor counters.
func TestIterationLatency_AWarmUpIterationRecordsNothing(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond
	tick := start.Add(500 * ms) // inside the 1s warm-up

	results := []Result{{
		Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
		Deadline: tick.Add(120 * ms),
		Outcome: Outcome{
			Category: CategoryTimeout, NotSent: true, NotSentOn: BlockedOnStream,
			SentAt: tick, DoneAt: tick.Add(120 * ms),
		},
	}}

	sc := scenarioOf(t, iterStats(t, results, start, time.Second).Report(), "flow")
	if sc.Iterations != 0 || sc.Latencies != 0 || sc.Censored != 0 {
		t.Errorf("iterations %d, observations %d, censored %d; want 0, 0, 0: the warm-up is out", sc.Iterations, sc.Latencies, sc.Censored)
	}
}

// Ground: contract — the counters do not move with the latency rule: iterations, the category
// split and the per-step reached/not-sent stay what the doc's formula gives.
func TestIterationLatency_TheCountersDoNotMove(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond

	var results []Result
	for i := range 98 {
		results = append(results, iterSuccess(start.Add(time.Duration(i)*ms), 30*ms))
	}
	for i := 98; i < 100; i++ {
		tick := start.Add(time.Duration(i) * ms)
		results = append(results, Result{
			Method: "flow", Iteration: true, IterationStep: 1, ScheduledAt: tick, BegunAt: tick, IterationTick: tick,
			Deadline: tick.Add(120 * ms),
			Outcome: Outcome{
				Category: CategoryTimeout, NotSent: true, NotSentOn: BlockedOnStream,
				SentAt: tick, DoneAt: tick.Add(120 * ms),
			},
		})
	}

	sc := scenarioOf(t, iterStats(t, results, start, 0).Report(), "flow")
	if sc.Iterations != 100 || sc.ByCategory[CategoryTimeout] != 2 || sc.ByCategory[CategorySuccess] != 98 {
		t.Errorf("iterations %d, by category %v; want 100, 2 timed out, 98 success", sc.Iterations, sc.ByCategory)
	}
	wantSteps(t, sc.Steps, [][5]int{{100, 0, 0, 0, 0}, {100, 0, 0, 2, 0}})
}

// Ground: contract — the iteration result carries the LAST step's send, not step 1's: the early
// answer rule budgets from the step that ended the iteration, as iterationResult's own doc says.
func TestIterationResult_CarriesTheLastStepsSend(t *testing.T) {
	tick := time.Now()
	ms := time.Millisecond

	first := Request{ScheduledAt: tick, scenario: &Call{Method: "a/One", Scenario: "flow"}}
	one := Result{
		Method: "a/One", ScheduledAt: tick, BegunAt: tick,
		Outcome: Outcome{Category: CategorySuccess, SentAt: tick, DoneAt: tick.Add(20 * ms)},
	}
	last := Result{
		Method: "a/Two", ScheduledAt: tick.Add(20 * ms), Deadline: tick.Add(1020 * ms),
		Outcome: Outcome{
			Category: CategoryTimeout, CodeFromTarget: true,
			SentAt: tick.Add(20 * ms), DoneAt: tick.Add(70 * ms),
		},
	}

	got := iterationResult(first, one, last, 1)
	if !got.SentAt.Equal(last.SentAt) {
		t.Errorf("iteration SentAt %v after the tick; want the last step's %v, not step 1's %v",
			got.SentAt.Sub(tick), last.SentAt.Sub(tick), one.SentAt.Sub(tick))
	}
	if !got.answeredEarly() {
		t.Error("iteration answeredEarly = false; want true: the last step's own budget decides")
	}
}

// Ground: contract — early is budgeted from the LAST step's send, not the tick, at the report
// level: step 2 went out at tick+990ms with its own 1s budget and the target's DEADLINE_EXCEEDED
// at tick+1840ms is 85% of that budget (early), but 92.5% from the tick (late if budgeted from
// step 1). The iteration is measured at 1840ms, not censored at the 1990ms deadline.
func TestIterationLatency_EarlyIsBudgetedFromTheLastStepsSendNotTheTick(t *testing.T) {
	start := time.Now()
	ms := time.Millisecond
	tick := start

	first := Request{ScheduledAt: tick, scenario: &Call{Method: "a/One", Scenario: "flow"}}
	one := Result{
		Method: "a/One", ScheduledAt: tick, BegunAt: tick, Deadline: tick.Add(time.Second),
		Outcome: Outcome{Category: CategorySuccess, SentAt: tick, DoneAt: tick.Add(990 * ms)},
	}
	last := Result{
		Method: "a/Two", ScheduledAt: tick.Add(990 * ms), Deadline: tick.Add(1990 * ms),
		Outcome: Outcome{
			Category: CategoryTimeout, CodeFromTarget: true, Code: "DeadlineExceeded",
			SentAt: tick.Add(990 * ms), DoneAt: tick.Add(1840 * ms),
		},
	}

	stats := iterStats(t, []Result{iterationResult(first, one, last, 1)}, start, 0)
	sc := scenarioOf(t, stats.Report(), "flow")
	if sc.Latencies != 1 || sc.Censored != 0 {
		t.Errorf("observations %d, censored %d; want 1 and 0: the early answer is measured from the last step's send", sc.Latencies, sc.Censored)
	}
	// One observation carries no p99; the budgeting shows on p50, which the
	// sample does support: exact, and never past the iteration's own end.
	if !sc.P50.Defined || !sc.P50.Exact {
		t.Errorf("p50 %+v; want defined and exact", sc.P50)
	}
	if sc.P50.Floor() > 1840*ms {
		t.Errorf("p50 floor %v; want at most the 1840ms the iteration took", sc.P50.Floor())
	}
	if n := stats.scenarios["flow"].latency.Snapshot().CountAtOrAbove(1990 * ms); n != 0 {
		t.Errorf("%d observations at or above the 1990ms deadline; want 0: measured, not a bound at the deadline", n)
	}
}
