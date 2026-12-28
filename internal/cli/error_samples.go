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
	"io"
	"strings"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// jsonErrorSample has exactly these two fields; status is null when the call
// carried no gRPC code.
type jsonErrorSample struct {
	Status  *string `json:"status"`
	Message string  `json:"message"`
}

// errorSamplesJSON keys the examples by category name; empty, never null,
// when there are none.
func errorSamplesJSON(samples map[engine.Category][]engine.ErrorSample) map[string][]jsonErrorSample {
	out := make(map[string][]jsonErrorSample, len(samples))
	for category, pairs := range samples {
		for _, p := range pairs {
			item := jsonErrorSample{Message: p.Message}
			if name, ok := canonicalCodes[p.Status]; ok {
				item.Status = &name
			}
			out[category.Name()] = append(out[category.Name()], item)
		}
	}

	return out
}

// printErrorSamples prints the examples of the final text report. They are not
// run notes: those also go to the live screen.
func printErrorSamples(w io.Writer, run RunReport) {
	lang := reportLang(w)
	if block := lang.errorSamplesBlock(run.Report); block != "" {
		reportf(w, "\n%s\n%s", lang.text("masked failure examples:"), block)
	}
}

// printSearchErrorSamples prints them for each run of a breaking-point search,
// numbered as the rows of its table.
func printSearchErrorSamples(w io.Writer, run BreakpointRun) {
	lang := reportLang(w)
	for i := range run.Runs {
		if block := lang.errorSamplesBlock(run.Runs[i].Report); block != "" {
			reportf(w, "\n%s\n%s", lang.format("masked failure examples, run %d:", i+1), block)
		}
	}
}

// errorSamplesBlock groups the examples by row and, in the report's order of
// categories, by category; empty when no row has any.
func (l ReportLanguage) errorSamplesBlock(report engine.Report) string {
	var b strings.Builder
	for i := range report.Methods {
		m := &report.Methods[i]
		if len(m.ErrorSamples) == 0 {
			continue
		}

		row := displayMethod(m.Method)
		if m.Scenario != "" {
			row = l.format("scenario %s, step %d: %s", m.Scenario, m.Step, row)
		}
		b.WriteString("  " + row + "\n")
		for _, category := range categoryOrder {
			pairs := m.ErrorSamples[category]
			if len(pairs) == 0 {
				continue
			}

			b.WriteString("    " + l.text(category.String()) + "\n")
			for _, p := range pairs {
				status, ok := canonicalCodes[p.Status]
				if !ok {
					status = "-"
				}
				b.WriteString("      " + status + "  " + p.Message + "\n")
			}
		}
	}

	return b.String()
}
