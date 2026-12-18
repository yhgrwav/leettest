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

package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

var (
	aRunPlan = RealPlan{
		Target: "10.0.0.5:50051", PeakRPS: 800, Ramp: 30 * time.Second, Duration: 90 * time.Second,
	}
	aSearchPlan = RealPlan{Target: "10.0.0.5:50051", Search: true, From: 50, To: 800}
)

// Ground: contract — the line under the question tells the target, the peak
// and the duration, and calls them planned: a run that is stopped, or whose
// calls come late, does not do exactly this. The ramp is inside the duration
// and the line says so. The numbers are the plan's, printed as they are.
func TestConfirmText_ARunStatesItsPlannedNumbers(t *testing.T) {
	const want = "real mode: 10.0.0.5:50051, planned peak 800 rps, planned duration 1m30s, ramp 30s included"

	if got := ConfirmText(aRunPlan); got != want {
		t.Errorf("ConfirmText =\n%q\nwant\n%q", got, want)
	}
}

// Ground: contract — a search has no duration to promise and no single peak:
// the line gives the range it steps through and says it goes on until the
// system breaks, and does not borrow the numbers of a plain run.
func TestConfirmText_ASearchDoesNotPromiseADuration(t *testing.T) {
	const want = "real mode: 10.0.0.5:50051, search from 50 to 800 rps until it breaks, duration not promised"

	got := ConfirmText(aSearchPlan)
	if got != want {
		t.Errorf("ConfirmText =\n%q\nwant\n%q", got, want)
	}
	if strings.Contains(got, "planned") {
		t.Errorf("a search's line has planned numbers: %q", got)
	}
}

// Ground: contract — a search that starts with a ramp says so before its range:
// the ramp goes from 0 to the first step's rate (From), the search starts
// there, and it still promises no duration and no planned numbers. The ramp is
// printed as the plain line prints its own (30s, 1m30s). A search with no ramp
// keeps the line above, byte for byte (config refuses that in real; the text is
// not the place that decides).
func TestConfirmText_ASearchStatesItsRampBeforeItsRange(t *testing.T) {
	for _, tc := range []struct {
		ramp time.Duration
		want string
	}{
		{30 * time.Second, "real mode: 10.0.0.5:50051, ramp 30s to 50 rps, then search from 50 to 800 rps until it breaks, duration not promised"},
		{90 * time.Second, "real mode: 10.0.0.5:50051, ramp 1m30s to 50 rps, then search from 50 to 800 rps until it breaks, duration not promised"},
		{0, "real mode: 10.0.0.5:50051, search from 50 to 800 rps until it breaks, duration not promised"},
	} {
		plan := aSearchPlan
		plan.Ramp = tc.ramp

		got := ConfirmText(plan)
		if got != tc.want {
			t.Errorf("ramp %s: ConfirmText =\n%q\nwant\n%q", tc.ramp, got, tc.want)
		}
		if strings.Contains(got, "planned") {
			t.Errorf("ramp %s: a search's line has planned numbers: %q", tc.ramp, got)
		}
	}
}

// Ground: contract — only y and yes, in any case and with the spaces and the
// carriage return a console adds, start the run. Anything else, an empty line
// and the end of input included, does not: the default of [y/N] is no. The
// prompt goes to the writer with the plan above it.
func TestConfirm_OnlyAYesStarts(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer string
		yes    bool
	}{
		{"y", "y\n", true},
		{"Y", "Y\n", true},
		{"yes", "yes\n", true},
		{"YES", "YES\n", true},
		{"spaces", "  yes  \n", true},
		{"console line end", "y\r\n", true},
		{"a pipe that ended after y", "y", true},
		{"n", "n\n", false},
		{"no", "no\n", false},
		{"empty line", "\n", false},
		{"end of input", "", false},
		{"yy", "yy\n", false},
		{"yes please", "yes please\n", false},
		{"ye", "ye\n", false},
		{"y after a no", "n\ny\n", false},
	} {
		var out bytes.Buffer

		err := Confirm(t.Context(), strings.NewReader(tc.answer), &out, aRunPlan)

		switch {
		case tc.yes && err != nil:
			t.Errorf("%s: %q refused: %v", tc.name, tc.answer, err)
		case !tc.yes && !errors.Is(err, ErrNotConfirmed):
			t.Errorf("%s: %q: err = %v, want ErrNotConfirmed", tc.name, tc.answer, err)
		}

		if got := out.String(); !strings.Contains(got, ConfirmText(aRunPlan)) || !strings.HasSuffix(got, "Start? [y/N] ") {
			t.Errorf("%s: the prompt is\n%q\nwant the plan line, then «Start? [y/N] » with no line end", tc.name, got)
		}
	}
}

// Ground: contract — the plan is asked before anything is read, and the
// refusal says what happened and that nothing was sent; the text is the
// message the user reads.
func TestConfirm_TheRefusalSaysNothingWasSent(t *testing.T) {
	err := Confirm(t.Context(), strings.NewReader("n\n"), io.Discard, aRunPlan)

	if err == nil || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("err = %v, want a refusal that says nothing was sent", err)
	}
}

// Ground: signal — a context that is already cancelled wins over a «y» that
// is already waiting: a run is never started after a Ctrl+C because both the
// answer and the cancel were ready. The check is repeated: an implementation
// that picks at random between the two ready branches fails some of them. A
// run that is cancelled before the question reads nothing at all: the input is
// not touched, which a late read (a goroutine started anyway) would show.
func TestConfirm_ACancelledContextBeatsAWaitingYes(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	read := make(chan struct{}, 1)

	for i := range 200 {
		in := readFunc(func(p []byte) (int, error) {
			select {
			case read <- struct{}{}:
			default:
			}

			return copy(p, "y\n"), nil
		})

		err := Confirm(ctx, in, io.Discard, aRunPlan)

		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotConfirmed) {
			t.Fatalf("round %d: err = %v, want context.Canceled and not ErrNotConfirmed", i, err)
		}
	}

	select {
	case <-read:
		t.Error("the input was read for a run that was already cancelled")
	case <-time.After(100 * time.Millisecond):
	}
}

type readFunc func([]byte) (int, error)

func (f readFunc) Read(p []byte) (int, error) { return f(p) }

// Ground: contract — a terminal does not end the line on Ctrl+C, so the
// message that follows a cancelled question would be glued to «^C» and to the
// prompt. A cancel ends the line itself; an answer, which the user ends with
// Enter, adds nothing. Both ways of cancelling are covered: before the read
// and while it waits.
func TestConfirm_ACancelEndsTheQuestionsLine(t *testing.T) {
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	var before bytes.Buffer
	_ = Confirm(cancelled, strings.NewReader("y\n"), &before, aRunPlan)

	in, out := io.Pipe()
	t.Cleanup(func() { _ = out.Close() })

	var (
		waiting bytes.Buffer
		ctx, c2 = context.WithCancel(t.Context())
		done    = make(chan struct{})
	)

	go func() {
		defer close(done)
		_ = Confirm(ctx, in, &waiting, aRunPlan)
	}()

	time.Sleep(50 * time.Millisecond)
	c2()
	<-done

	for name, got := range map[string]string{"before the read": before.String(), "while waiting": waiting.String()} {
		if !strings.HasSuffix(got, "Start? [y/N] \n") {
			t.Errorf("%s: the output ends %q, want the prompt and then a line end", name, got)
		}
	}

	var answered bytes.Buffer
	_ = Confirm(t.Context(), strings.NewReader("n\n"), &answered, aRunPlan)

	if strings.HasSuffix(answered.String(), "\n") {
		t.Errorf("an answered question adds a line end: %q", answered.String())
	}
}

// Ground: signal — an answer that never comes does not hold the process once
// the run is cancelled (Ctrl+C, SIGTERM): Confirm returns the context's error
// at once and not ErrNotConfirmed, so the caller ends the way a cancelled
// connection does.
func TestConfirm_ACancelEndsAQuestionNobodyAnswers(t *testing.T) {
	in, out := io.Pipe()
	t.Cleanup(func() { _ = out.Close() })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)

	go func() { done <- Confirm(ctx, in, io.Discard, aRunPlan) }()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrNotConfirmed) {
			t.Errorf("err = %v, want context.Canceled and not ErrNotConfirmed", err)
		}
		if err == nil || !strings.Contains(err.Error(), "nothing was sent") {
			t.Errorf("err = %v, want a cancel that says nothing was sent", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Confirm is still waiting for an answer after the cancel")
	}
}
