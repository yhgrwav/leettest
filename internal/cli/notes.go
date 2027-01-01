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
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// silencePlanTolerancePercent is how far the rate sent in the silence's second
// may part from the plan of that second before the note names the plan too.
const silencePlanTolerancePercent = 10

// reportNotesAfter is everything the report says in words: what the target
// did, what the generator did, and the verdicts. One source for both the text
// report and the final screen of the live view, so what the screen shows and
// what the log keeps cannot drift apart. ramp is the part of the engine's
// excluded window that was the ramp (load.ramp), 0 for a run without one.
// searchStep says the report is a step of a breaking-point search. limitLine is
// the last line of a late generator's verdict (generatorLimitLine; with
// cpuNotMeasuredLine it says the generator's CPU was not measured).
func reportNotesAfter(report engine.Report, maxResponse string, ramp time.Duration, searchStep bool, limitLine string) []string {
	return English.reportNotesAfter(report, maxResponse, ramp, searchStep, limitLine)
}

func (l ReportLanguage) reportNotesAfter(report engine.Report, maxResponse string, ramp time.Duration, searchStep bool, limitLine string) []string {
	notes := make([]string, 0, 8)
	notes = append(notes, l.warmUpNote(report, ramp)...)

	totals := methodTotals(report)

	notes = append(notes, l.timedOutNotes(report)...)
	notes = append(notes, l.failedCodeNotes(report)...)
	notes = append(notes, l.streamNotes(report)...)
	notes = append(notes, l.startLagNote(report)...)
	notes = append(notes, l.rowNotes(report, totals, maxResponse)...)
	notes = append(notes, l.capHitNote(report)...)
	notes = append(notes, l.incompleteNote(report)...)
	notes = append(notes, l.seqOverflowNote(report)...)
	if v := l.verdictText(report, searchStep, limitLine); v != "" {
		notes = append(notes, v)
	}
	notes = append(notes, l.cutOffNote(totals)...)
	notes = append(notes, l.unansweredNote(totals)...)
	notes = append(notes, l.outsideNote(totals)...)
	notes = append(notes, l.unclassifiedNote(totals)...)
	notes = append(notes, l.invalidMeasurementNote(totals)...)
	if n := l.windowsCapNote(report); n != "" {
		notes = append(notes, n)
	}

	return notes
}

// windowsCapNote tells the reader which methods the windows cap kept and how
// many were cut, beside the connections block it stands above.
func (l ReportLanguage) windowsCapNote(report engine.Report) string {
	if len(report.WindowsOmitted) == 0 {
		return ""
	}

	return l.format("over time: the %d methods with the highest planned rate; %d others omitted",
		len(report.Methods)-len(report.WindowsOmitted), len(report.WindowsOmitted))
}

// noteLine is one formatted note in the language, with the trailing newline
// the format strings may carry removed.
func (l ReportLanguage) noteLine(format string, args ...any) string {
	return strings.TrimRight(l.format(format, args...), "\n")
}

// Sent leaves the warmup out; this line holds it, so the two add up to
// every call that went out. The window is the ramp (the config's, ramp) and
// then the warm-up, and the line names whichever were there.
func (l ReportLanguage) warmUpNote(report engine.Report, ramp time.Duration) []string {
	if report.Warmup <= 0 {
		return nil
	}

	failed := ""
	if report.WarmupFailed > 0 {
		failed = l.format(" (%d failed)", report.WarmupFailed)
	}

	what := l.text("warm-up")
	switch {
	case ramp <= 0:
	case report.Warmup > ramp:
		what = l.text("ramp and warm-up")
	default:
		what = l.text("ramp")
	}

	return []string{l.noteLine("%s %d sent%s, excluded from stats", what, report.WarmupSent, failed)}
}

type noteTotals struct {
	censored     int
	invalid      int
	unanswered   int
	cutOff       int
	unclassified int
	outside      int
	rejected     []string
}

func methodTotals(report engine.Report) noteTotals {
	var totals noteTotals
	totals.rejected = make([]string, 0, len(report.Methods))
	for i := range report.Methods {
		m := &report.Methods[i]
		totals.censored += m.Censored
		totals.invalid += m.Invalid
		totals.unanswered += m.Unanswered
		totals.cutOff += m.CutOff
		totals.unclassified += m.Unclassified
		totals.outside += m.OutsideTimeline
		if m.Rejected.Count > 0 {
			totals.rejected = append(totals.rejected, displayMethod(m.Method))
		}
	}

	return totals
}

// What the target did: stated as measured, with no threshold. Whether the
// rate is more than it can take needs one, and picking it is not this
// report's job.
func (l ReportLanguage) timedOutNotes(report engine.Report) []string {
	var notes []string
	for i := range report.Methods {
		m := &report.Methods[i]
		if m.Streaming != nil {
			continue
		} // stream-specific deadline and gap counts are printed separately

		planned := l.format("%d", m.RPSLow)
		if m.RPSHigh != m.RPSLow {
			planned = l.format("%d-%d", m.RPSLow, m.RPSHigh)
		}
		rate := l.format("at %s rps", planned)
		switch {
		case isStepMethod(report, m):
			// No plan of its own: «at 0 rps» would be a number that lies, and the
			// sent rate is the head call's tick seen from one step.
			rate = ""
		case m.SilentFrom != nil:
			// The target saw what went out, not the plan; the plan of that
			// second is named only when the two part by more than
			// silencePlanTolerancePercent, and never when no stage ran then.
			rate = l.format("at %d rps", m.SentRPS)
			low, high := m.SilentPlannedLow, m.SilentPlannedHigh
			if high > 0 && (m.SentRPS*100 < low*(100-silencePlanTolerancePercent) ||
				m.SentRPS*100 > high*(100+silencePlanTolerancePercent)) {
				planned = l.format("%d", low)
				if high != low {
					planned = l.format("%d-%d", low, high)
				}
				rate = l.format("sent at %d rps (planned %s)", m.SentRPS, planned)
			}
		}

		// Both facts are about one method, so they make one note.
		var lines []string
		// A timeout the target answered itself, early, is not «no answer»: it
		// stays among the failed-call codes as sent by the target.
		stopped := m.TimedOut - m.AnsweredEarly
		if stopped > 0 {
			silence := ""
			switch {
			case m.SilentFrom != nil && m.LastAnswerAt != nil:
				silence = l.format(",\nand nothing after the call sent at %s of the run got one",
					formatDuration(*m.LastAnswerAt))
			case m.SilentFrom != nil:
				silence = l.text(",\nand the target answered nothing at all")
			}

			if rate != "" {
				rate += ", "
			}

			lines = append(lines, l.format("%s: %s%d of %d calls (%.1f%%) got no answer within %s%s.",
				displayMethod(m.Method), rate, stopped, m.Sent, share(stopped, m.Sent),
				formatDuration(m.Timeout), silence))
			// «Of them» is of the stopped calls: the engine counts the late sends
			// among them, an early answer sent late is not one of them.
			if late := m.TimedOutAfterWaitStopped; late > 0 {
				lines = append(lines, l.format("%d of them went out with less than half the timeout left: the target had\n"+
					"the smaller part of it.", late))
			}
		}

		if m.UnsentTimedOut > 0 {
			lines = append(lines, l.format("%s: %d calls timed out before going out: they waited on the connection or the\n"+
				"generator, not the target.", displayMethod(m.Method), m.UnsentTimedOut))
		}

		if len(lines) > 0 {
			notes = append(notes, strings.Join(lines, "\n"))
		}
	}

	return notes
}

// The category says whose fault a failure is; the code is what the
// target's logs call it. A code the client set is kept apart: next to the
// target's it would read as the target's answer.
func (l ReportLanguage) failedCodeNotes(report engine.Report) []string {
	var codeLines []string
	for i := range report.Methods {
		m := &report.Methods[i]
		for _, group := range []struct {
			fromTarget bool
			label      string
		}{{true, l.text("codes sent by the target")}, {false, l.text("codes set by the client")}} {
			var codes []string
			for _, c := range m.FailureCodes {
				if c.FromTarget == group.fromTarget {
					codes = append(codes, fmt.Sprintf("%s %d", c.Code, c.Count))
				}
			}
			if len(codes) > 0 {
				codeLines = append(codeLines, fmt.Sprintf("%s %s: %s", displayMethod(m.Method), group.label, strings.Join(codes, ", ")))
			}
		}
	}
	if len(codeLines) == 0 {
		return nil
	}

	return []string{l.text("failed calls by gRPC code:\n") + strings.Join(codeLines, "\n")}
}

// What the generator did. Named for what it measures: a generator late to
// pick up answers is not in it, so it does not vouch for the latencies.
func (l ReportLanguage) startLagNote(report engine.Report) []string {
	if !report.StartLagP99.Defined && report.StartLagMax <= 0 {
		return nil
	}

	lag := l.format("start lag, how late calls began against their schedule: p99 %s, max %s.\n"+
		"It does not see answers picked up late.",
		formatQuantile(startLagP99(report)), formatLatency(report.StartLagMax))
	if report.LateCancelMax > 0 {
		lag += l.format("\nTimeouts returned up to %s past their deadline.", formatLatency(report.LateCancelMax))
	}

	return []string{lag}
}

// rowNotes explains the rows under a method's percentiles that the run filled.
func (l ReportLanguage) rowNotes(report engine.Report, totals noteTotals, maxResponse string) []string {
	var notes []string //nolint:prealloc // five appends of zero or one note: nothing to preallocate

	notes = append(notes, l.requestErrorNote(totals)...)
	notes = append(notes, l.requestRejectedNotes(report, maxResponse)...)
	notes = append(notes, l.answerRowNotes(report)...)
	notes = append(notes, l.abandonedNote(report, totals)...)
	notes = append(notes, l.abortCutOffNote(report)...)

	return notes
}

// requestErrorNote speaks when some methods had requests that fail the same
// way at any rate.
func (l ReportLanguage) requestErrorNote(totals noteTotals) []string {
	if len(totals.rejected) > 0 {
		return []string{l.noteLine("The \"request error\" rows are calls that fail the same way at any rate. Either\n"+
			"the request is wrong - no such method, a bad argument, a body that does not match\n"+
			"the schema - or\n"+
			"a request refused as larger than accepted, by the target or a proxy in front of it.\n"+
			"Check the config for %s.", strings.Join(totals.rejected, ", "))}
	}

	return nil
}

// requestRejectedNotes gives one invalid-run line per method that measured
// nothing about the load.
func (l ReportLanguage) requestRejectedNotes(report engine.Report, maxResponse string) []string {
	var notes []string
	if report.RequestRejected {
		for i := range report.Methods {
			if note := l.invalidNote(&report.Methods[i], maxResponse); note != "" {
				notes = append(notes, l.noteLine("%s", note))
			}
		}
	}

	return notes
}

// answerRowNotes speaks when overload, failure or bad-response answers were
// counted.
func (l ReportLanguage) answerRowNotes(report engine.Report) []string {
	var overload, failure, bad int
	for i := range report.Methods {
		overload += report.Methods[i].Overload.Count
		failure += report.Methods[i].Failure.Count
		bad += report.Methods[i].BadResponse.Count
	}
	if overload+failure+bad > 0 {
		rows := []string{l.text("A method's percentiles are the time to serve a call: successes, and timeouts\n" +
			"as lower bounds. The rows under it time the other answers:")}
		if overload > 0 {
			rows = append(rows, l.text("\"overload\": the status says overloaded or unavailable (RESOURCE_EXHAUSTED,\n"+
				"UNAVAILABLE), from the target or a proxy in front of it; a proxy with no live\n"+
				"backend says the same;"))
		}
		if failure > 0 {
			rows = append(rows, l.text("\"failure\": the status says the call broke (INTERNAL, UNKNOWN, ABORTED and\n"+
				"others), from the target or a proxy in front of it;"))
		}
		if bad > 0 {
			rows = append(rows, l.text("\"bad response\": a reply came and the client did not accept it."))
		}
		return []string{strings.Join(rows, "\n")}
	}

	return nil
}

// unaryAborted keeps the legacy aggregate for unary-only reports. Only a
// mixed or streaming run needs to select the unary rows: stream aborts have
// their own counters and are not censored unary latencies.
func unaryAborted(report engine.Report) int {
	n := 0
	hasStream := false
	for i := range report.Methods {
		m := &report.Methods[i]
		if m.Streaming != nil {
			hasStream = true
			continue
		}
		n += m.Aborted
	}
	if !hasStream {
		return report.Aborted
	}
	return n
}

// abandonedNote speaks when calls other than the aborted ones were abandoned
// before answering.
func (l ReportLanguage) abandonedNote(report engine.Report, totals noteTotals) []string {
	// Aborted calls are censored too, but raising the timeout would not show
	// their tail: the stop cut them off, not the deadline.
	if timedOut := totals.censored - unaryAborted(report); timedOut > 0 {
		return []string{l.noteLine("%d requests were abandoned before answering. A percentile shown as \"> value\"\n"+
			"is a lower bound: the real tail lies above it. Raise the timeout to see it.", timedOut)}
	}

	return nil
}

// abortCutOffNote speaks when the stop cut calls off.
func (l ReportLanguage) abortCutOffNote(report engine.Report) []string {
	if aborted := unaryAborted(report); aborted > 0 {
		return []string{l.noteLine("%d requests were cut off by the abort. They are no fault of the target and are\n"+
			"not counted as failures; each is known only to have lasted until the abort.", aborted)}
	}

	return nil
}

func (l ReportLanguage) capHitNote(report engine.Report) []string {
	hit := report.CapHit
	if hit == nil {
		return nil
	}

	return []string{l.noteLine("invalid run: calls held their slots more than %s (the allowance) past their\n"+
		"deadline, and the in-flight cap was hit at %s. The generator lacked CPU, or the sender\n"+
		"does not honor deadlines; the target is not what filled the cap. At the hit %d slots\n"+
		"were being held past their own deadline; %d call was refused by the cap and\n"+
		"never sent.",
		formatDuration(engine.ReleaseMargin), formatDuration(hit.At), hit.OverDeadline, hit.Unsent)}
}

func (l ReportLanguage) incompleteNote(report engine.Report) []string {
	if !report.Incomplete {
		return nil
	}

	return []string{l.noteLine("incomplete: the run stopped before its planned end, and ran %s of the planned %s.\n"+
		"The numbers are honest but cover only the part that ran; do not compare them with a\n"+
		"full run.", formatDuration(report.Duration), formatDuration(report.Planned))}
}

func (l ReportLanguage) cutOffNote(totals noteTotals) []string {
	if totals.cutOff <= 0 {
		return nil
	}

	return []string{l.noteLine("%d calls were cut off after going out: no status came back, and the other end,\n"+
		"the target or a proxy in front of it, may have processed them.", totals.cutOff)}
}

func (l ReportLanguage) unansweredNote(totals noteTotals) []string {
	if totals.unanswered <= 0 {
		return nil
	}

	return []string{l.noteLine("%d requests never reached the target and carry no latency, so they are\n"+
		"counted as failures but left out of the percentiles above.", totals.unanswered)}
}

func (l ReportLanguage) outsideNote(totals noteTotals) []string {
	if totals.outside <= 0 {
		return nil
	}

	return []string{l.noteLine("warning: %d requests fell outside the per-second timeline and are missing\n"+
		"from it. The generator ran far behind its schedule or a clock jumped; the\n"+
		"totals above still count them.", totals.outside)}
}

func (l ReportLanguage) unclassifiedNote(totals noteTotals) []string {
	if totals.unclassified <= 0 {
		return nil
	}

	return []string{l.noteLine("warning: %d requests came back without a category and are left out of the\n"+
		"percentiles. This is a bug in the sender, not in the target. Please report it.", totals.unclassified)}
}

func (l ReportLanguage) invalidMeasurementNote(totals noteTotals) []string {
	if totals.invalid <= 0 {
		return nil
	}

	return []string{l.noteLine("warning: %d measurements were impossible (negative latency) and left out.\n"+
		"This is a bug in LeetTest, not in the target. Please report it.", totals.invalid)}
}

// runNotes are reportNotesAfter and what the CLI measured beside the engine: the
// CPU the process used and the host clock.
func runNotes(run RunReport) []string {
	return English.runNotes(run)
}

func (l ReportLanguage) runNotes(run RunReport) []string {
	_, limitLine, _ := l.generatorLimitLine(run)
	notes := l.reportNotesAfter(run.Report, run.MaxResponse, run.ramp(), run.searchStep, limitLine)
	notes = append(notes, l.stopNotes(run)...)
	notes = append(notes, l.connectionNotes(run.Target, run.Connections)...)
	notes = append(notes, l.closesNotes(run.Closes)...)
	notes = append(notes, l.dnsRefreshNotes(run.DNSRefresh)...)

	if line := l.cpuNote(run.GeneratorCPU); line != "" {
		notes = append(notes, line)
	}

	if clockGrew(run) {
		notes = append(notes, l.format("invalid run: clock step changed during the run: %s before, %s after. The floor of\n"+
			"\"waited\" was set from the step before, so the waits by cause are counted wrong.",
			formatLatency(run.ClockStepBefore), formatLatency(run.ClockStep)))
	}
	if m := coarseClockMethod(run); m != nil {
		notes = append(notes, l.format("invalid run: the clock step on this host (%s) is over a quarter of the p50 of\n"+
			"%s (%s). Each latency is off by up to one step, so the percentiles are\n"+
			"off by over %d%%. Run on a host with a finer clock, such as Linux next to the target.",
			formatLatency(run.ClockStep), strings.TrimPrefix(m.Method, "/"), formatLatency(m.P50.Value),
			100/engine.ClockStepRatio))
	}
	if obs := coarseStreamClock(run); obs != nil {
		notes = append(notes, l.format("invalid run: the clock step (%s) exceeds a quarter of %s %s p50 (%s). Use a host with a finer clock, such as Linux next to the target.", formatLatency(run.ClockStep), strings.TrimPrefix(obs.method, "/"), l.text(obs.metric), formatLatency(obs.p50)))
	}
	if run.ClockStep >= time.Microsecond {
		line := l.format("clock step %s on this host: every latency and wait is +/- %s",
			formatLatency(run.ClockStep), formatLatency(run.ClockStep))
		if run.WaitFloor > engine.StreamWaitFloor {
			line += l.format("; a wait counts from %s, four steps of the %s before the run",
				formatLatency(run.WaitFloor), formatLatency(run.ClockStepBefore))
		}
		notes = append(notes, line+".")
	}

	return notes
}

// coarseClockMethod is the first method whose p50 the clock step is over
// 1/engine.ClockStepRatio of, or nil.
func coarseClockMethod(run RunReport) *engine.MethodReport {
	for i := range run.Methods {
		m := &run.Methods[i]
		if m.P50.Defined && engine.ClockStepRatio*run.ClockStep > m.P50.Value {
			return m
		}
	}

	return nil
}

type streamClockObservation struct {
	method, metric string
	p50            time.Duration
}

// Each stream distribution must meet the same clock accuracy requirement,
// including a duration when an empty stream has no first message.
func coarseStreamClock(run RunReport) *streamClockObservation {
	for i := range run.Methods {
		row := &run.Methods[i]
		s := row.Streaming
		if s == nil {
			continue
		}
		for i, q := range []*engine.StreamLatency{&s.FirstMessage, &s.Duration, &s.Gaps} {
			if q.P50.Defined && engine.ClockStepRatio*run.ClockStep > q.P50.Value {
				label := [3]string{"first message", "stream duration", "message gaps"}[i] // lang:key
				return &streamClockObservation{method: row.Method, metric: label, p50: q.P50.Value}
			}
		}
	}
	return nil
}

func share(part, whole int) float64 {
	if whole == 0 {
		return 0
	}

	return float64(part) / float64(whole) * 100
}

// invalidNote says why a method measured nothing about load and what to do,
// or "" when it did. Every sent call failed the same way at any rate: the
// request was wrong, the client could not send it, or the client refused the
// replies. Bad responses are told apart by the code: the target's OK on all of
// them is an extract that found nothing, the client's own oversized code on
// all of them is a reply over the limit, no such code on any is an encoding;
// a mix gets the general line.
func invalidNote(m *engine.MethodReport, maxResponse string) string {
	return English.invalidNote(m, maxResponse)
}

func (l ReportLanguage) invalidNote(m *engine.MethodReport, maxResponse string) string {
	bad := m.BadResponse.Count
	if m.Sent == 0 || m.Rejected.Count+m.ClientError+bad != m.Sent {
		return ""
	}
	name := displayMethod(m.Method)

	switch m.Sent {
	case m.Rejected.Count:
		return l.format("invalid run: every measured call of %s came back as a request that will not\n"+
			"be served, by the target or a proxy in front of it. Nothing about the load was\n"+
			"tested there; fix the request and run again.", name)
	case m.ClientError:
		return l.format("invalid run: the client could not send any call of %s: the request did not\n"+
			"encode, or the client's own stack refused it; see the codes set by the client.\n"+
			"Nothing reached the target.", name)
	case bad:
		if len(m.ExpectFailures) > 0 {
			return l.format("invalid run: no measured call of %s returned a usable reply.\n"+
				"See the expect rows for failed checks; other bad responses may have different causes.", name)
		}
		oversized, missed := 0, 0
		for _, c := range m.FailureCodes {
			switch {
			case !c.FromTarget && c.Code == "ResourceExhausted":
				oversized += c.Count
			case c.FromTarget && c.Code == "OK":
				// The target said OK and the client refused the content: the
				// reply could not be decoded or lacked a value to extract.
				missed += c.Count
			}
		}
		switch {
		case missed == bad && m.ExpectFailures != nil:
			return l.format("invalid run: every measured call of %s returned OK, but none produced a usable reply.\n"+
				"Check the reply schema and any configured extraction paths.", name)
		case missed == bad:
			return l.format("invalid run: no reply of %s gave a value an extract or a put reads from it:\n"+
				"the target answered OK, and the path leads to nothing in the reply (a field the\n"+
				"target left out or set to zero is not there) or a value of a put is over 256 bytes.\n"+
				"Nothing about the load was tested there; fix the path or the target and run again.", name)
		case oversized == bad && maxResponse != "":
			return l.format("invalid run: every response of %s was larger than max_response_size (%s):\n"+
				"raise it.", name, maxResponse)
		case oversized == bad:
			return l.format("invalid run: every response of %s was larger than 4MiB, the gRPC default:\n"+
				"set app.max_response_size above it.", name)
		case oversized == 0 && missed == 0:
			return l.format("invalid run: responses of %s came compressed with an encoding the client does\n"+
				"not accept. gRPC lets a server compress only with an encoding the client\n"+
				"announced in grpc-accept-encoding: the target or a proxy in front of it breaks that.", name)
		}
	}

	return l.format("invalid run: every measured call of %s failed the same way at any rate:\n"+
		"request error %d, client error %d, bad response %d. Nothing about the load was\n"+
		"tested there.", name, m.Rejected.Count, m.ClientError, bad)
}

// The step after the run is clockGrowthNum/clockGrowthDen of the one before
// or more: the drift tolerance of the wait floor, not a share of a measured
// value (the floor stands on engine.ClockStepRatio steps of the step before,
// so any growth already moves a counted wait past its error bound). Integers,
// so the boundary is exact.
const (
	clockGrowthNum = 5
	clockGrowthDen = 4
)

// clockGrew says the step after the run grew by the ratio above or more over
// the one before, which set the wait floor. Under 1µs, where the "+/-" note
// starts, the step is the cost of reading the clock, not its tick: it moves
// no printed number.
func clockGrew(run RunReport) bool {
	return run.ClockStepBefore > 0 && run.ClockStep >= time.Microsecond &&
		clockGrowthDen*run.ClockStep >= clockGrowthNum*run.ClockStepBefore
}

// startLagP99 is the report's start-lag p99, never above its maximum: the histogram gives the
// top of the bucket, the maximum is exact.
func startLagP99(report engine.Report) metrics.Quantile {
	q := report.StartLagP99
	if q.Defined && report.StartLagMax > 0 && q.Value > report.StartLagMax {
		q.Value = report.StartLagMax
	}

	return q
}
