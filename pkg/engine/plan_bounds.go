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
	"math"
	"time"
	"unsafe"
)

func checkPlanBounds(calls []Call) error {
	var longestPlan, longestActive, longestTimeout time.Duration
	var rows uint64
	remaining := uint64(math.MaxInt)

	for i, call := range calls {
		duration, ticks, err := stagePlanBounds(call.Stages)
		if err != nil {
			return fmt.Errorf("call %d: %w", i, err)
		}
		if call.startAfter > 0 && (len(call.Stages) < 2 || call.Stages[0] != (Stage{Duration: call.startAfter}) || call.Profile || call.Scenario != "" || len(call.Next) > 0) {
			return fmt.Errorf("call %d: inconsistent delayed flow plan", i)
		}
		longestPlan = max(longestPlan, duration)
		longestActive = max(longestActive, duration-call.startAfter)

		// Workers can report a result for every step of every iteration.
		steps := uint64(len(call.Next)) + 1
		rows += steps
		if ticks > remaining/steps {
			return fmt.Errorf("call %d: planned result count exceeds %d", i, math.MaxInt)
		}
		remaining -= ticks * steps

		// Nonpositive timeouts mean no deadline. The in-flight check reports
		// unbounded calls with their row keys.
		held := max(0, call.Timeout)
		for _, step := range call.Next {
			timeout := max(0, step.Timeout)
			if timeout > math.MaxInt64-held {
				return fmt.Errorf("call %d: total step timeout exceeds time.Duration", i)
			}
			held += timeout
		}
		longestTimeout = max(longestTimeout, held)
	}

	if longestTimeout > math.MaxInt64-timelineSlack-longestPlan {
		return fmt.Errorf("plan duration plus timeout and slack exceeds time.Duration")
	}

	if longestPlan > longestActive {
		// Reserve rounds each total span down to seconds then adds one; apply
		// exactly the same rounding, including the common drain and slack.
		tail := longestTimeout + timelineSlack
		extra := (longestPlan+tail)/time.Second - (longestActive+tail)/time.Second
		if !delayReserveFits(rows, uint64(extra)) { //nolint:gosec // the delayed span cannot be shorter
			return fmt.Errorf("start_after would add over 64 MiB of timeline storage: shorten the delay or use fewer methods")
		}
	}
	return nil
}

// Bound only the backing storage the delay adds, not old plans or total process RSS.
// Sizeof tracks the concrete preallocated counters on this architecture.
func delayReserveFits(rows, seconds uint64) bool {
	const budget = 64 << 20
	if seconds == 0 {
		return true
	}
	perSecond := uint64(budget) / seconds
	lag := uint64(unsafe.Sizeof(lagSecond{}))
	return perSecond >= lag && rows <= (perSecond-lag)/uint64(unsafe.Sizeof(second{}))
}

func stagePlanBounds(stages []Stage) (time.Duration, uint64, error) {
	var duration time.Duration
	var ticks uint64
	for i, stage := range stages {
		positive := max(0, stage.Duration)
		if positive > math.MaxInt64-duration {
			return 0, 0, fmt.Errorf("stage %d: total stage duration exceeds time.Duration", i)
		}
		duration += positive

		count := stage.Ticks()
		if count > math.MaxInt-ticks {
			return 0, 0, fmt.Errorf("stage %d: planned tick count exceeds %d", i, math.MaxInt)
		}
		ticks += count
	}

	return duration, ticks, nil
}
