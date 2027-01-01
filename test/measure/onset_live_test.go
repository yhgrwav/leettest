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
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/clock"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

const (
	onsetHold        = 30 * time.Second // the first 5 seconds are settle, not measured
	onsetSettle      = 5 * time.Second
	onsetMaxArrivals = 78_000 // 30 * (500+600+700+800); no retries or extra steps
)

type onsetProfile struct {
	name               string
	delays             [4]time.Duration
	noise, spike, want bool
}

type onsetArrival struct {
	number, stage, local int
	delay                time.Duration
}

type onsetJournal struct {
	mu                  sync.Mutex
	phase, base, excess int
	profile             onsetProfile
	entries             []onsetArrival
}

func (j *onsetJournal) begin(stage, base int) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.phase, j.base = stage, base
}

// The stand, not the generator, records each received request's selected
// delay. The storage is capped at exactly the nominal plan's arrivals.
func (j *onsetJournal) answer(c stand.Call) stand.Behavior {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.phase < 0 || j.phase >= len(j.profile.delays) || c.N < 1 || c.N > len(j.entries) {
		j.excess++
		return stand.Behavior{Delay: 20 * time.Millisecond}
	}
	local := c.N - j.base
	delay := j.profile.delays[j.phase]
	if j.profile.spike && j.phase == 2 && local > 10500 && local <= 11200 {
		// 700 rps, a one-second burst 10s into the measured window.
		delay = 80 * time.Millisecond
	}
	if j.profile.noise {
		delay += time.Duration(local%3-1) * time.Millisecond
	}
	j.entries[c.N-1] = onsetArrival{number: c.N, stage: j.phase, local: local, delay: delay}

	return stand.Behavior{Delay: delay}
}

type onsetStepEvidence struct {
	RPS                                                                                                                        int `json:"rps"`
	Arrived, Answered, Sent, WarmupSent, Failed, WarmupFailed, NotSent, WarmupNotSent, Aborted, Scheduled, Latencies, Censored int
	ClockBefore, ClockAfter, P99Low, P99High, StartLagP99, Duration, Planned, Warmup                                           time.Duration
	Defined, Exact, GeneratorLate, GeneratorTail, Incomplete, CoarseClock                                                      bool
	ScheduleNotExact                                                                                                           []string
}

type onsetEvidence struct {
	GoVersion      string
	Profile        string
	Steps          []onsetStepEvidence
	Outcome        string
	SearchError    string
	ExcessArrivals int
}

func onsetCSV(path string, header []string, rows int, row func(int) []string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	w := csv.NewWriter(f)
	if err := w.Write(header); err != nil {
		return errors.Join(err, f.Close())
	}
	for i := range rows {
		if err := w.Write(row(i)); err != nil {
			return errors.Join(err, f.Close())
		}
	}
	w.Flush()
	return errors.Join(w.Error(), f.Close())
}

func onsetSave(t *testing.T, dir string, target *stand.Stand, journal *onsetJournal, evidence onsetEvidence, text string) {
	t.Helper()
	arrivals, holds := target.Arrivals(), target.Holds()
	journal.mu.Lock()
	defer journal.mu.Unlock()
	evidence.ExcessArrivals = journal.excess
	raw, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Error(err)
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "steps.json"), raw, 0o600); err != nil {
		t.Error(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "report.txt"), []byte(text), 0o600); err != nil {
		t.Error(err)
	}
	if err := onsetCSV(filepath.Join(dir, "arrivals.csv"), []string{"arrival_number", "since_first_ns", "step", "step_arrival", "selected_delay_ns"}, len(arrivals), func(i int) []string {
		var e onsetArrival
		if i < len(journal.entries) {
			e = journal.entries[i]
		}
		return []string{strconv.Itoa(i + 1), strconv.FormatInt(arrivals[i].Sub(arrivals[0]).Nanoseconds(), 10), strconv.Itoa(e.stage + 1), strconv.Itoa(e.local), strconv.FormatInt(e.delay.Nanoseconds(), 10)}
	}); err != nil {
		t.Error(err)
	}
	if err := onsetCSV(filepath.Join(dir, "holds.csv"), []string{"completion_number", "actual_hold_ns"}, len(holds), func(i int) []string {
		return []string{strconv.Itoa(i + 1), strconv.FormatInt(holds[i].Nanoseconds(), 10)}
	}); err != nil {
		t.Error(err)
	}
}

// The expected counts come from the chosen stand profile and the plan, never
// from the generator's counters. Check the entire journal range for the step.
func onsetCheckJournal(t *testing.T, j *onsetJournal, phase, base, count, rps int) {
	t.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.excess != 0 || base+count > len(j.entries) {
		t.Fatalf("journal exceeded plan: %d extra", j.excess)
	}
	var spikeCount int
	for i := range count {
		e := j.entries[base+i]
		if e.number != base+i+1 || e.stage != phase || e.local != i+1 {
			t.Fatalf("wrong journal identity at arrival %d: %+v", base+i+1, e)
		}
		want := j.profile.delays[phase]
		if j.profile.spike && phase == 2 && i >= rps*15 && i < rps*16 {
			want = 80 * time.Millisecond
			spikeCount++
		}
		if j.profile.noise {
			switch (i + 1) % 3 {
			case 0:
				want -= time.Millisecond
			case 2:
				want += time.Millisecond
			}
		}
		if e.delay != want {
			t.Fatalf("arrival %d chose %v, want %v", e.number, e.delay, want)
		}
	}
	if j.profile.spike && phase == 2 && spikeCount != rps {
		t.Fatalf("spike %d arrivals, want %d", spikeCount, rps)
	}
}

// Ground: signal — real TCP gRPC calls reach an isolated stand whose independent
// profile has a known acceleration, flat/noisy plateau or unconfirmed spike.
// The test is explicitly opt-in: five profiles take about ten minutes. Run only
// on Linux, one load test at a time, and write all raw evidence to a fresh folder.
func TestLiveSearchOnset(t *testing.T) {
	if os.Getenv("LEETTEST_LIVE_SEARCH_ONSET") != "1" || runtime.GOOS != "linux" {
		t.Skip("opt in to the Linux live search onset acceptance test")
	}
	base := os.Getenv("LEETTEST_SEARCH_ONSET_EVIDENCE_DIR")
	if !filepath.IsAbs(base) {
		t.Fatal("LEETTEST_SEARCH_ONSET_EVIDENCE_DIR must be an absolute existing directory")
	}
	if stat, err := os.Stat(base); err != nil || !stat.IsDir() {
		t.Fatal("LEETTEST_SEARCH_ONSET_EVIDENCE_DIR must be an existing directory")
	}
	ms := time.Millisecond
	rising := [4]time.Duration{20 * ms, 20 * ms, 40 * ms, 80 * ms}
	flat := [4]time.Duration{20 * ms, 20 * ms, 20 * ms, 20 * ms}
	profiles := []onsetProfile{
		{name: "clean", delays: rising, want: true},
		{name: "clean-repeat", delays: rising, want: true},
		{name: "noisy", delays: rising, noise: true, want: true},
		{name: "flat-noisy", delays: flat, noise: true},
		{name: "brief-spike", delays: flat, noise: true, spike: true},
	}
	for _, profile := range profiles {
		if !t.Run(profile.name, func(t *testing.T) { runOnsetProfile(t, base, profile) }) {
			return
		}
	}
}

func runOnsetProfile(t *testing.T, base string, profile onsetProfile) {
	t.Helper()
	dir := filepath.Join(base, profile.name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatalf("create fresh profile folder: %v", err)
	}
	journal := &onsetJournal{phase: -1, profile: profile, entries: make([]onsetArrival, onsetMaxArrivals)}
	lis, listenErr := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatal(listenErr)
	}
	target := stand.StartOn(lis, journal.answer)
	evidence := onsetEvidence{GoVersion: runtime.Version(), Profile: profile.name}
	var reportText string
	t.Cleanup(func() { target.Stop(); onsetSave(t, dir, target, journal, evidence, reportText) })

	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	defer cancel()
	sender := grpcsender.New(grpcsender.Options{Target: target.Target(), DialOptions: []grpc.DialOption{target.DialOption()}})
	t.Cleanup(func() { _ = sender.Close() })
	if err := sender.Connect(ctx); err != nil {
		t.Fatal(err)
	}

	plan := breakpoint.Plan{From: 500, To: 800, Step: 100, Hold: onsetHold, Settle: onsetSettle, Timeout: time.Second, P99Limit: 300 * time.Millisecond}
	var runs []cli.RunReport
	step := 0
	result, err := breakpoint.Search(ctx, plan, func(ctx context.Context, rps int, settle, hold time.Duration, maxInFlight int) (engine.Report, error) {
		// If a step breaks, no extra repeat/probe traffic is allowed in this
		// fixture. Preserve its evidence, then stop; a red run stays red.
		if step >= 4 || rps != 500+step*100 || settle != onsetSettle || hold != onsetHold {
			return engine.Report{}, fmt.Errorf("unexpected extra search step %d at %d rps", step, rps)
		}
		count0, answered0 := len(target.Arrivals()), len(target.Holds())
		journal.begin(step, count0)
		before := clock.StepOf(time.Now)
		eng, err := engine.New(engine.Options{
			Calls:  []engine.Call{{Method: target.Method(), Timeout: plan.Timeout, Stages: []engine.Stage{{StartRPS: rps, TargetRPS: rps, Duration: hold}}}},
			Sender: sender, MaxInFlight: maxInFlight, Warmup: settle, WaitFloor: engine.WaitFloorFor(before), ClockStep: before,
		})
		if err != nil {
			return engine.Report{}, err
		}
		runErr := eng.Run(ctx)
		raw := eng.Report()
		after := clock.StepOf(time.Now)
		run := cli.RunReport{Report: raw, ClockStepBefore: before, ClockStep: max(before, after)}
		runs = append(runs, run)
		arrived, answered := len(target.Arrivals())-count0, len(target.Holds())-answered0
		ev := onsetStepEvidence{RPS: rps, Arrived: arrived, Answered: answered, Sent: raw.Sent, WarmupSent: raw.WarmupSent, Failed: raw.Failed, WarmupFailed: raw.WarmupFailed, NotSent: raw.NotSent, WarmupNotSent: raw.WarmupNotSent, Aborted: raw.Aborted, Scheduled: raw.Scheduled, ClockBefore: before, ClockAfter: after, StartLagP99: raw.StartLagP99.Value, Duration: raw.Duration, Planned: raw.Planned, Warmup: raw.Warmup, GeneratorLate: cli.GeneratorLate(run), GeneratorTail: raw.GeneratorDecidedTail(), Incomplete: raw.Incomplete, CoarseClock: cli.ClockTooCoarse(run), ScheduleNotExact: raw.ScheduleNotExact}
		if len(raw.Methods) == 1 {
			m := raw.Methods[0]
			ev.P99Low, ev.P99High = m.P99.Low, m.P99.Value
			ev.Defined, ev.Exact = m.P99.Defined, m.P99.Exact
			ev.Latencies, ev.Censored = m.Latencies, m.Censored
		}
		evidence.Steps = append(evidence.Steps, ev)
		t.Logf("%+v", ev)
		if runErr != nil {
			return raw, runErr
		}
		wantAll := rps * 30
		wantMeasured := rps * 25
		if arrived != wantAll || answered != wantAll || raw.Sent != wantMeasured || raw.Scheduled != wantMeasured || raw.WarmupSent != rps*5 ||
			raw.Failed != 0 || raw.WarmupFailed != 0 || raw.NotSent != 0 || raw.WarmupNotSent != 0 || raw.Aborted != 0 ||
			ev.GeneratorLate || ev.GeneratorTail || ev.Incomplete || ev.CoarseClock || len(raw.ScheduleNotExact) > 0 || before <= 0 || after <= 0 ||
			len(raw.Methods) != 1 || !ev.Defined || !ev.Exact || ev.Censored != 0 || ev.Latencies != wantMeasured || ev.P99High > plan.P99Limit {
			return raw, fmt.Errorf("step %d failed independent evidence checks", rps)
		}
		minimumHold := profile.delays[step]
		if profile.noise {
			minimumHold -= time.Millisecond
		}
		for _, held := range target.Holds()[answered0:] {
			if held < minimumHold {
				return raw, fmt.Errorf("stand answered before its selected minimum delay: %v < %v", held, minimumHold)
			}
		}
		onsetCheckJournal(t, journal, step, count0, wantAll, rps)
		step++
		return raw, nil
	})
	evidence.Outcome = fmt.Sprint(result.Outcome)
	if err != nil {
		evidence.SearchError = err.Error()
		t.Fatal(err)
	}
	var out bytes.Buffer
	cli.PrintBreakpoint(&out, cli.BreakpointRun{Language: cli.English, Target: target.Target(), Method: target.Method(), Plan: plan, Result: result, Runs: runs, Connections: 1})
	reportText = out.String()
	t.Log(reportText)
	if result.Outcome != breakpoint.HeldThroughout || result.Held != 800 || len(result.Steps) != 4 || step != 4 {
		t.Fatalf("limit or step count changed: %+v", result)
	}
	if profile.want {
		if !strings.Contains(reportText, "p99 growth onset: (600, 700]") || !strings.Contains(reportText, "confirmed at 800") {
			t.Fatal("expected onset (600,700], confirmed at 800")
		}
	} else if !strings.Contains(reportText, "p99 growth onset: not determined") || strings.Contains(reportText, "confirmed at ") {
		t.Fatal("false confirmed onset")
	}
}
