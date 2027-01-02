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
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// RunReport is the engine's report with what only the CLI knows about the
// run: the methods nothing could be checked against before it,
// and the reply size limit as the config wrote it, empty for the gRPC default.
type RunReport struct {
	Language ReportLanguage
	engine.Report
	Unchecked   []Unchecked
	MaxResponse string
	// Flows are the pools of the config's flows with what went through them; nil
	// when the config has none.
	Flows []FlowReport
	// MethodsSource is where the methods came from; nil when none was
	// resolved (-fake).
	MethodsSource *MethodsSource
	// ClockStep is the larger of the host clock's steps measured before and
	// after the run.
	ClockStep time.Duration
	// ClockStepBefore is the step measured before the run, which set the
	// engine's wait floor; 0 when not measured.
	ClockStepBefore time.Duration
	// GeneratorCPU is what the CLI measured of the process's CPU use beside
	// the run; nil when it could not.
	GeneratorCPU *GeneratorCPU
	// Target is what the run went to, as the config wrote it; the report
	// printers set it, the notes about connections name its host.
	Target string
	// Name is what the run is called (ServiceLabel), the same string as the
	// JSON report's name; empty prints no name line.
	Name string
	// Settings are what the run was started with; nil prints no settings line.
	Settings *RunSettings
	// MetadataRefresh is what the refresh of app.metadata did; nil when there
	// is none, which prints no line and writes null.
	MetadataRefresh *MetadataRefresh
	// DNSRefresh is what the refresh of the addresses did; nil without one.
	DNSRefresh *DNSRefresh
	// Closes is how the run's connections were closed; nil when the sender
	// does not count, which prints no line and writes null.
	Closes *CloseStats
	// Passport is the config and the machine of the run; nil prints no machine
	// line and leaves the passport out of the JSON.
	Passport *Passport
	// Thresholds are the verdicts on the limits the config set; nil when it
	// set none, which prints no block and writes null.
	Thresholds []threshold.Result
	// Stop is the moment load.stop_on_errors ended the run; nil when it did
	// not.
	Stop *errstop.Trip
	// StopPlanned is the rate the plan of the stopped method offered at the
	// moment of the stop; nil when the plan had already ended. The caller
	// computes it from the method's stages: the trip does not carry it.
	StopPlanned *float64

	// searchStep marks a step of a breaking-point search: the generator's lag
	// ends the search there and does not make the step an invalid run.
	searchStep bool
}

// RunSettings echoes what a run was started with, as configured: the
// reader of a pasted report sees which run it is.
type RunSettings struct {
	// MaxInFlight is the flag value, else the default; in a search's step the
	// cap of that step.
	MaxInFlight int
	// Connections is app.connections, not what opened.
	Connections int
	// Warmup is the warm-up as the config wrote it; in a search's step the
	// settle.
	Warmup time.Duration
	// Ramp is load.ramp as the config wrote it: the time each call takes to
	// rise from 0 to its rps before its duration starts; 0 when there is none.
	Ramp time.Duration
	// Compression is app.compression: "gzip", or empty for none.
	Compression string
	// IdleTimeout is app.idle_timeout as configured; 0 when it was left out,
	// which prints nothing and is null in JSON.
	IdleTimeout time.Duration
	// Mode is app.mode: "local" or "real". Empty prints nothing.
	Mode string
	// StopOnErrors is load.stop_on_errors as written; empty when left out,
	// which prints nothing.
	StopOnErrors     string
	StopOnUnexpected string
}

// ramp is the ramp the run's config set; 0 without settings, which cannot tell
// the ramp from the warm-up in the engine's window.
func (r RunReport) ramp() time.Duration {
	if r.Settings == nil {
		return 0
	}

	return r.Settings.Ramp
}

// ClockTooCoarse says the clock step is over a quarter of some method's p50.
func ClockTooCoarse(run RunReport) bool {
	return coarseClockMethod(run) != nil || clockGrew(run)
}

// PrintReport writes the finished run to w as text. English uses ASCII;
// other report languages use UTF-8 with terminal control characters escaped.
func PrintReport(w io.Writer, target string, run RunReport) {
	w = reportWriter(w, run.Language)
	run.Target = target

	printRunHeader(w, target, run)
	printMethodTable(w, run)
	printScenarioBlocks(w, run)
	printFlowBlocks(w, run)
	printRampBlocks(w, run)
	printProfiles(w, run.Profiles)
	printWindowsBlocks(w, run)
	printRunNotes(w, run)
	printErrorSamples(w, run)
	printConnectionsBlock(w, target, run.Connections)
	printUncheckedNote(w, run.Unchecked)
	printThresholdsBlock(w, run)
}

func printRunHeader(w io.Writer, target string, run RunReport) {
	report := run.Report

	reportf(w, "run finished: %s in %s\n", target, formatDuration(report.Duration))
	if run.MethodsSource != nil {
		fmt.Fprintln(w, run.MethodsSource.lineIn(reportLang(w)))
	}
	printPassport(w, run.Passport)
	printRunSchedule(w, run)
	if run.Name != "" {
		reportf(w, "name: %s\n", run.Name)
	}
	if s := run.Settings; s != nil {
		if s.Mode != "" {
			reportf(w, "mode: %s\n", s.Mode)
		}
		ramp := ""
		if s.Ramp > 0 {
			ramp = fmt.Sprintf(", ramp %s", s.Ramp)
		}
		reportf(w, "settings: warm-up %s%s, max in flight %d, connections %d%s%s\n", s.Warmup, ramp, s.MaxInFlight, s.Connections, compressionSuffix(s.Compression), idleSuffix(s.IdleTimeout))
		printMetadataRefresh(w, run.MetadataRefresh)
		if s.StopOnUnexpected != "" {
			fmt.Fprintln(w, "stop_on_unexpected: "+s.StopOnUnexpected)
		}
		if line := reportLang(w).stopLimitLine(s.StopOnErrors); line != "" {
			fmt.Fprintln(w, line)
		}
	}
	reportf(w, "sent %d, failed %d", report.Sent, report.Failed)
	if report.NotSent > 0 {
		reportf(w, ", not sent %d", report.NotSent)
	}
	if report.Aborted > 0 {
		reportf(w, ", aborted %d", report.Aborted)
	}
	fmt.Fprintln(w)
	if t := report.Traffic; t != nil {
		reportf(w, "traffic: sent %s, received %s (message bodies only, without HTTP/2, headers and TLS)\n",
			formatBitRate(t.SentBitsPerSecond), formatBitRate(t.ReceivedBitsPerSecond))
	}
	fmt.Fprintln(w)
}

// formatBitRate prints bits per second in the unit that reads best, steps of
// 10^3, with 3 significant digits rounded to nearest: 400 bit/s, 1.23 kbit/s,
// 98.8 Mbit/s. A value that rounds up to 1000 takes the next unit.
func formatBitRate(bits float64) string {
	if bits <= 0 {
		return "0 bit/s"
	}

	units := [...]string{"bit/s", "kbit/s", "Mbit/s", "Gbit/s"}
	v, i := bits, 0
	for i < len(units)-1 && math.Round(v) >= 1000 {
		v /= 1000
		i++
	}

	switch {
	case v >= 99.95:
		return fmt.Sprintf("%.0f %s", v, units[i])
	case v >= 9.995:
		return fmt.Sprintf("%.1f %s", v, units[i])
	default:
		return fmt.Sprintf("%.2f %s", v, units[i])
	}
}

func printMethodTable(w io.Writer, run RunReport) {
	l := reportLang(w)
	fmt.Fprintf(w, "%s %s %s %s %9s %9s %9s %9s\n",
		padRight(l.text("method"), 44), padLeft(l.text("sent"), 8), padLeft(l.text("failed"), 8), padLeft(l.text("sent/s"), 9), "p50", "p90", "p95", "p99")

	compression := ""
	if run.Settings != nil {
		compression = run.Settings.Compression
	}

	for i := range run.Methods {
		printMethodRow(w, &run.Methods[i], compression, run.ramp())
	}
}

func printMethodRow(w io.Writer, m *engine.MethodReport, compression string, ramp time.Duration) {
	reportf(w, "%-44s %8d %8d %9.0f %9s %9s %9s %9s\n",
		displayMethod(m.Method), m.Sent, m.Failed, m.RPS,
		formatQuantile(m.P50), formatQuantile(m.P90), formatQuantile(m.P95), formatQuantile(m.P99))

	if m.PlannedDuration > 0 {
		rate := strconv.Itoa(m.RPSLow)
		if m.RPSHigh != m.RPSLow {
			rate = fmt.Sprintf("%d-%d", m.RPSLow, m.RPSHigh)
		}
		if ramp > 0 && m.PlannedDuration > ramp {
			// PlannedDuration is the stages' sum, the ramp in it; the user set
			// the duration, the rate is of the part after the ramp.
			reportf(w, "  plan: %s rps for %s, after a %s ramp\n", rate, m.PlannedDuration-ramp, ramp)
		} else {
			reportf(w, "  plan: %s rps for %s\n", rate, m.PlannedDuration)
		}
	}

	if !m.P99.Defined {
		reportf(w, "  p99: too few observations (%d of %d)\n", m.Latencies, metrics.MinCount(0.99))
	}

	if m.P999.Defined {
		reportf(w, "  p99.9: %s\n", formatQuantile(m.P999))
	} else {
		reportf(w, "  p99.9: too few observations (%d of %d)\n", m.Latencies, metrics.MinCount(0.999))
	}

	// Without compression raw and wire are the same number: no line.
	if b := m.RequestBytes; b != nil && compression != "" {
		reportf(w, "  bytes: %.0f -> %.0f per call\n", b.Raw, b.Wire)
	}

	if m.Dataset != nil {
		fmt.Fprintln(w, reportLang(w).datasetLine(m.Dataset))
	}
	if m.Templates != nil {
		fmt.Fprintln(w, reportLang(w).templatesLine(m.Templates))
	}
	if m.ResponseBytes != nil {
		reportf(w, "  response: %.0f B per call\n", *m.ResponseBytes)
	}
	if line := reportLang(w).warmupLine(m.Warmup); line != "" {
		fmt.Fprintln(w, line)
	}

	printAnswerRows(w, m)
}

// warmupLine is the method's warm-up measured apart from the run. The p99 of a
// warm-up too small for one is told with the count, as p99.9 is, never as a
// number.
func (l ReportLanguage) warmupLine(w *engine.WarmupReport) string {
	if w == nil {
		return ""
	}

	p99 := "p99 " + formatQuantile(w.P99)
	if !w.P99.Defined {
		p99 = l.format("p99 too few observations (%d of %d)", w.Calls, metrics.MinCount(0.99))
	}
	line := l.format("  warm-up: %d calls, p50 %s, %s", w.Calls, formatQuantile(w.P50), p99)
	if w.ResponseBytes != nil {
		line += l.format(", response %.0f B", *w.ResponseBytes)
	}

	return line
}

func printAnswerRows(w io.Writer, m *engine.MethodReport) {
	for _, sub := range answerRows(m) {
		r := sub.r
		fmt.Fprintf(w, "%s %8s %8d %9s %9s %9s %9s %9s\n", padRight("  "+reportLang(w).text(sub.label), 44), "", r.Count, "",
			formatQuantile(r.P50), formatQuantile(r.P90), formatQuantile(r.P95), formatQuantile(r.P99))
	}
	if s := m.StatusOutcomes; s != nil {
		l := reportLang(w)
		fmt.Fprintln(w, "  "+l.format("unexpected outcomes: %d", s.Unexpected))
		for _, c := range s.Expected {
			fmt.Fprintln(w, "  "+l.format("expected %s: %d; p50 %s, p90 %s, p95 %s, p99 %s, max %s", c.Code, c.Count, formatQuantile(c.P50), formatQuantile(c.P90), formatQuantile(c.P95), formatQuantile(c.P99), formatQuantile(c.Max)))
		}
	}
	// The bad response row is last. Keep the config keywords in every language.
	for _, f := range m.ExpectFailures {
		fmt.Fprintf(w, "  expect %s %s %d\n", f.Path, f.Operator, f.Count)
	}
}

func printRunNotes(w io.Writer, run RunReport) {
	for _, note := range reportLang(w).runNotes(run) {
		reportf(w, "\n%s\n", note)
	}
}

// Not a note: the notes are also the JSON report's and the live screen's,
// where the block would repeat per_connection or crowd the verdicts.
func printConnectionsBlock(w io.Writer, target string, c *engine.Connections) {
	if block := reportLang(w).connectionsBlock(target, c); block != "" {
		reportf(w, "\n%s\n", block)
	}
}

func printUncheckedNote(w io.Writer, methods []Unchecked) {
	if note := reportLang(w).uncheckedNote(methods); note != "" {
		reportf(w, "\n%s\n", note)
	}
}

func printThresholdsBlock(w io.Writer, run RunReport) {
	if block := thresholdsBlock(reportLang(w), run.Thresholds, &run); block != "" {
		reportf(w, "\n%s\n", block)
	}
}

// uncheckedNote names the methods nothing could be checked against before
// the run. It goes with the report rather than only into the progress output:
// a warning printed before a full-screen run is gone by the time the numbers
// are read, and a typo in one of these methods shows up above only as
// failures.
func uncheckedNote(methods []Unchecked) string { return English.uncheckedNote(methods) }

func (l ReportLanguage) uncheckedNote(methods []Unchecked) string {
	if len(methods) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString(l.text("not checked before the run:"))
	for _, m := range methods {
		// "off" only when the target said it does not implement reflection.
		// Refused, timed out or answered with something else is a different
		// fact, and naming it "off" would send the reader to the wrong place.
		why := l.format("server reflection could not be used: %v", m.Err)
		if errors.Is(m.Err, descriptor.ErrReflectionUnsupported) {
			why = l.text("server reflection is off on the target")
		}

		fmt.Fprintf(&b, "\n  %s: %s", displayMethod(m.Method), why)
	}
	b.WriteString(l.text("\nA method that does not exist on the target is then seen only as the failures\nabove."))

	return b.String()
}

// formatQuantile prints a percentile the way it is known: an exact value, a
// lower bound when the tail ran past the timeout, or a dash when nothing was
// measured at all.
func formatQuantile(q metrics.Quantile) string {
	if !q.Defined {
		return "-"
	}
	if !q.Exact {
		// A lower bound is rounded down: rounded up it would state more than
		// is known.
		return ">" + formatLatencyWith(q.Value, scaledDown)
	}

	return formatLatency(q.Value)
}

// formatLatency prints a latency with the 3 significant figures the
// histograms keep: 312us, 10.3ms, 1.71s, 12.3s, then minutes and seconds.
func formatLatency(d time.Duration) string {
	return formatLatencyWith(d, scaled)
}

// formatLatencyWith is formatLatency with the rounding given: scaled for a
// measured value, scaledDown for a lower bound.
func formatLatencyWith(d time.Duration, scale func(n, unit int64, dec int) int64) string {
	n := d.Nanoseconds()
	switch {
	case n < 0:
		return "-" + formatLatencyWith(-d, scale)
	case n == 0:
		return "0"
	case n < 1000:
		return fmt.Sprintf("%dns", n)
	}

	for _, u := range []struct {
		size int64
		name string
	}{{1e3, "us"}, {1e6, "ms"}} {
		for dec := 2; dec >= 0; dec-- {
			if v := scale(n, u.size, dec); v < 1000 {
				return fixed(v, dec) + u.name
			}
		}
	}
	if v := scale(n, 1e9, 2); v < 1000 {
		return fixed(v, 2) + "s"
	}
	if v := scale(n, 1e9, 1); v < 600 {
		return fixed(v, 1) + "s"
	}

	secs := scale(n, 1e9, 0)

	return fmt.Sprintf("%dm%02ds", secs/60, secs%60)
}

// formatDuration prints a length of time: to the microsecond below a
// millisecond, the millisecond below a second, the tenth below a minute.
func formatDuration(d time.Duration) string {
	n := d.Nanoseconds()
	switch {
	case n < 0:
		return "-" + formatDuration(-d)
	case n == 0:
		return "0"
	case n < 1000:
		return fmt.Sprintf("%dns", n)
	}

	if v := scaled(n, 1e3, 0); v < 1000 {
		return fmt.Sprintf("%dus", v)
	}
	if v := scaled(n, 1e6, 0); v < 1000 {
		return fmt.Sprintf("%dms", v)
	}

	return formatSeconds(n)
}

// formatSeconds prints n nanoseconds to the tenth of a second below a minute,
// to the second from then on. Both round: 59.96s is 1m00s.
func formatSeconds(n int64) string {
	if v := scaled(n, 1e9, 1); v < 600 {
		return fixed(v, 1) + "s"
	}

	secs := scaled(n, 1e9, 0)

	return fmt.Sprintf("%dm%02ds", secs/60, secs%60)
}

// scaled is n in units of unit with dec decimals, as an integer rounded half
// away from zero: 10.35ms at 1e6 and 1 is 104. Integer arithmetic, since a
// float of 10.35 is 10.3499… and would round down.
func scaled(n, unit int64, dec int) int64 {
	k := int64(1)
	for range dec {
		k *= 10
	}

	return (n*k + unit/2) / unit
}

// scaledDown is scaled rounded down, for a lower bound.
func scaledDown(n, unit int64, dec int) int64 {
	k := int64(1)
	for range dec {
		k *= 10
	}

	return n * k / unit
}

// fixed writes v, holding dec decimals, as a number: 104 with 1 is 10.4.
func fixed(v int64, dec int) string {
	if dec == 0 {
		return strconv.FormatInt(v, 10)
	}

	k := int64(1)
	for range dec {
		k *= 10
	}

	return fmt.Sprintf("%d.%0*d", v/k, dec, v%k)
}

type answerRow struct {
	label string
	r     engine.RefusalLatency
}

// answerRows are a method's answers other than a success, each timed apart,
// in a fixed order and only when there are any.
func answerRows(m *engine.MethodReport) []answerRow {
	var rows []answerRow
	for _, row := range []answerRow{
		{"request error", m.Rejected}, {"overload", m.Overload}, {"failure", m.Failure}, {"bad response", m.BadResponse}, // lang:key
	} {
		if row.r.Count > 0 {
			rows = append(rows, row)
		}
	}

	return rows
}
