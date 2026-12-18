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
	"testing"
	"time"
)

func capCalls(rates ...int) []Call {
	calls := make([]Call, 0, len(rates))
	for i, r := range rates {
		calls = append(calls, Call{
			Method:  "a.B/M" + string(rune('A'+i)),
			Timeout: 100 * time.Millisecond,
			Stages:  []Stage{{StartRPS: r, TargetRPS: r, Duration: 2 * time.Second}},
		})
	}

	return calls
}

func runWindows(t *testing.T, rates ...int) Report {
	t.Helper()

	e, err := New(Options{Calls: capCalls(rates...), Sender: FakeSender{Delay: time.Millisecond},
		MaxInFlight: 64, Windows: true})
	if err != nil {
		t.Fatalf("new: %v", err)
	}

	if err := e.Run(t.Context()); err != nil {
		t.Fatalf("run: %v", err)
	}

	return e.Report()
}

// Ground: contract — the memory cap: a run windows its eight fastest methods
// only; the rest are named, in the report and in the JSON, and the text says
// the rule.
func TestWindowsCap_KeepsTheEightFastestAndNamesTheCut(t *testing.T) {
	report := runWindows(t, 1, 2, 3, 4, 5, 6, 7, 8, 9)

	withWindows := 0
	for _, m := range report.Methods {
		if len(m.Windows) > 0 {
			withWindows++
		}
	}

	if withWindows != 8 {
		t.Errorf("methods with windows = %d, want the cap of 8", withWindows)
	}

	if len(report.WindowsOmitted) != 1 {
		t.Fatalf("WindowsOmitted = %v, want the one cut method", report.WindowsOmitted)
	}

	// rates rise with the letters, so the slowest call (10 rps, M A) is the cut.
	if report.WindowsOmitted[0] != "a.B/MA" {
		t.Errorf("cut name = %q, want a.B/MA: the lowest planned rate", report.WindowsOmitted[0])
	}
}

// Ground: boundary — at the cap nothing is cut: no names, no note.
func TestWindowsCap_EightMethodsAreAllKept(t *testing.T) {
	report := runWindows(t, 1, 2, 3, 4, 5, 6, 7, 8)

	if len(report.WindowsOmitted) != 0 {
		t.Errorf("WindowsOmitted = %v, want none at the cap", report.WindowsOmitted)
	}

	for _, m := range report.Methods {
		if len(m.Windows) == 0 {
			t.Errorf("%s lost its windows below the cap", m.Method)
		}
	}
}
