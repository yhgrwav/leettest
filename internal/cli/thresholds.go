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
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	shr "github.com/yhgrwav/leettest/pkg/share"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// thresholdScenario is display metadata. Compare never compares scenario
// threshold labels; they were unknown fields in older schema-v1 readers.
// Preserve valid strings but do not make a foreign value a new input error.
// The dedicated summary/HTML readers validate the fields they consume.
type thresholdScenario string

func (s *thresholdScenario) UnmarshalJSON(raw []byte) error {
	var label string
	if err := json.Unmarshal(raw, &label); err == nil {
		*s = thresholdScenario(label)
	}
	return nil
}

// jsonThreshold is the verdict on one limit, the same twelve keys for every
// key, with an additional scenario key on whole-iteration limits only. The
// ones that do not belong to it are null. Durations are whole
// microseconds, the percent is as the config wrote it.
type jsonThreshold struct {
	// Method is null for a search or whole-iteration limit.
	Method   *string            `json:"method"`
	Scenario *thresholdScenario `json:"scenario,omitempty"`
	Key      string             `json:"key"`
	Verdict  string             `json:"verdict"`
	// Reason says why a verdict is unknown; null for pass and fail.
	Reason *string `json:"reason"`
	// LimitUS and Value belong to a latency limit; Value is null when the
	// percentile was not measured.
	LimitUS *int64        `json:"limit_us"`
	Value   *jsonQuantile `json:"value"`
	// LimitPercent, Bad, BadClient and Total belong to errors; the counts are
	// null when no call was counted.
	LimitPercent *string `json:"limit_percent"`
	Bad          *int    `json:"bad"`
	BadClient    *int    `json:"bad_client"`
	Total        *int    `json:"total"`
	// LimitRPS and HeldRPS belong to a search's limit.
	LimitRPS *int `json:"limit_rps"`
	HeldRPS  *int `json:"held_rps"`
}

// thresholdsJSON is the list a report writes; nil, which writes null, when
// the config set no limits, never an empty list that reads as "all pass".
func thresholdsJSON(results []threshold.Result) *[]jsonThreshold {
	if len(results) == 0 {
		return nil
	}

	out := make([]jsonThreshold, len(results))
	for i := range results {
		out[i] = jsonThresholdOf(&results[i])
	}

	return &out
}

func jsonThresholdOf(r *threshold.Result) jsonThreshold {
	t := jsonThreshold{Key: string(r.Key), Verdict: string(r.Verdict)}
	if r.Scenario != "" {
		t.Scenario = new(thresholdScenario(r.Scenario))
	}
	if r.Method != "" {
		t.Method = new(r.Method)
	}
	if r.Reason != "" {
		t.Reason = new(string(r.Reason))
	}

	switch r.Key {
	case threshold.HeldRPS:
		t.LimitRPS, t.HeldRPS = new(r.LimitRPS), new(r.HeldRPS)
	case threshold.Errors:
		t.LimitPercent = new(r.LimitPercent)
		if r.Total > 0 {
			t.Bad, t.BadClient, t.Total = new(r.Bad), new(r.BadClient), new(r.Total)
		}
	case threshold.P50, threshold.P90, threshold.P95, threshold.P99, threshold.P999:
		t.LimitUS = new(micros(r.Limit))
		t.Value = quantile(r.Value)
	}

	return t
}

// thresholdsUndecided says some limit stayed unknown for a reason of its own:
// not because the run was stopped or already invalid, which the outcome and
// the other invalid reasons say.
func thresholdsUndecided(results []threshold.Result) bool {
	for i := range results {
		r := &results[i]
		if r.Verdict == threshold.VerdictUnknown && r.Reason != threshold.ReasonInvalid && r.Reason != threshold.ReasonIncomplete {
			return true
		}
	}

	return false
}

// reasonWords say in words why a limit is not decided.
var reasonWords = map[threshold.Reason]string{
	threshold.ReasonIncomplete:      "the run was stopped",                 // lang:key
	threshold.ReasonInvalid:         "the run is invalid",                  // lang:key
	threshold.ReasonFewObservations: "too few observations",                // lang:key
	threshold.ReasonRunLimit:        "the search hit the run's own limit",  // lang:key
	threshold.ReasonGenerator:       "the generator was late",              // lang:key
	threshold.ReasonStream:          "calls waited for a free stream",      // lang:key
	threshold.ReasonClientErrors:    "the client's own failures decide it", // lang:key
	threshold.ReasonNothingSent:     "nothing was sent",                    // lang:key
	threshold.ReasonCensored:        "timeouts in the tail",                // lang:key
}

// thresholdsBlock is the text report's last block: the worst verdict, then a
// row per limit. run is the report the limits were checked against, nil for a
// search. Empty when there are no limits.
func thresholdsBlock(language ReportLanguage, results []threshold.Result, run *RunReport) string {
	if len(results) == 0 {
		return ""
	}

	var b strings.Builder

	b.WriteString(language.text("Thresholds: "))
	b.WriteString(thresholdsHeader(language, results))
	b.WriteString("\n")

	var rows strings.Builder
	for i := range results {
		fmt.Fprintf(&rows, "  %s\n", strings.Join(thresholdCells(language, &results[i], run), "\t"))
	}
	b.WriteString(alignColumns(rows.String()))

	return strings.TrimRight(b.String(), "\n")
}

// thresholdsHeader is the worst row's verdict; the count is of the rows with
// that verdict.
func thresholdsHeader(language ReportLanguage, results []threshold.Result) string {
	switch threshold.Overall(results) {
	case threshold.VerdictFail:
		return language.format("FAILED, %d of %d limits missed", countVerdict(results, threshold.VerdictFail), len(results))
	case threshold.VerdictUnknown:
		return language.format("not decided, %d of %d limits could not be checked", countVerdict(results, threshold.VerdictUnknown), len(results))
	case threshold.VerdictPass:
	}

	return language.text("passed")
}

func countVerdict(results []threshold.Result, v threshold.Verdict) int {
	n := 0

	for i := range results {
		if results[i].Verdict == v {
			n++
		}
	}

	return n
}

// thresholdCells are a row's columns: what is checked, the limit, the
// verdict, and what was measured with the reason of an unknown.
func thresholdCells(language ReportLanguage, r *threshold.Result, run *RunReport) []string {
	var cells []string

	if r.Method != "" {
		cells = append(cells, displayMethod(r.Method))
	} else if r.Scenario != "" {
		cells = append(cells, language.format("scenario %s", r.Scenario))
	}
	cells = append(cells, string(r.Key))

	var detail string

	switch r.Key {
	case threshold.HeldRPS:
		cells = append(cells, fmt.Sprintf(">= %d", r.LimitRPS))
		detail = language.format("held %d", r.HeldRPS)
	case threshold.Errors:
		cells = append(cells, "<= "+r.LimitPercent)
		detail = shareText(language, r, run)
	case threshold.P50, threshold.P90, threshold.P95, threshold.P99, threshold.P999:
		cells = append(cells, "<= "+exactLatency(r.Limit))
		detail = latencyText(r)
	}

	if r.Reason != "" {
		detail += " - " + language.text(reasonWords[r.Reason])
		if r.Verdict == threshold.VerdictUnknown {
			switch r.Reason {
			case threshold.ReasonFewObservations:
				detail += ". " + language.text("Run longer at the same rate to collect more measured calls.")
			case threshold.ReasonClientErrors:
				detail += ". " + language.text("Resolve the client-side failures and repeat the run.")
			case threshold.ReasonNothingSent:
				detail += ". " + language.text("Check the not-sent counts and confirm that the plan schedules this method after warm-up.")
			}
		}
	}

	return append(cells, language.text(string(r.Verdict)), detail)
}

// exactLatency prints whole microseconds with no rounding: 199950us is
// 199.95ms. A limit is printed this way, so it is read as it was set.
func exactLatency(d time.Duration) string {
	us := d.Microseconds()

	switch {
	case us >= 1_000_000:
		return exactUnits(us, 1_000_000, 6) + "s"
	case us >= 1000:
		return exactUnits(us, 1000, 3) + "ms"
	}

	return strconv.FormatInt(us, 10) + "us"
}

// exactUnits is us in units of unit, whose zeros are digits long, without the
// trailing zeros of the fraction.
func exactUnits(us, unit int64, digits int) string {
	whole, frac := us/unit, us%unit
	if frac == 0 {
		return strconv.FormatInt(whole, 10)
	}

	return strings.TrimRight(fmt.Sprintf("%d.%0*d", whole, digits, frac), "0")
}

// exactNanos prints d to the nanosecond, in the unit its size picks and
// without trailing zeros: 100.4us, 200.0006ms, 1.000000001s.
func exactNanos(d time.Duration) string {
	n := d.Nanoseconds()

	switch {
	case n >= 1e9:
		return exactUnits(n, 1e9, 9) + "s"
	case n >= 1e6:
		return exactUnits(n, 1e6, 6) + "ms"
	case n >= 1e3:
		return exactUnits(n, 1e3, 3) + "us"
	}

	return strconv.FormatInt(n, 10) + "ns"
}

// failLatency is the value beside a FAIL when the table's three figures are
// not over the limit: the value at whole microseconds (the nearest for a
// measured value, down for a lower bound) if that is over it, else to the
// nanosecond, which always is.
func failLatency(value time.Duration, exact bool, limit time.Duration) string {
	micros, prefix := value.Round(time.Microsecond), ""
	if !exact {
		micros, prefix = value.Truncate(time.Microsecond), ">"
	}

	if micros > limit {
		return prefix + exactLatency(micros)
	}

	return prefix + exactNanos(value)
}

// latencyText is the measured percentile as the report prints it. The row
// must not contradict its verdict: beside a pass a value rounded over the
// printed limit is written as the whole microseconds cut off it; beside a
// fail one that is not over it is written with the digits that make it so.
func latencyText(r *threshold.Result) string {
	q := r.Value
	if !q.Defined {
		return "-"
	}

	text := formatQuantile(q)

	printed, err := time.ParseDuration(strings.TrimPrefix(text, ">"))
	if err != nil {
		return text
	}

	over := printed > r.Limit

	switch {
	case r.Verdict == threshold.VerdictFail && !over:
		return failLatency(q.Value, q.Exact, r.Limit)
	case r.Verdict == threshold.VerdictPass && over:
		text = exactLatency(q.Value)
		if !q.Exact {
			text = ">" + text
		}
	}

	return text
}

// shareText is the share of failed calls with the parts it is made of.
func shareText(language ReportLanguage, r *threshold.Result, run *RunReport) string {
	if r.Total == 0 {
		return "-"
	}

	text := shareWithoutLying(r)

	noConn := 0

	if run != nil && r.Scenario == "" {
		for i := range run.Methods {
			if run.Methods[i].Method == r.Method {
				noConn = run.Methods[i].NotSentConnection
			}
		}
	}

	parts := ""

	if noConn > 0 || r.BadClient > 0 {
		var p []string
		if failed := r.Bad - noConn; failed > 0 {
			p = append(p, language.format("%d failed", failed))
		}
		if noConn > 0 {
			p = append(p, language.format("%d no connection", noConn))
		}
		if r.BadClient > 0 {
			p = append(p, language.format("%d client side", r.BadClient))
		}
		parts = ": " + strings.Join(p, ", ")
	}

	return language.format("%s (%d of %d%s)", text, r.Bad, r.Total, parts)
}

// shareWithoutLying prints the share beside the limit it was judged by
// (share.Format); the config has read r.LimitPercent already.
func shareWithoutLying(r *threshold.Result) string {
	limit, _ := shr.Parse(r.LimitPercent, "")

	verdict := shr.Undecided

	switch r.Verdict {
	case threshold.VerdictPass:
		verdict = shr.Holds
	case threshold.VerdictFail:
		verdict = shr.Breaks
	case threshold.VerdictUnknown:
	}

	return shr.Format(r.Bad, r.Total, limit, verdict)
}
