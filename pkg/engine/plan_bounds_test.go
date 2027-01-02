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
	"math"
	"testing"
	"time"
	"unsafe"
)

// Ground: boundary — plans near integer limits cannot safely run end to end.
func TestPlanBounds(t *testing.T) {
	const longest = time.Duration(math.MaxInt64)
	edge := longest - timelineSlack - time.Second
	slow := Stage{StartRPS: 1, TargetRPS: 1, Duration: time.Second}
	fast := Stage{StartRPS: math.MaxInt, TargetRPS: math.MaxInt, Duration: time.Second}
	ramp := Stage{StartRPS: math.MaxInt - 1, TargetRPS: math.MaxInt, Duration: 2*time.Second + 1}
	for _, tt := range []struct {
		name      string
		calls     []Call
		wantError bool
	}{
		{"deadline at limit", []Call{{Method: "/a/b", Stages: []Stage{slow}, Timeout: edge}}, false},
		{"deadline overflow", []Call{{Method: "/a/b", Stages: []Stage{slow}, Timeout: edge + 1}}, true},
		{"stage sum overflow", []Call{{Method: "/a/b", Stages: []Stage{
			{StartRPS: 1, TargetRPS: 1, Duration: longest/2 + 1},
			{StartRPS: 1, TargetRPS: 1, Duration: longest/2 + 1},
		}, Timeout: time.Second}}, true},
		{"count at limit", []Call{{Method: "/a/b", Stages: []Stage{fast}, Timeout: 1}}, false},
		{"total count overflow", []Call{
			{Method: "/a/b", Stages: []Stage{fast}, Timeout: 1},
			{Method: "/a/c", Stages: []Stage{{StartRPS: 1, TargetRPS: 1, Duration: 1}}, Timeout: 1},
		}, true},
		{"ramp count overflow", []Call{{Method: "/a/b", Stages: []Stage{ramp}, Timeout: 1}}, true},
		{"scenario count overflow", []Call{{Method: "/a/b", Scenario: "flow", Stages: []Stage{fast}, Timeout: 1,
			Next: []Step{{Method: "/a/c", Timeout: 1}}}}, true},
		{"scenario timeout overflow", []Call{{Method: "/a/b", Scenario: "flow", Stages: []Stage{slow}, Timeout: longest,
			Next: []Step{{Method: "/a/c", Timeout: 1}}}}, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckOptions(Options{Calls: tt.calls, MaxInFlight: math.MaxInt})
			if (err != nil) != tt.wantError {
				t.Fatalf("CheckOptions returned %v, want error %t", err, tt.wantError)
			}
		})
	}
}

// Ground: boundary — standalone schedulers validate the cumulative tick count before running.
func TestScheduler_PlanTickCountOverflow(t *testing.T) {
	fast := Stage{StartRPS: math.MaxInt, TargetRPS: math.MaxInt, Duration: time.Second}
	slow := Stage{StartRPS: 1, TargetRPS: 1, Duration: time.Second}
	scheduler := NewScheduler(Call{Method: "/a/b", Stages: []Stage{fast, slow}})
	if err := scheduler.validate(); err == nil {
		t.Fatal("scheduler accepted an overflowing tick count")
	}
}

// Ground: boundary — the allocation check must reject one second over the bound without allocating it.
func TestFlowStartAfterReserveBoundary(t *testing.T) {
	const rows = 2
	limit := time.Duration((64<<20)/(rows*unsafe.Sizeof(second{})+unsafe.Sizeof(lagSecond{}))) * time.Second
	cases := []struct {
		delay, other time.Duration
		fails        bool
	}{{limit, time.Second, false}, {limit + time.Second, time.Second, true}, {limit * 2, limit*2 + time.Second, false}}
	for _, tc := range cases {
		first := Call{Method: "a.B/One", Timeout: time.Second, Stages: []Stage{{StartRPS: 1, TargetRPS: 1, Duration: time.Second}}}
		if err := first.DelayStart(tc.delay); err != nil {
			t.Fatal(err)
		}
		second := Call{Method: "a.B/Two", Timeout: time.Second, Stages: []Stage{{StartRPS: 1, TargetRPS: 1, Duration: tc.other}}}
		err := checkPlanBounds([]Call{first, second})
		if (err != nil) != tc.fails {
			t.Errorf("delay=%s other=%s: %v", tc.delay, tc.other, err)
		}
	}
}
