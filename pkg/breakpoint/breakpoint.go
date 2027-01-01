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

package breakpoint

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
)

var (
	ErrPlan = errors.New("breaking-point plan")
	// ErrTooManyRates indicates that the plan exceeds the search step limit.
	ErrTooManyRates = errors.New("too many search rates")
)

const maxRates = 10_000

// Row names a row of a scenario: its step from 1, the head being step 1, and
// the key of its report row.
type Row struct {
	Step   int
	Method string
}

// Plan is a rising profile: rates from From up to To, each step Factor times
// the last (or Step more, when Step is set), each held for Hold, of which the
// first Settle is out of the step's verdict.
type Plan struct {
	From, To int
	// Factor is the geometric step, 1.25 when zero and Step is zero.
	Factor float64
	// Step is an absolute step in rps; it excludes Factor.
	Step   int
	Settle time.Duration
	Hold   time.Duration
	// Timeout is the calls' deadline. A broken step is repeated after a
	// cooldown of max(IterationTimeout, Settle) without load, so the target's
	// queue left from the first try does not confirm the break.
	Timeout time.Duration
	// StepTimeouts are the deadlines of the steps after the head of a scenario,
	// in order; empty for a plain call.
	StepTimeouts []time.Duration
	// MaxInFlight is the in-flight cap. Zero: each step gets the smallest it
	// can run with (engine.InFlightNeed). Set and too low for a step: the
	// search stops there with RunLimit, keeping what held below.
	MaxInFlight int
	// P99Limit, when set, breaks a step whose p99 is above it. Without it a
	// step breaks on the knee: p99 over KneeRatio times the baseline, the
	// lowest p99 of the steps that held before it. A scenario has no p99 limit
	// (the config refuses one); the search of a scenario judges the knee only.
	P99Limit time.Duration
	// ErrorsLimit is the share of failed calls a step may have and still
	// hold. Empty Text: share.Default.
	ErrorsLimit share.Percent
}

// EffectiveErrorsLimit is ErrorsLimit, or share.Default when none is set.
func (p Plan) EffectiveErrorsLimit() share.Percent {
	if p.ErrorsLimit.Text == "" {
		return share.Default
	}

	return p.ErrorsLimit
}

const (
	// KneeRatio breaks a step whose p99 is over this many times the
	// baseline, when no P99Limit is set. Hypothesis, docs/decisions.md.
	KneeRatio = 3
)

// Rates are the step rates of the plan, rounded to whole rps, none over To,
// each above the last: next = max(prev+1, round(prev×Factor)).
func (p Plan) Rates() ([]int, error) {
	switch {
	case p.From < 1:
		return nil, fmt.Errorf("%w: from %d, want at least 1 rps", ErrPlan, p.From)
	case p.To < p.From:
		return nil, fmt.Errorf("%w: to %d is below from %d", ErrPlan, p.To, p.From)
	case p.Factor != 0 && p.Step != 0:
		return nil, fmt.Errorf("%w: factor and step both set; set one", ErrPlan)
	case math.IsNaN(p.Factor) || math.IsInf(p.Factor, 0) || (p.Factor != 0 && p.Factor <= 1):
		return nil, fmt.Errorf("%w: factor %v, want finite and over 1", ErrPlan, p.Factor)
	case p.Step < 0:
		return nil, fmt.Errorf("%w: step %d, want over 0", ErrPlan, p.Step)
	case p.Hold <= 0:
		return nil, fmt.Errorf("%w: no hold", ErrPlan)
	case p.Settle < 0 || 2*p.Settle >= p.Hold:
		return nil, fmt.Errorf("%w: settle %v, want under half the hold %v", ErrPlan, p.Settle, p.Hold)
	}

	factor := p.Factor
	if factor == 0 {
		factor = 1.25
	}
	rates := []int{p.From}
	for prev := p.From; prev < p.To; {
		var next int
		if p.Step > 0 {
			if p.Step > p.To-prev {
				break
			}
			next = prev + p.Step
		} else {
			rounded := math.Round(float64(prev) * factor)
			// Compare with the exclusive limit: MaxInt can round up as a float.
			if rounded >= float64(uint64(math.MaxInt)+1) {
				break
			}
			next = max(prev+1, int(rounded))
			if next > p.To {
				break
			}
		}
		if len(rates) == maxRates {
			return nil, fmt.Errorf("%w: %w (at most %d)", ErrPlan, ErrTooManyRates, maxRates)
		}

		rates = append(rates, next)
		prev = next
	}

	return rates, nil
}

// RunStep runs one step: rps for hold, the first settle of it out of the
// statistics (as warm-up), with an in-flight cap of maxInFlight, and returns
// the run's report.
type RunStep func(ctx context.Context, rps int, settle, hold time.Duration, maxInFlight int) (engine.Report, error)

const (
	// ProbeCalls is how many calls a recovery probe at the first step's rate
	// holds for at least, so its p99 rests on 5 tail calls; it holds a
	// second at the least.
	ProbeCalls = 500
	// MaxProbes is how many probes a broken step waits for the target to
	// recover before its repeat.
	MaxProbes = 5
	// Recovered is how close to the baseline a probe's p99 must come.
	Recovered = 1.5
)

// Outcome is what the search found.
type Outcome int

const (
	// BrokeBetween: the target held at Result.Held and broke at Result.Broke.
	BrokeBetween Outcome = iota + 1
	// BrokeAtFirst: the first step already broke: the limit is at or below
	// Result.Broke.
	BrokeAtFirst
	// HeldThroughout: no step broke; the limit is above Result.Held.
	HeldThroughout
	// RunLimit: the run, not the target, gave out at Result.Broke —
	// generator late, in-flight cap or the stream limit: nothing is said
	// about the target above Result.Held.
	RunLimit
	// Stopped: the context ended the search; the last of Result.Steps is the
	// run it ended, Result.Held what held before it.
	Stopped
	// Invalid: a run was an invalid run (ErrInvalidRun); no breaking point.
	Invalid
)

// ErrInvalidRun, wrapped by a RunStep's error, says the run's numbers cannot
// be trusted (clock step, every call a request error); the search ends Invalid.
var (
	ErrInvalidRun    = errors.New("invalid run")
	ErrClockStep     = fmt.Errorf("%w: clock step", ErrInvalidRun)
	ErrRequestErrors = fmt.Errorf("%w: every call a request error", ErrInvalidRun)
)

// Cause is the closed list of reasons a run broke, gave out or was invalid;
// Step.Why carries the same with its numbers.
type Cause int

const (
	NoCause Cause = iota
	// The target's side.
	CauseErrors
	CauseP99Limit
	CauseP99VsBase
	CauseConnection
	CauseNoRecovery
	// The run's side.
	CauseGenerator
	CauseInFlightCap
	CauseStreamLimit
	CauseStreamWait
	// CauseClientErrors: the step's failures are over errors_limit only with
	// those the client had in them; the target's own are within it.
	CauseClientErrors
	// Validity.
	CauseClockStep
	CauseRequestErrors
	CauseFewFirstMessages
)

// Step is one step's run and verdict.
type Step struct {
	RPS    int
	Report engine.Report
	// Broken says the step broke; Why names the criterion with its numbers,
	// WhyPhrase is the same as a Phrase.
	Broken    bool
	Why       string
	WhyPhrase Phrase
	Cause     Cause
	Kind      Kind
	// BrokeStep, for a scenario, is the first row to break, in the order of the
	// steps; nil for a plain call and for a step that broke on no row.
	BrokeStep *Row
	// Recovered, for a Probe, says its p99 came within Recovered times the
	// baseline: a probe that did not break may still not have recovered.
	Recovered bool
	// RecoveryUndecided says an otherwise valid probe had no comparable p99.
	RecoveryUndecided bool
}

// Worst is the longest the search can take: every step breaks once and
// holds on its repeat after the cooldown and all probes.
func (p Plan) Worst() (time.Duration, error) {
	rates, err := p.Rates()
	if err != nil {
		return 0, err
	}
	n := time.Duration(len(rates))
	runs := 2*n + (n-1)*MaxProbes

	life := p.IterationTimeout()

	return 2*n*(p.Hold+life) + (n-1)*MaxProbes*(p.Settle+ProbeHold(rates[0])+life) + n*p.Cooldown() + runs*RunSlack, nil
}

// RunSlack is what a run takes beyond its hold and timeout in Worst: building
// the engine, a coarse timer (15.6ms on Windows), a late cancel. Hypothesis,
// docs/decisions.md: measured 0.5ms a run on Windows; 100ms keeps "at most" true.
const RunSlack = 100 * time.Millisecond

// Kind is what a run in Result.Steps was. Held and Broke come only from
// RateStep and Repeat runs, never from a Probe.
type Kind int

const (
	// RateStep is a step of the profile.
	RateStep Kind = iota
	// Repeat confirms or clears a broken step after the cooldown.
	Repeat
	// Probe checks at the first step's rate that the target has recovered.
	Probe
)

func (k Kind) String() string {
	switch k {
	case Repeat:
		return "repeat"
	case Probe:
		return "probe"
	default:
		return "step"
	}
}

type Result struct {
	Outcome     Outcome
	Held, Broke int
	// Cause is the reason of the run that ended the search.
	Cause Cause
	// BrokeStep is the first row to break in the run that ended the search, for
	// a scenario that broke; nil otherwise.
	BrokeStep *Row
	Steps     []Step
	// Notes say what the outcome does not: a step that broke once and held
	// on its repeat, a knee with no baseline below it. NotePhrases are the
	// same as phrases, one for each note.
	Notes       []string
	NotePhrases []Phrase
}

// IterationTimeout is the longest an iteration can live: the call's Timeout,
// and for a scenario the sum with its steps' (engine's longestTimeout).
func (p Plan) IterationTimeout() time.Duration {
	life := p.Timeout
	for _, d := range p.StepTimeouts {
		life += d
	}

	return life
}

// Cooldown is the pause without load before a broken step is repeated.
func (p Plan) Cooldown() time.Duration {
	return max(p.IterationTimeout(), p.Settle)
}

// ProbeHold is how long a recovery probe at rps measures, after the plan's
// settle: max(1s, ProbeCalls/rps).
func ProbeHold(rps int) time.Duration {
	return max(time.Second, time.Duration(ProbeCalls)*time.Second/time.Duration(rps))
}

// Run is a run about to start, as an Observer sees it. Step is the 1-based
// index of the step it runs or repeats, of at most Steps; Probe the 1-based
// index of a probe, of at most MaxProbes.
type Run struct {
	RPS   int
	Kind  Kind
	Step  int
	Steps int
	Probe int
}

// Observer is told of the search's progress, only between runs, never inside
// one's measured window. It must return quickly: the search waits for it, and
// the time it takes is added to the search's.
type Observer struct {
	// Started is called before each run.
	Started func(Run)
	// Finished is called after each run with its judgement.
	Finished func(Step)
	// Cooldown is called before the pause without load ahead of a repeat of
	// rps.
	Cooldown func(d time.Duration, rps int)
}

// SearchWith is Search telling obs of its progress.
func SearchWith(ctx context.Context, plan Plan, run RunStep, obs Observer) (Result, error) {
	rates, err := plan.Rates()
	if err != nil {
		return Result{}, err
	}

	s := search{plan: plan, run: run, first: rates[0], obs: obs, steps: len(rates)}
	res, err := s.loop(ctx, rates)
	switch {
	case errors.Is(err, ErrInvalidRun):
		res.Outcome, res.Broke, res.Cause = Invalid, 0, res.Steps[len(res.Steps)-1].Cause

		return res, nil
	case ctx.Err() != nil && errors.Is(err, ctx.Err()):
		res.Outcome, res.Broke, res.Cause = Stopped, 0, NoCause

		return res, nil
	}

	return res, err
}

// Search runs the plan's steps from the lowest until one breaks and a repeat
// of it breaks too, or the plan ends. A context ended on the way is the
// outcome Stopped and an invalid run the outcome Invalid, not errors.
func Search(ctx context.Context, plan Plan, run RunStep) (Result, error) {
	return SearchWith(ctx, plan, run, Observer{})
}

type search struct {
	plan     Plan
	run      RunStep
	first    int
	baseline time.Duration
	// rowBase is a scenario's baseline of each row, by step: the row's lowest
	// defined p99 of the steps that held. scenario says the runs are a
	// scenario's; baseline is then unused.
	rowBase  map[int]time.Duration
	scenario bool
	res      Result

	obs Observer
	// index is the 1-based step under way, of steps; probeN the probe's.
	index, steps, probeN int
}

// record keeps a run's judgement and tells the observer.
func (s *search) record(step Step) {
	s.res.Steps = append(s.res.Steps, step)
	if s.obs.Finished != nil {
		s.obs.Finished(step)
	}
}

func (s *search) started(rps int, kind Kind) {
	if s.obs.Started == nil {
		return
	}
	r := Run{RPS: rps, Kind: kind, Step: s.index, Steps: s.steps}
	if kind == Probe {
		r.Probe = s.probeN
	}
	s.obs.Started(r)
}

func (s *search) loop(ctx context.Context, rates []int) (Result, error) {
	plan := s.plan
	for i, rps := range rates {
		s.index = i + 1
		step, err := s.step(ctx, rps, plan.Hold, RateStep)
		if err != nil || s.limited(step) {
			return s.res, err
		}
		if !step.Broken {
			s.hold(step)

			continue
		}

		if s.obs.Cooldown != nil {
			s.obs.Cooldown(plan.Cooldown(), rps)
		}
		if cooled := sleep(ctx, plan.Cooldown()); cooled != nil {
			return s.res, cooled
		}
		if i > 0 {
			verdict, probeErr := s.probe(ctx)
			if probeErr != nil {
				return s.res, probeErr
			}
			if verdict != recoveryConfirmed {
				s.broke(step, BrokeBetween)
				if verdict == recoveryUndecided {
					s.note(phrase("%d: recovery could not be determined: no comparable p99 from valid probes (attempted %d)", rps, MaxProbes))
				} else {
					s.note(phrase("%d: broke and did not recover within %d probes of %v at %s",
						rps, MaxProbes, ProbeHold(s.first), s.rate(s.first)))
					s.res.Cause = CauseNoRecovery
				}
				return s.res, nil
			}
		}

		repeat, err := s.step(ctx, rps, plan.Hold, Repeat)
		if err != nil {
			return s.res, err
		}
		if s.limited(repeat) {
			return s.res, nil
		}
		if repeat.Broken {
			if i == 0 {
				s.note(phrase("no lower step to check recovery against; start lower (from) for a reliable result"))

				return s.broke(repeat, BrokeAtFirst), nil
			}

			return s.broke(repeat, BrokeBetween), nil
		}
		s.note(phrase("%d broke once, held on repeat", rps))
		s.hold(repeat)
	}

	s.res.Outcome = HeldThroughout

	return s.res, nil
}

// step runs rps for hold and judges it, or names the cap that cannot run it.
func (s *search) step(ctx context.Context, rps int, hold time.Duration, kind Kind) (Step, error) {
	call := engine.Call{
		Timeout: s.plan.Timeout,
		Stages:  []engine.Stage{{StartRPS: rps, TargetRPS: rps, Duration: hold}},
	}
	for _, d := range s.plan.StepTimeouts {
		call.Next = append(call.Next, engine.Step{Timeout: d})
	}
	need := engine.InFlightNeed([]engine.Call{call})
	step := Step{RPS: rps, Kind: kind}
	if s.plan.MaxInFlight > 0 && need > s.plan.MaxInFlight {
		step.Cause = CauseInFlightCap
		why := phrase("in-flight cap %d is too low for %s with timeout %v", s.plan.MaxInFlight, s.rate(rps), s.plan.Timeout)
		if len(call.Next) > 0 {
			why = phrase("in-flight cap %d is too low for %s with the steps' timeouts totalling %v", s.plan.MaxInFlight, s.rate(rps), s.plan.IterationTimeout())
		}
		step.because(why)
		s.record(step)

		return step, nil
	}
	if s.plan.MaxInFlight > 0 {
		need = s.plan.MaxInFlight
	}

	s.started(rps, kind)
	report, err := s.run(ctx, rps, s.plan.Settle, hold, need)
	step.Report = report
	switch {
	case errors.Is(err, ErrInvalidRun):
		step.Cause = CauseRequestErrors
		why := phrase("invalid run: every call a request error")
		if errors.Is(err, ErrClockStep) {
			step.Cause, why = CauseClockStep, phrase("invalid run: clock step")
		}
		if why.String() != err.Error() {
			// An error that says more than its kind: its own words.
			why = phrase("%s", err.Error())
		}
		step.because(why)
		s.record(step)

		return step, err
	case ctx.Err() != nil:
		// Stopped inside the run: kept as it ran, never judged.
		s.record(step)

		return step, ctx.Err()
	case err != nil:
		return step, err
	}
	s.scenario = scenarioRun(report)
	var why Phrase
	step.Broken, step.Cause, why = s.waits(rps, report)
	if why.Format == "" && s.scenario {
		step.Cause, why = undersentRows(rps, report)
	}
	if why.Format == "" && !s.scenario {
		step.Cause, why = undersent(rps, report)
	}
	if why.Format == "" && s.scenario {
		step.Broken, step.Cause, why, step.BrokeStep = s.brokenRows(report, kind)
	}
	if why.Format == "" && !s.scenario {
		step.Broken, step.Cause, why = s.broken(report, kind)
	}
	step.because(why)
	if kind == Probe && !step.Broken && step.Why == "" {
		// No baseline: nothing to be far from, the knee is not checked either.
		verdict := s.recovery(report)
		step.Recovered = verdict == recoveryConfirmed
		step.RecoveryUndecided = verdict == recoveryUndecided
	}
	s.record(step)

	return step, nil
}

// undersent names a run whose generator did not send its schedule: sent
// short of the calls scheduled in the measured window by over 0.1%, at least
// one call.
func undersent(rps int, r engine.Report) (cause Cause, why Phrase) {
	if r.Sent >= r.Scheduled-max(1, r.Scheduled/1000) {
		return NoCause, Phrase{}
	}

	return CauseGenerator, phrase("the generator sent %d of %d scheduled calls at %d rps; the target above that is untested",
		r.Sent, r.Scheduled, rps)
}

// limited ends the search on a step where the run gave out.
func (s *search) limited(step Step) bool {
	if step.Broken || step.Why == "" {
		return false
	}
	s.res.Outcome, s.res.Broke, s.res.Cause = RunLimit, step.RPS, step.Cause

	return true
}

// hold keeps a held step. Its p99 lowers the baseline only when it is defined:
// a step too short for a p99 says nothing, and zero would be the lowest.
func (s *search) hold(step Step) {
	s.res.Held = step.RPS
	if scenarioRun(step.Report) {
		s.holdRows(step.Report)

		return
	}
	got, ok := definedP99(step.Report)
	if ok && (s.baseline == 0 || got < s.baseline) {
		s.baseline = got
	}
}

// because sets the step's why: the phrase and its English.
func (step *Step) because(why Phrase) {
	step.Why, step.WhyPhrase = why.String(), why
}

// note adds a note to the result: the phrase and its English.
func (s *search) note(p Phrase) {
	s.res.Notes = append(s.res.Notes, p.String())
	s.res.NotePhrases = append(s.res.NotePhrases, p)
}

func (s *search) broke(step Step, outcome Outcome) Result {
	s.res.Outcome, s.res.Broke, s.res.Cause, s.res.BrokeStep = outcome, step.RPS, step.Cause, step.BrokeStep

	return s.res
}

// waits judges a step by its client-side waits (engine.Report.WaitVerdict):
// the run's side gave out — why without broken — or the target's side broke.
// Nothing to say: "".
func (s *search) waits(rps int, r engine.Report) (broken bool, cause Cause, why Phrase) {
	at := rate(rps, scenarioRun(r))
	if r.CapHit != nil {
		return false, CauseInFlightCap, phrase("in-flight cap reached at %s; the target above that is untested", at)
	}
	wait, side, ok := r.WaitVerdict()
	switch {
	case !ok:
		return false, NoCause, Phrase{}
	case side == engine.SideTarget:
		return true, CauseConnection, phrase("the connection to the target was not ready for %d calls at %s", r.ConnectionCauseCalls, at)
	case wait == engine.WaitStream && r.Connections != nil && r.Connections.InFlightAnnounced && r.Connections.Open > 1:
		// The limit of the run is what the connections allow together; one
		// that announced none leaves it unknown, and the wait stays a wait.
		return false, CauseStreamLimit, phrase("stream limits of %d connections (%d in flight) reached at %s; the target above that is untested",
			r.Connections.Open, r.Connections.InFlightLimit, at)
	case wait == engine.WaitStream && r.Connections != nil && r.Connections.InFlightAnnounced:
		return false, CauseStreamLimit, phrase("stream limit %d of a single connection reached at %s; the target above that is untested",
			r.Connections.InFlightLimit, at)
	case wait == engine.WaitStream:
		return false, CauseStreamWait, phrase("calls waited for a stream at %s; the target above that is untested", at)
	default:
		return false, CauseGenerator, phrase("the generator fell behind at %s; the target above that is untested", at)
	}
}

// broken judges a step the run held: failures against errors_limit, then the
// user's p99 limit or the knee over the baseline. Failures the target's own
// share keeps within the limit but all of them do not (share.Undecided) say
// nothing of the target: the step is the run's limit, except for a probe, which
// only has to show the p99 back.
func (s *search) broken(r engine.Report, kind Kind) (broken bool, cause Cause, why Phrase) {
	limit := s.plan.EffectiveErrorsLimit()
	bad, client, total := failures(r)

	switch verdict := share.Decide(bad, client, total, limit); {
	case verdict == share.Breaks:
		return true, CauseErrors, phrase("%s over errors_limit %s", failedText(r, limit, verdict), limit.Text)
	case verdict == share.Undecided && kind != Probe:
		return false, CauseClientErrors, phrase("%s over errors_limit %s only with the client's; the target's own are within it, the target above that is untested",
			failedText(r, limit, verdict), limit.Text)
	}
	for i := range r.Methods {
		m := &r.Methods[i]
		if m.Streaming != nil && !SearchP99(m).Defined {
			return false, CauseFewFirstMessages, phrase("too few first messages for p99; the target above this rate is untested")
		}
	}
	// The printed p99 is the bucket's top; a step breaks only on what is
	// certainly over, the bucket's bottom. The baseline stays as printed.
	got, floor := p99(r), p99Floor(r)
	if s.plan.P99Limit > 0 {
		if floor > s.plan.P99Limit {
			return true, CauseP99Limit, phrase("p99 %v over p99_limit %v", overLimit(got, s.plan.P99Limit), s.plan.P99Limit)
		}

		return false, NoCause, Phrase{}
	}
	if s.baseline > 0 && floor > KneeRatio*s.baseline {
		return true, CauseP99VsBase, phrase("p99 %v = %.1fx baseline %v (no p99_limit set)", short(got), float64(got)/float64(s.baseline), short(s.baseline))
	}

	return false, NoCause, Phrase{}
}

// failures counts a run's calls as a pass threshold on errors does: every
// failure and every call lost to the connection is bad, those the client got
// wrong are bad too but say nothing of the target, the calls lost to the
// connection are among the total. Over the methods, so with several they add up.
func failures(r engine.Report) (bad, client, total int) {
	for i := range r.Methods {
		m := &r.Methods[i]
		client += m.Rejected.Count + m.ClientError + m.BadResponse.Count
	}

	return r.Failed + r.NotSentConnection, client, r.Sent + r.NotSentConnection
}

// failedText names the failures with the share beside the limit it is judged
// by, and, when there are any, the parts that are not the target's.
func failedText(r engine.Report, limit share.Percent, v share.Verdict) Phrase {
	bad, client, total := failures(r)

	return failedCounts(bad, client, r.NotSentConnection, total, limit, v)
}

// failedCounts is failedText over counts: bad of total, client of them the
// client's, noConn of them calls lost to the connection.
func failedCounts(bad, client, noConn, total int, limit share.Percent, v share.Verdict) Phrase {
	text := share.Format(bad, total, limit, v)
	if client == 0 && noConn == 0 {
		return phrase("failed %d of %d calls (%s)", bad, total, text)
	}

	parts := Phrases{Items: []Phrase{phrase("%d failed", bad-noConn)}, Sep: ", "}
	if noConn > 0 {
		parts.Items = append(parts.Items, phrase("%d no connection", noConn))
	}
	if client > 0 {
		parts.Items = append(parts.Items, phrase("%d client side", client))
	}

	return phrase("failed %d of %d calls (%s: %s)", bad, total, text, parts)
}

// noBaselineText is the note of a probe judged with no baseline: every step
// that held measured too few calls for a p99.
const noBaselineText = "no baseline: the first step measured too few calls for a p99, the knee was not checked"

// probe runs up to MaxProbes probes at the first step's rate until one comes
// within Recovered of the baseline; with no baseline the first one has recovered.
func (s *search) probe(ctx context.Context) (recoveryVerdict, error) {
	if s.noBaseline() && !slices.Contains(s.res.Notes, noBaselineText) {
		s.note(phrase(noBaselineText))
	}
	verdict := recoveryUndecided
	for k := range MaxProbes {
		s.probeN = k + 1
		// The settle goes on top: inside ProbeHold it would leave a probe
		// as short as the settle nothing to measure.
		step, err := s.step(ctx, s.first, s.plan.Settle+ProbeHold(s.first), Probe)
		if err != nil {
			return recoveryUndecided, err
		}
		if step.Recovered {
			return recoveryConfirmed, nil
		}
		if step.Broken || (step.Why == "" && !step.RecoveryUndecided) {
			verdict = recoveryFailed
		}
	}

	return verdict, nil
}

// overLimit is the p99 as the reason prints it: the first of three digits,
// whole microseconds (nearest) and the full nanoseconds that is over the
// limit, so that "p99 200ms over p99_limit 200ms" is never written. got is
// over limit.
func overLimit(got, limit time.Duration) time.Duration {
	if s := short(got); s > limit {
		return s
	}

	if s := got.Round(time.Microsecond); s > limit {
		return s
	}

	return got
}

// short rounds d to 3 significant digits for the text.
func short(d time.Duration) time.Duration {
	unit := time.Duration(1)
	for d/unit >= 1000 {
		unit *= 10
	}

	return d.Round(unit)
}

// SearchP99 is the step metric: the first message of a stream, otherwise the unary RPC. A sparse first-message histogram cannot decide a search step.
func SearchP99(m *engine.MethodReport) metrics.Quantile {
	if m.Streaming == nil {
		return m.P99
	}
	if m.Streaming.FirstMessage.Count < metrics.MinCount(0.99) {
		return metrics.Quantile{}
	}
	return m.Streaming.FirstMessage.P99
}

// p99 is the highest p99 over the methods, 0 when none is defined.
func p99(r engine.Report) time.Duration {
	top, _ := definedP99(r)

	return top
}

// p99Floor is the highest lowest-value of a method's p99 bucket, 0 when none
// is defined: what the limit and the knee are compared with. Not the floor of
// the method with the highest p99: one method's bound can be over a limit
// another's bucket top only reaches.
func p99Floor(r engine.Report) time.Duration {
	var floor time.Duration
	for i := range r.Methods {
		if q := SearchP99(&r.Methods[i]); q.Defined {
			floor = max(floor, q.Floor())
		}
	}

	return floor
}

// definedP99 is p99 and whether any method has one.
func definedP99(r engine.Report) (top time.Duration, ok bool) {
	for i := range r.Methods {
		if q := SearchP99(&r.Methods[i]); q.Defined {
			top, ok = max(top, q.Value), true
		}
	}

	return top, ok
}

func sleep(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
