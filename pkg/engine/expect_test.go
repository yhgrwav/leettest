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
	"fmt"
	"reflect"
	"testing"
	"time"
)

// Ground: contract - rule totals describe measured replies, not extra failed calls or transport errors.
func TestExpectReasonsCountMeasuredReplies(t *testing.T) {
	stats := NewStats()
	start := time.Now()
	stats.Start(start, time.Second)
	id := ExpectRule{"id", "not_empty"}
	status := ExpectRule{"status", "equal"}
	tick := start.Add(time.Second)
	record := func(scheduled, iteration time.Time, category Category, code string, err error) {
		stats.Record(Result{Method: "wallet/Get", ScheduledAt: scheduled, IterationTick: iteration,
			Outcome: Outcome{SentAt: scheduled, DoneAt: scheduled.Add(time.Millisecond), Category: category, Code: code, CodeFromTarget: true, Err: err}})
	}
	record(tick, start, CategoryBadResponse, "OK", ExpectMismatch{id}) // A warm-up iteration's later step.
	record(tick, tick, CategorySuccess, "OK", nil)
	record(tick, tick, CategoryBadResponse, "OK", ExpectMismatch{status, id})
	record(tick, tick, CategoryBadResponse, "OK", fmt.Errorf("reply: %w", ExpectMismatch{id}))
	record(tick, tick, CategoryServerFault, "Internal", nil)
	m := stats.Report().Methods[0]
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
