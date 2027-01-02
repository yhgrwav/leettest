package engine

import (
	"testing"
	"time"
)

// Ground: boundary — fractional counts, a descending tail, exact stop instants.
func TestProfile_Report(t *testing.T) {
	const sec = time.Second
	stages := []Stage{
		{StartRPS: 0, TargetRPS: 3, Duration: sec},
		{StartRPS: 3, TargetRPS: 0, Duration: sec},
		{StartRPS: 1, TargetRPS: 1, Duration: sec},
	}
	start := time.Now()

	// One answered call planned on each side of the first boundary, answered a
	// second later, and one that never went out.
	record := func(s *Stats, at time.Duration, category Category, notSent bool) {
		s.Record(Result{
			Method: "m", ScheduledAt: start.Add(at), BegunAt: start.Add(at),
			Outcome: Outcome{SentAt: start.Add(at), DoneAt: start.Add(at + sec), Category: category, NotSent: notSent},
		})
	}
	stats := func() *Stats {
		s := NewStats()
		s.setMethodStages("m", stages)
		s.setProfile(1, "m", stages)
		s.Start(start, 0)

		return s
	}

	s := stats()
	record(s, sec-1, CategorySuccess, false)
	record(s, sec, CategoryServerFault, false)
	record(s, sec+1, CategoryTimeout, true)
	got := s.profileReports(3*sec, false)

	if len(got) != 1 || got[0].CallIndex != 1 || got[0].Method != "m" || len(got[0].Stages) != 3 {
		t.Fatalf("profiles = %+v", got)
	}
	a, b, c := got[0].Stages[0], got[0].Stages[1], got[0].Stages[2]
	if a.Planned != 2 || b.Planned != 2 || c.Planned != 1 {
		t.Errorf("planned = %d %d %d, want 2 2 1", a.Planned, b.Planned, c.Planned)
	}
	if a.Sent != 1 || a.Failed != 0 || a.Samples != 1 || !a.P95.Defined {
		t.Errorf("first stage = %+v, want the call planned 1ns before its end", a)
	}
	if b.Sent != 1 || b.Failed != 1 || b.Samples != 0 || b.P95.Defined {
		t.Errorf("second stage = %+v, want one failed refusal and no sample", b)
	}
	if c.Start != 2*sec || c.Sent != 0 || c.State != StageComplete {
		t.Errorf("third stage = %+v", c)
	}

	for _, tc := range []struct {
		stop time.Duration
		want [3]string
	}{
		{0, [3]string{StagePending, StagePending, StagePending}},
		{sec, [3]string{StageComplete, StagePending, StagePending}},
		{sec + 1, [3]string{StageComplete, StagePartial, StagePending}},
		{3 * sec, [3]string{StageComplete, StageComplete, StageComplete}},
	} {
		st := stats().profileReports(tc.stop, true)[0].Stages
		if have := [3]string{st[0].State, st[1].State, st[2].State}; have != tc.want {
			t.Errorf("stop at %v: %v, want %v", tc.stop, have, tc.want)
		}
	}

	// A tick handed out at the boundary began the stage.
	s = stats()
	record(s, sec, CategorySuccess, false)
	if state := s.profileReports(sec, true)[0].Stages[1].State; state != StagePartial {
		t.Errorf("a stage with its first tick out = %q, want partial", state)
	}
	// A plan walked to its end is complete even if the run ended sooner.
	if state := stats().profileReports(2*sec, false)[0].Stages[2].State; state != StageComplete {
		t.Errorf("a walked plan = %q, want complete", state)
	}
}

// Ground: contract — the live target of a falling stage is its peak.
func TestEngine_TargetRateOfAFallingStage(t *testing.T) {
	e := &Engine{opts: Options{Calls: []Call{{Method: "m", Stages: []Stage{{StartRPS: 50, TargetRPS: 10, Duration: time.Second}}}}}}
	if got := e.targetRates()["m"]; got != 50 {
		t.Errorf("target = %d, want 50", got)
	}
}

// Ground: contract — a warm-up profile keeps the whole planned count and
// separately identifies the measured ticks, rather than hiding the stages.
func TestEngine_ProfileRowsWithWarmup(t *testing.T) {
	for _, warmup := range []time.Duration{0, 50 * time.Millisecond} {
		e, err := New(Options{
			Calls:  []Call{{Method: "m", Timeout: time.Second, Profile: true, Stages: []Stage{{StartRPS: 20, TargetRPS: 20, Duration: 200 * time.Millisecond}}}},
			Sender: &FakeSender{}, MaxInFlight: 100, Warmup: warmup,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		report := e.Report()
		if len(report.Profiles) != 1 || len(report.Profiles[0].Stages) != 1 {
			t.Fatalf("warm-up %v: profiles %+v", warmup, report.Profiles)
		}
		stage := report.Profiles[0].Stages[0]
		if stage.Planned != 4 || stage.Sent != report.Sent {
			t.Errorf("warm-up %v: stage %+v, report sent %d", warmup, stage, report.Sent)
		}
		if warmup == 0 && stage.MeasuredPlanned != nil || warmup > 0 && (stage.MeasuredPlanned == nil || *stage.MeasuredPlanned != 3) {
			t.Errorf("warm-up %v: measured planned %v", warmup, stage.MeasuredPlanned)
		}
	}
}
