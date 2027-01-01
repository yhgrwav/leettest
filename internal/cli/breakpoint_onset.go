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
	"math"
	"math/big"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

const onsetMinSamples = 10000

type onsetPoint struct {
	sent      int
	low, high time.Duration
}

type onsetTrend int

const (
	onsetUncertain onsetTrend = iota
	onsetBelow
	onsetAbove
)

func onsetProduct(value time.Duration, sent int, scale int64) *big.Int {
	n := new(big.Int).Mul(big.NewInt(int64(value)), big.NewInt(int64(sent)))
	return n.Mul(n, big.NewInt(scale))
}

// All original steps have the same measured window, so the exact count
// ratio is also the exact offered-rate ratio. Compare both bucket edges with
// a 10% margin; widened intervals must not be reduced to their midpoint.
func onsetTransition(a, b onsetPoint) onsetTrend {
	if onsetProduct(b.low, a.sent, 10).Cmp(onsetProduct(a.high, b.sent, 11)) > 0 {
		return onsetAbove
	}
	if onsetProduct(b.high, a.sent, 10).Cmp(onsetProduct(a.low, b.sent, 11)) <= 0 {
		return onsetBelow
	}
	return onsetUncertain
}

func onsetQuantile(r engine.Report, scenario bool, n int) (metrics.Quantile, bool) {
	for i := range r.Methods {
		m := &r.Methods[i]
		if m.Failed != 0 || m.Aborted != 0 || m.NotSent != 0 || m.Invalid != 0 || m.Censored != 0 || m.Latencies != m.Sent {
			return metrics.Quantile{}, false
		}
	}
	if scenario {
		if len(r.Scenarios) != 1 {
			return metrics.Quantile{}, false
		}
		s := r.Scenarios[0]
		return s.P99, s.Iterations == n && s.Latencies == n && s.Censored == 0 && s.ByCategory[engine.CategorySuccess] == n
	}
	if len(r.Methods) != 1 || r.Methods[0].Sent != n {
		return metrics.Quantile{}, false
	}
	return r.Methods[0].P99, true
}

func onsetObservation(step *breakpoint.Step, run *RunReport, scenario bool, measured time.Duration) (point onsetPoint, reason string) {
	r := &step.Report
	n := headSent(*r)
	if r.Incomplete || r.CapHit != nil || r.RequestRejected || r.DatasetExhausted != nil || r.SeqOverflow != nil ||
		r.Failed != 0 || r.Aborted != 0 || r.NotSent != 0 || r.Scheduled != n || r.Planned <= 0 ||
		r.SendingEnded != r.Planned || r.Warmup < 0 || r.Planned-r.Warmup != measured {
		return onsetPoint{}, "a step did not complete successfully" // lang:key
	}
	switch step.Cause {
	case breakpoint.NoCause, breakpoint.CauseP99Limit, breakpoint.CauseP99VsBase:
	default:
		return onsetPoint{}, "a step was limited or invalid" // lang:key
	}
	if r.GeneratorDecidedTail() {
		return onsetPoint{}, "a step was limited or invalid" // lang:key
	}
	if n < onsetMinSamples {
		return onsetPoint{}, "fewer than 10000 successful observations in a step" // lang:key
	}
	q, ok := onsetQuantile(*r, scenario, n)
	clock := run.ClockStep
	if !ok || !q.Defined || !q.Exact || clock <= 0 || run.ClockStepBefore <= 0 || clock < run.ClockStepBefore ||
		q.Low <= clock || q.Value < q.Low || q.Value > time.Duration(math.MaxInt64)-clock {
		return onsetPoint{}, "a step has no comparable p99 bounds" // lang:key
	}
	return onsetPoint{sent: n, low: q.Low - clock, high: q.Value + clock}, ""
}

func onsetRate(n int, measured time.Duration) string {
	x := new(big.Int).Mul(big.NewInt(int64(n)), big.NewInt(int64(time.Second)))
	return new(big.Rat).SetFrac(x, big.NewInt(int64(measured))).RatString()
}

// onsetLine uses the first adjacent below/above/above transitions, never
// jumping over an uncertain pair or a missing original step. Recovery probes
// and repeats are not new rates. The observation does not revise the search.
func (l ReportLanguage) onsetLine(run BreakpointRun) string {
	unknown := func(reason string) string { return l.format("p99 growth onset: not determined (%s)", l.text(reason)) }
	switch run.Result.Outcome {
	case breakpoint.HeldThroughout, breakpoint.BrokeBetween, breakpoint.BrokeAtFirst:
	default:
		return unknown("the search was invalid or interrupted") // lang:key
	}
	rates, err := run.Plan.Rates()
	measured := run.Plan.Hold - run.Plan.Settle
	if err != nil || measured <= 0 || len(run.Runs) != len(run.Result.Steps) {
		return unknown("missing step evidence") // lang:key
	}
	scenario := run.Scenario != ""
	unit := l.rateUnit(scenario)
	var prev, start, firstRise onsetPoint
	last := onsetUncertain
	index := 0
	for i := range run.Result.Steps {
		step := &run.Result.Steps[i]
		if step.Kind == breakpoint.Repeat || step.Kind == breakpoint.Probe {
			continue
		}
		if step.Kind != breakpoint.RateStep || index >= len(rates) || step.RPS != rates[index] {
			return unknown("missing step evidence") // lang:key
		}
		point, reason := onsetObservation(step, &run.Runs[i], scenario, measured)
		if reason != "" {
			return unknown(reason)
		}
		index++
		if index > 1 {
			if point.sent <= prev.sent {
				return unknown("measured rates did not rise") // lang:key
			}
			trend := onsetTransition(prev, point)
			switch trend {
			case onsetUncertain:
				return unknown("p99 growth is uncertain between two steps") // lang:key
			case onsetBelow:
				firstRise = onsetPoint{}
			case onsetAbove:
				if index == 2 {
					return unknown("no earlier stable step") // lang:key
				}
				if last == onsetBelow {
					start, firstRise = prev, point
				} else if firstRise.sent > 0 {
					return l.format("p99 growth onset: (%s, %s] %s, confirmed at %s %s (client observation)",
						onsetRate(start.sent, measured), onsetRate(firstRise.sent, measured), unit, onsetRate(point.sent, measured), unit)
				}
			}
			last = trend
		}
		prev = point
	}
	return unknown("no confirmed sustained growth") // lang:key
}
