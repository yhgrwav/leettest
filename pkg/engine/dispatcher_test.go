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
	"math/rand/v2"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/clock"
)

// Ground: boundary — a call that leaves before its moment is a call the plan
// did not make; latency from scheduledAt would then be short.
func TestWaitUntil_NeverBeforeTheMoment(t *testing.T) {
	for i := range 300 {
		at := time.Now().Add(time.Duration(rand.Int64N(int64(3 * time.Millisecond))))
		if err := waitUntil(t.Context(), at, true); err != nil {
			t.Fatalf("wait %d: %v", i, err)
		}
		if now := time.Now(); now.Before(at) {
			t.Fatalf("wait %d returned %v before its moment", i, at.Sub(now))
		}
	}
}

// Ground: boundary — a stop cuts the exact wait, it does not wait it out.
// Each part waits 1s and is cancelled after 1ms; it must return the
// context's error more than 500ms before its moment, half the wait. Without
// a look at ctx a part returns at the moment; looking only after the timer
// phase, 2ms before it. How fast a cancel is seen is the environment's: in a
// container with a CPU quota under one core it waited out the quota period,
// up to ~36ms (#142, reviews), so this test does not time it.
func TestWaitUntil_CancelCutsTheWait(t *testing.T) {
	for _, part := range []struct {
		name string
		wait func(context.Context, time.Time) error
	}{
		{"busy-wait", spinUntil},
		{"microsecond sleep", sleepPrecisely},
		{"the whole wait", func(ctx context.Context, at time.Time) error { return waitUntil(ctx, at, true) }},
	} {
		ctx, cancel := context.WithCancel(t.Context())
		start := time.Now()
		at := start.Add(time.Second)

		// Not a timer: a Go timer is itself up to 1ms late.
		go func() {
			for time.Since(start) < time.Millisecond {
				runtime.Gosched()
			}
			cancel()
		}()

		err := part.wait(ctx, at)
		if left := time.Until(at); left <= 500*time.Millisecond {
			t.Errorf("%s: returned %v before its moment, want over 500ms: the wait was not cut", part.name, left)
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: returned %v, want the context's error", part.name, err)
		}
	}
}

// Ground: boundary — a moment already gone is not waited for.
func TestWaitUntil_APastMomentReturnsAtOnce(t *testing.T) {
	// The shortest of 20: a pause of a loaded runner lengthens one call, a wait
	// lengthens them all.
	took := time.Hour
	for range 20 {
		start := time.Now()
		if err := waitUntil(t.Context(), start.Add(-time.Second), true); err != nil {
			t.Fatalf("wait: %v", err)
		}
		took = min(took, time.Since(start))
	}
	if took > 100*time.Microsecond+clock.StepOf(time.Now) {
		t.Errorf("took %v for a past moment", took)
	}
}

// Ground: boundary — exact only where a microsecond sleep exists (Linux), the
// clock is finer than 1µs (on Windows, ~0.5ms, a busy-wait was measured worse
// than the timer) and the runtime has two Ps or more: with one P the exact
// wait holds the P and the goroutines reading the answers wait for it, up to
// ~10ms.
func TestExactSchedule_NeedsAPreciseSleepAFineClockAndTwoPs(t *testing.T) {
	for _, tc := range []struct {
		precise bool
		step    time.Duration
		procs   int
		exact   bool
	}{
		{true, 40 * time.Nanosecond, 2, true},
		{true, 999 * time.Nanosecond, 2, true},
		{true, 40 * time.Nanosecond, 8, true},
		{true, time.Microsecond, 2, false},
		{true, 500 * time.Microsecond, 2, false},
		{false, 40 * time.Nanosecond, 2, false},
		{true, 40 * time.Nanosecond, 1, false},
		{true, 999 * time.Nanosecond, 1, false},
		{false, 40 * time.Nanosecond, 1, false},
	} {
		if got := exactScheduleFor(tc.precise, tc.step, tc.procs); got != tc.exact {
			t.Errorf("precise sleep %v, step %v, %d Ps: exact %v, want %v", tc.precise, tc.step, tc.procs, got, tc.exact)
		}
	}
}

// Ground: boundary — the P count that decides comes from the runtime
// (GOMAXPROCS), not from the number of cores: a host with many cores and
// GOMAXPROCS=1 has one P. Not parallel: it changes the process's GOMAXPROCS.
func TestNewDispatcher_OnePUsesThePlainTimer(t *testing.T) {
	prev := runtime.GOMAXPROCS(1)
	t.Cleanup(func() { runtime.GOMAXPROCS(prev) })

	if NewDispatcher(nil).exact {
		t.Error("exact wait with GOMAXPROCS 1, want the plain timer")
	}
}

// Ground: boundary — with two Ps the dispatcher keeps what the host allows
// (exact on Linux with a fine clock). Not parallel, as above.
func TestNewDispatcher_TwoPsKeepTheHostVerdict(t *testing.T) {
	prev := runtime.GOMAXPROCS(2)
	t.Cleanup(func() { runtime.GOMAXPROCS(prev) })

	want := exactScheduleFor(preciseSleep, clock.StepOf(time.Now), 2)
	if got := NewDispatcher(nil).exact; got != want {
		t.Errorf("exact %v with GOMAXPROCS 2, want the host's verdict %v", got, want)
	}
}

// Ground: hot path — one dispatcher for the run: its wait costs the same
// however many methods there are.
func TestDispatcher_OneGoroutineForEveryCall(t *testing.T) {
	calls := []Call{
		{Method: "a.B/One", Stages: []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 200 * time.Millisecond}}},
		{Method: "a.B/Two", Stages: []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 200 * time.Millisecond}}},
		{Method: "a.B/Three", Stages: []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 200 * time.Millisecond}}},
	}
	before := runtime.NumGoroutine()

	out := make(chan Request, 4096)
	done := make(chan error, 1)
	go func() { done <- NewDispatcher(calls).Run(t.Context(), out) }()

	peak := 0
	for range 20 {
		time.Sleep(5 * time.Millisecond)
		peak = max(peak, runtime.NumGoroutine()-before)
	}
	if err := <-done; err != nil {
		t.Fatalf("run: %v", err)
	}
	// The one above is the Run goroutine itself.
	if peak > 1 {
		t.Errorf("%d goroutines while dispatching 3 calls, want 1", peak)
	}
}

// Ground: contract — one stream of requests, in the order of their moments,
// every call's count exact.
func TestDispatcher_MergesInScheduleOrder(t *testing.T) {
	calls := []Call{
		{Method: "a.B/One", Stages: []Stage{{StartRPS: 100, TargetRPS: 100, Duration: 100 * time.Millisecond}}},
		{Method: "a.B/Two", Stages: []Stage{{StartRPS: 150, TargetRPS: 150, Duration: 100 * time.Millisecond}}},
		{Method: "a.B/Three", Stages: []Stage{{StartRPS: 200, TargetRPS: 200, Duration: 100 * time.Millisecond}}},
	}
	out := make(chan Request, 4096)
	if err := NewDispatcher(calls).Run(t.Context(), out); err != nil {
		t.Fatalf("run: %v", err)
	}
	close(out)

	counts := map[string]int{}
	var last time.Time
	for req := range out {
		if req.ScheduledAt.Before(last) {
			t.Errorf("%s at %v came after a later moment", req.Method, req.ScheduledAt.Sub(last))
		}
		last = req.ScheduledAt
		counts[req.Method]++
	}
	for method, want := range map[string]int{"a.B/One": 10, "a.B/Two": 15, "a.B/Three": 20} {
		if counts[method] != want {
			t.Errorf("%s: %d requests, want %d", method, counts[method], want)
		}
	}
}

// dispatcherSendSelectLine is the line of the select in dispatcher.go that holds
// the send to out: the one place Run waits on its reader.
func dispatcherSendSelectLine(t testing.TB) int {
	t.Helper()

	src, err := os.ReadFile("dispatcher.go")
	if err != nil {
		t.Fatalf("read dispatcher.go: %v", err)
	}

	lines := strings.Split(string(src), "\n")
	for i, l := range lines {
		if !strings.Contains(l, "case out <- ") {
			continue
		}
		for j := i; j >= 0; j-- {
			if strings.HasPrefix(strings.TrimSpace(lines[j]), "select {") {
				return j + 1
			}
		}
	}

	t.Fatal("no `case out <- ` in dispatcher.go")

	return 0
}

// dispatcherStandsInSendAt reports whether some goroutine of the stack dump is
// blocked in a select (or a bare send) whose own frame is Dispatcher.Run at
// dispatcher.go:line. The line, not only the function: a wait elsewhere in Run
// or in a callee (the wait for the next tick is inside waitUntil) is not the send.
func dispatcherStandsInSendAt(dump string, line int) bool {
	at := fmt.Sprintf("dispatcher.go:%d ", line)

	for g := range strings.SplitSeq(dump, "\n\n") {
		lines := strings.SplitN(g, "\n", 4)
		if len(lines) < 3 {
			continue
		}

		blocked := strings.Contains(lines[0], "[select") || strings.Contains(lines[0], "[chan send")
		if blocked && strings.Contains(lines[1], "(*Dispatcher).Run(") && strings.Contains(lines[2], at) {
			return true
		}
	}

	return false
}

// dispatcherStandsInSend reads the stacks of the running test: Run has no seam
// in the send.
func dispatcherStandsInSend(line int) bool {
	buf := make([]byte, 1<<20)
	buf = buf[:runtime.Stack(buf, true)]

	return dispatcherStandsInSendAt(string(buf), line)
}

// Ground: the helper above decides when TestDispatcherRunStopsOnCancelWhileStandingInTheSend
// cancels. Only the select with the send counts: a goroutine blocked in waitUntil
// (called from Run), in another line of Run, or in the same line of another
// function does not.
// Mutation: the blocking point moved into waitUntil leaves the dump with
// waitUntil in frame 1, and the helper says false.
func TestDispatcherStandsInSendCountsOnlyTheSendSelect(t *testing.T) {
	const line = 115

	frame := func(state, fn, file string) string {
		return "goroutine 8 [" + state + "]:\n" +
			"github.com/yhgrwav/leettest/pkg/engine." + fn + "(0x1, {0x2, 0x3})\n" +
			"\tC:/x/pkg/engine/" + file + " +0x2df\n" +
			"github.com/yhgrwav/leettest/pkg/engine.TestDispatcherRunStopsOnCancelWhileStandingInTheSend.func1()\n" +
			"\tC:/x/pkg/engine/dispatcher_test.go:300 +0x4d\n"
	}

	for name, tc := range map[string]struct {
		dump string
		want bool
	}{
		"select at the send":      {frame("select", "(*Dispatcher).Run", "dispatcher.go:115"), true},
		"chan send at the send":   {frame("chan send", "(*Dispatcher).Run", "dispatcher.go:115"), true},
		"another line of Run":     {frame("select", "(*Dispatcher).Run", "dispatcher.go:107"), false},
		"inside waitUntil":        {frame("select", "waitUntil", "dispatcher.go:240"), false},
		"waitUntil on that line":  {frame("select", "waitUntil", "dispatcher.go:115"), false},
		"sleeping at the send":    {frame("sleep", "(*Dispatcher).Run", "dispatcher.go:115"), false},
		"another file, same line": {frame("select", "(*Dispatcher).Run", "scheduler.go:115"), false},
		"no goroutine":            {"", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := dispatcherStandsInSendAt(tc.dump, line); got != tc.want {
				t.Errorf("dispatcherStandsInSendAt = %v, want %v for\n%s", got, tc.want, tc.dump)
			}
		})
	}
}

// Ground: contract — Dispatcher.Run returns on cancel when nobody reads: it
// stands in the send to out, and the context is its only way out. The engine's
// mover is the Dispatcher, so the cancel that stops a run must unblock this
// send too, as it does the Scheduler's (TestRunStopsOnCancelWhileStandingInTheSend).
// Mutation: remove `case <-ctx.Done()` from that select, the run never returns
// and the guard fails the test.
func TestDispatcherRunStopsOnCancelWhileStandingInTheSend(t *testing.T) {
	const guard = 10 * time.Second

	d := NewDispatcher([]Call{{Method: "a.B/C", Stages: []Stage{{StartRPS: 1000, TargetRPS: 1000, Duration: time.Hour}}}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Nothing receives from out: the first request builds and Run waits on it for good.
	out := make(chan Request)
	errc := make(chan error, 1)

	go func() { errc <- d.Run(ctx, out) }()

	line := dispatcherSendSelectLine(t)
	limit := time.Now().Add(guard)
	for !dispatcherStandsInSend(line) {
		if time.Now().After(limit) {
			t.Fatalf("Run did not reach the send to out within %s", guard)
		}

		time.Sleep(time.Millisecond)
	}

	cancel()

	select {
	case err := <-errc:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want %v", err, context.Canceled)
		}
	case <-time.After(guard):
		t.Fatalf("Run did not return within %s of the cancel while standing in the send to out", guard)
	}
}
