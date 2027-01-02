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
	"fmt"
	"math"
	"math/big"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// RecoveryOptions selects the adjacent fixed holds around one spike. The indices are one-based.
type RecoveryOptions struct {
	CallIndex, SpikeStage int
	Window                time.Duration
	TolerancePercent      string
}

// RecoveryEvidence contains only bounded counts and raw quantiles; no individual requests.
type RecoveryEvidence struct {
	Options                                                       RecoveryOptions
	ToleranceMilliPercent                                         int64
	Method                                                        string
	SpikeStart, SpikeEnd, PostEnd                                 time.Duration
	SpikePlanned, SpikeSeen, SpikeSent, SpikeFailed, SpikeInvalid int
	PostTail                                                      time.Duration
	BaselineSamples                                               int
	BaselineP50, BaselineP99                                      metrics.Quantile
	Windows                                                       []RecoveryWindowEvidence
	Terminal, Fatal, PlanDone                                     bool
}

// RecoveryWindowEvidence is one complete planned window, independent of response arrival order.
type RecoveryWindowEvidence struct {
	Phase                                                     string
	Index                                                     int
	Start, Width                                              time.Duration
	Planned, Seen, Sent, Failed, Samples, Invalid, LateStarts int
	P50, P99                                                  metrics.Quantile
}

// RecoveryAnalysis is the final client-side observation, not a run verdict.
type RecoveryAnalysis struct {
	CallIndex, SpikeStage                int
	Method                               string
	Window                               time.Duration
	TolerancePercent                     string
	BaselineSamples                      int
	BaselineLow, BaselineHigh            *time.Duration
	SpikePlanned, SpikeSent, SpikeFailed int
	PostTail                             time.Duration
	Status, Reason                       string
	Confirmation                         *time.Duration
	Windows                              []RecoveryWindowAnalysis
}

// RecoveryWindowAnalysis includes conservative widened quantile bounds when eligible.
type RecoveryWindowAnalysis struct {
	Phase                          string
	Index                          int
	Start, Width                   time.Duration
	Planned, Sent, Failed, Samples int
	P99Low, P99High                *time.Duration
	Quality, Relation              string
}

const (
	recoveryMinSamples = 1000
	recoveryScale      = int64(100000)
	maxRecoveryWindows = 60
)

// ParseRecoveryTolerance parses a bounded exact growth allowance in
// thousandths of a percent. A growth is not a share and may exceed 100%.
func ParseRecoveryTolerance(text string) (int64, error) {
	const key = "load.recovery.tolerance_percent"
	invalid := func() (int64, error) {
		return 0, fmt.Errorf("%s must be a percent from 0%% to 999999.999%%, up to 3 decimal places", key)
	}
	body, ok := strings.CutSuffix(text, "%")
	if !ok {
		return invalid()
	}
	whole, fraction, hasFraction := strings.Cut(body, ".")
	if !recoveryDigits(whole, 6) || hasFraction && !recoveryDigits(fraction, 3) {
		return invalid()
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return invalid()
	}
	f, err := strconv.ParseInt((fraction + "000")[:3], 10, 64)
	if err != nil {
		return invalid()
	}
	return w*1000 + f, nil
}

func recoveryDigits(text string, maxLen int) bool {
	if text == "" || len(text) > maxLen {
		return false
	}
	for i := range len(text) {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	return true
}

// CheckRecoveryPlan validates an explicit selected spike and the planned
// bounded window geometry, without allocating observations or dialing.
func CheckRecoveryPlan(stages []Stage, spikeStage int, window time.Duration) error {
	if window <= 0 || window%time.Microsecond != 0 {
		return fmt.Errorf("load.recovery.window must be a positive whole number of microseconds")
	}
	if spikeStage <= 1 || spikeStage >= len(stages) {
		return fmt.Errorf("load.recovery.spike_stage must have an immediately previous and next stage")
	}
	for i, stage := range stages {
		if stage.Duration <= 0 || stage.StartRPS < 0 || stage.TargetRPS < 0 || stage.StartRPS == 0 && stage.TargetRPS == 0 {
			return fmt.Errorf("load.recovery: invalid stage %d", i+1)
		}
	}
	if _, _, err := stagePlanBounds(stages); err != nil {
		return fmt.Errorf("load.recovery: %w", err)
	}
	baseline, spike, post := stages[spikeStage-2], stages[spikeStage-1], stages[spikeStage]
	if baseline.StartRPS != baseline.TargetRPS || spike.StartRPS != spike.TargetRPS || post.StartRPS != post.TargetRPS ||
		baseline.StartRPS <= 0 || baseline.StartRPS != post.StartRPS || spike.StartRPS <= baseline.StartRPS {
		return fmt.Errorf("load.recovery requires adjacent constant positive-rate holds: same baseline/post rate, higher spike rate")
	}
	if post.Duration/window > maxRecoveryWindows {
		return fmt.Errorf("load.recovery: at most %d full post windows; increase window or shorten the post stage", maxRecoveryWindows)
	}
	return nil
}

func checkRecovery(opts Options) error {
	r := opts.Recovery
	if r == nil {
		return nil
	}
	if r.CallIndex < 1 || r.CallIndex > len(opts.Calls) {
		return fmt.Errorf("load.recovery.call_index must name a call")
	}
	if opts.Warmup != 0 {
		return fmt.Errorf("load.recovery is not available with warmup or ramp")
	}
	for _, call := range opts.Calls {
		if call.Scenario != "" || len(call.Next) > 0 || call.Gate != nil ||
			call.Put != nil && !call.CheckedReplies[0] {
			return fmt.Errorf("load.recovery is not available with scenarios or flows")
		}
	}
	c := opts.Calls[r.CallIndex-1]
	if !c.Profile {
		return fmt.Errorf("load.recovery.call_index must name a call with explicit stages")
	}
	if _, err := ParseRecoveryTolerance(r.TolerancePercent); err != nil {
		return err
	}
	return CheckRecoveryPlan(c.Stages, r.SpikeStage, r.Window)
}

type recoveryWindowTally struct {
	RecoveryWindowEvidence
	latency *metrics.Latencies
}

// recoveryLedger stores at most three baseline and sixty post histograms.
// Its lock protects the optional collector against concurrent final Report.
type recoveryLedger struct {
	mu                     sync.Mutex
	data                   RecoveryEvidence
	windows                []recoveryWindowTally
	baselineCount          int
	baselineStart, postEnd time.Duration
	floor                  time.Duration
}

func newRecoveryLedger(opts RecoveryOptions, call Call, floor time.Duration) *recoveryLedger {
	stages := call.Stages
	baseline, spike, post := stages[opts.SpikeStage-2], stages[opts.SpikeStage-1], stages[opts.SpikeStage]
	var spikeStart time.Duration
	for i := 0; i < opts.SpikeStage-1; i++ {
		spikeStart += stages[i].Duration
	}
	spikeEnd := spikeStart + spike.Duration
	countBase := int(min(3, baseline.Duration/opts.Window))
	countPost := int(post.Duration / opts.Window)
	// Counts and time products fit because CheckRecoveryPlan has already
	// validated all stage bounds and the window cap.
	baseWidth := time.Duration(countBase) * opts.Window
	postWidth := time.Duration(countPost) * opts.Window
	tolerance, _ := ParseRecoveryTolerance(opts.TolerancePercent)
	l := &recoveryLedger{
		data: RecoveryEvidence{Options: opts, Method: call.rowKey(), ToleranceMilliPercent: tolerance,
			SpikeStart: spikeStart, SpikeEnd: spikeEnd, PostEnd: spikeEnd + post.Duration, SpikePlanned: int(spike.Ticks()), //nolint:gosec // validated by stagePlanBounds
			PostTail: post.Duration - postWidth},
		baselineCount: countBase, baselineStart: spikeStart - baseWidth, postEnd: spikeEnd + postWidth,
		floor: floor, windows: make([]recoveryWindowTally, 0, countBase+countPost),
	}
	l.addWindows("baseline", countBase, l.baselineStart, baseline.Duration-baseWidth, baseline.StartRPS)
	l.addWindows("post", countPost, spikeEnd, 0, post.StartRPS)
	return l
}

func (l *recoveryLedger) addWindows(phase string, n int, start, relative time.Duration, rate int) {
	width := l.data.Options.Window
	for i := range n {
		from := relative + time.Duration(i)*width
		// Stage.Ticks with a clipped duration counts all constant-stage
		// offsets strictly before that boundary, preserving fractional ticks.
		left := Stage{StartRPS: rate, TargetRPS: rate, Duration: from}.Ticks()
		right := Stage{StartRPS: rate, TargetRPS: rate, Duration: from + width}.Ticks()
		l.windows = append(l.windows, recoveryWindowTally{
			RecoveryWindowEvidence: RecoveryWindowEvidence{Phase: phase, Index: i + 1, Start: start + time.Duration(i)*width, Width: width, Planned: int(right - left)}, //nolint:gosec // validated plan
			latency:                metrics.NewUncensoredLatencies(),
		})
	}
}

func recoveryLatency(r Result) (time.Duration, bool) {
	if r.ScheduledAt.IsZero() || r.BegunAt.IsZero() || r.SentAt.IsZero() || r.DoneAt.IsZero() ||
		r.BegunAt.Before(r.ScheduledAt) || r.SentAt.Before(r.BegunAt) || r.DoneAt.Before(r.SentAt) {
		return 0, false
	}
	d := r.Latency()
	// time.Sub saturates. Existing HDR range is one hour; never allocate a
	// censored histogram in this successful-only ledger or hide overflow.
	return d, d >= 0 && d <= time.Hour && r.ScheduledAt.Add(d).Equal(r.DoneAt)
}

func (l *recoveryLedger) offer(r Result, origin time.Time) {
	if r.Method != l.data.Method || r.Iteration || r.ScheduledAt.IsZero() || origin.IsZero() {
		return
	}
	at := r.ScheduledAt.Sub(origin)
	if !origin.Add(at).Equal(r.ScheduledAt) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	switch {
	case at >= l.data.SpikeStart && at < l.data.SpikeEnd:
		l.offerSpike(r)
	case at >= l.baselineStart && at < l.data.SpikeStart:
		i := int((at - l.baselineStart) / l.data.Options.Window)
		l.offerWindow(&l.windows[i], r)
	case at >= l.data.SpikeEnd && at < l.postEnd:
		i := l.baselineCount + int((at-l.data.SpikeEnd)/l.data.Options.Window)
		l.offerWindow(&l.windows[i], r)
	}
}

func (l *recoveryLedger) offerSpike(r Result) {
	l.data.SpikeSeen++
	if r.NotSent {
		return
	}
	l.data.SpikeSent++
	if r.Category != CategorySuccess && r.Category != CategoryAborted {
		l.data.SpikeFailed++
	}
	_, valid := recoveryLatency(r)
	switch r.Category {
	case CategorySuccess, CategoryClientFault, CategoryServerFault, CategoryOverload, CategoryBadResponse, CategoryTimeout, CategoryCutOff:
	default:
		valid = false
	}
	if !valid {
		l.data.SpikeInvalid++
	}
}

func (l *recoveryLedger) offerWindow(w *recoveryWindowTally, r Result) {
	w.Seen++
	if r.NotSent {
		return
	}
	w.Sent++
	if r.Category != CategorySuccess && r.Category != CategoryAborted {
		w.Failed++
	}
	if r.QueueTime() > l.floor {
		w.LateStarts++
	}
	d, ok := recoveryLatency(r)
	if !ok || r.Category == CategoryAborted || r.Category == CategoryUnknown {
		w.Invalid++
		return
	}
	if r.Category == CategorySuccess {
		w.latency.Record(d)
	}
}

func (l *recoveryLedger) finish(fatal, planDone bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.data.Terminal, l.data.Fatal, l.data.PlanDone = true, fatal, planDone
}

func (l *recoveryLedger) evidence() *RecoveryEvidence {
	l.mu.Lock()
	defer l.mu.Unlock()
	data := l.data
	data.Windows = make([]RecoveryWindowEvidence, len(l.windows))
	baseline := make([]*metrics.Snapshot, 0, l.baselineCount)
	for i := range l.windows {
		w := &l.windows[i]
		snap := w.latency.Snapshot()
		v := w.RecoveryWindowEvidence
		v.Samples = int(snap.Count() - snap.CensoredCount())
		if snap.CensoredCount() != 0 || snap.InvalidCount() != 0 {
			v.Invalid++
		}
		v.P50, v.P99 = snap.Percentile(0.50), snap.Percentile(0.99)
		data.Windows[i] = v
		if i < l.baselineCount {
			baseline = append(baseline, snap)
			data.BaselineSamples += v.Samples
		}
	}
	if len(baseline) == 3 {
		merged := metrics.Merge(baseline...)
		if merged.InvalidCount() == 0 && merged.CensoredCount() == 0 {
			data.BaselineP50, data.BaselineP99 = merged.Percentile(0.50), merged.Percentile(0.99)
		}
	}
	return &data
}

// Recovery is a collector-only option. The ordinary and slowest-only
// collectors are unchanged; these paths are selected once at run startup.
func (e *Engine) collectRecovery(results <-chan Result) {
	measured := e.startedAt.Add(e.opts.Warmup)
	for r := range results {
		if e.checks != nil {
			e.checks.reject(&r, measured)
		}
		e.stats.Record(r)
		e.recovery.offer(r, e.startedAt)
	}
}
func (e *Engine) collectSampledRecovery(results <-chan sampledResult) {
	measured := e.startedAt.Add(e.opts.Warmup)
	for pair := range results {
		r := pair.Result
		if e.checks != nil {
			e.checks.reject(&r, measured)
		}
		e.stats.Record(r)
		e.slowest.offer(r, pair.Wire, measured)
		e.recovery.offer(r, e.startedAt)
	}
}

func recoveryBounds(q50, q99 metrics.Quantile, clock time.Duration) (low, high time.Duration, ok bool) {
	if !q50.Defined || !q50.Exact || clock > q50.Value/ClockStepRatio ||
		!q99.Defined || !q99.Exact || q99.Low <= clock || q99.Value < q99.Low || q99.Value > time.Duration(math.MaxInt64)-clock {
		return 0, 0, false
	}
	return q99.Low - clock, q99.Value + clock, true
}

func recoveryWindow(w RecoveryWindowEvidence, covered, clock time.Duration, clockOK bool) RecoveryWindowAnalysis {
	out := RecoveryWindowAnalysis{Phase: w.Phase, Index: w.Index, Start: w.Start, Width: w.Width, Planned: w.Planned, Sent: w.Sent, Failed: w.Failed, Samples: w.Samples}
	switch {
	case w.Start < 0 || w.Width <= 0 || w.Width > time.Duration(math.MaxInt64)-w.Start || w.Start+w.Width > covered || w.Seen != w.Planned || w.Sent != w.Planned:
		out.Quality = "incomplete"
	case w.Failed != 0 || w.Invalid != 0 || w.Samples != w.Planned || !clockOK ||
		int64(w.Seen) >= metrics.MinCount(0.99) && int64(w.LateStarts) >= metrics.MinAbove(0.99, int64(w.Seen)):
		out.Quality = "invalid"
	case w.Samples < recoveryMinSamples:
		out.Quality = "insufficient_samples"
	default:
		low, high, ok := recoveryBounds(w.P50, w.P99, clock)
		if ok {
			out.Quality = "eligible"
			out.P99Low, out.P99High = &low, &high
		} else {
			out.Quality = "invalid"
		}
	}
	return out
}

func recoveryProduct(value time.Duration, scale int64) *big.Int {
	return new(big.Int).Mul(big.NewInt(int64(value)), big.NewInt(scale))
}

func recoveryRelation(w RecoveryWindowAnalysis, low, high time.Duration, tolerance int64) string {
	scale := recoveryScale + tolerance
	switch {
	case recoveryProduct(*w.P99High, recoveryScale).Cmp(recoveryProduct(low, scale)) <= 0:
		return "within"
	case recoveryProduct(*w.P99Low, recoveryScale).Cmp(recoveryProduct(high, scale)) > 0:
		return "above"
	default:
		return "uncertain"
	}
}

func recoveryGlobalInvalid(r Report, external bool) bool {
	if external || !r.Recovery.Terminal || r.Recovery.Fatal || r.CapHit != nil || r.RequestRejected || r.Aborted != 0 {
		return true
	}
	for i := range r.Methods {
		m := &r.Methods[i]
		if m.Invalid != 0 || m.InvalidLag != 0 || m.Unclassified != 0 {
			return true
		}
	}
	return false
}

// recoveryGeometry checks the bounded evidence before it can affect the
// output. In particular a caller constructing a Report by hand cannot turn
// two copied or split windows into a pair of adjacent observations.
func recoveryGeometry(r Report, e *RecoveryEvidence) bool {
	o := e.Options
	if o.CallIndex < 1 || o.SpikeStage < 2 || e.Method == "" || r.Planned <= 0 || r.SendingEnded < 0 || r.SendingEnded > r.Planned ||
		e.SpikeStart < 0 || e.SpikeEnd <= e.SpikeStart || e.PostEnd <= e.SpikeEnd || e.PostEnd > r.Planned ||
		e.PostTail < 0 || e.PostTail >= o.Window || e.SpikePlanned <= 0 ||
		e.SpikeSeen < 0 || e.SpikeSeen > e.SpikePlanned || e.SpikeSent < 0 || e.SpikeSent > e.SpikeSeen ||
		e.SpikeFailed < 0 || e.SpikeFailed > e.SpikeSent || e.SpikeInvalid < 0 || e.SpikeInvalid > e.SpikeSent {
		return false
	}
	nBase, nPost, baseSamples := 0, 0, 0
	var prevBaseEnd time.Duration
	prevPostEnd := e.SpikeEnd
	for _, w := range e.Windows {
		if w.Width != o.Window || w.Start < 0 || w.Width > time.Duration(math.MaxInt64)-w.Start ||
			w.Planned < 0 || w.Seen < 0 || w.Seen > w.Planned || w.Sent < 0 || w.Sent > w.Seen ||
			w.Failed < 0 || w.Failed > w.Sent || w.Samples < 0 || w.Samples > w.Sent-w.Failed ||
			w.Invalid < 0 || w.Invalid > w.Seen || w.LateStarts < 0 || w.LateStarts > w.Seen {
			return false
		}
		end := w.Start + w.Width
		switch w.Phase {
		case "baseline":
			if nPost != 0 || nBase >= 3 || w.Index != nBase+1 || end > e.SpikeStart ||
				nBase > 0 && w.Start != prevBaseEnd || w.Samples > math.MaxInt-baseSamples {
				return false
			}
			nBase++
			prevBaseEnd = end
			baseSamples += w.Samples
		case "post":
			if nPost >= maxRecoveryWindows || w.Index != nPost+1 || w.Start != prevPostEnd || end > e.PostEnd {
				return false
			}
			nPost++
			prevPostEnd = end
		default:
			return false
		}
	}
	return (nBase == 0 || prevBaseEnd == e.SpikeStart) && baseSamples == e.BaselineSamples &&
		prevPostEnd <= e.PostEnd && e.PostEnd-prevPostEnd == e.PostTail
}

// planWalked is an existing Stats distinction: natural completion can
// precede Planned by the final tick's gap. Read it only in an enabled run.
func (s *Stats) recoveryPlanWalked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.planDone
}

// EvaluateRecovery compares widened intervals after the real run completes.
// clockInvalid and runInvalid carry the CLI's existing clock and overall
// invalid-run checks (including unknown thresholds on a complete run).
// It never changes the run's ordinary verdict or adds more observations.
func EvaluateRecovery(r Report, before, after time.Duration, clockInvalid, runInvalid bool) *RecoveryAnalysis {
	e := r.Recovery
	if e == nil {
		return nil
	}
	o := e.Options
	out := &RecoveryAnalysis{
		CallIndex: o.CallIndex, SpikeStage: o.SpikeStage, Method: e.Method, Window: o.Window, TolerancePercent: o.TolerancePercent,
		BaselineSamples: e.BaselineSamples, SpikePlanned: e.SpikePlanned, SpikeSent: e.SpikeSent, SpikeFailed: e.SpikeFailed,
		PostTail: e.PostTail, Status: "insufficient_data", Reason: "invalid_run", Windows: []RecoveryWindowAnalysis{},
	}
	// Normally only the Engine creates this evidence. Do not allocate an
	// arbitrary window list or use an invalid tolerance from a Go embedder.
	tolerance, err := ParseRecoveryTolerance(o.TolerancePercent)
	if err != nil {
		out.TolerancePercent = ""
		return out
	}
	if len(e.Windows) > maxRecoveryWindows+3 || tolerance != e.ToleranceMilliPercent || o.Window <= 0 || o.Window%time.Microsecond != 0 || !recoveryGeometry(r, e) {
		return out
	}
	out.Windows = make([]RecoveryWindowAnalysis, len(e.Windows))
	clock := max(before, after)
	clockOK := before > 0 && after > 0 && !clockInvalid
	reason := ""
	switch {
	case r.GeneratorDecidedTail():
		reason = "generator_limited"
	case !clockOK:
		reason = "clock_unreliable"
	case recoveryGlobalInvalid(r, runInvalid):
		reason = "invalid_run"
	}
	covered := r.SendingEnded
	if e.PlanDone && e.Terminal && !e.Fatal && !r.Incomplete {
		covered = r.Planned
	}
	// Preserve counts for invalid runs, but never make their fully covered
	// windows look comparable or print a credible baseline.
	for i, w := range e.Windows {
		out.Windows[i] = recoveryWindow(w, covered, clock, reason == "")
	}
	if reason != "" {
		out.Reason = reason
		return out
	}
	baselineReason := out.baselineReason(e, clock)
	if baselineReason == "" {
		for i := range out.Windows {
			w := &out.Windows[i]
			if w.Phase == "post" && w.Quality == "eligible" {
				w.Relation = recoveryRelation(*w, *out.BaselineLow, *out.BaselineHigh, e.ToleranceMilliPercent)
			}
		}
	}
	switch {
	case baselineReason != "":
		out.Reason = baselineReason
	case covered < e.SpikeEnd || e.SpikeSeen != e.SpikePlanned || e.SpikeSent != e.SpikePlanned || e.SpikeInvalid != 0:
		out.Reason = "spike_incomplete"
	default:
		out.decidePost(e.SpikeEnd)
	}
	return out
}

func (r *RecoveryAnalysis) baselineReason(e *RecoveryEvidence, clock time.Duration) string {
	n := 0
	for _, w := range r.Windows {
		if w.Phase == "baseline" {
			n++
		}
	}
	if n != 3 {
		return "baseline_incomplete"
	}
	for i := range r.Windows {
		w := &r.Windows[i]
		if w.Phase == "baseline" && w.Quality != "eligible" {
			return "baseline_" + w.Quality
		}
	}
	low, high, ok := recoveryBounds(e.BaselineP50, e.BaselineP99, clock)
	if !ok {
		return "baseline_invalid"
	}
	r.BaselineLow, r.BaselineHigh = &low, &high
	return ""
}

func (r *RecoveryAnalysis) decidePost(spikeEnd time.Duration) {
	consecutive, n := 0, 0
	for i := range r.Windows {
		w := &r.Windows[i]
		if w.Phase != "post" {
			continue
		}
		n++
		if w.Quality != "eligible" {
			r.Reason = "post_" + w.Quality
			return
		}
		switch w.Relation {
		case "within":
			consecutive++
			if consecutive == 2 {
				elapsed := w.Start + w.Width - spikeEnd
				if elapsed <= 0 {
					r.Reason = "post_invalid"
					return
				}
				r.Status, r.Reason, r.Confirmation = "confirmed", "confirmed_within_tolerance", &elapsed
				if n == 2 {
					r.Reason = "first_two_within"
				}
				return
			}
		case "above":
			consecutive = 0
		default:
			r.Reason = "threshold_uncertain"
			return
		}
	}
	if n < 2 {
		r.Reason = "too_few_post_windows"
		return
	}
	r.Status, r.Reason = "not_confirmed", "no_confirmed_pair"
}
