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
	"io"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// Modes of the JSON report.
const (
	ModeRun        = "run"
	ModeBreakpoint = "breakpoint"
)

// The values of BreakpointRun.StopReason and of the JSON stop_reason.
const (
	StopDatasetExhausted = "dataset_exhausted"
	StopRequested        = "requested"
)

// BreakpointRun is what the breaking-point report needs: the search's plan
// and result, and the run's header.
type BreakpointRun struct {
	Language ReportLanguage
	Target   string
	Version  string
	Method   string
	// Scenario is the name of the scenario the search steps, empty for a call.
	Scenario  string
	Name      string
	StartedAt time.Time
	Plan      breakpoint.Plan
	Result    breakpoint.Result
	// StopReason is who ended the search: StopDatasetExhausted, StopSeqOverflow,
	// StopRequested, or "" when nobody did.
	StopReason string
	// MethodsSource is where the method came from; nil when none was resolved
	// (-fake).
	MethodsSource *MethodsSource
	// Runs, when it has one per Result.Steps, are the runs with what only
	// the CLI knows (the clock step); otherwise each run is its engine report.
	Runs []RunReport
	// Connections is app.connections as configured.
	Connections int
	// Compression is app.compression: "gzip", or empty for none.
	Compression string
	// Mode is app.mode: "local" or "real". Empty prints nothing.
	Mode string
	// Ramp is load.ramp as configured: the rise from 0 to Plan.From before the
	// first step. 0 prints no ramp.
	Ramp time.Duration
	// MetadataRefresh is what the refresh of app.metadata did over the whole
	// search; nil when there is none.
	MetadataRefresh *MetadataRefresh
	// DNSRefresh is what the refresh of the addresses did over the search.
	DNSRefresh *DNSRefresh
	// Closes is how the connections were closed over the whole search (one
	// sender serves every step); nil when the sender does not count.
	Closes *CloseStats
	// Passport is the config and the machine of the search; nil prints no
	// machine line and leaves the passport out of the JSON.
	Passport *Passport
	// Thresholds is the verdict on breakpoint.pass; nil when the config set
	// none.
	Thresholds []threshold.Result
}

// PlanLineRamp is the line printed before the first step: how many steps and
// the longest the search can take, connecting within connect included, rounded
// up to a second. A first step preceded by a ramp from 0 adds the ramp once,
// before the rounding (a repeat of the first step starts at its rate and ramps
// no more); a ramp of 0 adds nothing.
func PlanLineRamp(p breakpoint.Plan, connect, ramp time.Duration) string {
	rates, err := p.Rates()
	if err != nil {
		return ""
	}
	worst, _ := p.Worst()
	at := (worst + connect + ramp + time.Second - 1).Truncate(time.Second)

	return fmt.Sprintf("breakpoint: up to %d steps, at most %v", len(rates), at) // lang:en: stderr
}

// outcomeNames are the JSON names of the outcomes: a closed list.
var outcomeNames = map[breakpoint.Outcome]string{
	breakpoint.BrokeBetween:   "broke",
	breakpoint.BrokeAtFirst:   "broke_at_first",
	breakpoint.HeldThroughout: "held_all",
	breakpoint.RunLimit:       "run_limit",
	breakpoint.Stopped:        "stopped",
	breakpoint.Invalid:        "invalid",
}

// causeNames are the JSON names of the causes: a closed list.
var causeNames = map[breakpoint.Cause]string{
	breakpoint.CauseErrors:           "errors",
	breakpoint.CauseP99Limit:         "p99_limit",
	breakpoint.CauseP99VsBase:        "p99_vs_base",
	breakpoint.CauseConnection:       "connection",
	breakpoint.CauseNoRecovery:       "no_recovery",
	breakpoint.CauseGenerator:        "generator",
	breakpoint.CauseInFlightCap:      "in_flight_cap",
	breakpoint.CauseStreamLimit:      "stream_limit",
	breakpoint.CauseStreamWait:       "stream_wait",
	breakpoint.CauseClientErrors:     "client_errors",
	breakpoint.CauseClockStep:        "clock_step",
	breakpoint.CauseRequestErrors:    "request_errors",
	breakpoint.CauseFewFirstMessages: "few_first_messages",
}

// causeName is the JSON name of c, nil for a cause outside causeNames.
func causeName(c breakpoint.Cause) *string {
	if name, ok := causeNames[c]; ok {
		return &name
	}

	return nil
}

// window is the measured part of a run of kind at rps: a step's hold less the
// settle, a probe's ProbeHold (its settle runs before it).
func window(p breakpoint.Plan, step *breakpoint.Step) time.Duration {
	if step.Kind == breakpoint.Probe {
		return breakpoint.ProbeHold(step.RPS)
	}

	return p.Hold - p.Settle
}

// sentRPS is the rate the generator sent in the measured window, rounded
// down: a short run never prints as full. For a scenario it is the rate of
// the head row, the iterations started: Report.Sent counts the calls of every
// row.
func sentRPS(p breakpoint.Plan, step *breakpoint.Step) int {
	w := window(p, step)
	if w <= 0 {
		return 0
	}

	return int(time.Duration(headSent(step.Report)) * time.Second / w)
}

// headSent is what the search's rate is measured against: Report.Sent for a
// call, the head row's Sent for a scenario. A report of a scenario with no head
// row counts nothing; a sum of the other rows' calls would overstate it.
func headSent(r engine.Report) int {
	if len(r.Scenarios) == 0 {
		return r.Sent
	}

	for i := range r.Methods {
		if m := &r.Methods[i]; m.Scenario != "" && m.Step == 1 {
			return m.Sent
		}
	}

	return 0
}

// rateText is a rate as the report words it: requests per second of a call,
// iterations per second of a scenario.
func rateText(n int, scenario bool) string { return English.rateText(n, scenario) }

func (l ReportLanguage) rateText(n int, scenario bool) string {
	return fmt.Sprintf("%d %s", n, l.rateUnit(scenario))
}

// rateUnit is the unit of a search's rate in the text.
func (l ReportLanguage) rateUnit(scenario bool) string {
	if scenario {
		return l.text("iterations/s")
	}

	return "rps"
}

// lastWhy is the why of the last run, the one that ended the search.
func lastWhy(res breakpoint.Result) (breakpoint.Step, bool) {
	if len(res.Steps) == 0 {
		return breakpoint.Step{}, false
	}

	return res.Steps[len(res.Steps)-1], true
}

// headline is the search's answer in one line, and a second line with the
// criterion where the outcome has one.
func headline(res breakpoint.Result, scenario bool, language ReportLanguage) (head, criterion string) {
	last, _ := lastWhy(res)
	at := func(n int) string { return language.rateText(n, scenario) }

	switch res.Outcome {
	case breakpoint.BrokeBetween:
		return language.format("held %s, broke at %s", at(res.Held), at(res.Broke)), brokeLine(res, scenario, language)
	case breakpoint.BrokeAtFirst:
		return language.format("broke at the first step, %s: the limit is at or below it", at(res.Broke)), brokeLine(res, scenario, language)
	case breakpoint.HeldThroughout:
		return language.format("held every step up to %s: the limit is above it", at(res.Held)), ""
	case breakpoint.RunLimit:
		if res.Held == 0 {
			return language.format("the run gave out at the first step (%s); nothing was learned about the target", at(res.Broke)), language.why(&last)
		}

		return language.format("the run gave out at %s, not the target: %s; the target held %s", at(res.Broke), language.why(&last), at(res.Held)), ""
	case breakpoint.Stopped:
		switch {
		case len(res.Steps) <= 1:
			return language.text("stopped at the first step; nothing was learned about the target"), ""
		case res.Held == 0:
			return language.format("stopped at %s (%v); nothing held so far", at(last.RPS), last.Kind), ""
		}

		return language.format("stopped at %s (%v); held %s so far", at(last.RPS), last.Kind, at(res.Held)), ""
	case breakpoint.Invalid:
		reason := language.text("every call a request error")
		if res.Cause == breakpoint.CauseClockStep {
			reason = language.text("clock step")
		}

		return language.format("invalid search: %s at %s; no breaking point is reported", reason, at(last.RPS)), language.why(&last)
	}

	return language.text("no outcome"), ""
}

// brokeLine names the criterion of the run that confirmed the break.
func brokeLine(res breakpoint.Result, scenario bool, language ReportLanguage) string {
	for i := len(res.Steps) - 1; i >= 0; i-- {
		if s := &res.Steps[i]; s.Broken && s.RPS == res.Broke {
			line := fmt.Sprintf("%s: %s", language.rateText(s.RPS, scenario), language.why(s))
			if res.Cause == breakpoint.CauseNoRecovery {
				line += language.format("; the target did not recover within %d probes", breakpoint.MaxProbes)
			}

			return line
		}
	}

	return ""
}

// verdict is a run's last column, read off its judgement.
func verdict(res *breakpoint.Result, i int, language ReportLanguage) string {
	if res.Outcome == breakpoint.Stopped && i == len(res.Steps)-1 {
		return language.text("stopped")
	}

	return stepVerdict(&res.Steps[i], language)
}

// stepVerdict is a run's verdict word as its judgement gives it.
func stepVerdict(s *breakpoint.Step, language ReportLanguage) string {
	switch {
	case s.Broken:
		return language.text("broke: ") + language.why(s)
	case s.Cause == breakpoint.CauseClockStep || s.Cause == breakpoint.CauseRequestErrors:
		return language.text("invalid: ") + language.why(s)
	case s.Why != "":
		return language.text("run limit: ") + language.why(s)
	case s.RecoveryUndecided:
		return language.text("recovery undetermined: no comparable p99")
	case s.Kind == breakpoint.Probe && s.Recovered:
		return language.text("recovered")
	case s.Kind == breakpoint.Probe:
		return language.text("not recovered")
	}

	return language.text("held")
}

// runsTableOf is the runs as rows under a heading, each line led by indent:
// the text report and the search's screen print the same rows. For a scenario
// the p99 is the iteration's, under its own heading.
func runsTableOf(plan breakpoint.Plan, steps []breakpoint.Step, verdicts []string, indent string, scenario bool, language ReportLanguage) string {
	heading := "p99"
	if scenario {
		heading = language.text("iteration p99")
	} else if hasStreamStep(steps) {
		heading = language.text("first message p99")
	}

	var b strings.Builder
	fmt.Fprintln(&b, indent+strings.Join([]string{language.text("kind"), language.text("planned"), language.text("sent"), language.text("failed"), heading, language.text("verdict")}, "\t"))
	for i := range steps {
		s := &steps[i]
		fmt.Fprintf(&b, "%s%v\t%d\t%d\t%d\t%s\t%s\n", indent, language.text(s.Kind.String()), s.RPS, sentRPS(plan, s), s.Report.Failed, runP99(s.Report, scenario), verdicts[i])
	}
	return alignColumns(b.String())
}

func hasStreamStep(steps []breakpoint.Step) bool {
	for i := range steps {
		for j := range steps[i].Report.Methods {
			if steps[i].Report.Methods[j].Streaming != nil {
				return true
			}
		}
	}
	return false
}

// runP99 is the p99 a row of the runs table shows: the first method's of a
// call (the only one), the iteration's of a scenario.
func runP99(r engine.Report, scenario bool) string {
	if scenario {
		if len(r.Scenarios) > 0 {
			return formatQuantile(r.Scenarios[0].P99)
		}

		return "-"
	}

	if len(r.Methods) > 0 {
		if q := breakpoint.SearchP99(&r.Methods[0]); q.Defined {
			return formatQuantile(q)
		}
	}

	return "-"
}

// confirmingRun is the run the scenario block is about: the last that is not a
// probe, the repeat of the broken step when there is one. The probe runs
// below the break; its iterations say nothing of the step that broke.
func confirmingRun(run BreakpointRun) (RunReport, bool) {
	steps := run.Result.Steps
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Kind == breakpoint.Probe {
			continue
		}
		if len(run.Runs) == len(steps) {
			return run.Runs[i], true
		}

		return RunReport{Report: steps[i].Report}, true
	}

	return RunReport{}, false
}

// printRowData says what the datasets and the templates of a scenario's rows
// did, one line per row in the order of the steps, each naming its row: the
// rows are in the report by name, the head is not the first.
func printRowData(w io.Writer, report engine.Report) {
	rows := make([]*engine.MethodReport, 0, len(report.Methods))
	for i := range report.Methods {
		if m := &report.Methods[i]; m.Scenario != "" {
			rows = append(rows, m)
		}
	}
	slices.SortFunc(rows, func(a, b *engine.MethodReport) int { return a.Step - b.Step })

	for _, m := range rows {
		if m.Dataset != nil {
			reportf(w, "  step %d, %s: %s\n", m.Step, displayMethod(m.Method), strings.TrimPrefix(reportLang(w).datasetLine(m.Dataset), "  "))
		}
		if m.Templates != nil {
			reportf(w, "  step %d, %s: %s\n", m.Step, displayMethod(m.Method), strings.TrimPrefix(reportLang(w).templatesLine(m.Templates), "  "))
		}
	}
}

// PrintBreakpoint writes the search's text report: the answer, every run a
// row, the notes.
func PrintBreakpoint(w io.Writer, run BreakpointRun) {
	w = reportWriter(w, run.Language)
	res := run.Result

	scenario := run.Scenario != ""
	if scenario {
		reportf(w, "breaking point: scenario %s, %d steps; rates are iterations per second\n", run.Scenario, len(run.Plan.StepTimeouts)+1)
	} else {
		reportf(w, "breaking point: %s\n", run.Method)
	}
	if run.MethodsSource != nil {
		fmt.Fprintln(w, run.MethodsSource.lineIn(reportLang(w)))
	}
	head, why := headline(res, scenario, run.Language)
	if line := run.Language.exhaustedLine(run); line != "" {
		why = line
	}
	if line := run.Language.overflowLine(run); line != "" {
		why = line
	}
	reportf(w, "  %s\n", head)
	if why != "" {
		reportf(w, "  %s\n", why)
	}
	// S is cumulative, so the last run's report holds the count of the search.
	if len(res.Steps) > 0 && scenario {
		printRowData(w, res.Steps[len(res.Steps)-1].Report)
	} else if len(res.Steps) > 0 {
		if last := res.Steps[len(res.Steps)-1].Report; len(last.Methods) > 0 {
			if last.Methods[0].Dataset != nil {
				fmt.Fprintln(w, reportLang(w).datasetLine(last.Methods[0].Dataset))
			}
			if last.Methods[0].Templates != nil {
				fmt.Fprintln(w, reportLang(w).templatesLine(last.Methods[0].Templates))
			}
		}
	}
	fmt.Fprintln(w)

	printPassport(w, run.Passport)
	printSearchSchedule(w, run.Passport, res.Steps)
	if run.Name != "" {
		reportf(w, "name: %s\n", run.Name)
	}
	if run.Mode != "" {
		reportf(w, "mode: %s\n", run.Mode)
	}
	var ramp string
	if run.Ramp > 0 {
		ramp = reportLang(w).format("first step after a %s ramp, ", run.Ramp)
	}
	reportf(w, "settings: settle %s, hold %s, %smax in flight %s, connections %d%s\n",
		run.Plan.Settle, run.Plan.Hold, ramp, reportLang(w).searchCap(run.Plan), run.Connections, compressionSuffix(run.Compression))
	printMetadataRefresh(w, run.MetadataRefresh)
	printDNSRefresh(w, run.DNSRefresh)
	fmt.Fprintln(w)

	verdicts := make([]string, len(res.Steps))
	for i := range res.Steps {
		verdicts[i] = verdict(&res, i, run.Language)
	}
	fmt.Fprint(w, runsTableOf(run.Plan, res.Steps, verdicts, "  ", scenario, run.Language))
	if scenario {
		if last, ok := confirmingRun(run); ok {
			printScenarioBlocks(w, last)
		}
	}
	for i := range run.Runs {
		printRampBlocksIn(w, run.Runs[i], run.Language.rateUnit(scenario))
	}
	printSearchErrorSamples(w, run)

	if notes := reportLang(w).searchNotes(res, run.Closes); len(notes) > 0 {
		fmt.Fprintln(w, "\n"+run.Language.text("notes:"))
		for _, n := range notes {
			reportf(w, "  - %s\n", n)
		}
	}
	if block := thresholdsBlock(reportLang(w), run.Thresholds, nil); block != "" {
		reportf(w, "\n%s\n", block)
	}
}

// compressionSuffix ends the settings line: ", compression gzip", nothing for none.
func compressionSuffix(name string) string {
	if name == "" {
		return ""
	}

	return ", compression " + name
}

// idleSuffix ends the settings line after the compression: ", idle_timeout
// 50s", nothing when app.idle_timeout was left out.
func idleSuffix(d time.Duration) string {
	if d <= 0 {
		return ""
	}

	return ", idle_timeout " + d.String()
}

// searchCap is the cap the search was told: the flag's, else each step's own.
func (l ReportLanguage) searchCap(p breakpoint.Plan) string {
	if p.MaxInFlight > 0 {
		return strconv.Itoa(p.MaxInFlight)
	}

	return l.text("per step")
}

// exhaustedLine says which dataset ended the search, at which rate; empty when
// the search was not ended by one. It follows the stop reason, not only the
// run's report: whoever stopped the search first is the reason.
func (l ReportLanguage) exhaustedLine(run BreakpointRun) string {
	last, ok := lastWhy(run.Result)
	if !ok || run.StopReason != StopDatasetExhausted || run.Result.Outcome != breakpoint.Stopped || last.Report.DatasetExhausted == nil {
		return ""
	}

	ex := last.Report.DatasetExhausted

	return l.format("dataset %s (call %s) ran out at %s", path.Base(strings.ReplaceAll(ex.File, `\`, "/")), displayMethod(ex.Method), l.rateText(last.RPS, run.Scenario != ""))
}

// overflowLine says which call ended the search by a {{seq}} its field could
// not hold, at which rate; empty when the search was not ended by one.
func (l ReportLanguage) overflowLine(run BreakpointRun) string {
	last, ok := lastWhy(run.Result)
	if !ok || run.StopReason != StopSeqOverflow || run.Result.Outcome != breakpoint.Stopped || last.Report.SeqOverflow == nil {
		return ""
	}

	o := last.Report.SeqOverflow

	return l.format("{{seq}} of %s outgrew its field (limit %d) at %s", displayMethod(o.Method), o.Limit, l.rateText(last.RPS, run.Scenario != ""))
}

// searchNotes are the search's notes, the same in the text and in JSON, and,
// where it found a break over one connection, the warning that the number is
// one backend's behind an L4 balancer. A search that found no break or did not
// finish is about something else; a sender that said nothing of its
// connections gives no ground for it.
func searchNotes(res breakpoint.Result, closes *CloseStats) []string {
	return English.searchNotes(res, closes)
}

func (l ReportLanguage) searchNotes(res breakpoint.Result, closes *CloseStats) []string {
	notes := append([]string{}, res.Notes...)
	if len(res.NotePhrases) == len(res.Notes) {
		for i := range res.NotePhrases {
			notes[i] = l.phrase(res.NotePhrases[i])
		}
	}

	if (res.Outcome == breakpoint.BrokeBetween || res.Outcome == breakpoint.BrokeAtFirst) && len(res.Steps) > 0 {
		if c := res.Steps[len(res.Steps)-1].Report.Connections; c != nil && c.Open == 1 {
			notes = append(notes, l.text(oneConnectionSearchNote))
		}
	}

	return append(notes, l.closesNotes(closes)...)
}

// BreakpointReport is the search as --output json writes it: mode
// "breakpoint", none of a plain run's top-level fields.
type BreakpointReport struct {
	SchemaVersion   int        `json:"schema_version"`
	Mode            string     `json:"mode"`
	LeetTestVersion string     `json:"leettest_version"`
	Target          string     `json:"target"`
	Name            string     `json:"name"`
	MethodsSource   *string    `json:"methods_source"`
	Method          string     `json:"method"`
	StartedAt       string     `json:"started_at"`
	Settings        jsonSearch `json:"settings"`
	// MetadataRefresh is what the refresh of app.metadata did over the search;
	// null without one.
	MetadataRefresh *jsonMetadataRefresh `json:"metadata_refresh"`
	// Closes is how the connections of the whole search were closed: one sender
	// serves every step. Null when the sender does not count.
	Closes *jsonCloses `json:"closes"`
	// Passport is the config and the machine of the search; the steps in
	// breakpoint.runs carry none.
	Passport   *jsonPassport  `json:"passport,omitempty"`
	Breakpoint jsonBreakpoint `json:"breakpoint"`
	// InvalidReasons are the deciding run's reasons — the last step that is not
	// a probe; empty when that run is valid; a starved probe keeps the search valid.
	InvalidReasons []string `json:"invalid_reasons"`
	// Thresholds is the verdict on breakpoint.pass; null when the config set
	// none.
	Thresholds *[]jsonThreshold `json:"thresholds"`
}

// jsonSearch is the search's own settings: the flag's cap, null when the
// flag is not set and each step takes the smallest it can run with; the
// settle as warmup_us and the ramp before the first step as ramp_us (0
// without one).
type jsonSearch struct {
	Mode        string `json:"mode"`
	MaxInFlight *int   `json:"max_in_flight"`
	Connections int    `json:"connections"`
	WarmupUS    int64  `json:"warmup_us"`
	RampUS      int64  `json:"ramp_us"`
	// Compression is "gzip" or null.
	Compression *string `json:"compression"`
}

type jsonBreakpoint struct {
	// Outcome: broke, broke_at_first, held_all, run_limit, stopped, invalid.
	Outcome  string `json:"outcome"`
	HeldRPS  *int   `json:"held_rps"`
	BrokeRPS *int   `json:"broke_rps"`
	// ErrorsLimit is breakpoint.errors_limit as written, "1%" when the
	// config sets none: the share of failed calls a step may have and hold.
	ErrorsLimit string `json:"errors_limit"`
	// Why is the cause of the run that ended the search, from a closed list;
	// the numbers are in notes.
	Why *string `json:"why"`
	// StopReason is who ended the search: "dataset_exhausted", "requested", or
	// null when it ended itself.
	StopReason *string `json:"stop_reason"`
	// Scenario is the name of the searched scenario, null for a call.
	Scenario *string `json:"scenario"`
	// RateUnit is what the rates count: "iterations" of a scenario, "calls".
	RateUnit      string  `json:"rate_unit"`
	LatencyMetric *string `json:"latency_metric"`
	// BrokeStep is the step that broke first in the run that ended the search;
	// null for a call and where no step is named.
	BrokeStep *jsonBrokeStep `json:"broke_step"`
	Notes     []string       `json:"notes"`
	Runs      []jsonRunBP    `json:"runs"`
}

// jsonBrokeStep is a scenario step: its 1-based place (the head is 1) and the
// method of its row.
type jsonBrokeStep struct {
	Step   int    `json:"step"`
	Method string `json:"method"`
}

func brokeStepJSON(r *breakpoint.Row) *jsonBrokeStep {
	if r == nil {
		return nil
	}

	return &jsonBrokeStep{Step: r.Step, Method: r.Method}
}

type jsonRunBP struct {
	Kind       string `json:"kind"`
	PlannedRPS int    `json:"planned_rps"`
	SentRPS    int    `json:"sent_rps"`
	Broken     bool   `json:"broken"`
	// Recovered is a probe's verdict: back within 1.5× the baseline; null
	// for a step or a repeat.
	Recovered *bool   `json:"recovered"`
	Why       *string `json:"why"`
	// BrokeStep is the step that broke first in this run; null for a call.
	BrokeStep *jsonBrokeStep `json:"broke_step"`
	Report    JSONReport     `json:"report"`
}

// rate is a found rate for JSON: 0, no rate found, is null.
func rate(n int) *int {
	if n == 0 {
		return nil
	}

	return &n
}

// NewBreakpointReport builds the search's JSON report.
func NewBreakpointReport(run BreakpointRun) BreakpointReport {
	res := run.Result
	bp := jsonBreakpoint{
		Outcome:     outcomeNames[res.Outcome],
		ErrorsLimit: run.Plan.EffectiveErrorsLimit().Text,
		Why:         causeName(res.Cause),
		Notes:       searchNotes(res, run.Closes),
		RateUnit:    "calls",
		Runs:        make([]jsonRunBP, 0, len(res.Steps)),
	}
	scenario := run.Scenario != ""
	if hasStreamStep(res.Steps) {
		bp.LatencyMetric = new("first_message")
	}
	if scenario {
		bp.Scenario = &run.Scenario
		bp.RateUnit = "iterations"
		bp.BrokeStep = brokeStepJSON(res.BrokeStep)
	}
	if run.StopReason != "" && res.Outcome == breakpoint.Stopped {
		bp.StopReason = &run.StopReason
	}
	switch res.Outcome {
	case breakpoint.BrokeBetween, breakpoint.RunLimit:
		bp.HeldRPS, bp.BrokeRPS = rate(res.Held), rate(res.Broke)
	case breakpoint.BrokeAtFirst:
		bp.BrokeRPS = rate(res.Broke)
	case breakpoint.HeldThroughout, breakpoint.Stopped:
		bp.HeldRPS = rate(res.Held)
	}
	if line := brokeLine(res, scenario, English); line != "" && res.Outcome != breakpoint.Invalid {
		bp.Notes = append([]string{line}, bp.Notes...)
	}

	dec := -1
	for i := range res.Steps {
		if res.Steps[i].Kind != breakpoint.Probe {
			dec = i
		}
	}
	if dec < 0 && len(res.Steps) > 0 {
		dec = len(res.Steps) - 1
	}

	var invalid = make([]string, 0, 2)

	for i := range res.Steps {
		s := &res.Steps[i]
		r := RunReport{Report: s.Report}
		if len(run.Runs) == len(res.Steps) {
			r = run.Runs[i]
		}
		r.MethodsSource = run.MethodsSource
		r.searchStep = true
		outcome := OutcomeComplete
		switch {
		case s.Cause == breakpoint.CauseClockStep || s.Cause == breakpoint.CauseRequestErrors:
			outcome = OutcomeInvalid
		case s.Report.Incomplete:
			outcome = OutcomeIncomplete
		}
		var rec *bool
		if s.Kind == breakpoint.Probe {
			rec = &s.Recovered
		}
		report := NewJSONReport(JSONRun{Target: run.Target, Name: run.Name, Version: run.Version, Outcome: outcome, StartedAt: s.Report.StartedAt, Run: r})
		if i == dec {
			invalid = report.InvalidReasons
		}
		bp.Runs = append(bp.Runs, jsonRunBP{
			Kind: s.Kind.String(), PlannedRPS: s.RPS, SentRPS: sentRPS(run.Plan, s),
			Broken: s.Broken, Recovered: rec, Why: causeName(s.Cause), BrokeStep: brokeStepJSON(s.BrokeStep),
			Report: report,
		})
	}

	settings := jsonSearch{Mode: run.Mode, Connections: run.Connections, WarmupUS: micros(run.Plan.Settle), RampUS: micros(run.Ramp), Compression: compressionOf(run.Compression)}
	if run.Plan.MaxInFlight > 0 {
		settings.MaxInFlight = &run.Plan.MaxInFlight
	}

	return BreakpointReport{
		Settings:        settings,
		MetadataRefresh: metadataRefreshJSON(run.MetadataRefresh),
		Closes:          closesJSONOf(run.Closes),
		Passport:        passportJSON(run.Passport),
		SchemaVersion:   JSONSchemaVersion, Mode: ModeBreakpoint,
		LeetTestVersion: run.Version, Target: run.Target, Name: run.Name, Method: run.Method,
		MethodsSource:  run.MethodsSource.kind(),
		StartedAt:      run.StartedAt.UTC().Format(time.RFC3339Nano),
		Breakpoint:     bp,
		InvalidReasons: invalid,
		Thresholds:     thresholdsJSON(run.Thresholds),
	}
}

// WriteBreakpointJSON writes the search's report as one JSON object and a
// newline.
func WriteBreakpointJSON(w io.Writer, run BreakpointRun) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)

	return enc.Encode(NewBreakpointReport(run))
}
