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
	"testing"
	"time"
)

// The scheduled count is the dispatcher's ticks, i × 1s / rps within each
// stage, counted from the warmup on: a tick exactly at the warmup's end is
// measured, as Stats.Record files it.
func TestScheduledAfter_CountsTheTicksOfTheMeasuredWindow(t *testing.T) {
	for _, tc := range []struct {
		name   string
		stages []Stage
		warmup time.Duration
		want   int
	}{
		{"no warmup", []Stage{{StartRPS: 100, TargetRPS: 100, Duration: time.Second}}, 0, 100},
		{"a tick on the warmup's end", []Stage{{StartRPS: 100, TargetRPS: 100, Duration: time.Second}}, 100 * time.Millisecond, 90},
		{"ticks off the millisecond", []Stage{{StartRPS: 300, TargetRPS: 300, Duration: time.Second}}, 333 * time.Millisecond, 200},
		{"a duration not a whole tick", []Stage{{StartRPS: 3, TargetRPS: 3, Duration: 1100 * time.Millisecond}}, 0, 4},
		{"two stages, warmup in the first", []Stage{
			{StartRPS: 10, TargetRPS: 10, Duration: time.Second},
			{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
		}, 500 * time.Millisecond, 5 + 20},
		{"warmup past the first stage", []Stage{
			{StartRPS: 10, TargetRPS: 10, Duration: time.Second},
			{StartRPS: 20, TargetRPS: 20, Duration: time.Second},
		}, 1500 * time.Millisecond, 10},
	} {
		if got := ScheduledAfter(tc.stages, tc.warmup); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Ground: contract — the schedule counts the ramp's ticks by the stage's own
// offsets: 0 to 100 over 1s is 50 ticks, then the hold's 100. A tick of the hold
// exactly at the warmup's end (1s) is measured. A warmup in the middle of the
// ramp (500ms) leaves the ticks from 500ms: 13 of the ramp's 50 come before it
// (N(0.5s) = 12.5), 37 after, and the hold's 100.
func TestScheduledAfter_CountsTheRamp(t *testing.T) {
	up := []Stage{
		{StartRPS: 0, TargetRPS: 100, Duration: time.Second},
		{StartRPS: 100, TargetRPS: 100, Duration: time.Second},
	}
	for _, tc := range []struct {
		name   string
		stages []Stage
		warmup time.Duration
		want   int
	}{
		{"no warmup", up, 0, 150},
		{"the warmup is the ramp", up, time.Second, 100},
		{"the warmup in the middle of the ramp", up, 500 * time.Millisecond, 137},
		{"a ramp down", []Stage{{StartRPS: 900, TargetRPS: 100, Duration: 10 * time.Second}}, 0, 5000},
	} {
		if got := ScheduledAfter(tc.stages, tc.warmup); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

// Sent and Scheduled are of one window: on a sender that answers every call,
// every scheduled call after the warmup is sent, none of the warmup's is.
func TestReport_ScheduledIsTheWindowSentCountsIn(t *testing.T) {
	stages := []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 200 * time.Millisecond}}
	eng, err := New(Options{
		Calls:       []Call{{Method: "a.B/One", Timeout: 100 * time.Millisecond, Stages: stages}},
		Sender:      FakeSender{Delay: time.Millisecond},
		MaxInFlight: 64,
		Warmup:      50 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("new: %v", err)
	}
	if err := eng.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	r := eng.Report()
	if r.Scheduled != 15 || r.Sent+r.NotSent != r.Scheduled || r.WarmupSent != 5 {
		t.Errorf("scheduled %d, sent %d + not sent %d, warmup sent %d; want 15 = 15 + 0, 5",
			r.Scheduled, r.Sent, r.NotSent, r.WarmupSent)
	}
}
