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
	"container/heap"
	"context"
	"fmt"
	"runtime"
	"time"

	"github.com/yhgrwav/leettest/pkg/clock"
)

const (
	// timerMargin is how long before a moment the exact wait leaves the Go
	// timer, which wakes up to 1ms late on Linux.
	timerMargin = 2 * time.Millisecond
	// spinWindow is how long before a moment it stops sleeping and
	// busy-waits.
	spinWindow = 50 * time.Microsecond
)

// The reasons a schedule is not exact, as the report names them.
const (
	// ScheduleNoPreciseSleep: the host cannot sleep to a microsecond.
	ScheduleNoPreciseSleep = "no_precise_sleep"
	// ScheduleClockStep: the host clock steps by 1µs or more.
	ScheduleClockStep = "clock_step"
	// ScheduleGOMAXPROCS: fewer than two Ps.
	ScheduleGOMAXPROCS = "gomaxprocs"
)

// Dispatcher hands out the requests of every call of a run, in the order of
// their scheduled moments. One goroutine for the whole run: its wait costs
// the same however many methods there are.
type Dispatcher struct {
	calls []Call
	// start is the plan's moment zero; zero means when Run begins.
	start time.Time
	exact bool
	// notExact is why exact is false, in the order of the Schedule* names;
	// empty when it is true.
	notExact []string
}

func NewDispatcher(calls []Call) *Dispatcher {
	return newDispatcher(calls, 0)
}

// newDispatcher judges the schedule once, here, and nothing in Run asks again.
// step is the clock step the caller measured; 0 measures it.
func newDispatcher(calls []Call, step time.Duration) *Dispatcher {
	if step <= 0 {
		step = dispatcherStepOf(time.Now)
	}

	reasons := scheduleReasonsFor(preciseSleep, step, runtime.GOMAXPROCS(0))

	return &Dispatcher{calls: calls, exact: len(reasons) == 0, notExact: reasons}
}

// Run sends each request to out at its scheduled moment until every call's
// plan is done or ctx ends.
func (d *Dispatcher) Run(ctx context.Context, out chan<- Request) error {
	for _, call := range d.calls {
		if err := NewScheduler(call).validate(); err != nil {
			return fmt.Errorf("%s: %w", call.Method, err)
		}
	}

	exact, start := d.exact, d.start
	if start.IsZero() {
		start = time.Now()
	}

	var queue cursors
	for _, call := range d.calls {
		// A dataset call with no counter counts this run from its first record.
		c := &cursor{call: counted(call), stageStart: start}
		if c.advance() {
			queue = append(queue, c)
		}
	}
	heap.Init(&queue)

	for queue.Len() > 0 {
		c := queue[0]
		if err := waitUntil(ctx, c.at, exact); err != nil {
			return err
		}

		if c.call.Gate != nil && !c.call.Gate() {
			// The tick is skipped: no request, no seq, no record; the plan goes on.
			c.i++
			if c.advance() {
				heap.Fix(&queue, 0)
			} else {
				heap.Pop(&queue)
			}

			continue
		}

		if c.call.spent() {
			return &DatasetExhaustedError{Method: c.call.rowKey(), File: c.call.Dataset.File}
		}

		if c.call.Template != nil {
			if err := c.call.seqOverflow(); err != nil {
				return err
			}
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case out <- c.call.newRequest(c.at):
		}
		// The count of the call is S, not c.i: that one starts over with each
		// stage. It moves once the request has left, so a request built and
		// never handed out used no record.
		c.call.handedOut()

		if c.call.Template != nil {
			c.call.Template.handedOut()
		}

		c.i++
		if c.advance() {
			heap.Fix(&queue, 0)
		} else {
			heap.Pop(&queue)
		}
	}

	return nil
}

// cursor walks one call's plan: the i-th call of stage stage.
type cursor struct {
	call       Call
	stage, i   int
	stageStart time.Time
	at         time.Time
}

// advance sets at to the moment of the current call, moving on to the next
// stage when this one is done; false when the plan is.
func (c *cursor) advance() bool {
	for c.stage < len(c.call.Stages) {
		stage := c.call.Stages[c.stage]
		if offset, ok := stage.offset(c.i); ok {
			c.at = c.stageStart.Add(offset)

			return true
		}
		c.stageStart = c.stageStart.Add(stage.Duration)
		c.stage++
		c.i = 0
	}

	return false
}

type cursors []*cursor

func (q cursors) Len() int           { return len(q) }
func (q cursors) Less(i, j int) bool { return q[i].at.Before(q[j].at) }
func (q cursors) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *cursors) Push(x any) {
	if c, ok := x.(*cursor); ok {
		*q = append(*q, c)
	}
}

func (q *cursors) Pop() any {
	old := *q
	last := old[len(old)-1]
	*q = old[:len(old)-1]

	return last
}

// exactSchedule says whether the dispatcher waits to each moment exactly, on
// this host.
func exactSchedule() bool {
	return exactScheduleFor(preciseSleep, stepOf(time.Now), runtime.GOMAXPROCS(0))
}

// stepOf is the clock-step measure exactSchedule reads; a variable so a test
// can count how often a run measures.
var stepOf = clock.StepOf

// dispatcherStepOf is the clock-step measure newDispatcher reads when the
// caller passed step 0; a variable so a test can count measurements.
var dispatcherStepOf = clock.StepOf

// exactScheduleFor is exactSchedule on a host that can or cannot sleep to a
// microsecond (Linux, clock_nanosleep), has a clock of step and procs Ps. Not
// on a clock of 1µs or coarser (Windows, ~0.5ms): a wait cannot end closer
// than a step, and there a busy-wait was measured worse than the plain timer.
// Not on one P either: the wait keeps it, and the goroutines that read the
// answers wait for it to be taken back.
func exactScheduleFor(precise bool, step time.Duration, procs int) bool {
	return precise && step < time.Microsecond && procs >= 2
}

// scheduleReasonsFor is why exactScheduleFor is false for the same inputs: one
// name for each condition it fails, in the order no_precise_sleep, clock_step,
// gomaxprocs; none when it is true.
func scheduleReasonsFor(precise bool, step time.Duration, procs int) []string {
	var reasons []string
	if !precise {
		reasons = append(reasons, ScheduleNoPreciseSleep)
	}
	if step >= time.Microsecond {
		reasons = append(reasons, ScheduleClockStep)
	}
	if procs < 2 {
		reasons = append(reasons, ScheduleGOMAXPROCS)
	}

	return reasons
}

// waitUntil returns at at, or when ctx ends with its error. Not exact: a plain
// timer, which on Linux wakes up to 1ms late (the runtime waits in epoll with
// millisecond timeouts). Exact: the Go timer to timerMargin before at, a
// microsecond sleep to spinWindow before it, a busy-wait for the rest — short,
// so that a host whose every core is busy does not preempt it for a slice.
func waitUntil(ctx context.Context, at time.Time, exact bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	sleep := time.Until(at)
	if exact {
		sleep -= timerMargin
	}
	if sleep > 0 {
		timer := time.NewTimer(sleep)
		select {
		case <-ctx.Done():
			timer.Stop()

			return ctx.Err()
		case <-timer.C:
		}
	}
	if !exact {
		return nil
	}

	if err := sleepPrecisely(ctx, at.Add(-spinWindow)); err != nil {
		return err
	}

	return spinUntil(ctx, at)
}

// spinUntil busy-waits to at, or until ctx ends with its error.
func spinUntil(ctx context.Context, at time.Time) error {
	for time.Now().Before(at) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		runtime.Gosched()
	}

	return nil
}
