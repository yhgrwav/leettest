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
	"fmt"
	"math"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// One method as two plain calls (reviews/one-method-twice.md): the first call
// keeps the bare method for a key, the next has "(call k)", and every row
// keeps its own plan, bodies and counts. The key and namespace tests are in
// rowkeys_test.go; the stand counts the sum of both plans in test/measure.

// Ground: contract — assertions 1, 2: two plain calls of one method at
// different rates and durations are two rows, each with its own Sent, sent/s,
// timeout, dataset and latency distribution; the first row stays bare, the
// second is "(call 2)", both say the gRPC method and no scenario; the sender
// still gets the real method. Mutations: the second call keyed bare (one row
// for both), the suffix numbered from 0, the histograms merged by method.
func TestRun_TwoPlainCallsOfOneMethodHaveARowEach(t *testing.T) {
	plainBodies, plainRef := smRecords("plain", 100)
	secondBodies, secondRef := smRecords("second", 100)

	sender := &scripted{do: map[string]func(context.Context, Request) (Outcome, error){
		smGet: func(ctx context.Context, req Request) (Outcome, error) {
			if strings.HasPrefix(string(req.Payload), "second") {
				return reply(40*time.Millisecond, CategorySuccess)(ctx, req)
			}

			return Outcome{Category: CategorySuccess}, nil
		},
	}}

	eng, report := smRun(t, Options{
		Calls: []Call{
			{
				Method: smGet, Timeout: time.Second, Payloads: plainBodies, Dataset: plainRef,
				Stages: []Stage{{StartRPS: 10, TargetRPS: 10, Duration: time.Second}},
			},
			{
				Method: smGet, Timeout: 2 * time.Second, Payloads: secondBodies, Dataset: secondRef,
				Stages: []Stage{{StartRPS: 20, TargetRPS: 20, Duration: 250 * time.Millisecond}},
			},
		},
		Sender:      sender,
		MaxInFlight: 256,
	})

	secondKey := smGet + " (call 2)"
	if len(report.Methods) != 2 {
		t.Fatalf("%d rows, want 2: one per plain call", len(report.Methods))
	}
	first, ok := methodRow(report, smGet)
	if !ok {
		t.Fatalf("no row for the bare %s: the first plain call must stay bare", smGet)
	}
	second, ok := methodRow(report, secondKey)
	if !ok {
		t.Fatalf("no row %q", secondKey)
	}

	for _, m := range []MethodReport{first, second} {
		if m.Scenario != "" || m.Step != 0 || m.GRPCMethod != smGet {
			t.Errorf("%s: scenario %q step %d grpc %q, want none, 0 and %q", m.Method, m.Scenario, m.Step, m.GRPCMethod, smGet)
		}
	}

	if first.Sent != 10 || second.Sent != 5 {
		t.Errorf("sent: first %d, second %d; want 10 and 5, each call's own plan", first.Sent, second.Sent)
	}
	// The first call's window is its sending window (0.9 s of its 1 s plan):
	// 10/0.9 = 11.1 at most. The second's is 0.25 s: 5 over it is 20.
	if math.Abs(first.RPS-10) > 1.5 || math.Abs(second.RPS-20) > 0.5 {
		t.Errorf("sent/s: first %.2f, second %.2f; want about 10 and 20", first.RPS, second.RPS)
	}
	if first.Timeout != time.Second || second.Timeout != 2*time.Second {
		t.Errorf("timeouts: first %v, second %v; want 1s and 2s, each call's own", first.Timeout, second.Timeout)
	}

	if first.Dataset == nil || second.Dataset == nil {
		t.Fatalf("datasets: first %v, second %v; want both", first.Dataset, second.Dataset)
	}
	if first.Dataset.File != "data/plain.jsonl" || second.Dataset.File != "data/second.jsonl" {
		t.Errorf("dataset files %q and %q, want each call's own", first.Dataset.File, second.Dataset.File)
	}
	if first.Dataset.Used != 10 || second.Dataset.Used != 5 {
		t.Errorf("dataset used: first %d, second %d; want 10 and 5", first.Dataset.Used, second.Dataset.Used)
	}

	// The second call's bodies were held 40 ms, the first's answered at once:
	// one distribution for both would read one number under both rows. Too few
	// calls to carry a p99 — the medians say it.
	if first.P50.Value >= 20*time.Millisecond {
		t.Errorf("first row p50 %v, want the at-once answers of its own bodies", first.P50.Value)
	}
	if second.P50.Value < 40*time.Millisecond || second.P50.Value > 200*time.Millisecond {
		t.Errorf("second row p50 %v, want the 40ms its own bodies were held", second.P50.Value)
	}

	smWantTarget(t, eng, smGet, 10)
	smWantTarget(t, eng, secondKey, 20)

	// The key stays out of the request: Invoke needs the real method.
	sent := sender.methods()
	if got := slices.Compact(slices.Sorted(slices.Values(sent))); !slices.Equal(got, []string{smGet}) {
		t.Errorf("the sender got methods %q, want only %q", got, smGet)
	}
}

// Ground: hot path — a repeated plain call is sent, not iterated: one result
// per request, keyed, with no iteration record and no per-request results
// slice. Mutation: launch routing every request that carries a call into
// iterate (the phantom iteration is dropped by Record, so only the pool's
// own results show it).
func TestWorkerPool_RepeatedPlainCallIsSentNotIterated(t *testing.T) {
	call := Call{Method: "a/One", Timeout: time.Second}
	call.key = "a/One (call 2)"
	req := call.newRequest(time.Now())

	got, err := runPool(t.Context(), FakeSender{}, 8, func(in chan<- Request) {
		in <- req
	})
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("%d results for one plain request, want 1 (a repeated plain call is sent, not iterated): %+v", len(got), got)
	}
	if got[0].Method != "a/One (call 2)" || got[0].Iteration || !got[0].IterationTick.IsZero() {
		t.Errorf("result = %q iteration %v tick %v, want the row key, no iteration, no tick", got[0].Method, got[0].Iteration, got[0].IterationTick)
	}
}

// Ground: contract — edge: each plain call keeps its own template count; a
// count kept by the bare method is overwritten by the later call and both
// rows say one number. Mutation: templatesReport by RPC method.
func TestRun_TwoPlainCallsKeepTheirOwnTemplateCounts(t *testing.T) {
	first, second := newCountingTemplate(0), newCountingTemplate(0)

	_, report := smRun(t, Options{
		Calls: []Call{
			{Method: smGet, Template: first.Template, Timeout: time.Second, Stages: []Stage{{StartRPS: 10, TargetRPS: 10, Duration: time.Second}}},
			{Method: smGet, Template: second.Template, Timeout: time.Second, Stages: []Stage{{StartRPS: 20, TargetRPS: 20, Duration: 250 * time.Millisecond}}},
		},
		Sender:      &scripted{},
		MaxInFlight: 256,
	})

	for _, w := range []struct {
		key  string
		last uint64
	}{{smGet, 10}, {smGet + " (call 2)", 5}} {
		m, ok := methodRow(report, w.key)
		switch {
		case !ok:
			t.Errorf("no row %q", w.key)
		case m.Templates == nil:
			t.Errorf("%s: no Templates", w.key)
		case m.Templates.LastSeq != w.last:
			t.Errorf("%s: LastSeq %d, want %d", w.key, m.Templates.LastSeq, w.last)
		}
	}
}

// Ground: contract — assertion 5: a cancel records every plain call on its
// own row: two rows, each with its own aborted count, the run incomplete.
// A record keyed by the bare method puts both calls' aborts on one row.
func TestRun_CancelRecordsEachPlainCallOnItsOwnRow(t *testing.T) {
	var entered atomic.Int64
	sender := &scripted{do: map[string]func(context.Context, Request) (Outcome, error){
		smGet: func(ctx context.Context, _ Request) (Outcome, error) {
			entered.Add(1)
			<-ctx.Done()

			return Outcome{}, fmt.Errorf("send: %w", ctx.Err())
		},
	}}

	eng, err := New(Options{
		Calls: []Call{
			{Method: smGet, Timeout: time.Second, Stages: []Stage{{StartRPS: 10, TargetRPS: 10, Duration: 5 * time.Second}}},
			{Method: smGet, Timeout: time.Second, Stages: []Stage{{StartRPS: 10, TargetRPS: 10, Duration: 5 * time.Second}}},
		},
		Sender:      sender,
		MaxInFlight: 256,
	})
	if err != nil {
		t.Fatalf("new: %v (two plain calls of one method are allowed)", err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- eng.Run(ctx) }()

	deadline := time.Now().Add(5 * time.Second)
	for entered.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if entered.Load() < 2 {
		t.Fatal("the two calls did not both reach the sender")
	}
	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("run: %v, want context.Canceled", err)
	}

	report := eng.Report()
	if !report.Incomplete {
		t.Error("the report does not say the run was cut short")
	}
	first, ok := methodRow(report, smGet)
	second, ok2 := methodRow(report, smGet+" (call 2)")
	if !ok || !ok2 {
		t.Fatalf("rows: bare %v, (call 2) %v; want both", ok, ok2)
	}
	if first.Aborted < 1 || second.Aborted < 1 {
		t.Errorf("aborted: first %d, second %d; want each call's own", first.Aborted, second.Aborted)
	}
	if report.Aborted != first.Aborted+second.Aborted {
		t.Errorf("run aborted %d, rows %d + %d: the aborts are not the two rows'", report.Aborted, first.Aborted, second.Aborted)
	}
}

// GUARD (green at once): the stop monitor's source judges the two rows apart:
// Recent names each by its key with its own failed share.
// Ground: contract — assertion 5, stop_on_errors judges a row, not a method.
func TestRecent_TwoPlainCallsAreJudgedApart(t *testing.T) {
	start := time.Unix(1_000, 0)
	stats := reserved(start, 0)

	stats.Record(finishing(start, smGet, 0, time.Second, CategorySuccess))
	stats.Record(finishing(start, smGet+" (call 2)", 0, time.Second, CategoryServerFault))
	stats.Record(finishing(start, smGet+" (call 2)", 0, 1200*time.Millisecond, CategoryServerFault))

	got := stats.Recent(nil, start.Add(2500*time.Millisecond), 5)
	if len(got) != 2 {
		t.Fatalf("%d rows in the window, want 2: %+v", len(got), got)
	}
	first := recentFor(t, got, smGet)
	second := recentFor(t, got, smGet+" (call 2)")
	if first.Failed != 0 || first.Total != 1 {
		t.Errorf("the bare row: %d failed of %d, want 0 of 1", first.Failed, first.Total)
	}
	if second.Failed != 2 || second.Total != 2 {
		t.Errorf("the (call 2) row: %d failed of %d, want 2 of 2", second.Failed, second.Total)
	}
}

// Ground: contract — assertion 1, the live view: the planned rate of a
// repeated plain call is its own plan, looked up by the row key; a plain-only
// plan used to skip the keys (scenarioKeys), so the "(call 2)" row found no
// call and said 0. Mutation: scenarioKeys without the plain repeats.
func TestStatsExportInto_PlannedRPSOfARepeatedPlainCallIsItsPlans(t *testing.T) {
	stats, _ := startedStats(0, smGet, smGet+" (call 2)")
	calls := []Call{rkPlain(smGet), rkPlain(smGet)}
	calls[0].Stages = []Stage{{StartRPS: 10, TargetRPS: 10, Duration: time.Hour}}
	calls[1].Stages = []Stage{{StartRPS: 20, TargetRPS: 20, Duration: time.Hour}}

	view := exportOf(stats, calls...)

	rates := map[string]float64{}
	for _, m := range view.Methods {
		rates[m.Name] = m.PlannedRPS
	}
	if rates[smGet] != 10 {
		t.Errorf("planned rps of %q = %v, want 10 (the first call's plan)", smGet, rates[smGet])
	}
	if rates[smGet+" (call 2)"] != 20 {
		t.Errorf("planned rps of %q = %v, want 20 (the second call's own plan)", smGet+" (call 2)", rates[smGet+" (call 2)"])
	}
}
