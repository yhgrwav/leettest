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
	"cmp"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// PrintRepeatLabel heads the report of run i of n.
func PrintRepeatLabel(w io.Writer, language ReportLanguage, i, n int) {
	reportf(reportWriter(w, language), "\nrun %d/%d\n", i, n)
}

// PrintRepeatRanges prints how far p99 and sent/s of each method lie apart
// across the runs: the lowest and the highest of the runs' own values. A value
// some run does not have makes that line unavailable; nothing is filled in.
func PrintRepeatRanges(w io.Writer, language ReportLanguage, runs []RunReport) {
	w = reportWriter(w, language)

	methods := repeatMethods(runs)

	reportf(w, "\nspread of %d runs of one plan, lowest to highest:\n", len(runs))

	for _, method := range methods {
		fmt.Fprintf(w, "  %s\n", displayMethod(method))
		printRange(w, "p99", runs, method, p99Of, formatLatency)
		printRange(w, "sent/s", runs, method, rateOf, func(v float64) string { return fmt.Sprintf("%.0f", v) })
	}
}

// repeatMethods lists the method identities in first-appearance order.
func repeatMethods(runs []RunReport) []string {
	var methods []string
	for r := range runs {
		for i := range runs[r].Methods {
			if m := runs[r].Methods[i].Method; !slices.Contains(methods, m) {
				methods = append(methods, m)
			}
		}
	}

	return methods
}

// p99Of is the run's measured p99, or why there is none to compare.
func p99Of(_ *RunReport, m *engine.MethodReport) (p99 time.Duration, why string) {
	switch {
	case !m.P99.Defined:
		return 0, "too few observations"
	case !m.P99.Exact:
		return 0, "only a lower bound"
	}

	return m.P99.Value, ""
}

// rateOf is the run's sent/s, or why there is none to compare.
func rateOf(run *RunReport, m *engine.MethodReport) (rate float64, why string) {
	if run.Duration <= run.Warmup {
		return 0, "no measured window"
	}

	return m.RPS, ""
}

func printRange[T cmp.Ordered](w io.Writer, name string, runs []RunReport, method string,
	value func(*RunReport, *engine.MethodReport) (T, string), format func(T) string,
) {
	minimum, maximum, run, why := repeatRange(runs, method, value)
	if why != "" {
		reportf(w, "    %s: unavailable (run %d: %s)\n", name, run, reportLang(w).text(why))
		return
	}

	reportf(w, "    %s: %s to %s\n", reportLang(w).text(name), format(minimum), format(maximum))
}

// repeatRange returns the range of measured values, or the first 1-based run
// that makes it unavailable. A missing row is not a measurement.
func repeatRange[T cmp.Ordered](runs []RunReport, method string,
	value func(*RunReport, *engine.MethodReport) (T, string),
) (minimum, maximum T, badRun int, reason string) {
	for i := range runs {
		run := &runs[i]
		var v T
		why := "no row for the method"
		if at := slices.IndexFunc(run.Methods, func(m engine.MethodReport) bool { return m.Method == method }); at >= 0 {
			v, why = value(run, &run.Methods[at])
		}
		if why != "" {
			return minimum, maximum, i + 1, why
		}
		if i == 0 {
			minimum, maximum = v, v
		} else {
			minimum, maximum = min(minimum, v), max(maximum, v)
		}
	}

	return minimum, maximum, 0, ""
}
