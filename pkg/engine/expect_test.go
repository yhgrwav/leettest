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
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Ground: contract - rule totals describe measured replies, not extra failed calls or transport errors.
func TestExpectReasonsCountMeasuredReplies(t *testing.T) {
	calls := []Call{{Method: "wallet/Get", CheckedReplies: map[int]bool{0: true}}}
	start := time.Now()
	e := &Engine{stats: NewStats(), opts: Options{Calls: calls, Warmup: time.Second}, checks: checksFor(calls), startedAt: start}
	e.stats.Start(start, time.Second)
	results := make(chan Result, 5)
	id := ExpectRule{"id", "not_empty"}
	status := ExpectRule{"status", "equal"}
	tick := start.Add(time.Second)
	record := func(scheduled, iteration time.Time, category Category, code string, err error) {
		results <- Result{Method: "wallet/Get", ScheduledAt: scheduled, IterationTick: iteration,
			Outcome: Outcome{SentAt: scheduled, DoneAt: scheduled.Add(time.Millisecond), Category: category, Code: code, CodeFromTarget: true, Err: err}}
	}
	record(tick, start, CategoryBadResponse, "OK", ExpectMismatch{id}) // A warm-up iteration's later step.
	record(tick, tick, CategorySuccess, "OK", nil)
	record(tick, tick, CategoryBadResponse, "OK", ExpectMismatch{status, id})
	record(tick, tick, CategoryBadResponse, "OK", fmt.Errorf("reply: %w", ExpectMismatch{id}))
	record(tick, tick, CategoryServerFault, "Internal", nil)
	close(results)
	e.collect(results)
	m := e.Report().Methods[0]
	want := []ExpectFailure{{"id", "not_empty", 2}, {"status", "equal", 1}}
	if !reflect.DeepEqual(m.ExpectFailures, want) || m.Failed != 3 || m.BadResponse.Count != 2 {
		t.Errorf("reasons=%v failed=%d bad_response=%d", m.ExpectFailures, m.Failed, m.BadResponse.Count)
	}
	if len(m.FailureCodes) != 1 || m.FailureCodes[0] != (CodeCount{Code: "Internal", Count: 1, FromTarget: true}) {
		t.Errorf("failure codes = %v", m.FailureCodes)
	}
}

// Ground: contract - configured checks with no violations differ from a row without checks.
func TestExpectReasonsBelongOnlyToConfiguredRows(t *testing.T) {
	e := &Engine{stats: NewStats(), opts: Options{Calls: []Call{
		{Method: "one", Scenario: "flow", Next: []Step{{Method: "two"}, {Method: "three"}}, CheckedReplies: map[int]bool{0: true, 2: true}},
		{Method: "plain"},
	}}}
	e.checks = checksFor(e.opts.Calls)
	tick := time.Now()
	e.stats.Start(tick, 0)
	for _, m := range []string{"one", "two", "three", "plain"} {
		e.stats.Record(Result{Method: m, ScheduledAt: tick, Outcome: Outcome{SentAt: tick, DoneAt: tick.Add(time.Millisecond), Category: CategorySuccess}})
	}
	methods := e.Report().Methods
	if len(methods) != 4 {
		t.Fatalf("rows: %d", len(methods))
	}
	for _, m := range methods {
		want := m.Method == "one" || m.Method == "three"
		if (m.ExpectFailures != nil) != want || len(m.ExpectFailures) != 0 {
			t.Errorf("%s: reasons = %#v", m.Method, m.ExpectFailures)
		}
	}
}

// Ground: hot path - a delayed reply check must not move either RPC timestamp or the refusal histogram.
func TestExpectInspectionIsOutsideRPCLatency(t *testing.T) {
	tick := time.Now().Add(-time.Hour)
	sent, answered := tick.Add(time.Millisecond), tick.Add(5*time.Millisecond)
	entered, release := make(chan struct{}), make(chan struct{})
	call := &Call{Method: "wallet/Get", KeepResponse: true, Put: func([]byte) error {
		close(entered)
		<-release
		return ExpectMismatch{{Path: "id", Operator: "not_empty"}}
	}}
	pool := NewWorkerPool(senderFunc(func(context.Context, Request) (Outcome, error) {
		return Outcome{Category: CategorySuccess, SentAt: sent, DoneAt: answered, Code: "OK", CodeFromTarget: true}, nil
	}), 1)
	in := make(chan Request, 1)
	out := make(chan Result, 1)
	in <- Request{Method: call.Method, scenario: call, ScheduledAt: tick, KeepResponse: true}
	close(in)
	done := make(chan error, 1)
	go func() { done <- pool.Run(t.Context(), in, out) }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("reply check not called: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	result := <-out
	if result.Category != CategoryBadResponse || !result.DoneAt.Equal(answered) || !result.SentAt.Equal(sent) {
		t.Fatalf("reply-check timestamps: sent=%s end=%s category=%s", result.SentAt, result.DoneAt, result.Category)
	}
	stats := NewStats()
	stats.Start(tick, 0)
	stats.Record(result)
	bad := stats.Report().Methods[0].BadResponse
	if bad.Count != 1 || !bad.Max.Defined || bad.Max.Value < 4900*time.Microsecond || bad.Max.Value > 5100*time.Microsecond {
		t.Errorf("bad reply latency must describe the 5ms RPC: %#v", bad)
	}
}

type errorProbe struct{ inspections int }

func (*errorProbe) Error() string { return "reply could not be decoded" }
func (e *errorProbe) As(any) bool { e.inspections++; return false }

// Ground: hot path - ordinary bad replies must not trigger the additional rule inspection when expect is off.
func TestNoReplyChecksDoesNotInspectErrors(t *testing.T) {
	stats := NewStats()
	tick := time.Now()
	stats.Start(tick, 0)
	probe := &errorProbe{}
	stats.Record(Result{Method: "test/Get", ScheduledAt: tick, Outcome: Outcome{SentAt: tick, DoneAt: tick.Add(time.Millisecond), Category: CategoryBadResponse, Code: "OK", Err: probe}})
	if probe.inspections != 0 {
		t.Fatalf("disabled reply checks inspected the error %d times", probe.inspections)
	}
}
