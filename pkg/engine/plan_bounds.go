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
)

func checkPlanBounds(calls []Call) error {
	var longestPlan, longestTimeout time.Duration
	remaining := uint64(math.MaxInt)

	for i, call := range calls {
		duration, ticks, err := stagePlanBounds(call.Stages)
		if err != nil {
			return fmt.Errorf("call %d: %w", i, err)
		}
		longestPlan = max(longestPlan, duration)

		// Workers can report a result for every step of every iteration.
		steps := uint64(len(call.Next)) + 1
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

	return nil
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
