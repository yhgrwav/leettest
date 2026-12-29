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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

func repeatRun(rows ...engine.MethodReport) RunReport {
	return RunReport{Report: engine.Report{Duration: 10 * time.Second, Methods: rows}}
}

func repeatRow(method string, p99 time.Duration, rps float64) engine.MethodReport {
	return engine.MethodReport{Method: method, RPS: rps, P99: metrics.Quantile{Value: p99, Defined: p99 > 0, Exact: true}}
}

func repeatText(runs ...RunReport) string {
	var out bytes.Buffer
	PrintRepeatRanges(&out, English, runs)

	return out.String()
}

// Ground: contract — the range is the minimum and maximum of the runs' own
// values, per method, and a value that is not comparable is never made up.
func TestPrintRepeatRanges(t *testing.T) {
	clipped := repeatRow("/a.S/A", 10*time.Millisecond, 90)
	clipped.P99.Exact = false

	for _, tc := range []struct {
		name        string
		runs        []RunReport
		want, never []string
	}{
		{
			name: "min and max in any run order, methods matched by name",
			runs: []RunReport{
				repeatRun(repeatRow("/a.S/A", 30*time.Millisecond, 80), repeatRow("/a.S/B", time.Millisecond, 5)),
				repeatRun(repeatRow("/a.S/B", 2*time.Millisecond, 5), repeatRow("/a.S/A", 10*time.Millisecond, 90)),
				repeatRun(repeatRow("/a.S/A", 20*time.Millisecond, 70), repeatRow("/a.S/B", 3*time.Millisecond, 5)),
			},
			want: []string{
				"a.S/A\n    p99: 10.0ms to 30.0ms\n    sent/s: 70 to 90\n",
				"a.S/B\n    p99: 1.00ms to 3.00ms\n    sent/s: 5 to 5\n",
			},
		},
		{
			name: "a clipped p99 keeps the rate",
			runs: []RunReport{repeatRun(repeatRow("/a.S/A", 30*time.Millisecond, 80)), repeatRun(clipped)},
			want: []string{"p99: unavailable (run 2: only a lower bound)\n", "sent/s: 80 to 90\n"},
		},
		{
			name: "no samples, a zero rate counts",
			runs: []RunReport{repeatRun(repeatRow("/a.S/A", 0, 0)), repeatRun(repeatRow("/a.S/A", time.Millisecond, 4))},
			want: []string{"p99: unavailable (run 1: too few observations)\n", "sent/s: 0 to 4\n"},
		},
		{
			name: "a missing method",
			runs: []RunReport{repeatRun(repeatRow("/a.S/A", time.Millisecond, 4)), repeatRun()},
			want: []string{"p99: unavailable (run 2: no row for the method)\n", "sent/s: unavailable (run 2: no row for the method)\n"},
		},
		{
			name:  "no measured window",
			runs:  []RunReport{repeatRun(repeatRow("/a.S/A", time.Millisecond, 4)), {Report: engine.Report{Methods: []engine.MethodReport{repeatRow("/a.S/A", time.Millisecond, 0)}}}},
			want:  []string{"sent/s: unavailable (run 2: no measured window)\n"},
			never: []string{"sent/s: 0"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := repeatText(tc.runs...)
			for _, w := range tc.want {
				if !strings.Contains(got, w) {
					t.Errorf("no %q in:\n%s", w, got)
				}
			}
			for _, n := range tc.never {
				if strings.Contains(got, n) {
					t.Errorf("%q in:\n%s", n, got)
				}
			}
		})
	}
}
