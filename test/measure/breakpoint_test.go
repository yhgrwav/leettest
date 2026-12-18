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
	"context"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

// stepsOn runs each step through the whole stack against the stand, on one
// connection for the search, the step's settle as warm-up.
func stepsOn(t *testing.T, s *stand.Stand, timeout time.Duration) breakpoint.RunStep {
	t.Helper()

	sender := grpcsender.New(grpcsender.Options{
		Target:      s.Target(),
		DialOptions: []grpc.DialOption{s.DialOption()},
	})
	if err := sender.Connect(t.Context()); err != nil {
		t.Fatalf("connect to the stand: %v", err)
	}
	t.Cleanup(func() { _ = sender.Close() })

	return func(ctx context.Context, rps int, settle, hold time.Duration, maxInFlight int) (engine.Report, error) {
		eng, err := engine.New(engine.Options{
			Calls: []engine.Call{{
				Method: s.Method(), Timeout: timeout,
				Stages: []engine.Stage{{StartRPS: rps, TargetRPS: rps, Duration: hold}},
			}},
			Sender:      sender,
			MaxInFlight: maxInFlight,
			Warmup:      settle,
		})
		if err != nil {
			return engine.Report{}, err
		}
		if err := eng.Run(ctx); err != nil {
			return engine.Report{}, err
		}

		return eng.Report(), nil
	}
}

// The premise of the cooldown before a repeat: a target keeps working off
// the calls we gave up on, so a step right after a broken one meets its
// backlog. 200 rps for 1s against 100 queues (1/100 − 1/200) × 200 = 1s; the
// run returns once its last call times out, 500ms later, leaving ~0.5s, and
// 50 rps right after waits it out (p99 far over 20ms). After a further
// cooldown of max(timeout, settle) = 500ms nothing is left: the probe stays
// near 20ms. Rates a -race build still sends on time (#144); the premise holds
// only if they were sent, so a short run fails the test with its numbers.
func TestBreakpoint_ATargetsQueueOutlivesTheStep(t *testing.T) {
	const (
		// 50 rps needs 2.5s of it to carry metrics.MinCount(0.99) = 100 observations:
		// under that many the run reports no p99 at all and the probe reads 0s.
		probeHold = 2500 * time.Millisecond
		// With a gap up to this, ≥ 200ms of the backlog is left and the probe's
		// p99 is ≥ 220ms, over twice the 100ms bound it is judged by.
		maxBacklogGap = 300 * time.Millisecond
	)
	target := stand.Start(stand.Capacity(100, 20*time.Millisecond))
	t.Cleanup(target.Stop)

	run := stepsOn(t, target, 500*time.Millisecond)
	probe := func(rps int, hold time.Duration) engine.MethodReport {
		r, err := run(t.Context(), rps, 0, hold, 2*rps)
		if err != nil {
			t.Fatalf("run %d: %v", rps, err)
		}
		if planned := float64(rps) * hold.Seconds(); float64(r.Sent) < 0.95*planned {
			t.Fatalf("%d rps for %v sent %d of %.0f planned: the premise needs 95%%", rps, hold, r.Sent, planned)
		}
		m := r.Methods[0]
		t.Logf("%d rps for %v: sent %d, p50 %v, p90 %v, p99 %v, start lag p99 %v",
			rps, hold, r.Sent, m.P50.Value, m.P90.Value, m.P99.Value, r.StartLagP99.Value)

		return m
	}

	probe(200, time.Second)
	broken := time.Now()
	got := probe(50, probeHold).P99.Value
	// The backlog is ~0.5s when the broken step returns and shrinks while the
	// runner does its own work between the runs (#346: 1.4s on a loaded -race
	// runner, the probe then met ~70ms). The time from the return to the end of
	// the probe, less its hold, is that gap; it includes the last call's tail,
	// which only lowers the bar for asserting.
	gap := time.Since(broken) - probeHold
	switch {
	case gap > maxBacklogGap:
		t.Logf("the runner took %v between the steps; the backlog was worked off before the probe: premise not checked", gap)
	case got < 100*time.Millisecond:
		t.Errorf("right after a broken step, 50 rps p99 %v: no backlog seen (gap between the steps %v)", got, gap)
	}

	// The probe above ran 1.5s into the backlog and worked it off.
	probe(200, time.Second)
	time.Sleep(500 * time.Millisecond)

	// A backlog B left by the cooldown delays the first calls of the probe,
	// by B, B−10ms, B−20ms… (the stand works a call in 10ms, calls come every
	// 20ms): many calls, never one. Of 75 calls p99 is the slowest one, and on
	// a loaded machine the in-process stand's 20ms timer alone is late by 20ms
	// or more for a call with no queue behind it (#296); p90 is the 8th
	// slowest, over 3 × 20ms = 60ms only for B over 110ms. Without the
	// cooldown B is ~440ms and p90 ~390ms.
	m := probe(50, 1500*time.Millisecond)
	if !m.P90.Defined || m.P90.Value > 60*time.Millisecond {
		t.Errorf("after a cooldown, 50 rps p90 %v (p50 %v, p99 %v), want near the 20ms delay: a queue left holds the first calls back",
			m.P90.Value, m.P50.Value, m.P99.Value)
	}
}

// A target of known capacity is the outside source for "breaks at": the
// stand serves 270 calls a second, and the search must name an interval that
// holds it — held at 244, broke at 305, the steps of ×1.25 from 100 around
// 270. At 305 the queue grows by 1/270 − 1/305 = 0.42ms a call, ~320ms over
// the 2.5s hold: under the 500ms timeout, but p99 ~340ms against the first
// step's ~20ms is past the 3× knee. At 244 nothing queues.
func TestBreakpoint_FindsTheStandsCapacity(t *testing.T) {
	target := stand.Start(stand.Capacity(270, 20*time.Millisecond))
	t.Cleanup(target.Stop)

	plan := breakpoint.Plan{
		From: 100, To: 400, Settle: 500 * time.Millisecond, Hold: 2500 * time.Millisecond,
		Timeout: 500 * time.Millisecond,
	}
	res, err := breakpoint.Search(t.Context(), plan, stepsOn(t, target, plan.Timeout))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if res.Outcome != breakpoint.BrokeBetween || res.Held != 244 || res.Broke != 305 {
		t.Errorf("%v: held %d, broke %d; want BrokeBetween 244 305, the steps around 270", res.Outcome, res.Held, res.Broke)
	}
	for _, step := range res.Steps {
		t.Logf("%d rps: sent %d, failed %d, broken %v (%s)", step.RPS, step.Report.Sent, step.Report.Failed, step.Broken, step.Why)
	}
}

// A probe as short as the settle still measures: from 250 a probe is
// ProbeHold(250) = 2s, the same as the settle. The stand serves 280 calls a
// second: 250 holds, 313 queues 1/280 − 1/313 = 0.38ms a call, ~0.5s over the
// 4.5s hold, past the 3× knee over 20ms. After the 2s cooldown the queue is
// gone, so the probe at 250 recovers, the repeat of 313 breaks again, and the
// search names 250–313. A probe whose settle ate its hold sends nothing
// measured, cannot recover, and the search would stop without the repeat.
func TestBreakpoint_AProbeAsShortAsTheSettleStillMeasures(t *testing.T) {
	target := stand.Start(stand.Capacity(280, 20*time.Millisecond))
	t.Cleanup(target.Stop)

	plan := breakpoint.Plan{
		From: 250, To: 313, Settle: 2 * time.Second, Hold: 4500 * time.Millisecond,
		Timeout: time.Second,
	}
	res, err := breakpoint.Search(t.Context(), plan, stepsOn(t, target, plan.Timeout))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	for _, step := range res.Steps {
		t.Logf("%v %d rps: sent %d, failed %d, broken %v, recovered %v (%s)",
			step.Kind, step.RPS, step.Report.Sent, step.Report.Failed, step.Broken, step.Recovered, step.Why)
	}

	probes, recovered, repeats := 0, 0, 0
	for _, step := range res.Steps {
		switch step.Kind {
		case breakpoint.Probe:
			probes++
			// The product's own rule for a run that sent its schedule; the
			// schedule itself must be the whole ProbeHold after the settle.
			r := step.Report
			if r.Scheduled < breakpoint.ProbeCalls || r.Sent < r.Scheduled-max(1, r.Scheduled/1000) {
				t.Errorf("a probe measured %d of %d scheduled calls, want at least %d scheduled and sent: its whole %v after the settle",
					r.Sent, r.Scheduled, breakpoint.ProbeCalls, breakpoint.ProbeHold(plan.From))
			}
			if step.Recovered {
				recovered++
			}
		case breakpoint.Repeat:
			repeats++
		}
	}
	if probes == 0 || recovered != 1 || repeats != 1 {
		t.Errorf("%d probes, %d recovered, %d repeats; want the first probe to recover and one repeat", probes, recovered, repeats)
	}
	if res.Outcome != breakpoint.BrokeBetween || res.Held != 250 || res.Broke != 313 {
		t.Errorf("%v: held %d, broke %d; want BrokeBetween 250 313", res.Outcome, res.Held, res.Broke)
	}
	if slices.ContainsFunc(res.Notes, func(n string) bool { return strings.Contains(n, "recovery could not be determined") }) {
		t.Errorf("notes %q: recovery was left undetermined", res.Notes)
	}
}

// A target that does not come back after its break: once a call has queued
// over 100ms, it hangs every call from then on. The probes never recover,
// and the search names the break without a repeat.
func TestBreakpoint_ATargetThatDoesNotRecoverIsNamedSo(t *testing.T) {
	var broken atomic.Bool
	limited := stand.Capacity(270, 20*time.Millisecond)
	target := stand.Start(func(c stand.Call) stand.Behavior {
		if broken.Load() {
			return stand.Behavior{Hang: true}
		}
		b := limited(c)
		if b.Delay > 100*time.Millisecond {
			broken.Store(true)
		}

		return b
	})
	t.Cleanup(target.Stop)

	plan := breakpoint.Plan{
		From: 100, To: 400, Settle: 500 * time.Millisecond, Hold: 2500 * time.Millisecond,
		Timeout: 500 * time.Millisecond,
	}
	res, err := breakpoint.Search(t.Context(), plan, stepsOn(t, target, plan.Timeout))
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	recovered := slices.ContainsFunc(res.Notes, func(n string) bool { return strings.Contains(n, "did not recover") })
	if res.Outcome != breakpoint.BrokeBetween || !recovered {
		t.Errorf("%v notes %q, want BrokeBetween that did not recover", res.Outcome, res.Notes)
	}
	if slices.ContainsFunc(res.Steps, func(s breakpoint.Step) bool { return s.Kind == breakpoint.Repeat }) {
		t.Errorf("a repeat ran against a target that never recovered")
	}
}
