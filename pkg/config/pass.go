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

package config

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/yhgrwav/leettest/internal/typo"
	"github.com/yhgrwav/leettest/pkg/share"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// maxLatencyLimit is the longest latency the histogram keeps; a limit must be
// below it, since longer values are cut to it.
const maxLatencyLimit = time.Hour

// minP999Calls is how many observations p99.9 is printed from (#267).
const minP999Calls = 1000

var latencyKeys = []threshold.Key{threshold.P50, threshold.P90, threshold.P95, threshold.P99, threshold.P999}

func passErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrThreshold, fmt.Sprintf(format, args...))
}

const searchPassText = "pass with load.breakpoint: a search has no single p99, use breakpoint.pass.held_rps"

// searchPassErr is the refusal of a pass section on the searched call itself.
func searchPassErr() error {
	return passErr("%s", searchPassText)
}

// resolvePass reads the pass sections into the limits the run is judged by.
// It runs after Validate, so the rates, durations and timeouts it compares
// with are valid.
func (m *MasterConfig) resolvePass() error {
	var errs []error

	search := m.Load.Breakpoint != nil

	for i := range m.Load.Calls {
		call := &m.Load.Calls[i]
		switch {
		case search:
			if call.RawPass != nil {
				errs = append(errs, fmt.Errorf("%s: %w", call.where(i), searchPassErr()))
			}
			for k := range call.Steps {
				if call.Steps[k].RawPass != nil {
					errs = append(errs, fmt.Errorf("%w: load.calls[%d].steps[%d]: %s", ErrThreshold, i, k, searchPassText))
				}
			}
		case call.RawPass != nil:
			limits, err := call.resolvePass(m.Load.Warmup)
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", call.where(i), err))
			} else {
				call.Pass = limits
			}
		}
		if !search {
			errs = append(errs, call.resolveStepsPass(i, m.Load.Warmup)...)
		}
		if call.RawIterationPass != nil {
			switch {
			case search:
				errs = append(errs, passErr("load.calls[%d].iteration_pass is not supported with load.breakpoint", i))
			case call.Scenario == "":
				errs = append(errs, passErr("load.calls[%d].iteration_pass needs a scenario with steps", i))
			default:
				limits, err := readIterationLimits(*call.RawIterationPass)
				if err != nil {
					errs = append(errs, fmt.Errorf("load.calls[%d].iteration_pass: %w", i, err))
				} else {
					call.IterationPass = limits
				}
			}
		}
	}

	if b := m.Load.Breakpoint; b != nil && b.RawPass != nil {
		unit := "requests"
		if m.Load.Calls[0].isScenario() {
			unit = "iterations"
		}

		limit, err := b.resolvePass(m.Load.Calls[0].Timeout, unit)
		if err != nil {
			errs = append(errs, err)
		} else {
			b.Pass = limit
		}
	}

	return errors.Join(errs...)
}

func sortedKeys(raw map[string]any) []string {
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	return keys
}

// passPlan is what a pass section is checked against: the timeout of the row it
// judges and the plan of the call. row and runs are the words of the refusals:
// "call" and "call" for a call and the head of a scenario, "step" and
// "scenario" for a step, whose p999 needs the plan of the call (the iteration is
// the unit of the schedule, a step gets no more calls than the head).
type passPlan struct {
	timeout   time.Duration
	rps       Rate
	duration  time.Duration
	warmup    time.Duration
	row, runs string
	// planned is measured ticks of a staged call (possibly zero). A profile
	// has no legacy rps or duration, so it must never use that budget.
	planned   int
	staged    bool
	iteration bool
}

func (c *Call) resolvePass(warmup time.Duration) (threshold.Limits, error) {
	return readLimits(map[string]any(*c.RawPass),
		passPlan{timeout: c.Timeout, rps: c.RPS, duration: c.Duration, warmup: warmup, row: "call", runs: "call", planned: measuredByStages(c, warmup), staged: c.Stages != nil})
}

// resolveStepsPass reads the pass of each step of call i, an error of a step
// named by its path.
func (c *Call) resolveStepsPass(i int, warmup time.Duration) []error {
	var errs []error
	planned := measuredByStages(c, warmup)

	for k := range c.Steps {
		step := &c.Steps[k]
		if step.RawPass == nil {
			continue
		}

		limits, err := readLimits(map[string]any(*step.RawPass),
			passPlan{timeout: step.Timeout, rps: c.RPS, duration: c.Duration, warmup: warmup, row: "step", runs: "scenario", planned: planned, staged: c.Stages != nil})
		if err != nil {
			errs = append(errs, fmt.Errorf("load.calls[%d].steps[%d]: %w", i, k, err))

			continue
		}
		step.Pass = limits
	}

	return errs
}

// readIterationLimits accepts only the percentiles already measured for the
// entire iteration. Its duration limit is not bounded by the timeout of a
// single RPC; the histogram's range still bounds it.
func readIterationLimits(raw IterationPass) (threshold.Limits, error) {
	for _, key := range sortedKeys(raw) {
		switch threshold.Key(key) {
		case threshold.P50, threshold.P99, threshold.Errors:
		default:
			return threshold.Limits{}, passErr("iteration_pass.%s is not a limit; use p50, p99 or errors%s", key, typo.Hint(key, []string{"p50", "p99", "errors"}))
		}
	}
	return readLimits(raw, passPlan{iteration: true})
}

func readLimits(raw map[string]any, plan passPlan) (threshold.Limits, error) {
	var (
		limits threshold.Limits
		errs   []error
	)

	if len(raw) == 0 {
		return limits, passErr("pass has no limits: set p50, p90, p95, p99, p999 or errors, or leave pass out")
	}

	for _, key := range sortedKeys(raw) {
		if key != string(threshold.Errors) && !slices.Contains(latencyKeys, threshold.Key(key)) {
			errs = append(errs, passErr("pass.%s is not a limit; the keys are p50, p90, p95, p99, p999 and errors%s", key, typo.Hint(key, []string{"p50", "p90", "p95", "p99", "p999", "errors"})))
		}
	}
	if len(errs) > 0 {
		return limits, errors.Join(errs...)
	}

	dest := map[threshold.Key]*time.Duration{
		threshold.P50: &limits.P50, threshold.P90: &limits.P90, threshold.P95: &limits.P95,
		threshold.P99: &limits.P99, threshold.P999: &limits.P999,
	}
	for _, key := range latencyKeys {
		v, set := raw[string(key)]
		if !set {
			continue
		}

		d, err := plan.latencyLimit(key, v)
		if err != nil {
			errs = append(errs, err)

			continue
		}
		*dest[key] = d
	}

	if v, set := raw[string(threshold.Errors)]; set {
		p, err := percentLimit(v, "pass.errors")
		if err != nil {
			errs = append(errs, passErr("%v", err))
		} else {
			limits.Errors = &p
		}
	} else {
		for _, key := range latencyKeys {
			if _, has := raw[string(key)]; has {
				errs = append(errs, passErr("pass.%s needs pass.errors next to it: a target that rejects calls fast passes a latency limit", key))
			}
		}
	}

	return limits, errors.Join(errs...)
}

func (p passPlan) latencyLimit(key threshold.Key, v any) (time.Duration, error) {
	text, ok := v.(string)
	if !ok {
		return 0, passErr("pass.%s is %v, want a duration such as 200ms", key, v)
	}

	d, err := time.ParseDuration(text)
	switch {
	case err != nil:
		return 0, passErr("pass.%s %q is not a duration such as 200ms", key, text)
	case d <= 0:
		return 0, passErr("pass.%s %s is not above zero", key, text)
	case d%time.Microsecond != 0:
		return 0, passErr("pass.%s %s is not whole microseconds: the report prints microseconds, a finer limit cannot be read from it", key, text)
	case !p.iteration && d >= p.timeout:
		return 0, passErr("pass.%s %s is not below the %s's timeout %s: a call that timed out is known only as at least that, so the limit would check nothing",
			key, text, p.row, p.timeout)
	case d >= maxLatencyLimit:
		return 0, passErr("pass.%s %s is not below %s: the histogram keeps no longer latency", key, text, maxLatencyLimit)
	}

	if key == threshold.P999 && p.staged {
		if p.planned < minP999Calls {
			return 0, passErr("pass.p999 needs %d calls measured: the stages plan %d measured calls", minP999Calls, p.planned)
		}
	} else if key == threshold.P999 {
		// ceil(1000s / rps) in whole nanoseconds: rps x duration would
		// overflow int64 for a long run at a high rate.
		rps := time.Duration(p.rps)
		need := (minP999Calls*time.Second + rps - 1) / rps
		if p.duration-p.warmup < need {
			return 0, passErr("pass.p999 needs %d calls measured: at %d rps that is %s after the warm-up, the %s runs %s",
				minP999Calls, p.rps, need, p.runs, p.duration-p.warmup)
		}
	}

	return d, nil
}

// percentLimit reads a share for the config key key. A value that is not a
// string (1, [1%]) is printed as the decoder gave it and refused: no text of
// that kind passes the grammar.
func percentLimit(v any, key string) (share.Percent, error) {
	written, ok := v.(string)
	if !ok {
		written = fmt.Sprint(v)
	}

	return share.Parse(written, key)
}

// resolvePass reads breakpoint.pass; unit is what a step of the plan counts,
// "requests" for a call and "iterations" for a scenario, for the refusals' text.
func (b *Breakpoint) resolvePass(timeout time.Duration, unit string) (threshold.SearchLimit, error) {
	raw := map[string]any(*b.RawPass)

	var errs []error

	for _, key := range sortedKeys(raw) {
		if key != "held_rps" {
			errs = append(errs, passErr("breakpoint.pass.%s is not a limit of a search; the only one is held_rps%s", key, typo.Hint(key, []string{"held_rps"})))
		}
	}
	if len(errs) > 0 {
		return threshold.SearchLimit{}, errors.Join(errs...)
	}

	v, set := raw["held_rps"]
	if !set {
		return threshold.SearchLimit{}, passErr("breakpoint.pass has no held_rps: set it or leave pass out")
	}

	held, err := wholeRate(v, unit)
	if err != nil {
		return threshold.SearchLimit{}, err
	}

	rates, err := b.Plan(timeout, 0).Rates()
	if err != nil {
		return threshold.SearchLimit{}, fmt.Errorf("%w: breakpoint.pass.held_rps: %w", ErrBreakpoint, err)
	}

	below, above := 0, 0

	for _, rate := range rates {
		switch {
		case rate == held:
			return threshold.SearchLimit{HeldRPS: held}, nil
		case rate < held:
			below = rate
		case above == 0:
			above = rate
		}
	}

	switch {
	case below == 0:
		return threshold.SearchLimit{}, passErr("breakpoint.pass.held_rps %d is not a step of the plan: %d is the first", held, above)
	case above == 0:
		return threshold.SearchLimit{}, passErr("breakpoint.pass.held_rps %d is not a step of the plan: %d is the last", held, below)
	default:
		return threshold.SearchLimit{}, passErr("breakpoint.pass.held_rps %d is not a step of the plan: %d or %d", held, below, above)
	}
}

// wholeRate reads held_rps: a whole number as YAML wrote it, never a float or
// a string.
func wholeRate(v any, unit string) (int, error) {
	var n int64

	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	case uint64:
		if x > math.MaxInt32 {
			return 0, passErr("breakpoint.pass.held_rps %d is too large", x)
		}

		n = int64(x)
	default:
		return 0, passErr("breakpoint.pass.held_rps is %v, want a whole number of %s per second", v, unit)
	}

	if n < 1 || n > math.MaxInt32 {
		return 0, passErr("breakpoint.pass.held_rps %d is not a positive whole number of %s per second", n, unit)
	}

	return int(n), nil
}
