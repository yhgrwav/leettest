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

package main

import (
	"strings"
	"testing"
)

// Ground: contract — each Ctrl+C press of a search says on stderr what it does, after the plan line.
func TestRun_ASearchStopSaysWhatEachPressDoes(t *testing.T) {
	path := writeSearchOf(t, "127.0.0.1:1", `  breakpoint:
    from: 50
    to: 80
    settle: 100ms
    hold: 5s
`, "300ms", checkMethod)

	const (
		stopping = "stopping: the search ends with this run; waiting for its calls in flight. Ctrl+C again to cut them off"
		aborting = "aborting: requests in flight are cut off and counted as aborted. Ctrl+C again to exit without a report"
	)

	for _, tc := range []struct {
		name    string
		presses int
		want    []string
	}{
		{"one press", 1, []string{stopping}},
		{"two presses", 2, []string{stopping, aborting}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			old := exitNow
			exitNow = func() { t.Error("exited without a report") }
			t.Cleanup(func() { exitNow = old })

			res := runSignalledOn(t, path, func(stops, _ chan<- struct{}) {
				for range tc.presses {
					stops <- struct{}{}
				}
			})
			if exitCode(res.err) != 3 {
				t.Fatalf("exit code %d, want 3\n%s", exitCode(res.err), res.stderr)
			}

			lines := strings.Split(res.stderr, "\n")
			plan := -1
			for i, line := range lines {
				if strings.HasPrefix(line, "breakpoint: ") {
					plan = i
					break
				}
			}
			if plan < 0 {
				t.Fatalf("stderr has no plan line\n%s", res.stderr)
			}

			prev := plan
			for _, want := range tc.want {
				found := -1
				for i, line := range lines {
					if line == want {
						found = i
						break
					}
				}
				if found < 0 {
					t.Fatalf("stderr has no whole line %q\n%s", want, res.stderr)
				}
				if found <= prev {
					t.Fatalf("line %q is at index %d, want after %d\n%s", want, found, prev, res.stderr)
				}
				prev = found
			}

			if tc.presses == 1 {
				for _, line := range lines {
					if strings.HasPrefix(line, "aborting:") {
						t.Fatalf("one press printed an aborting line\n%s", res.stderr)
					}
				}
			}
		})
	}
}
