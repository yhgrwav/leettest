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
	"reflect"
	"testing"
	"time"
)

// Ground: contract — expected outcomes form an overlay, not a second transport classification.
func TestExpectedStatusesKeepSuccessLatencySeparate(t *testing.T) {
	start := time.Unix(100, 0)
	opts := Options{Calls: []Call{{Method: "a"}}, ExpectedStatuses: map[int][]string{0: {"OK", "NOT_FOUND"}}}
	opts.Calls = keyedCalls(opts.Calls)
	e := &Engine{opts: opts, startedAt: start, stats: NewStats(), statuses: statusLedgerFor(opts)}
	e.stats.Start(start, 0)
	results := make(chan Result, 200)
	for range 100 {
		success := answered(start, CategorySuccess, time.Millisecond)
		success.Code, success.CodeFromTarget = "OK", true
		refusal := answered(start, CategoryClientFault, 65*time.Millisecond)
		refusal.Code, refusal.CodeFromTarget = "NotFound", true
		results <- success
		results <- refusal
	}
	close(results)
	e.collect(results)
	m := e.Report().Methods[0]
	if m.Sent != 200 || m.Failed != 100 || m.Latencies != 100 || m.Rejected.Count != 100 || !m.P99.Defined || m.P99.Value < time.Millisecond || m.P99.Value > 1100*time.Microsecond {
		t.Fatalf("legacy physical counts or successful latency changed: sent=%d failed=%d latencies=%d rejected=%d p99=%+v", m.Sent, m.Failed, m.Latencies, m.Rejected.Count, m.P99)
	}
	got := m.StatusOutcomes.Expected[0]
	if got.Count != 100 || !got.P99.Defined || got.P99.Value < 65*time.Millisecond || got.P99.Value > 66*time.Millisecond {
		t.Fatalf("expected refusal latency: %+v", got)
	}
}

// Ground: contract - direct library calls follow the same restrictions as YAML.
func TestExpectedStatusesOptionCompatibility(t *testing.T) {
	put := func([]byte) error { return nil }
	for _, tc := range []struct {
		name    string
		checked bool
		put     func([]byte) error
		codes   []string
		bad     bool
	}{
		{"expect without OK", true, put, []string{"NOT_FOUND"}, true},
		{"checked marker without OK", true, nil, []string{"NOT_FOUND"}, true},
		{"producer-only flow", false, put, []string{"OK"}, true},
		{"expect with OK", true, put, []string{"OK", "NOT_FOUND"}, false},
		{"plain refusal", false, nil, []string{"NOT_FOUND"}, false},
		{"legacy producer", false, put, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{
				Calls:  []Call{{Method: "a.B/C", Timeout: time.Second, Stages: []Stage{{StartRPS: 1, TargetRPS: 1, Duration: time.Second}}, Put: tc.put, KeepResponse: tc.put != nil, CheckedReplies: map[int]bool{0: tc.checked}}},
				Sender: FakeSender{}, MaxInFlight: 16,
			}
			if tc.codes != nil {
				opts.ExpectedStatuses = map[int][]string{0: tc.codes}
			}
			if err := CheckOptions(opts); (err != nil) != tc.bad {
				t.Errorf("CheckOptions: got %v, want invalid=%v", err, tc.bad)
			}
			if _, err := New(opts); (err != nil) != tc.bad {
				t.Errorf("New: got %v, want invalid=%v", err, tc.bad)
			}
		})
	}
}

// Ground: contract - configured rows have independent outcomes even for the same method.
func TestExpectedStatusesOverlay(t *testing.T) {
	start := time.Unix(100, 0)
	opts := Options{Calls: []Call{{Method: "m"}, {Method: "m"}, {Method: "z"}}, Warmup: time.Second, ExpectedStatuses: map[int][]string{0: {"OK", "NOT_FOUND"}, 1: {"NOT_FOUND"}}}
	opts.Calls = keyedCalls(opts.Calls)
	e := &Engine{opts: opts, startedAt: start, stats: NewStats(), statuses: statusLedgerFor(opts)}
	e.stats.Start(start, time.Second)
	rows := make(chan Result, 620)
	add := func(key string, n int, tick time.Time, category Category, code string, wire, unsent bool) {
		for range n {
			rows <- Result{Method: key, ScheduledAt: tick, Outcome: Outcome{Category: category, Code: code, CodeFromTarget: wire, NotSent: unsent, SentAt: tick, DoneAt: tick.Add(3 * time.Millisecond)}}
		}
	}
	warm := start.Add(200 * time.Millisecond)
	measured := start.Add(2 * time.Second)
	add("m", 2, warm, CategoryClientFault, "NotFound", false, false)
	for _, key := range []string{"m", "m (call 2)"} {
		add(key, 200, measured, CategorySuccess, "OK", true, false)
		add(key, 100, measured, CategoryClientFault, "NotFound", true, false)
	}
	add("m", 1, measured, CategoryClientFault, "NotFound", false, false)
	add("m", 1, measured, CategoryBadResponse, "OK", true, false)
	add("m", 1, measured, CategoryTimeout, "NotFound", true, false)
	add("m", 1, measured, CategoryAborted, "NotFound", true, false)
	add("m", 1, measured, CategoryTimeout, "NotFound", false, true)
	add("z", 1, measured, CategoryClientFault, "NotFound", true, false)
	close(rows)
	e.collect(rows)
	for _, m := range e.Report().Methods {
		switch m.Method {
		case "m", "m (call 2)":
			wantUnexpected, wantFailed := 3, 103
			if m.Method != "m" {
				wantUnexpected, wantFailed = 200, 100
			}
			if m.Failed != wantFailed || m.StatusOutcomes == nil || m.StatusOutcomes.Unexpected != wantUnexpected || len(m.StatusOutcomes.Expected) != 1 {
				t.Fatalf("%s failed=%d outcomes=%+v", m.Method, m.Failed, m.StatusOutcomes)
			}
			v := m.StatusOutcomes.Expected[0]
			if v.Code != "NOT_FOUND" || v.Count != 100 || !v.P99.Defined || v.P99.Value < 3*time.Millisecond || v.P99.Value > 3100*time.Microsecond {
				t.Fatalf("expected refusal latencies: %+v", v)
			}
		case "z":
			if m.StatusOutcomes != nil || m.Failed != 1 {
				t.Fatalf("unconfigured row changed")
			}
		default:
			t.Fatal(m.Method)
		}
	}
	for _, tc := range []struct {
		now  time.Time
		want []Recent
	}{
		{start.Add(time.Second), []Recent{{Method: "m", Total: 2, Failed: 2}}},
		{start.Add(3 * time.Second), []Recent{{Method: "m", Total: 305, Failed: 5}, {Method: "m (call 2)", Total: 300, Failed: 200}}},
		{start.Add(8 * time.Second), nil},
	} {
		got := e.RecentUnexpected(nil, tc.now, 5)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("window at %s: got %+v want %+v", tc.now.Sub(start), got, tc.want)
		}
	}
}
