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
	"encoding/json"
	"io"
	"math"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// RepeatJSON describes a series, not a stored history. Runs contains only
// completed valid reports, including reports with missed thresholds.
type RepeatJSON struct {
	Version      string
	Requested    int
	Outcome      string
	RunExitCodes []int
	Runs         []RunReport
}

type jsonRepeat struct {
	SchemaVersion   int                `json:"schema_version"`
	Mode            string             `json:"mode"`
	LeetTestVersion string             `json:"leettest_version"`
	RequestedRuns   int                `json:"requested_runs"`
	CompletedRuns   int                `json:"completed_runs"`
	Outcome         string             `json:"outcome"`
	RunExitCodes    []int              `json:"run_exit_codes"`
	Spread          []jsonRepeatMethod `json:"spread"`
}

type jsonRange[T cmp.Ordered] struct {
	Min T `json:"min"`
	Max T `json:"max"`
}

type jsonUnavailable struct {
	Run    int    `json:"run"`
	Reason string `json:"reason"`
}

type jsonRepeatMethod struct {
	Method                   string                    `json:"method"`
	P99NS                    *jsonRange[time.Duration] `json:"p99_ns"`
	P99Unavailable           *jsonUnavailable          `json:"p99_unavailable"`
	SentPerSecond            *jsonRange[float64]       `json:"sent_per_second"`
	SentPerSecondUnavailable *jsonUnavailable          `json:"sent_per_second_unavailable"`
}

func jsonRepeatRange[T cmp.Ordered](runs []RunReport, method string,
	value func(*RunReport, *engine.MethodReport) (T, string),
) (*jsonRange[T], *jsonUnavailable) {
	lo, hi, badRun, reason := repeatRange(runs, method, value)
	if reason != "" {
		code := map[string]string{
			"too few observations":  "too_few_observations",
			"only a lower bound":    "lower_bound",
			"no row for the method": "no_method",
			"no measured window":    "no_measured_window",
			"nonfinite rate":        "nonfinite",
		}[reason]
		return nil, &jsonUnavailable{Run: badRun, Reason: code}
	}

	return &jsonRange[T]{Min: lo, Max: hi}, nil
}

func jsonRateOf(run *RunReport, m *engine.MethodReport) (rate float64, reason string) {
	rate, reason = rateOf(run, m)
	if reason == "" && (math.IsNaN(rate) || math.IsInf(rate, 0)) {
		return 0, "nonfinite rate"
	}

	return rate, reason
}

// WriteRepeatJSON writes one compact report, including null spread for an
// incomplete or invalid series. It cannot turn an unavailable p99 into a zero.
func WriteRepeatJSON(w io.Writer, series RepeatJSON) error {
	out := jsonRepeat{
		SchemaVersion:   JSONSchemaVersion,
		Mode:            "repeat",
		LeetTestVersion: series.Version,
		RequestedRuns:   series.Requested,
		CompletedRuns:   len(series.Runs),
		Outcome:         series.Outcome,
		RunExitCodes:    append([]int{}, series.RunExitCodes...),
	}
	if series.Outcome == OutcomeComplete && len(series.Runs) == series.Requested {
		out.Spread = []jsonRepeatMethod{}
		for _, method := range repeatMethods(series.Runs) {
			p99, p99Unavailable := jsonRepeatRange(series.Runs, method, p99Of)
			rate, rateUnavailable := jsonRepeatRange(series.Runs, method, jsonRateOf)
			out.Spread = append(out.Spread, jsonRepeatMethod{
				Method: method, P99NS: p99, P99Unavailable: p99Unavailable,
				SentPerSecond: rate, SentPerSecondUnavailable: rateUnavailable,
			})
		}
	}

	return json.NewEncoder(w).Encode(out)
}
