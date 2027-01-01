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
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// jsonSlowCall is a completed RPC observation, not a histogram estimate.
type jsonSlowCall struct {
	SentAt    string `json:"sent_at"`
	LatencyNS int64  `json:"latency_ns"`
	Category  string `json:"category"`
	RequestID string `json:"request_id"`
}

// jsonSlowCalls is output-only evidence. The typed saved-report reader also
// uses jsonMethod for compare, which must keep ignoring this unrelated field,
// regardless of its JSON shape. Do not retain or decode any individual entry.
// The default slice marshaler still writes an array (omitzero omits nil).
type jsonSlowCalls []jsonSlowCall

func (s *jsonSlowCalls) UnmarshalJSON(_ []byte) error {
	*s = nil
	return nil
}

const slowCallDisplayLimit = 10

// slowCallsJSON keeps an empty list for an enabled row. The ledger has already
// paired and ranked the observations; defensively bound and validate the shape
// here as well, so rendering a manually built report cannot print arbitrary IDs.
func slowCallsJSON(samples []engine.SlowCall) jsonSlowCalls {
	samples = samples[:min(len(samples), slowCallDisplayLimit)]
	out := make(jsonSlowCalls, 0, len(samples))
	for _, sample := range samples {
		if !displayableSlowCall(sample) {
			continue
		}
		out = append(out, jsonSlowCall{
			SentAt: sample.SentAt.UTC().Format(time.RFC3339Nano), LatencyNS: sample.Latency.Nanoseconds(),
			Category: sample.Category.Name(), RequestID: sample.RequestID,
		})
	}
	return out
}

func displayableSlowCall(s engine.SlowCall) bool {
	if s.SentAt.IsZero() || s.SentAt.UTC().Year() < 0 || s.SentAt.UTC().Year() > 9999 || s.Latency < 0 || len(s.RequestID) != 32 {
		return false
	}
	for i := range len(s.RequestID) {
		c := s.RequestID[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	switch s.Category {
	case engine.CategorySuccess, engine.CategoryTimeout, engine.CategoryClientFault,
		engine.CategoryOverload, engine.CategoryServerFault, engine.CategoryBadResponse:
		return true
	default:
		return false
	}
}

// printSlowestCalls writes only the final report, including an explicit empty
// state when sampling was enabled but no RPC qualified.
func printSlowestCalls(w io.Writer, report engine.Report, run int) {
	if !report.SlowestCallsEnabled {
		return
	}
	lang := reportLang(w)
	if run > 0 {
		reportf(w, "\nslowest observed calls, run %d (client-side, completed only; up to 10 per row):\n", run)
	} else {
		reportf(w, "\nslowest observed calls (client-side, completed only; up to 10 per row):\n")
	}
	if len(report.Methods) == 0 {
		fmt.Fprintln(w, "  "+lang.text("no qualifying calls"))
	}
	for i := range report.Methods {
		m := &report.Methods[i]
		row := displayMethod(m.Method)
		if m.Scenario != "" {
			if m.GRPCMethod != "" {
				row = displayMethod(m.GRPCMethod)
			}
			row = lang.format("scenario %s, step %d: %s", m.Scenario, m.Step, row)
		}
		fmt.Fprintln(w, "  "+row)
		samples := slowCallsJSON(m.SlowestCalls)
		if len(samples) == 0 {
			fmt.Fprintln(w, "    "+lang.text("no qualifying calls"))
		}
		for _, sample := range samples {
			fmt.Fprintf(w, "    %s  %s  %s  %s\n", sample.SentAt, time.Duration(sample.LatencyNS).String(),
				lang.text(strings.ReplaceAll(sample.Category, "_", " ")), sample.RequestID)
		}
	}
}

func printSearchSlowestCalls(w io.Writer, run BreakpointRun) {
	for i := range run.Result.Steps {
		report := run.Result.Steps[i].Report
		if len(run.Runs) == len(run.Result.Steps) {
			report = run.Runs[i].Report
		}
		printSlowestCalls(w, report, i+1)
	}
}
