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
	"strconv"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// maxWindowRows is the most rows a method's time block has; more windows are
// folded into the same rows.
const maxWindowRows = 12

// windowRow is one line of the time block: the fold of one or more windows,
// its quantiles recomputed from their merged distributions.
type windowRow struct {
	start, width time.Duration
	sent, failed int
	latency      *metrics.Snapshot
}

func printWindowsBlocks(w io.Writer, run RunReport) {
	for i := range run.Methods {
		printWindowsBlock(w, run, &run.Methods[i])
	}
}

// printWindowsBlock prints the method's windows over time: one row for each
// fold of them, and nothing when the fold would be one row — the table above
// already says what a run of one row would.
func printWindowsBlock(w io.Writer, run RunReport, m *engine.MethodReport) {
	rows := windowRows(m.Windows)
	if len(rows) < 2 {
		return
	}

	l := reportLang(w)
	span := l.format("rows of %s", windowRowSize(rows[0].width))
	if hadWarmup(run) {
		span += l.text(", since the end of warm-up")
	}

	reportf(w, "\nover time, %s (%s):\n", displayMethod(m.Method), span)
	for _, row := range rows {
		printWindowRow(w, row)
	}
}

func hadWarmup(run RunReport) bool {
	if run.Warmup > 0 {
		return true
	}

	return run.Settings != nil && run.Settings.Warmup > 0
}

// windowRows folds neighbouring windows into at most maxWindowRows rows: k of
// them to a row, the last row holding whatever is left.
func windowRows(windows []engine.Window) []windowRow {
	if len(windows) == 0 {
		return nil
	}

	perRow := (len(windows) + maxWindowRows - 1) / maxWindowRows
	rows := make([]windowRow, 0, (len(windows)+perRow-1)/perRow)

	for i := 0; i < len(windows); i += perRow {
		end := min(i+perRow, len(windows))
		row := windowRow{start: windows[i].Start}
		snapshots := make([]*metrics.Snapshot, 0, end-i)

		for j := i; j < end; j++ {
			window := &windows[j]
			row.sent += window.Sent
			row.failed += window.Failed
			row.width += window.Width
			if window.Latency != nil {
				snapshots = append(snapshots, window.Latency)
			}
		}

		if len(snapshots) == 0 {
			row.latency = metrics.NewWindowLatencies().Snapshot()
		} else {
			row.latency = metrics.Merge(snapshots...)
		}
		rows = append(rows, row)
	}

	return rows
}

func printWindowRow(w io.Writer, row windowRow) {
	label := windowLabel(row.start, row.width)
	if row.sent == 0 {
		reportf(w, "%s no calls\n", label)

		return
	}

	rate := windowRate(row.sent, row.width)
	if row.width < minRateWidth {
		rate = "n=" + strconv.Itoa(row.sent)
	}

	fmt.Fprintf(w, "%s %s %s %s %s\n", label,
		rate,
		windowFailedShare(row.sent, row.failed),
		windowQuantile(row.latency.Percentile(0.50)),
		windowQuantile(row.latency.Percentile(0.99)))
}

// windowLabel is +m:ss from the row's start, with a tenth when the row is not
// a whole number of seconds. The tenth is truncated: a label is a moment that
// has come, not one rounded up to.
func windowLabel(start, width time.Duration) string {
	nanos := start.Nanoseconds()
	seconds := nanos / int64(time.Second)
	minute, second := seconds/60, seconds%60

	if width%time.Second == 0 {
		return fmt.Sprintf("+%d:%02d", minute, second)
	}

	tenth := nanos % int64(time.Second) / int64(100*time.Millisecond)

	return fmt.Sprintf("+%d:%02d.%d", minute, second, tenth)
}

// windowRowSize is a row's width in seconds, to the nearest tenth, without a
// trailing .0.
func windowRowSize(width time.Duration) string {
	tenths := scaled(width.Nanoseconds(), int64(time.Second), 1)
	if tenths%10 == 0 {
		return strconv.FormatInt(tenths/10, 10) + " s"
	}

	return fixed(tenths, 1) + " s"
}

// windowRate is sent calls over the width the row covered: one decimal below
// ten, a whole number from there, and never a zero for a non-zero rate. The
// digits are cut off, never rounded up: `sent/s` is read as load, and a row
// must not claim calls that did not go out.
func windowRate(sent int, width time.Duration) string {
	if sent == 0 {
		return "0"
	}

	// The tenths and the whole calls are counted in integers, never in a float
	// cut down: a float of 3.0 is 2.9999… and would print the row's own rate as
	// 2.9. A tenth of a second is exact in nanoseconds, so dividing by it is too.
	rate := float64(sent) / width.Seconds()
	tenth := int64(width/time.Nanosecond) / 10
	switch {
	case rate < 0.1:
		return "<0.1"
	case rate < 10:
		tenths := int64(sent) * int64(time.Second) / tenth

		return strconv.FormatInt(tenths/10, 10) + "." + strconv.FormatInt(tenths%10, 10)
	}

	// Whole calls per second, the same cut: 10.6 is 10, never 11. A row shorter
	// than a second that sent something is under ten, so it never comes here.
	calls := int64(sent) * int64(time.Second) / tenth / 10

	return strconv.FormatInt(calls, 10)
}

// windowFailedShare is failed over sent, with the edges said as such: 0% and
// 100% only when true, under 1% and over 99% when the rounded share would lie.
func windowFailedShare(sent, failed int) string {
	switch {
	case failed == 0:
		return "0%"
	case failed == sent:
		return "100%"
	case failed*100 < sent:
		return "<1%"
	case failed*100 > 99*sent:
		return ">99%"
	}

	return strconv.Itoa((failed*100+sent/2)/sent) + "%"
}

// windowQuantile prints a window's latency with the two significant digits its
// histogram keeps: a measured value cut to them, a lower bound cut and marked.
func windowQuantile(q metrics.Quantile) string {
	if !q.Defined {
		return "-"
	}

	value := twoSignificant(q.Value)
	if !q.Exact {
		// A bound is stated by the coarsest rule the window has: truncating it says
		// "at least" more bluntly, never more than is known.
		return ">" + trimWindowLatency(formatLatencyWith(value, scaledDown))
	}

	// The digits below the two are the histogram's own rounding, not a reading:
	// a call of 1 987 us is held in the bucket [1 900 us, 2 047 us], whose top
	// formatLatency would print as 1.99ms. Two significant digits say what the
	// window knows and no more; the third it never had must not reach the row.
	return trimWindowLatency(formatLatency(value))
}

// twoSignificant truncates a duration to two significant decimal digits.
func twoSignificant(d time.Duration) time.Duration {
	nanos := d.Nanoseconds()
	if nanos < 100 {
		return d
	}

	step := int64(10)
	for nanos/step >= 100 {
		step *= 10
	}

	return time.Duration(nanos / step * step)
}

// trimWindowLatency drops the third significant digit the formatter writes as
// a trailing zero, so a two-digit value does not read as three.
func trimWindowLatency(text string) string {
	dot := strings.IndexByte(text, '.')
	if dot < 0 {
		return text
	}

	end := dot + 1
	for end < len(text) && text[end] >= '0' && text[end] <= '9' {
		end++
	}
	if end == dot+1 || text[end-1] != '0' {
		return text
	}

	fraction := text[dot+1 : end-1]
	if fraction == "" {
		return text[:dot] + text[end:]
	}

	return text[:dot+1] + fraction + text[end:]
}

// minRateWidth is the shortest row that prints a rate: a few calls in a sliver of a
// second divided by that sliver say nothing about the load, so such a row prints its count.
const minRateWidth = 500 * time.Millisecond
