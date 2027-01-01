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
	"context"
	"errors"
	"math"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

func holdRecovery(rate int, d time.Duration) Stage {
	return Stage{StartRPS: rate, TargetRPS: rate, Duration: d}
}

// Ground: written percentage is exact, can exceed 100% as a growth allowance,
// and no missing or exponent/negative percent is guessed.
func TestRecoveryTolerance(t *testing.T) {
	for _, tc := range []struct {
		text  string
		want  int64
		valid bool
	}{
		{"0%", 0, true}, {"25%", 25000, true}, {"1.125%", 1125, true}, {"999999.999%", 999999999, true},
		{"25", 0, false}, {"-1%", 0, false}, {"NaN%", 0, false}, {"1e3%", 0, false}, {"0.0001%", 0, false}, {"1000000%", 0, false}, {" 1%", 0, false}, {"", 0, false},
	} {
		got, err := ParseRecoveryTolerance(tc.text)
		if (err == nil) != tc.valid || tc.valid && got != tc.want {
			t.Errorf("%q: got %d,%v; want %d valid=%t", tc.text, got, err, tc.want, tc.valid)
		}
	}
}

// Ground: select actual adjacent positive holds by one-based spike index;
// no adaptation of requested W or allocation beyond sixty post windows.
func TestRecoveryPlanValidation(t *testing.T) {
	base := []Stage{holdRecovery(10, time.Second), holdRecovery(20, time.Second), holdRecovery(10, 60*time.Second)}
	for _, tc := range []struct {
		name   string
		stages []Stage
		spike  int
		width  time.Duration
		valid  bool
	}{
		{"sixty", base, 2, time.Second, true},
		{"sixty-one", []Stage{base[0], base[1], holdRecovery(10, 61*time.Second)}, 2, time.Second, false},
		{"no adjacent", base, 1, time.Second, false}, {"last", base, 3, time.Second, false}, {"far index", base, math.MaxInt, time.Second, false},
		{"zero", base, 2, 0, false}, {"sub-microsecond", base, 2, 999 * time.Nanosecond, false},
		{"wrong rate", []Stage{base[0], base[1], holdRecovery(11, time.Second)}, 2, time.Second, false},
		{"not a spike", []Stage{base[0], holdRecovery(10, time.Second), base[2]}, 2, time.Second, false},
		{"ramp", []Stage{base[0], {StartRPS: 20, TargetRPS: 10, Duration: time.Second}, base[2]}, 2, time.Second, false},
		{"overflow", []Stage{holdRecovery(1, time.Duration(math.MaxInt64)), base[1], base[2]}, 2, time.Second, false},
		{"short baseline/post", []Stage{base[0], base[1], holdRecovery(10, time.Second)}, 2, 2 * time.Second, true},
	} {
		if err := CheckRecoveryPlan(tc.stages, tc.spike, tc.width); (err == nil) != tc.valid {
			t.Errorf("%s: valid=%t, err=%v", tc.name, tc.valid, err)
		}
	}
}

var recoveryOrigin = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func recoveryResult(method string, offset, latency time.Duration, cat Category) Result {
	scheduled := recoveryOrigin.Add(offset)
	return Result{Method: method, ScheduledAt: scheduled, BegunAt: scheduled,
		Outcome: Outcome{Category: cat, SentAt: scheduled, DoneAt: scheduled.Add(latency)}}
}

// Ground: ticks reset at each K60 stage, and baseline windows end exactly at
// the spike start even when the baseline prefix or rate doesn't divide W.
func TestRecoveryLedgerWindowPlacement(t *testing.T) {
	stages := []Stage{holdRecovery(2, 500*time.Millisecond), holdRecovery(3, 900*time.Millisecond), holdRecovery(5, 500*time.Millisecond), holdRecovery(3, 600*time.Millisecond)}
	opts := RecoveryOptions{CallIndex: 1, SpikeStage: 3, Window: 250 * time.Millisecond, TolerancePercent: "25%"}
	l := newRecoveryLedger(opts, Call{Method: "m", Stages: stages}, time.Second)
	for _, offset := range []time.Duration{500 * time.Millisecond, 833333333, 1166666666, 1400 * time.Millisecond, 1600 * time.Millisecond, 1800 * time.Millisecond, 1900 * time.Millisecond, 2233333333} {
		// The large latency crosses window/stage boundaries; the tick stays.
		l.offer(recoveryResult("m", offset, time.Second, CategorySuccess), recoveryOrigin)
	}
	l.offer(recoveryResult("other", 833333333, time.Millisecond, CategorySuccess), recoveryOrigin)
	l.finish(false, false)
	e := l.evidence()
	if !e.Terminal || e.Fatal || e.SpikeStart != 1400*time.Millisecond || e.SpikeEnd != 1900*time.Millisecond || e.PostTail != 100*time.Millisecond || e.SpikePlanned != 3 || e.SpikeSent != 3 {
		t.Fatalf("incorrect spike/window plan: %+v", e)
	}
	if len(e.Windows) != 5 {
		t.Fatalf("got %d windows, want 5", len(e.Windows))
	}
	for i, planned := range []int{1, 0, 1, 1, 1} {
		w := e.Windows[i]
		if w.Planned != planned || w.Sent != planned || w.Samples != planned {
			t.Errorf("window %d: planned/sent/samples %+v, want %d", i, w, planned)
		}
	}
	if e.Windows[0].Start != 650*time.Millisecond || e.Windows[3].Start != 1900*time.Millisecond {
		t.Fatal("windows shifted from their exact K60 boundaries")
	}
}

func recoveryQ(low, value time.Duration) metrics.Quantile {
	return metrics.Quantile{Low: low, Value: value, Defined: true, Exact: true}
}
func recoveryEvidenceFixture() Report {
	e := &RecoveryEvidence{Options: RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: 10 * time.Second, TolerancePercent: "25%"}, ToleranceMilliPercent: 25000,
		Method: "m", SpikeStart: 30 * time.Second, SpikeEnd: 40 * time.Second, PostEnd: 80 * time.Second, SpikePlanned: 2000, SpikeSeen: 2000, SpikeSent: 2000,
		BaselineSamples: 3000, BaselineP50: recoveryQ(20*time.Millisecond, 20*time.Millisecond), BaselineP99: recoveryQ(20*time.Millisecond, 20*time.Millisecond), Terminal: true}
	for _, phase := range []string{"baseline", "post"} {
		n, first := 3, time.Duration(0)
		if phase == "post" {
			n, first = 4, e.SpikeEnd
		}
		for i := range n {
			latency := 20 * time.Millisecond
			if phase == "post" && i < 2 {
				latency = 80 * time.Millisecond
			}
			q := recoveryQ(latency, latency)
			e.Windows = append(e.Windows, RecoveryWindowEvidence{Phase: phase, Index: i + 1, Start: first + time.Duration(i)*10*time.Second, Width: 10 * time.Second,
				Planned: 1000, Seen: 1000, Sent: 1000, Samples: 1000, P50: q, P99: q})
		}
	}
	return Report{Recovery: e, Planned: 80 * time.Second, SendingEnded: 80 * time.Second}
}
func evalRecoveryFixture(r Report) *RecoveryAnalysis {
	return EvaluateRecovery(r, time.Nanosecond, time.Nanosecond, false, false)
}

// Ground: recovery requires two consecutive proven windows, and exact
// widened bucket arithmetic must not decide overlapping threshold intervals.
func TestRecoveryDecision(t *testing.T) {
	r := recoveryEvidenceFixture()
	got := evalRecoveryFixture(r)
	if got == nil || got.Status != "confirmed" || got.Reason != "confirmed_within_tolerance" || got.Confirmation == nil || *got.Confirmation != 40*time.Second {
		t.Fatalf("want 40s confirmation, got %+v", got)
	}
	for _, tc := range []struct {
		name, reason, status string
		edit                 func(*Report)
		confirm              time.Duration
	}{
		{"first two within", "first_two_within", "confirmed", func(r *Report) {
			for i := 3; i < 5; i++ {
				r.Recovery.Windows[i].P99 = recoveryQ(20*time.Millisecond, 20*time.Millisecond)
			}
		}, 20 * time.Second},
		{"alternating", "no_confirmed_pair", "not_confirmed", func(r *Report) {
			r.Recovery.Windows[3].P99 = recoveryQ(20*time.Millisecond, 20*time.Millisecond)
			r.Recovery.Windows[5].P99 = recoveryQ(80*time.Millisecond, 80*time.Millisecond)
		}, 0},
		{"gap before later pair", "post_incomplete", "insufficient_data", func(r *Report) { w := &r.Recovery.Windows[3]; w.Seen, w.Sent, w.Samples = 999, 999, 999 }, 0},
		{"uncertain before later pair", "threshold_uncertain", "insufficient_data", func(r *Report) { r.Recovery.Windows[3].P99 = recoveryQ(25*time.Millisecond, 25*time.Millisecond) }, 0},
		{"999 successful", "baseline_insufficient_samples", "insufficient_data", func(r *Report) {
			w := &r.Recovery.Windows[0]
			w.Planned, w.Seen, w.Sent, w.Samples = 999, 999, 999, 999
			r.Recovery.BaselineSamples = 2999
		}, 0},
		{"spike not sent", "spike_incomplete", "insufficient_data", func(r *Report) { r.Recovery.SpikeSent-- }, 0},
		{"spike response failures still qualify", "confirmed_within_tolerance", "confirmed", func(r *Report) { r.Recovery.SpikeFailed = 25 }, 40 * time.Second},
		{"stop before confirm", "post_incomplete", "insufficient_data", func(r *Report) { r.Incomplete = true; r.SendingEnded = 79 * time.Second }, 0},
		{"stop after confirm", "first_two_within", "confirmed", func(r *Report) {
			r.Incomplete = true
			r.SendingEnded = 60 * time.Second
			for i := 3; i < 5; i++ {
				r.Recovery.Windows[i].P99 = recoveryQ(20*time.Millisecond, 20*time.Millisecond)
			}
		}, 20 * time.Second},
		{"fatal", "invalid_run", "insufficient_data", func(r *Report) { r.Recovery.Fatal = true }, 0},
		{"not terminal", "invalid_run", "insufficient_data", func(r *Report) { r.Recovery.Terminal = false }, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recoveryEvidenceFixture()
			tc.edit(&r)
			g := evalRecoveryFixture(r)
			if g == nil || g.Status != tc.status || g.Reason != tc.reason {
				t.Fatalf("got %+v, want %s/%s", g, tc.status, tc.reason)
			}
			if tc.status == "confirmed" {
				if g.Confirmation == nil || *g.Confirmation != tc.confirm {
					t.Fatal("incorrect confirmation")
				}
			} else if g.Confirmation != nil {
				t.Fatal("invented confirmation time")
			}
		})
	}
	for _, tc := range []struct {
		name   string
		domain string
		d      int64
		b, p   metrics.Quantile
		want   string
	}{
		{"inclusive lower allowance", "25%", 25000, recoveryQ(101, 109), recoveryQ(120, 124), "within"},
		{"overlaps", "25%", 25000, recoveryQ(101, 109), recoveryQ(125, 130), "uncertain"},
		{"strict above", "25%", 25000, recoveryQ(101, 109), recoveryQ(139, 140), "above"},
		{"zero same bucket", "0%", 0, recoveryQ(101, 109), recoveryQ(101, 109), "uncertain"},
		{"equal at baseline upper bound", "0%", 0, recoveryQ(101, 109), recoveryQ(111, 120), "uncertain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recoveryEvidenceFixture()
			r.Recovery.ToleranceMilliPercent = tc.d
			r.Recovery.Options.TolerancePercent = tc.domain
			r.Recovery.BaselineP99 = tc.b
			r.Recovery.Windows[3].P99 = tc.p
			g := evalRecoveryFixture(r)
			if g == nil || len(g.Windows) != 7 || g.Windows[3].Relation != tc.want {
				t.Fatalf("want %s, got %+v", tc.want, g)
			}
		})
	}
	for _, tc := range []struct {
		before, after    time.Duration
		clockBad, runBad bool
		want             string
	}{
		{1, 0, false, false, "clock_unreliable"}, {0, 1, false, false, "clock_unreliable"}, {1, 1, true, false, "clock_unreliable"}, {1, 1, false, true, "invalid_run"},
	} {
		g := EvaluateRecovery(recoveryEvidenceFixture(), tc.before, tc.after, tc.clockBad, tc.runBad)
		if g == nil || g.Reason != tc.want || g.Status != "insufficient_data" || g.Confirmation != nil {
			t.Fatalf("invalidity guard: %+v want %s", g, tc.want)
		}
	}
	if g := evalRecoveryFixture(Report{}); g != nil {
		t.Fatal("disabled report emitted")
	}
}

// Ground: B is a percentile of combined underlying observations, not the
// mean of p99s, and target errors during a fully sent spike are allowed.
func TestRecoveryBaselineMerge(t *testing.T) {
	opts := RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: time.Second, TolerancePercent: "25%"}
	call := Call{Method: "m", Stages: []Stage{holdRecovery(1000, 3*time.Second), holdRecovery(2000, time.Second), holdRecovery(1000, 2*time.Second)}}
	l := newRecoveryLedger(opts, call, time.Second)
	for i := range 3000 {
		latency := time.Millisecond
		if i >= 2950 {
			latency = 10 * time.Millisecond
		}
		l.offer(recoveryResult("m", time.Duration(i)*time.Millisecond, latency, CategorySuccess), recoveryOrigin)
	}
	for i := range 2000 {
		c := CategorySuccess
		if i == 0 {
			c = CategoryBadResponse
		}
		l.offer(recoveryResult("m", 3*time.Second+time.Duration(i)*500*time.Microsecond, time.Millisecond, c), recoveryOrigin)
	}
	for i := range 2000 {
		l.offer(recoveryResult("m", 4*time.Second+time.Duration(i)*time.Millisecond, time.Millisecond, CategorySuccess), recoveryOrigin)
	}
	l.finish(false, false)
	e := l.evidence()
	if e.BaselineSamples != 3000 || !e.BaselineP99.Defined || e.BaselineP99.Low < 9*time.Millisecond || e.SpikeFailed != 1 || e.SpikeSent != 2000 {
		t.Fatalf("merge or spike counts incorrect: %+v", e)
	}
	g := evalRecoveryFixture(Report{Recovery: e, Planned: 6 * time.Second, SendingEnded: 6 * time.Second})
	if g == nil || g.Confirmation == nil || *g.Confirmation != 2*time.Second || g.Reason != "first_two_within" {
		t.Fatalf("expected 2s on merged evidence: %+v", g)
	}
}

func TestRecoveryLedgerConcurrentEvidence(t *testing.T) {
	opts := RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: time.Second, TolerancePercent: "25%"}
	call := Call{Method: "m", Stages: []Stage{holdRecovery(1000, 3*time.Second), holdRecovery(2000, time.Second), holdRecovery(1000, time.Second)}}
	l := newRecoveryLedger(opts, call, time.Second)
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 1000 {
			l.offer(recoveryResult("m", time.Duration(i)*time.Millisecond, time.Millisecond, CategorySuccess), recoveryOrigin)
		}
	})
	for range 10 {
		_ = l.evidence()
	}
	wg.Wait()
	l.finish(false, false)
	e := l.evidence()
	if len(e.Windows) != 4 || e.Windows[0].Samples != 1000 {
		t.Fatal("concurrent evidence lost observations")
	}
}

// Ground: the optional collector integrates without changing ordinary counts
// or selecting a different work path for the feature-off run.
func TestRecoveryEngineSelection(t *testing.T) {
	call := Call{Method: "m", Profile: true, Timeout: time.Second, Stages: []Stage{holdRecovery(1, 10*time.Millisecond), holdRecovery(2, 10*time.Millisecond), holdRecovery(1, 10*time.Millisecond)}}
	for _, sampled := range []bool{false, true} {
		for _, enabled := range []bool{false, true} {
			opts := Options{Calls: []Call{call}, Sender: slowFixtureSender{}, MaxInFlight: 8, SlowestCalls: sampled}
			if enabled {
				opts.Recovery = &RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: 10 * time.Millisecond, TolerancePercent: "25%"}
			}
			eng, err := New(opts)
			if err != nil {
				t.Fatal(err)
			}
			if err = eng.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
			r := eng.Report()
			if r.Sent != 3 || r.Failed != 0 || r.SlowestCallsEnabled != sampled || (r.Recovery != nil) != enabled {
				t.Fatalf("optional paths changed counters or feature state: %d sent/%d failed", r.Sent, r.Failed)
			}
			if enabled && (!r.Recovery.Terminal || r.Recovery.Fatal || r.Recovery.SpikeSent != 1) {
				t.Fatal("optional recovery path did not capture completed evidence")
			}
			if sampled && len(r.Methods[0].SlowestCalls) != 3 {
				t.Fatal("recovery dropped slowest observation")
			}
		}
	}
	opts := Options{Calls: []Call{call}, Sender: senderFunc(func(_ context.Context, _ Request) (Outcome, error) { return Outcome{}, errors.New("fixture failure") }), MaxInFlight: 8, Recovery: &RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: 10 * time.Millisecond, TolerancePercent: "25%"}}
	eng, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err = eng.Run(t.Context()); err == nil {
		t.Fatal("fatal fixture did not fail")
	}
	r := eng.Report()
	if r.Recovery == nil || !r.Recovery.Terminal || !r.Recovery.Fatal {
		t.Fatal("fatal engine result not marked terminal")
	}
}

// Ground: the bound may be unknown, at zero, outside representable widened
// duration, or too coarse; such a window supplies no comparable p99.
func TestRecoveryInvalidPrecisionAndBounds(t *testing.T) {
	for _, q := range []metrics.Quantile{
		{},
		{Defined: true, Exact: false, Low: 10, Value: 20},
		recoveryQ(1, 10),
		recoveryQ(10, 9),
		recoveryQ(10, time.Duration(math.MaxInt64)),
	} {
		r := recoveryEvidenceFixture()
		r.Recovery.Windows[3].P99 = q
		got := evalRecoveryFixture(r)
		if got == nil || got.Reason != "post_invalid" || got.Confirmation != nil || got.Windows[3].P99Low != nil || got.Windows[3].P99High != nil {
			t.Fatalf("invented comparable precision: %+v", got)
		}
	}
	r := recoveryEvidenceFixture()
	r.Recovery.Windows[3].P50 = recoveryQ(2, 3)
	if got := evalRecoveryFixture(r); got == nil || got.Reason != "post_invalid" {
		t.Fatal("coarse per-window p50 was not refused")
	}
	r = recoveryEvidenceFixture()
	r.Recovery.Windows[3].LateStarts = int(metrics.MinAbove(0.99, 1000))
	if got := evalRecoveryFixture(r); got == nil || got.Reason != "post_invalid" {
		t.Fatal("window p99 start lag was not refused")
	}
	r = recoveryEvidenceFixture()
	r.CapHit = &CapHit{}
	if got := evalRecoveryFixture(r); got == nil || got.Reason != "invalid_run" {
		t.Fatal("cap hit not invalid")
	}
}

func TestRecoveryOverRangeDoesNotAllocateCensoredHistogram(t *testing.T) {
	opts := RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: time.Second, TolerancePercent: "25%"}
	call := Call{Method: "m", Stages: []Stage{holdRecovery(1000, 3*time.Second), holdRecovery(2000, time.Second), holdRecovery(1000, time.Second)}}
	l := newRecoveryLedger(opts, call, time.Second)
	before := l.windows[0].latency.ByteSize()
	l.offer(recoveryResult("m", 0, time.Hour+time.Nanosecond, CategorySuccess), recoveryOrigin)
	if got := l.windows[0].latency.ByteSize(); got != before {
		t.Fatal("invalid duration expanded the fixed histogram")
	}
	e := l.evidence()
	if e.Windows[0].Invalid != 1 || e.Windows[0].Samples != 0 {
		t.Fatal("over-range sample was retained")
	}
}

// Ground: a globally invalid run must not expose an apparently comparable
// interval or relation even when every individual window is otherwise complete.
func TestRecoveryInvalidRunSuppressesBounds(t *testing.T) {
	for _, tc := range []struct {
		name, reason     string
		edit             func(*Report)
		before, after    time.Duration
		clockBad, runBad bool
	}{
		{"fatal", "invalid_run", func(r *Report) { r.Recovery.Fatal = true }, 1, 1, false, false},
		{"not terminal", "invalid_run", func(r *Report) { r.Recovery.Terminal = false }, 1, 1, false, false},
		{"cap hit", "invalid_run", func(r *Report) { r.CapHit = &CapHit{} }, 1, 1, false, false},
		{"request rejected", "invalid_run", func(r *Report) { r.RequestRejected = true }, 1, 1, false, false},
		{"generator limited", "generator_limited", func(r *Report) { r.Methods = []MethodReport{{Sent: 100, NotSent: 10, NotSentGenerator: 10}} }, 1, 1, false, false},
		{"clock unknown", "clock_unreliable", nil, 1, 0, false, false},
		{"clock bad", "clock_unreliable", nil, 1, 1, true, false},
		{"external invalid", "invalid_run", nil, 1, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recoveryEvidenceFixture()
			if tc.edit != nil {
				tc.edit(&r)
			}
			g := EvaluateRecovery(r, tc.before, tc.after, tc.clockBad, tc.runBad)
			if g == nil || g.Status != "insufficient_data" || g.Reason != tc.reason || g.BaselineLow != nil || g.BaselineHigh != nil || g.Confirmation != nil {
				t.Fatalf("invalid run exposed credible baseline: %+v", g)
			}
			if len(g.Windows) != 7 {
				t.Fatal("invalid run lost bounded count evidence")
			}
			for _, w := range g.Windows {
				if w.Quality != "invalid" || w.P99Low != nil || w.P99High != nil || w.Relation != "" || w.Samples != 1000 {
					t.Fatal("invalid run exposed a comparable window or lost honest counts")
				}
			}
		})
	}
}

// Ground: producer-only flows use Put with no checked-reply marker. A
// plain expect also uses Put, so the positive marker must still be allowed.
func TestRecoveryRejectsProducerOnlyFlow(t *testing.T) {
	c := Call{Method: "m", Profile: true, Timeout: time.Second, Stages: []Stage{holdRecovery(1, time.Second), holdRecovery(2, time.Second), holdRecovery(1, time.Second)}, KeepResponse: true, Put: func([]byte) error { return nil }}
	opts := Options{Calls: []Call{c}, Sender: slowFixtureSender{}, MaxInFlight: 8, Recovery: &RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: time.Second, TolerancePercent: "25%"}}
	if err := CheckOptions(opts); err == nil {
		t.Fatal("producer-only flow accepted by direct API")
	}
	opts.Calls[0].CheckedReplies = map[int]bool{0: true}
	if err := CheckOptions(opts); err != nil {
		t.Fatalf("plain expect wrongly rejected: %v", err)
	}
}

// Ground: exported evidence must not turn duplicate, missing, reordered or
// incorrectly sized post windows into a confirmed first adjacent pair.
func TestRecoveryRejectsMalformedWindowGeometry(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Report)
	}{
		{"duplicate post", func(r *Report) { r.Recovery.Windows[6] = r.Recovery.Windows[5] }},
		{"gap", func(r *Report) { r.Recovery.Windows[6].Start += time.Second }},
		{"missing final window", func(r *Report) { r.Recovery.Windows = r.Recovery.Windows[:6] }},
		{"wrong tail", func(r *Report) { r.Recovery.PostTail++ }},
		{"wrong width", func(r *Report) { r.Recovery.Windows[6].Width -= time.Second }},
		{"reordered baseline", func(r *Report) { w := r.Recovery.Windows; r.Recovery.Windows[0], r.Recovery.Windows[1] = w[1], w[0] }},
		{"wrong index", func(r *Report) { r.Recovery.Windows[6].Index = 99 }},
		{"missing baseline sample count", func(r *Report) { r.Recovery.BaselineSamples-- }},
		{"impossible spike counts", func(r *Report) { r.Recovery.SpikeSeen++ }},
		{"impossible samples", func(r *Report) { r.Recovery.Windows[3].Samples = -1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := recoveryEvidenceFixture()
			tc.edit(&r)
			g := evalRecoveryFixture(r)
			if g == nil || g.Status != "insufficient_data" || g.Reason != "invalid_run" || g.Confirmation != nil {
				t.Fatalf("malformed evidence supplied a verdict: %+v", g)
			}
		})
	}
}

// Ground: a naturally walked schedule is complete for analysis even when the
// last tick and its quick response finish before the planned end. Retain the
// original SendingEnded metric; this only changes analytics coverage.
func TestRecoveryNaturalLastTickCoverage(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sender := senderFunc(func(_ context.Context, _ Request) (Outcome, error) {
			sent := time.Now()
			time.Sleep(10 * time.Microsecond)
			return Outcome{Category: CategorySuccess, SentAt: sent, DoneAt: time.Now()}, nil
		})
		opts := Options{Calls: []Call{{Method: "m", Profile: true, Timeout: time.Second, Stages: []Stage{
			holdRecovery(1000, 3*time.Second), holdRecovery(2000, time.Second), holdRecovery(1000, 2*time.Second),
		}}}, Sender: sender, MaxInFlight: 5000, ClockStep: time.Millisecond,
			Recovery: &RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: time.Second, TolerancePercent: "25%"}}
		eng, err := New(opts)
		if err != nil {
			t.Fatal(err)
		}
		if err = eng.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		r := eng.Report()
		if r.Incomplete || r.Sent != 7000 || r.SendingEnded >= r.Planned {
			t.Fatalf("fixture not a fast natural completion: sent=%d incomplete=%t end=%s plan=%s", r.Sent, r.Incomplete, r.SendingEnded, r.Planned)
		}
		g := evalRecoveryFixture(r)
		if g == nil || g.Status != "confirmed" || g.Confirmation == nil || *g.Confirmation != 2*time.Second || !r.Recovery.PlanDone {
			t.Fatalf("fully walked plan lost its last complete window: %+v", g)
		}
		r.Incomplete = true
		r.Recovery.PlanDone = false
		if g = evalRecoveryFixture(r); g == nil || g.Reason != "post_incomplete" || g.Confirmation != nil {
			t.Fatal("stopped run incorrectly extended its incomplete interval")
		}
	})
}
