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
	"runtime"
	"slices"
	"testing"
	"time"
)

// Ground: boundary — a zero step means "measure the caller's clock", and that
// measurement is the only thing that can add clock_step here.
func TestDispatcherZeroStepMeasuresTheCallerClock(t *testing.T) {
	calls := []Call{{Method: "a.B/C", Stages: []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 50 * time.Millisecond}}}}

	// base is the host's reasons without clock_step: 40ns is under the 1µs
	// threshold, so the only way a coarse measure shows up is the zero step's.
	base := scheduleReasonsFor(preciseSleep, 40*time.Nanosecond, runtime.GOMAXPROCS(0))

	t.Run("zero step measures the caller clock once", func(t *testing.T) {
		saved := dispatcherStepOf
		measured := 0
		dispatcherStepOf = func(func() time.Time) time.Duration {
			measured++

			return 15625 * time.Microsecond
		}
		t.Cleanup(func() { dispatcherStepOf = saved })

		d := newDispatcher(calls, 0)
		if measured != 1 {
			t.Errorf("the clock step was measured %d times, want 1", measured)
		}
		if !slices.Contains(d.notExact, "clock_step") {
			t.Errorf("expected clock_step in notExact, got %v", d.notExact)
		}
		if len(d.notExact) != len(base)+1 {
			t.Errorf("len(notExact) is %d, want %d", len(d.notExact), len(base)+1)
		}
	})

	t.Run("a given step is not re-measured", func(t *testing.T) {
		saved := dispatcherStepOf
		measured := 0
		dispatcherStepOf = func(func() time.Time) time.Duration {
			measured++

			return 15625 * time.Microsecond
		}
		t.Cleanup(func() { dispatcherStepOf = saved })

		d := newDispatcher(calls, 40*time.Nanosecond)
		if measured != 0 {
			t.Errorf("the clock step was measured %d times, want 0", measured)
		}
		if slices.Contains(d.notExact, "clock_step") {
			t.Errorf("unexpected clock_step in notExact, got %v", d.notExact)
		}
	})

	t.Run("NewDispatcher takes the zero-step path", func(t *testing.T) {
		saved := dispatcherStepOf
		measured := 0
		dispatcherStepOf = func(func() time.Time) time.Duration {
			measured++

			return 15625 * time.Microsecond
		}
		t.Cleanup(func() { dispatcherStepOf = saved })

		d := NewDispatcher(calls)
		if measured != 1 {
			t.Errorf("the clock step was measured %d times, want 1", measured)
		}
		if !slices.Contains(d.notExact, "clock_step") {
			t.Errorf("expected clock_step in notExact, got %v", d.notExact)
		}
		if len(d.notExact) != len(base)+1 {
			t.Errorf("len(notExact) is %d, want %d", len(d.notExact), len(base)+1)
		}
	})
}
