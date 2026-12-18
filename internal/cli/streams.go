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
	"slices"
	"strings"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// clientWaitsMoved reports the methods whose p99 the client-side waits moved
// (engine.MethodReport.Moved) and whether that or calls never sent make a
// case for a verdict.
func clientWaitsMoved(report engine.Report) (moved []*engine.MethodReport, limited bool) {
	for i := range report.Methods {
		if m := &report.Methods[i]; m.Moved() {
			moved = append(moved, m)
		}
	}

	return moved, len(moved) > 0 || report.NotSent > 0
}

// clientWaitsShifted reports the methods whose printed p99 changes when the
// client-side waits are taken out, by less than clientWaitsMoved asks.
func clientWaitsShifted(report engine.Report) (shifted []*engine.MethodReport) {
	moved, _ := clientWaitsMoved(report)
	for i := range report.Methods {
		m := &report.Methods[i]
		if exactP99s(m) && !slices.Contains(moved, m) && formatQuantile(m.P99) != formatQuantile(m.P99WithoutClientWaits) {
			shifted = append(shifted, m)
		}
	}

	return shifted
}

// clientWaitsKept says no method's printed p99 changes without the waits:
// only then can a note say they did not move it.
func clientWaitsKept(report engine.Report) bool {
	for i := range report.Methods {
		m := &report.Methods[i]
		if m.P99WithoutClientWaits.Defined && formatQuantile(m.P99) != formatQuantile(m.P99WithoutClientWaits) {
			return false
		}
	}

	return true
}

func exactP99s(m *engine.MethodReport) bool {
	return m.P99.Defined && m.P99.Exact && m.P99WithoutClientWaits.Defined && m.P99WithoutClientWaits.Exact
}

func (l ReportLanguage) plural(n int, word string) string {
	return fmt.Sprintf("%d %s", n, l.noun(n, word))
}

// changedTimes is "once" for one change, "N times" for more.
func (l ReportLanguage) changedTimes(n int) string {
	if n == 1 {
		return l.text("once")
	}

	return l.plural(n, "time")
}

// cause is one reason calls waited: tail counts the calls that waited over
// the floor for it among those that set p99, plus the unsent it kept back; n
// counts them over the whole run.
type cause struct {
	tail, n int
	what    string
}

const (
	causeGenerator  = "generator late"       // lang:key
	causeStream     = "waited for a stream"  // lang:key
	causeConnection = "connection not ready" // lang:key
)

// rankedCauses lists the causes present in the tail, largest there first; a
// tie keeps the order generator, stream, connection. A cause common over the
// run but absent from the tail did not make p99.
func rankedCauses(report engine.Report) []cause {
	var out []cause
	for _, c := range []cause{
		{report.GeneratorTailCalls, report.GeneratorCauseCalls, causeGenerator},
		{report.StreamTailCalls, report.StreamCauseCalls, causeStream},
		{report.ConnectionTailCalls, report.ConnectionCauseCalls, causeConnection},
	} {
		if c.tail > 0 {
			out = append(out, c)
		}
	}
	slices.SortStableFunc(out, func(a, b cause) int { return b.tail - a.tail })

	return out
}

// verdictCause is the cause that names the verdict and whose limit it shows,
// by engine.Report.WaitVerdict: a move below the floor has nothing to name,
// and stays a note.
func verdictCause(report engine.Report) (cause, engine.Side, bool) {
	wait, side, ok := report.WaitVerdict()
	if !ok {
		return cause{}, "", false
	}

	var name string
	var unsent int
	switch wait {
	case engine.WaitGenerator:
		name, unsent = causeGenerator, report.NotSentGenerator
	case engine.WaitStream:
		name, unsent = causeStream, report.NotSentStream
	default:
		name, unsent = causeConnection, report.NotSentConnection
	}

	// The verdict's cause leads the tail, or, when p99 did not move, it is the
	// one that left calls unsent and may be behind another in the tail.
	for _, c := range rankedCauses(report) {
		if c.what == name {
			return c, side, true
		}
	}

	return cause{tail: unsent, n: unsent, what: name}, side, true
}

// verdictText is the verdict on a run held back by itself or its connection,
// or "" when nothing moved. It is about the run: the numbers of single methods
// go to streamNotes. For a step of a breaking-point search (searchStep) the
// generator's lag is the run's limit, not an invalid run (the search ends on
// it with its own cause). limitLine is the last line of the late generator's
// verdict (generatorLimitLine; cpuNotMeasuredLine outside a search).
func (l ReportLanguage) verdictText(report engine.Report, searchStep bool, limitLine string) string {
	top, side, ok := verdictCause(report)

	// A run the generator left a share of calls unsent in is invalid whoever
	// the verdict names (engine.MethodReport.LeftShare); its words are about the
	// generator, with no "limited by the run" in front of them.
	lateRun := !searchStep && report.GeneratorDecidedTail()
	if !ok && !lateRun {
		return ""
	}

	var b strings.Builder

	if side == engine.SideRun && !lateRun {
		b.WriteString(l.text("limited by the run, not the target: "))
	}
	switch {
	case lateRun && top.what == causeGenerator:
		b.WriteString(l.generatorLateHeading(report, limitLine))
	case lateRun:
		b.WriteString(l.generatorShareHeading(report, limitLine))
	case top.what == causeGenerator:
		b.WriteString(l.format("the generator fell behind for %s.", l.plural(top.n, "call")))
	case top.what == causeConnection:
		b.WriteString(l.format("the connection to the target was not ready for %s.", l.plural(top.n, "call")))
	default:
		b.WriteString(l.streamHeading(report))
	}

	// One cause has nothing to rank.
	ranked := rankedCauses(report)
	if len(ranked) > 1 {
		var parts []string
		for _, c := range ranked {
			parts = append(parts, fmt.Sprintf("%s %d", l.text(c.what), c.tail))
		}
		b.WriteString(l.format("\ncauses in the p99 tail, largest first: %s.", strings.Join(parts, "; ")))
	}

	// A call that waited for a stream means the limit was reached; without one
	// the limit says nothing about this run.
	streamCause := slices.ContainsFunc(ranked, func(c cause) bool { return c.what == causeStream })

	// Which backends are at their limit: the connections that waited.
	if conns := report.Connections; streamCause && severalConnections(conns) {
		if named := l.connectionsThatWaited(conns); named != "" {
			b.WriteString(l.format("\ncalls waited for a stream on %s.", named))
		}
	}

	moved, _ := clientWaitsMoved(report)
	if len(moved) > 0 {
		b.WriteString(l.format("\nThe printed p99 includes the wait for %d of %d methods.", len(moved), len(report.Methods)))
	}

	if conns := report.Connections; streamCause && conns != nil {
		if inFlight, ok := inFlightBound(conns); ok {
			b.WriteString(l.format(" The target was not tested\nabove %s in flight.", l.plural(inFlight, "call")))
		}
	}

	return b.String()
}

// streamHeading names the stream limit the run hit.
func (l ReportLanguage) streamHeading(report engine.Report) string {
	var b strings.Builder

	waited := l.format("%d of %d sent calls waited for", report.StreamWaited, report.Sent)
	conns := report.Connections

	switch {
	case conns == nil:
		b.WriteString(l.format("%s a stream (p99 %s)", waited, formatQuantile(report.StreamWaitP99)))
	case severalConnections(conns) && conns.InFlightAnnounced:
		b.WriteString(l.format("on %s the target allows %s in all\n(MAX_CONCURRENT_STREAMS), and %s one (p99 %s)",
			l.plural(conns.Open, "connection"), l.plural(conns.InFlightLimit, "stream"),
			waited, formatQuantile(report.StreamWaitP99)))
	case severalConnections(conns) && announcedBy(conns) > 0:
		b.WriteString(l.format("on %s %s a stream\n(p99 %s), and %d of %d connections announced a stream limit",
			l.plural(conns.Open, "connection"), waited, formatQuantile(report.StreamWaitP99), announcedBy(conns), conns.Open))
	case conns.LimitAnnounced && !severalConnections(conns):
		b.WriteString(l.format("on %s the target allows %s\n(MAX_CONCURRENT_STREAMS), and %s one (p99 %s)",
			l.plural(conns.Open, "connection"), l.plural(int(conns.LastLimit), "stream"),
			waited, formatQuantile(report.StreamWaitP99)))
	default:
		b.WriteString(l.format("on %s %s a stream\n(p99 %s), and the target announced no limit",
			l.plural(conns.Open, "connection"), waited, formatQuantile(report.StreamWaitP99)))
	}

	if report.NotSentStream > 0 {
		b.WriteString(l.format(", %d more were not sent", report.NotSentStream))
	}
	b.WriteString(".")

	return b.String()
}

// shortStreamVerdict is verdictText in one ASCII phrase.
func (l ReportLanguage) shortStreamVerdict(report engine.Report) string {
	if report.GeneratorDecidedTail() {
		return l.text("invalid run: the generator fell behind")
	}

	top, side, ok := verdictCause(report)
	if !ok {
		return ""
	}

	run := ""
	if side == engine.SideRun {
		run = l.text("limited by the run: ")
	}
	switch top.what {
	case causeGenerator:
		return run + l.text("the generator fell behind")
	case causeConnection:
		return run + l.text("the connection to the target was not ready")
	}

	conns := report.Connections

	switch {
	case conns == nil:
		return run + l.text("calls waited for streams")
	case severalConnections(conns) && conns.InFlightAnnounced:
		return l.format("limited by %s: target allows %s in all", l.plural(conns.Open, "connection"), l.plural(conns.InFlightLimit, "stream"))
	case severalConnections(conns) && announcedBy(conns) > 0:
		return l.format("limited by %s: stream limit announced by %d of %d", l.plural(conns.Open, "connection"), announcedBy(conns), conns.Open)
	case conns.LimitAnnounced && !severalConnections(conns):
		return l.format("limited by %s: target allows %s",
			l.plural(conns.Open, "connection"), l.plural(int(conns.LastLimit), "stream"))
	default:
		return l.format("limited by %s: no stream limit announced", l.plural(conns.Open, "connection"))
	}
}

// streamNotes are the facts behind the verdict: the connections, why calls
// did not go out, and what each moved method's p99 is without the wait.
func (l ReportLanguage) streamNotes(report engine.Report) []string {
	var notes []string

	if c := report.Connections; severalConnections(c) {
		notes = append(notes, l.connectionsStreamLine(c))
	} else if c != nil {
		line := l.format("connections: %d", c.Open)
		if c.Reconnects > 0 {
			line += l.format(" (reconnects: %d)", c.Reconnects)
		}

		switch {
		case c.LimitChanges > 0:
			line += l.format("; target stream limit %d to %d, changed %s", c.FirstLimit, c.LastLimit, l.changedTimes(c.LimitChanges))
		case c.LimitAnnounced:
			line += l.format("; target stream limit %d", c.LastLimit)
		default:
			line += l.text("; no stream limit announced")
		}

		notes = append(notes, line+".")
	}

	if report.NotSent > 0 {
		var reasons []string
		for _, r := range []struct {
			n    int
			what string
		}{
			{report.NotSentStream, l.text("waited for a stream")},
			{report.NotSentConnection, l.text("waited for the connection")},
			{report.NotSentGenerator, l.text("generator late")},
		} {
			if r.n > 0 {
				reasons = append(reasons, fmt.Sprintf("%s %d", r.what, r.n))
			}
		}
		if unknown := report.NotSent - report.NotSentStream - report.NotSentConnection - report.NotSentGenerator; unknown > 0 {
			reasons = append(reasons, l.format("cause unknown %d (a defect of the tool; please report it)", unknown))
		}
		notes = append(notes, l.format("not sent %d: %s.", report.NotSent, strings.Join(reasons, ", ")))
	}

	moved, limited := clientWaitsMoved(report)
	for _, m := range moved {
		notes = append(notes, l.format("%s: p99 without client-side waits (generator, connection, stream) is %s.",
			displayMethod(m.Method), formatQuantile(m.P99WithoutClientWaits)))
	}
	for _, m := range clientWaitsShifted(report) {
		added := m.P99.Value - m.P99WithoutClientWaits.Value
		// The p99 without the waits can sit above the p99 by histogram rounding; waits
		// add no negative time, so such a method gets no line.
		if added <= 0 || m.P99.Value <= 0 {
			continue
		}
		// Floored, not rounded: 9.55% rounded up would print the threshold's own 10% on a
		// run with no verdict.
		share := "<1%"
		if n := 100 * added / m.P99.Value; n >= 1 {
			share = fmt.Sprintf("%d%%", n)
		}
		notes = append(notes, l.format("%s: client-side waits added %s to p99 (%s).",
			displayMethod(m.Method), formatLatency(added), share))
	}

	unmoved := l.text("client-side waits (generator, connection, stream) did not move p99.")
	switch {
	case limited, !clientWaitsKept(report):
	case report.StreamWaited > 0:
		notes = append(notes, l.format("%d of %d sent calls waited for a stream (p99 %s); %s",
			report.StreamWaited, report.Sent, formatQuantile(report.StreamWaitP99), unmoved))
	case report.GeneratorCauseCalls > 0 || report.ConnectionCauseCalls > 0:
		var waited []string
		for _, c := range []cause{
			{n: report.GeneratorCauseCalls, what: causeGenerator},
			{n: report.ConnectionCauseCalls, what: causeConnection},
		} {
			if c.n > 0 {
				waited = append(waited, fmt.Sprintf("%s %d", l.text(c.what), c.n))
			}
		}
		notes = append(notes, l.format("calls that waited over 1ms: %s; %s", strings.Join(waited, ", "), unmoved))
	}

	return notes
}

// pluralForms are the counted forms of the nouns plural takes: Russian one,
// few, many; German one, other; the Chinese measure word and noun.
var pluralForms = map[string]struct {
	ru [3]string
	de [2]string
	zh string
}{
	"request":    {[3]string{"запрос", "запроса", "запросов"}, [2]string{"Anfrage", "Anfragen"}, "个请求"},
	"call":       {[3]string{"вызов", "вызова", "вызовов"}, [2]string{"Aufruf", "Aufrufe"}, "次调用"},
	"connection": {[3]string{"соединение", "соединения", "соединений"}, [2]string{"Verbindung", "Verbindungen"}, "个连接"},
	"stream":     {[3]string{"поток", "потока", "потоков"}, [2]string{"Stream", "Streams"}, "个流"},
	"time":       {[3]string{"раз", "раза", "раз"}, [2]string{"Mal", "Mal"}, "次"},
}

// russianPlural picks the Russian form for n: 1 вызов, 2 вызова, 5 вызовов.
func russianPlural(n int) int {
	switch n10, n100 := n%10, n%100; {
	case n10 == 1 && n100 != 11:
		return 0
	case n10 >= 2 && n10 <= 4 && (n100 < 12 || n100 > 14):
		return 1
	}
	return 2
}
