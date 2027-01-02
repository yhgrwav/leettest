package engine

import (
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: boundary — a warm-up tick still began its own stage even when it
// is not measured. An exact boundary stop after that result is partial.
func TestProfileWarmup_BegunStageIsNotPending(t *testing.T) {
	start := time.Now()
	stages := []Stage{{StartRPS: 1, TargetRPS: 1, Duration: time.Second}, {StartRPS: 1, TargetRPS: 1, Duration: time.Second}}
	s := NewStats()
	s.setProfile(1, "m", stages)
	s.Start(start, 1500*time.Millisecond)
	tick := start.Add(time.Second)
	s.Record(Result{Method: "m", ScheduledAt: tick, BegunAt: tick, Outcome: Outcome{Category: CategorySuccess, SentAt: tick, DoneAt: tick.Add(time.Millisecond)}})
	r := s.profileReports(time.Second, true)[0].Stages[1]
	if r.State != StagePartial || r.Sent != 0 || r.Samples != 0 {
		t.Errorf("warm-up began stage but sent no measured call: %+v", r)
	}
}

// Ground: contract — each iteration is attributed once by its original tick,
// with the whole-iteration observation and not-sent-first/later semantics.
func TestProfileScenario_WholeIterationStageTallies(t *testing.T) {
	start := time.Now()
	stages := []Stage{{StartRPS: 5, TargetRPS: 5, Duration: time.Second}, {StartRPS: 5, TargetRPS: 5, Duration: time.Second}}
	s := NewStats()
	s.setScenario("flow", []string{"a/One", "a/Two"})
	s.setProfile(1, "flow", stages)
	s.Start(start, 500*time.Millisecond)

	record := func(at, latency time.Duration, category Category, notSent bool, step int) {
		tick := start.Add(at)
		r := iterSuccess(tick, latency)
		r.Category, r.NotSent, r.IterationStep = category, notSent, step
		r.Deadline = tick.Add(time.Second)
		s.Record(r)
	}
	// The warm-up result completes in the next stage; it is not measured.
	record(400*time.Millisecond, 800*time.Millisecond, CategorySuccess, false, 1)
	record(600*time.Millisecond, 500*time.Millisecond, CategorySuccess, false, 1)
	record(800*time.Millisecond, 300*time.Millisecond, CategoryTimeout, true, 1)
	record(time.Second, 80*time.Millisecond, CategorySuccess, false, 1)
	record(1200*time.Millisecond, 400*time.Millisecond, CategoryTimeout, true, 0)
	record(1400*time.Millisecond, 80*time.Millisecond, CategoryServerFault, false, 1)
	record(1600*time.Millisecond, 50*time.Millisecond, CategoryAborted, false, 1)
	record(1800*time.Millisecond, 80*time.Millisecond, CategorySuccess, false, 1)

	profiles := s.profileReports(2*time.Second, false)
	if len(profiles) != 1 || len(profiles[0].Stages) != 2 {
		t.Fatalf("scenario profile missing: %+v", profiles)
	}
	a, b := profiles[0].Stages[0], profiles[0].Stages[1]
	if profiles[0].Scenario != "flow" || profiles[0].Method != "a/One" {
		t.Errorf("profile not attached to its scenario: %+v", profiles[0])
	}
	if a.MeasuredPlanned == nil || *a.MeasuredPlanned != 2 || b.MeasuredPlanned == nil || *b.MeasuredPlanned != 5 {
		t.Errorf("warm-up measured planned counts: %+v, %+v", a, b)
	}
	if a.Iterations == nil || *a.Iterations != 2 || b.Iterations == nil || *b.Iterations != 5 {
		t.Errorf("scenario iteration result counts: %+v, %+v", a, b)
	}
	if a.Planned != 5 || a.Sent != 2 || a.Failed != 1 || a.Samples != 2 {
		t.Errorf("first stage counts whole measured iteration and censored later step, not warm-up: %+v", a)
	}
	if b.Planned != 5 || b.Sent != 4 || b.Failed != 1 || b.Samples != 3 {
		t.Errorf("second stage excludes unsent head, times success/abort, counts sent failure: %+v", b)
	}
	// Independent ledger: the first stage has an exact 500ms iteration and
	// a later-not-sent iteration known only as at least 300ms. The high
	// percentile is a lower bound, not an exact 500ms observation.
	wantDist := metrics.NewLatencies()
	wantDist.Record(500 * time.Millisecond)
	wantDist.RecordCensored(300 * time.Millisecond)
	if want := wantDist.Snapshot().Percentile(0.95); a.P95 != want || a.P95.Exact || !a.P95.Defined {
		t.Errorf("first-stage p95 %+v, want underlying iteration observations %+v", a.P95, want)
	}
	if sc := s.scenarioReports()[0]; a.Samples+b.Samples != sc.Latencies || sc.Iterations != 7 {
		t.Errorf("stage observations %d + %d must cover existing scenario observations %d, 7 iteration results: %+v", a.Samples, b.Samples, sc.Latencies, sc)
	}
}

// Ground: contract — steps of different durations are not additional stage
// samples. An iteration's p95 is calculated from its whole tick-to-end time.
func TestProfileScenario_OneIterationNotTwoStepSamples(t *testing.T) {
	start := time.Now()
	s := NewStats()
	s.setScenario("flow", []string{"a/One", "a/Two"})
	s.setProfile(1, "flow", []Stage{{StartRPS: 1, TargetRPS: 1, Duration: time.Second}})
	s.Start(start, 0)
	for _, r := range okIteration(start, 50*time.Millisecond, 150*time.Millisecond) {
		s.Record(r)
	}
	p := s.profileReports(time.Second, false)[0].Stages[0]
	wantDist := metrics.NewLatencies()
	wantDist.Record(200 * time.Millisecond)
	if p.Samples != 1 || p.Sent != 1 || p.Iterations == nil || *p.Iterations != 1 || p.P95 != wantDist.Snapshot().Percentile(0.95) {
		t.Errorf("stage must contain just the whole 200ms iteration, not step distributions: %+v", p)
	}
	if p.MeasuredPlanned != nil {
		t.Errorf("without warm-up measured_planned must be absent: %+v", p)
	}
}

// Ground: boundary — compare the bounded search with independently walking
// the existing scheduler offset at neighboring instants around each actual
// rounded tick, including ascending/descending ramps with a zero endpoint.
func TestProfileWarmup_TickCountMatchesSchedule(t *testing.T) {
	for from := 0; from <= 8; from++ {
		for to := 0; to <= 8; to++ {
			if from == 0 && to == 0 {
				continue
			}
			stage := Stage{StartRPS: from, TargetRPS: to, Duration: 1100*time.Millisecond + 7*time.Nanosecond}
			var ticks []time.Duration
			for i := 0; ; i++ {
				at, ok := stage.offset(i)
				if !ok {
					break
				}
				ticks = append(ticks, at)
			}
			for _, tick := range ticks {
				for _, cutoff := range []time.Duration{tick - 1, tick, tick + 1} {
					want := 0
					for _, at := range ticks {
						if at >= cutoff {
							want++
						}
					}
					if got := ScheduledAfter([]Stage{stage}, cutoff); got != want {
						t.Fatalf("stage %+v cutoff %v: got %d want %d ticks", stage, cutoff, got, want)
					}
				}
			}
		}
	}
}

// Ground: boundary — one tick per nanosecond for an hour. This also takes
// the large-constant-offset path; measurement budget must not walk trillions
// of ticks or allocate one object per tick.
func TestProfileWarmup_HugeStageCount(t *testing.T) {
	stage := Stage{StartRPS: 1000000000, TargetRPS: 1000000000, Duration: time.Hour}
	cutoff := 59*time.Minute + 5*time.Nanosecond
	want := int(stage.Duration - cutoff)
	if got := ScheduledAfter([]Stage{stage}, cutoff); got != want {
		t.Errorf("huge stage measured ticks = %d, want %d", got, want)
	}
}

// Ground: contract — the ordinary engine setup attaches a profile to a
// scenario, not the repeated raw method names, and leaves an unprofiled
// scenario alone. Only an in-memory fake sender is used.
func TestProfileScenario_EngineRegistersTheIterationProfile(t *testing.T) {
	stages := []Stage{{StartRPS: 20, TargetRPS: 20, Duration: 150 * time.Millisecond}, {StartRPS: 20, TargetRPS: 20, Duration: 150 * time.Millisecond}}
	calls := []Call{
		{Method: "a/One", Timeout: 30 * time.Millisecond, Stages: stages, Scenario: "profiled", Profile: true, Next: []Step{{Method: "a/Two", Timeout: 30 * time.Millisecond}}},
		{Method: "a/One", Timeout: 30 * time.Millisecond, Stages: []Stage{{StartRPS: 10, TargetRPS: 10, Duration: 300 * time.Millisecond}}, Scenario: "another", Next: []Step{{Method: "a/Two", Timeout: 30 * time.Millisecond}}},
	}
	e, err := New(Options{Calls: calls, Sender: FakeSender{Delay: time.Millisecond}, MaxInFlight: 64, Warmup: 50 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := e.Report()
	if len(r.Profiles) != 1 || r.Profiles[0].Scenario != "profiled" || r.Profiles[0].CallIndex != 1 || len(r.Profiles[0].Stages) != 2 {
		t.Fatalf("scenario profile registration: %+v", r.Profiles)
	}
	a, b := r.Profiles[0].Stages[0], r.Profiles[0].Stages[1]
	if a.MeasuredPlanned == nil || *a.MeasuredPlanned != 2 || b.MeasuredPlanned == nil || *b.MeasuredPlanned != 3 || a.Iterations == nil || b.Iterations == nil {
		t.Fatalf("expected 5 measured planned iterations and explicit result tallies: %+v %+v", a, b)
	}
	sc := scenarioOf(t, r, "profiled")
	if *a.Iterations+*b.Iterations != sc.Iterations || a.Sent+b.Sent != sc.Steps[0].Reached-sc.Steps[0].NotSentHere || a.Samples+b.Samples != sc.Latencies {
		t.Errorf("scenario's stage counts must sum to its measured evidence, not the other scenario or step calls: %+v %+v vs %+v", a, b, sc)
	}
}
