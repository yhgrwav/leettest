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
	"slices"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// The states of a profile's stage.
const (
	// StageComplete: the scheduled interval passed. It says nothing of
	// delivery or of the target.
	StageComplete = "complete"
	// StagePartial: the run stopped inside the interval.
	StagePartial = "partial"
	// StagePending: the run stopped before the interval began.
	StagePending = "pending"
)

// ProfileReport is one call's profile stage by stage. CallIndex counts the
// run's calls from 1.
type ProfileReport struct {
	CallIndex int
	Method    string
	// Scenario identifies a whole-iteration profile; Method remains its head row.
	Scenario string
	Stages   []StageReport
}

// StageReport is one stage; a call belongs to it by its planned tick, whenever
// it was sent or ended. Start counts from the start of the run. Planned is the
// ticks of the whole stage; Sent, Failed and Samples follow the rules of the
// method's totals and latencies.
type StageReport struct {
	Index    int
	Start    time.Duration
	Duration time.Duration
	FromRPS  int
	ToRPS    int
	Planned  int
	// MeasuredPlanned is set when the run has a warm-up,
	// including zero for a wholly warm-up stage.
	MeasuredPlanned *int
	// Iterations counts all measured scenario results, including an unsent
	// first step. Nil for profiles of ordinary calls.
	Iterations *int
	Sent       int
	Failed     int
	Samples    int
	P95        metrics.Quantile
	State      string
}

// profileTally is what Record files by stage for one profile call. It is made
// before the run; Record allocates nothing for it.
type profileTally struct {
	callIndex int
	method    string
	scenario  string
	stages    []Stage
	tallies   []stageTally
	// ends is when each stage ends, from the start of the run.
	ends []time.Duration
}

type stageTally struct {
	// seen counts every result of the stage, sent or not.
	seen, sent, failed int
	iterations         int
	latency            *metrics.Latencies
}

// of is the stage a tick at offset from the start of the run belongs to,
// stages being half-open; nil for a tick outside the plan.
func (p *profileTally) of(offset time.Duration) *stageTally {
	if offset < 0 {
		return nil
	}
	// A stage is half-open: a tick at its end is the next one's.
	i, atEnd := slices.BinarySearch(p.ends, offset)
	if atEnd {
		i++
	}
	if i >= len(p.tallies) {
		return nil
	}

	return &p.tallies[i]
}

// setProfile makes stage tallies for a method row or an already registered
// scenario. Scenario names and method row keys share a unique namespace.
func (s *Stats) setProfile(callIndex int, method string, stages []Stage) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p := &profileTally{callIndex: callIndex, method: method, stages: slices.Clone(stages),
		tallies: make([]stageTally, 0, len(stages)), ends: make([]time.Duration, 0, len(stages))}
	if sc := s.scenarios[method]; sc != nil {
		p.scenario = method
		if len(sc.steps) > 0 {
			p.method = sc.steps[0]
		}
	}
	var end time.Duration
	for _, stage := range stages {
		p.tallies = append(p.tallies, stageTally{latency: metrics.NewLatencies()})
		end += stage.Duration
		p.ends = append(p.ends, end)
	}
	if s.profiles == nil {
		s.profiles = make(map[string]*profileTally)
	}
	s.profiles[method] = p
}

// profileReports is every profile with its stages' states: stop is how long
// after the start sending ended, cut whether that was before the plan was done.
func (s *Stats) profileReports(stop time.Duration, cut bool) []ProfileReport {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.profiles) == 0 {
		return nil
	}

	out := make([]ProfileReport, 0, len(s.profiles))
	for _, p := range s.profiles {
		report := ProfileReport{CallIndex: p.callIndex, Method: p.method, Scenario: p.scenario, Stages: make([]StageReport, len(p.stages))}
		var start time.Duration
		for i, stage := range p.stages {
			t := &p.tallies[i]
			dist := t.latency.Snapshot()
			state := StageComplete
			switch {
			case !cut || stop >= start+stage.Duration:
			case stop <= start && t.seen == 0:
				state = StagePending
			default:
				state = StagePartial
			}
			report.Stages[i] = StageReport{
				Index: i + 1, Start: start, Duration: stage.Duration,
				FromRPS: stage.StartRPS, ToRPS: stage.TargetRPS,
				Planned: int(stage.Ticks()), //nolint:gosec // checkPlanBounds keeps a run's ticks in an int
				Sent:    t.sent, Failed: t.failed, Samples: int(dist.Count()),
				P95: dist.Percentile(0.95), State: state,
			}
			if s.warmup > 0 {
				measured := stage.ticksAfter(s.warmup - start)
				report.Stages[i].MeasuredPlanned = &measured
			}
			if p.scenario != "" {
				iterations := t.iterations
				report.Stages[i].Iterations = &iterations
			}
			start += stage.Duration
		}
		out = append(out, report)
	}
	slices.SortFunc(out, func(a, b ProfileReport) int { return a.CallIndex - b.CallIndex })

	return out
}
