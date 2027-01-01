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
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

var slowOrigin = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

func slowFixture(row string, n int, latency, sendLag time.Duration) (Result, SlowCallWire) {
	r := Result{
		Method: row, ScheduledAt: slowOrigin,
		Outcome: Outcome{Category: CategorySuccess, SentAt: slowOrigin.Add(sendLag), DoneAt: slowOrigin.Add(latency)},
	}
	return r, SlowCallWire{RequestID: fmt.Sprintf("%032x", n), SentAt: r.SentAt, DoneAt: r.DoneAt}
}

// Ground: contract — ten independent RPC examples per method row, even when
// two scenario steps use the same RPC. Arrival, duplicate and ties cannot
// decide which observed records are retained.
func TestSlowestCallsTopTen(t *testing.T) {
	calls := keyedCalls([]Call{{Method: "a.B/M", Scenario: "flow", Next: []Step{{Method: "a.B/M"}}}})
	a, b := calls[0].keyAt(0), calls[0].keyAt(1)
	if a == b {
		t.Fatal("fixture has no separate step identities")
	}
	l := slowestFor(calls)
	for n := 0; n < 12; n++ {
		r, w := slowFixture(a, n, time.Duration(10+n/2), time.Duration(3-2*(n%2)))
		if n >= 10 {
			// Both values tie on duration and observed send; lexical ID wins.
			r.SentAt, w.SentAt = slowOrigin, slowOrigin
		}
		l.offer(r, w, slowOrigin)
		if n == 11 {
			l.offer(r, w, slowOrigin) // a duplicate does not consume another slot
		}
	}
	r, w := slowFixture(b, 100, 100, 1)
	l.offer(r, w, slowOrigin)
	r.Method = "not-a-planned-row"
	l.offer(r, w, slowOrigin)
	rows := []MethodReport{{Method: a}, {Method: b}}
	l.fill(rows)
	if got := len(rows[0].SlowestCalls); got != 10 {
		t.Fatalf("first row retained %d, want ten", got)
	}
	for i, n := range []int{10, 11, 9, 8, 7, 6, 5, 4, 3, 2} {
		item := rows[0].SlowestCalls[i]
		if item.RequestID != fmt.Sprintf("%032x", n) || item.Latency != time.Duration(10+n/2) || item.Category != CategorySuccess {
			t.Errorf("row rank %d does not carry the expected observation %d", i, n)
		}
	}
	if len(rows[1].SlowestCalls) != 1 || rows[1].SlowestCalls[0].RequestID != w.RequestID {
		t.Fatal("second row mixed with first")
	}
	// The caller cannot change the collector's retained evidence.
	rows[0].SlowestCalls[0].RequestID = "changed"
	l.fill(rows)
	if rows[0].SlowestCalls[0].RequestID != fmt.Sprintf("%032x", 10) {
		t.Fatal("report aliases retained storage")
	}
	// Offer precisely the same values backwards.
	reverse := slowestFor(calls)
	for n := 11; n >= 0; n-- {
		r, w := slowFixture(a, n, time.Duration(10+n/2), time.Duration(3-2*(n%2)))
		if n >= 10 {
			r.SentAt, w.SentAt = slowOrigin, slowOrigin
		}
		reverse.offer(r, w, slowOrigin)
	}
	reversed := []MethodReport{{Method: a}}
	reverse.fill(reversed)
	if len(reversed[0].SlowestCalls) != 10 {
		t.Fatal("reverse order lost the top ten")
	}
	for i := range rows[0].SlowestCalls {
		if rows[0].SlowestCalls[i] != reversed[0].SlowestCalls[i] {
			t.Fatalf("arrival order decided rank %d", i)
		}
	}
}

// Ground: only complete raw observations of qualifying categories count; a
// fallback timestamp or a censored deadline is not a slow-call observation.
func TestSlowestCallsEligibility(t *testing.T) {
	const row = "a.B/M"
	for _, tc := range []struct {
		name string
		want bool
		edit func(*Result, *SlowCallWire)
	}{
		{"success", true, nil},
		{"target rejection", true, func(r *Result, _ *SlowCallWire) { r.Category = CategoryClientFault }},
		{"overload", true, func(r *Result, _ *SlowCallWire) { r.Category = CategoryOverload }},
		{"failure", true, func(r *Result, _ *SlowCallWire) { r.Category = CategoryServerFault }},
		{"reply assertion rejected", true, func(r *Result, _ *SlowCallWire) { r.Category = CategoryBadResponse }},
		{"early target timeout", true, func(r *Result, _ *SlowCallWire) {
			r.Category, r.CodeFromTarget, r.Deadline = CategoryTimeout, true, slowOrigin.Add(time.Second)
		}},
		{"client timeout", false, func(r *Result, _ *SlowCallWire) {
			r.Category, r.Deadline = CategoryTimeout, slowOrigin.Add(time.Second)
		}},
		{"late target timeout", false, func(r *Result, _ *SlowCallWire) {
			r.Category, r.CodeFromTarget, r.Deadline = CategoryTimeout, true, r.DoneAt
		}},
		{"not sent", false, func(r *Result, _ *SlowCallWire) { r.NotSent = true }},
		{"iteration summary", false, func(r *Result, _ *SlowCallWire) { r.Iteration = true }},
		{"aborted", false, func(r *Result, _ *SlowCallWire) { r.Category = CategoryAborted }},
		{"unreachable", false, func(r *Result, _ *SlowCallWire) { r.Category = CategoryUnreachable }},
		{"cut off", false, func(r *Result, _ *SlowCallWire) { r.Category = CategoryCutOff }},
		{"client error", false, func(r *Result, _ *SlowCallWire) { r.Category = CategoryClientError }},
		{"unclassified", false, func(r *Result, _ *SlowCallWire) { r.Category = CategoryUnknown }},
		{"warm-up plain", false, func(r *Result, _ *SlowCallWire) { r.ScheduledAt = slowOrigin.Add(-time.Nanosecond) }},
		{"warm-up scenario step", false, func(r *Result, _ *SlowCallWire) { r.IterationTick = slowOrigin.Add(-time.Nanosecond) }},
		{"missing payload event despite fallback", false, func(_ *Result, w *SlowCallWire) { w.SentAt = time.Time{} }},
		{"missing end event despite fallback", false, func(_ *Result, w *SlowCallWire) { w.DoneAt = time.Time{} }},
		{"raw end mismatch", false, func(_ *Result, w *SlowCallWire) { w.DoneAt = w.DoneAt.Add(1) }},
		{"raw send mismatch", false, func(_ *Result, w *SlowCallWire) { w.SentAt = w.SentAt.Add(1) }},
		{"missing id", false, func(_ *Result, w *SlowCallWire) { w.RequestID = "" }},
		{"oversize id", false, func(_ *Result, w *SlowCallWire) { w.RequestID = strings.Repeat("a", 4096) }},
		{"hostile id", false, func(_ *Result, w *SlowCallWire) { w.RequestID = strings.Repeat("a", 31) + "<" }},
		{"uppercase id", false, func(_ *Result, w *SlowCallWire) { w.RequestID = strings.Repeat("A", 32) }},
		{"sent before scheduled", false, func(r *Result, w *SlowCallWire) { r.SentAt, w.SentAt = r.ScheduledAt.Add(-1), r.ScheduledAt.Add(-1) }},
		{"ended before sent", false, func(r *Result, w *SlowCallWire) { r.DoneAt, w.DoneAt = r.SentAt.Add(-1), r.SentAt.Add(-1) }},
		{"saturated duration", false, func(r *Result, w *SlowCallWire) {
			r.DoneAt, w.DoneAt = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
		}},
		{"unencodable send timestamp", false, func(r *Result, w *SlowCallWire) {
			r.ScheduledAt = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)
			r.SentAt, r.DoneAt, w.SentAt, w.DoneAt = r.ScheduledAt, r.ScheduledAt, r.ScheduledAt, r.ScheduledAt
		}},
		{"exact zero", true, func(r *Result, w *SlowCallWire) {
			r.SentAt, r.DoneAt, w.SentAt, w.DoneAt = r.ScheduledAt, r.ScheduledAt, r.ScheduledAt, r.ScheduledAt
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := slowestFor([]Call{{Method: row}})
			r, w := slowFixture(row, 1, 10*time.Millisecond, time.Millisecond)
			if tc.edit != nil {
				tc.edit(&r, &w)
			}
			l.offer(r, w, slowOrigin)
			rows := []MethodReport{{Method: row}}
			l.fill(rows)
			if rows[0].SlowestCalls == nil {
				t.Fatal("enabled empty row must not become an omitted row")
			}
			if got := len(rows[0].SlowestCalls); (got == 1) != tc.want {
				t.Errorf("retained %d, want observation=%t", got, tc.want)
			}
		})
	}
}

func TestSlowestCallsConcurrentFill(t *testing.T) {
	l := slowestFor([]Call{{Method: "m"}})
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := range 100 {
			r, w := slowFixture("m", i, time.Duration(i+1), 0)
			l.offer(r, w, slowOrigin)
		}
	})
	for range 100 {
		rows := []MethodReport{{Method: "m"}}
		l.fill(rows)
		if len(rows[0].SlowestCalls) > 10 {
			t.Error("over-cap report")
		}
	}
	wg.Wait()
	rows := []MethodReport{{Method: "m"}}
	l.fill(rows)
	if len(rows[0].SlowestCalls) != 10 || rows[0].SlowestCalls[0].Latency != 100 {
		t.Fatal("concurrent collection lost the expected top ten")
	}
}

type slowFixtureSender struct{}

func (slowFixtureSender) Send(ctx context.Context, req Request) (Outcome, error) {
	out := Outcome{Category: CategorySuccess, Code: "OK", SentAt: req.ScheduledAt, DoneAt: req.ScheduledAt.Add(time.Millisecond)}
	if c := SlowCallCaptureFromContext(ctx); c != nil {
		c.Publish(SlowCallWire{RequestID: fmt.Sprintf("%032x", req.ScheduledAt.UnixNano()), SentAt: out.SentAt, DoneAt: out.DoneAt})
	}
	return out, nil
}

// Ground: the engine must select the optional paired path before sending.
// A custom sender which supplies explicit paired evidence can be observed;
// turning the option off must not inject evidence context or samples.
func TestSlowestCallsEngineOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		eng, err := New(Options{Calls: []Call{{Method: "m", Timeout: time.Second, Stages: []Stage{{StartRPS: 2, TargetRPS: 2, Duration: time.Second}}}},
			Sender: slowFixtureSender{}, MaxInFlight: 4, SlowestCalls: enabled})
		if err != nil {
			t.Fatal(err)
		}
		if err := eng.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		r := eng.Report()
		if r.SlowestCallsEnabled != enabled || len(r.Methods) != 1 || r.Methods[0].Sent != 2 {
			t.Fatalf("enabled=%t report state differs from the plan", enabled)
		}
		m := r.Methods[0]
		if enabled {
			if len(m.SlowestCalls) != 2 {
				t.Fatal("enabled path lost observations")
			}
			for _, sample := range m.SlowestCalls {
				if sample.Latency != time.Millisecond || sample.Category != CategorySuccess {
					t.Fatal("wrong observed sample")
				}
			}
		} else if m.SlowestCalls != nil {
			t.Fatal("disabled path emitted samples")
		}
	}
}

func TestSlowestCallsCaptureIsOneUse(t *testing.T) {
	_, w := slowFixture("m", 1, time.Millisecond, 0)
	ctx, c := withSlowCallCapture(t.Context())
	if SlowCallCaptureFromContext(ctx) != c || SlowCallCaptureFromContext(t.Context()) != nil {
		t.Fatal("capture escaped opt-in scope")
	}
	c.Publish(w)
	if got := c.take(); got != w {
		t.Fatal("valid paired observation lost")
	}
	c.Publish(w)
	if got := c.take(); got != (SlowCallWire{}) {
		t.Fatal("post-return event reopened sealed capture")
	}
	_, c = withSlowCallCapture(t.Context())
	c.Publish(w)
	c.Publish(w)
	if got := c.take(); got != (SlowCallWire{}) {
		t.Fatal("ambiguous duplicate accepted")
	}
	_, c = withSlowCallCapture(t.Context())
	invalid := w
	invalid.RequestID = "invalid"
	c.Publish(invalid)
	c.Publish(w)
	if got := c.take(); got != (SlowCallWire{}) {
		t.Fatal("malformed duplicate accepted")
	}
}

// Ground: paired collection must not change any legacy stats or reply-check
// counts, including the distinction between gRPC OK and bad response.
func TestSlowestCallsCollectorLegacyParity(t *testing.T) {
	calls := []Call{{Method: "m", CheckedReplies: map[int]bool{0: true}}}
	makeEngine := func(enabled bool) *Engine {
		stats := NewStats()
		stats.Reserve(2*time.Second, "m")
		stats.Start(slowOrigin, time.Second)
		e := &Engine{opts: Options{Calls: calls, Warmup: time.Second}, stats: stats, checks: checksFor(calls), startedAt: slowOrigin}
		if enabled {
			e.slowest = slowestFor(calls)
		}
		return e
	}
	ordinary, sampled := makeEngine(false), makeEngine(true)
	plainOut := make(chan Result, 3)
	sampleOut := make(chan sampledResult, 3)
	for i, category := range []Category{CategorySuccess, CategoryBadResponse, CategoryClientFault} {
		r, w := slowFixture("m", i, time.Millisecond, 0)
		// The reply check and status refusal are measured, success is warm-up.
		if i > 0 {
			r.ScheduledAt = r.ScheduledAt.Add(time.Second)
			r.SentAt = r.SentAt.Add(time.Second)
			r.DoneAt = r.DoneAt.Add(time.Second)
			w.SentAt, w.DoneAt = r.SentAt, r.DoneAt
		}
		r.BegunAt = r.SentAt
		r.Category, r.Code = category, "OK"
		if category == CategoryBadResponse {
			r.Err = ExpectMismatch{{Path: "amount", Operator: "eq"}}
		}
		if category == CategoryClientFault {
			r.Code = "NotFound"
		}
		plainOut <- r
		sampleOut <- sampledResult{Result: r, Wire: w}
	}
	close(plainOut)
	close(sampleOut)
	ordinary.collect(plainOut)
	sampled.collectSampled(sampleOut)
	for _, e := range []*Engine{ordinary, sampled} {
		e.stats.EndSending(slowOrigin.Add(2 * time.Second))
		e.stats.Finish(slowOrigin.Add(2 * time.Second))
	}
	oldReport, newReport := ordinary.stats.Report(), sampled.stats.Report()
	ordinary.checks.fill(oldReport.Methods)
	sampled.checks.fill(newReport.Methods)
	if !reflect.DeepEqual(oldReport, newReport) {
		t.Fatal("paired collector changed legacy stats or reply checks")
	}
	sampled.slowest.fill(newReport.Methods)
	if len(newReport.Methods) != 1 || len(newReport.Methods[0].SlowestCalls) != 2 {
		t.Fatal("warm-up or reply-check result collected incorrectly")
	}
	got := newReport.Methods[0].SlowestCalls
	if got[0].Category != CategoryBadResponse || got[1].Category != CategoryClientFault {
		t.Fatal("sample does not preserve final categories")
	}
}

// Ground: scenario row keys, iteration tick and post-extraction outcome are
// assigned before handing the paired result to the collector. A failed
// iteration delivers no prior step evidence if the worker itself fails.
func TestSlowestCallsScenarioPairedResults(t *testing.T) {
	fail := errors.New("fixture failure")
	for _, fatal := range []bool{false, true} {
		sc := keyedCalls([]Call{{Method: "m", Scenario: "flow", Next: []Step{
			{Method: "m", Payload: []byte("second"), Extract: func([]byte, []string) error { return fail }},
		}}})[0]
		sender := senderFunc(func(ctx context.Context, req Request) (Outcome, error) {
			n := 1
			if len(req.Payload) > 0 {
				n = 2
			}
			out := Outcome{Category: CategorySuccess, SentAt: req.ScheduledAt, DoneAt: req.ScheduledAt.Add(time.Millisecond)}
			SlowCallCaptureFromContext(ctx).Publish(SlowCallWire{RequestID: fmt.Sprintf("%032x", n), SentAt: out.SentAt, DoneAt: out.DoneAt})
			if fatal && n == 2 {
				return out, fail
			}
			return out, nil
		})
		pool := NewWorkerPool(sender, 1)
		in, out := make(chan Request, 1), make(chan sampledResult, 3)
		in <- Request{Method: sc.Method, scenario: &sc, ScheduledAt: slowOrigin}
		close(in)
		err := pool.runSampled(t.Context(), in, out)
		close(out)
		if fatal {
			if !errors.Is(err, fail) || len(out) != 0 {
				t.Fatal("fatal iteration leaked unreported step evidence")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(out) != 3 {
			t.Fatalf("expected two RPC results and one iteration summary, got %d", len(out))
		}
		first, second, summary := <-out, <-out, <-out
		if first.Method != sc.keyAt(0) || second.Method != sc.keyAt(1) || first.Method == second.Method ||
			!first.IterationTick.Equal(slowOrigin) || !second.IterationTick.Equal(slowOrigin) ||
			first.Wire.RequestID != fmt.Sprintf("%032x", 1) || second.Wire.RequestID != fmt.Sprintf("%032x", 2) ||
			second.Category != CategoryBadResponse || !summary.Iteration || summary.Wire != (SlowCallWire{}) {
			t.Fatal("scenario result/evidence pairs diverged")
		}
		if pool.inFlight.Load() != 0 {
			t.Fatal("iteration held a slot through delivery")
		}
	}
}
