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
	"os"
	"strings"
	"sync"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// NewProgram builds the full-screen view of a run. RunLive drives it together
// with the run.
// reportOf is called once the run returns, for the report the final screen shows.
// extraOpts stand where the caller's environment differs from a terminal of
// its own — a test child that must not share the process's tty.
func NewProgram(target, service string, eng *engine.Engine, warmup time.Duration, settings *Settings, stopper *Stopper,
	reportOf func() RunReport, extraOpts ...tea.ProgramOption,
) *tea.Program {
	m := newModel(target, eng, warmup, settings, stopper)
	m.service = service
	m.reportOf = reportOf

	return tea.NewProgram(m, append([]tea.ProgramOption{
		tea.WithAltScreen(),
		// The view belongs on the error stream, not stdout where the report
		// goes. bubbletea's default is os.Stdout; without this a frame would
		// corrupt the JSON document of a run that writes one.
		tea.WithOutput(os.Stderr),
		// The CLI's own handler routes SIGINT through the stopper; Bubble Tea's
		// would end the view with "program was interrupted" on the first one,
		// taking the report with it. Ctrl+C as a key still arrives in raw mode.
		tea.WithoutSignalHandler(),
	}, extraOpts...)...)
}

// minWidth is the narrowest terminal the frame is laid out for. Below it
// the view is one line asking for more room; keys and the run go on.
const minWidth = 60

func (m *model) View() string {
	if m.width > 0 && m.width < minWidth {
		return truncate(m.text.TooNarrow(minWidth), m.width)
	}

	width := m.viewWidth()

	frame := m.styles.frame.Width(width - 4)
	if m.height > 6 {
		frame = frame.Height(m.height - 4)
	}

	return frame.Render(m.body(width))
}

// contentWidth is what the frame leaves for the body on a terminal this wide:
// the border takes one column a side and the padding two.
func contentWidth(width int) int {
	return width - 4 - 4
}

// body is everything inside the frame. The frame wraps whatever is wider than
// its content width, so a line laid out too wide breaks in the middle.
func (m *model) body(width int) string {
	inner := contentWidth(width)

	if m.done && m.height > 0 {
		full := m.fullBody(inner)
		if strings.Count(full, "\n")+1+frameHeight <= m.height {
			return full
		}

		return m.finalBody(inner, m.height-frameHeight)
	}

	return m.fullBody(inner)
}

// frameHeight is the lines the frame takes: a border and a padding line at
// the top and at the bottom.
const frameHeight = 4

func (m *model) fullBody(inner int) string {
	var b strings.Builder

	b.WriteString(m.header(inner))
	b.WriteString("\n\n")
	// The early warning is a live-view thing: the CLI repeats it on stderr once
	// the view is gone, so the final screen does not hold the room for it.
	if m.lagLine != "" && !m.done {
		b.WriteString(m.styles.warn.Render(strings.Join(wrapText(m.lagLine, inner), "\n")))
		b.WriteString("\n\n")
	}
	// The final screen switches nothing, so it shows no tabs.
	if !m.done {
		b.WriteString(m.tabBar(inner))
		b.WriteString("\n\n")
	}

	if m.done {
		b.WriteString(m.finalReport(inner))
	} else {
		b.WriteString(m.content(inner))
	}

	b.WriteString("\n\n")
	b.WriteString(m.footer())

	return b.String()
}

// content is what the active tab shows while the run goes on, or the help.
func (m *model) content(inner int) string {
	switch {
	case m.showHelp:
		return m.help(inner)
	case m.active == 0:
		return m.summary(inner)
	case m.active == m.settingsTab():
		return m.settingsView(inner)
	default:
		return m.method(inner, m.active-1)
	}
}

func (m *model) header(width int) string {
	status := m.text.Running()
	glyph := spinner(m.frame / 2)

	switch {
	case m.stopper.Stopping():
		status = m.text.Stopping()
	case m.done:
		status = m.text.Finished()
		glyph = "●"
	}

	target := m.target
	if target == FakeTarget {
		target = m.text.FakeTarget()
	}

	// One line, read left to right: what is happening, what a stop key would
	// do next, to which service, at which address. The project name lives in
	// the footer; the header is about the run.
	line := newHeaderLine(m.styles, width, m.styles.shimmer(glyph+" "+status, m.frame))
	line.add(m.styles.warn, m.stopHint(), m.stopAction())
	line.add(m.styles.value, m.service)
	line.add(m.styles.muted, target)

	s := m.snapshot
	clock := formatDuration(s.Elapsed) + " / " + formatDuration(s.Total)

	return line.text + "\n" +
		progress(m.styles, s.Elapsed, s.Total, width-lipgloss.Width(clock)-1) + m.styles.pad(1) +
		m.styles.muted.Render(clock)
}

// stopAction says what another press of the stop key does; it is empty while
// no stop is under way.
func (m *model) stopAction() string {
	if m.done {
		return ""
	}

	switch m.stopper.Stage() {
	case StageNone:
		return ""

	case StageStop:
		// With nothing in flight the run closes on its own, and another press
		// would have nothing to cut off.
		if m.snapshot.InFlight <= 0 {
			return ""
		}

		return m.text.StopAgainAborts()

	default:
		return m.text.StopAgainExits()
	}
}

// stopHint is the action with the count of calls the drain is still waiting
// for. Past the gentle stop the count is dropped: those calls are being cut
// off while the line is read, and the room goes to the way out of an abort
// that hangs.
func (m *model) stopHint() string {
	action := m.stopAction()
	if action == "" || m.stopper.Stage() > StageStop {
		return action
	}

	return m.text.InFlightCount(formatCount(m.snapshot.InFlight)) + " | " + action
}

// headerLine lays the header pieces out left to right, each behind a
// separator, and stops where the width runs out: the frame wraps a longer
// line, and a wrapped header shifts everything below it.
type headerLine struct {
	text string
	sep  string
	room int
}

// minPiece is the narrowest a cut piece may get: two columns and the
// ellipsis. Below it the piece carries nothing and is dropped.
const minPiece = 5

func newHeaderLine(s styles, width int, lead string) *headerLine {
	return &headerLine{
		text: lead,
		sep:  s.faint.Render("  |  "),
		room: width - lipgloss.Width(lead),
	}
}

// add appends the first piece that fits whole, falling back to the shorter
// ones given after it; the last one is cut to what is left. A piece with no
// room at all is dropped, the ones added before it keep theirs.
func (l *headerLine) add(style lipgloss.Style, texts ...string) {
	sepWidth := lipgloss.Width(l.sep)
	room := l.room - sepWidth

	for i, text := range texts {
		if text == "" {
			continue
		}

		if lipgloss.Width(text) > room {
			if i < len(texts)-1 {
				continue
			}
			// A shard of a word says nothing: below that the piece is
			// dropped and the line ends on the one before it.
			if room < minPiece {
				return
			}

			text = truncate(text, room)
		}

		l.text += l.sep + style.Render(text)
		l.room -= sepWidth + lipgloss.Width(text)

		return
	}
}

// ellipsis marks a cut. Three dots rather than "…": a CJK terminal may draw
// that one two columns wide while it is counted as one.
const ellipsis = "..."

// truncate shortens s to width columns, marking the cut with an ellipsis
// where there is room for one.
func truncate(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	if width < 1 {
		return ""
	}

	mark := ellipsis
	if width <= len(ellipsis) {
		mark = ""
	}

	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+len(mark) > width {
		runes = runes[:len(runes)-1]
	}

	return string(runes) + mark
}

func (m *model) tabBar(width int) string {
	var parts []string

	for i, name := range m.tabs {
		if i == m.active {
			parts = append(parts, m.styles.tabOn.Render(name))

			continue
		}
		parts = append(parts, m.styles.tab.Render(name))
	}

	row := strings.Join(parts, "")

	return row + "\n" + m.styles.faint.Render(strings.Repeat("─", width))
}

// helpKeyWidth is the key column of the help screen, wide enough for "<- -> tab".
const helpKeyWidth = 11

func (m *model) help(width int) string {
	rows := [][2]string{
		{"<- -> tab", m.text.HelpTabs()},
		{"enter", m.text.HelpSettings()},
		{"esc", m.text.HelpEscape()},
		{"?", m.text.HelpHelp()},
		{"q", m.text.HelpQuit()},
	}

	var b strings.Builder

	b.WriteString(m.styles.title.Render(m.text.HelpTitle()))
	b.WriteString("\n\n")

	indent := strings.Repeat(" ", helpKeyWidth)
	for _, row := range rows {
		for i, line := range wrapText(row[1], width-helpKeyWidth) {
			key := indent
			if i == 0 {
				key = padRight(row[0], helpKeyWidth)
			}
			b.WriteString(m.styles.helpKey.Render(key))
			b.WriteString(m.styles.helpText.Render(line))
			b.WriteString("\n")
		}
	}

	return b.String()
}

func (m *model) footerHints() string {
	if stage := m.hintStage(); stage >= 0 {
		// Fades by stepping down the text colours: a terminal has no opacity.
		fade := []lipgloss.Style{m.styles.value, m.styles.muted, m.styles.faint}

		return fade[stage].Render(m.text.UnknownKey(m.hintKey))
	}

	width := contentWidth(m.viewWidth())

	if m.done {
		return fitKeyHints(m.styles, width, hint{m.text.PressToExit(), 0})
	}

	if m.notice != "" {
		return m.styles.note.Render(m.notice)
	}

	if m.active == m.settingsTab() {
		// The phrases list their keys in reading order, three spaces apart;
		// the drop order is given here: esc, the way out, never goes.
		if !m.editing {
			return fitKeyHints(m.styles, width, append(phraseHints(m.text.SettingsLocked(), 2, 1, 0),
				hint{m.text.HintQuit(), 0})...)
		}

		return fitKeyHints(m.styles, width, append(phraseHints(m.text.SettingsHint(), 3, 2, 0, 1),
			hint{m.text.HintQuit(), 0})...)
	}

	if m.showHelp {
		return fitKeyHints(m.styles, width, hint{m.text.HintBack(), 0}, hint{m.text.HintQuit(), 0})
	}

	return fitKeyHints(m.styles, width, hint{m.text.HintTabs(), 1}, hint{m.text.HintHelp(), 2}, hint{m.text.HintQuit(), 0})
}

func (m *model) settingsView(width int) string {
	rows := []struct {
		label   string
		options []string
	}{
		{label: m.text.ModeRow(), options: m.modeOptions()},
		{label: m.text.PaletteRow(), options: m.paletteOptions()},
		{label: m.text.ReportLanguageRow(), options: m.reportLanguageOptions()},
	}

	var b strings.Builder

	for i, row := range rows {
		marker := "   "
		if m.editing && settingsRow(i) == m.row {
			marker = " ▸ "
		}

		lead := m.styles.pickOn.Render(marker) + m.styles.label.Render(fmt.Sprintf("%-12s", row.label))
		b.WriteString(lead)
		b.WriteString(m.flow(row.options, lipgloss.Width(lead), width))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(m.styles.muted.Render(truncateLeft(m.settings.Path(), width)))

	return b.String()
}

// flow lays options out after a lead of indent columns, starting a new line,
// indented the same, where the next option would not fit in width.
func (m *model) flow(options []string, indent, width int) string {
	var b strings.Builder

	used := indent

	for i, option := range options {
		w := lipgloss.Width(option)

		if i > 0 {
			if used+2+w > width {
				b.WriteString("\n" + m.styles.pad(indent))
				used = indent
			} else {
				b.WriteString(m.styles.pad(2))
				used += 2
			}
		}

		b.WriteString(option)
		used += w
	}

	return b.String()
}

// truncateLeft keeps the end of s, where a path keeps its file name.
func truncateLeft(s string, width int) string {
	if lipgloss.Width(s) <= width {
		return s
	}
	if width < 1 {
		return ""
	}

	mark := ellipsis
	if width <= len(ellipsis) {
		mark = ""
	}

	runes := []rune(s)
	for len(runes) > 0 && lipgloss.Width(string(runes))+len(mark) > width {
		runes = runes[1:]
	}

	return mark + string(runes)
}

func (m *model) reportLanguageOptions() []string {
	options := make([]string, len(reportLanguages))
	for i, language := range reportLanguages {
		selected := language == m.settings.EffectiveReportLanguage()
		options[i] = m.option(m.optionText(string(language), selected), selected)
	}
	return options
}

func (m *model) localizedFinalReport(width, height int) string {
	run := m.finished
	run.Language = m.settings.EffectiveReportLanguage()
	var report strings.Builder
	PrintReport(&report, m.target, run)
	body := strings.TrimRight(report.String(), "\n")
	if height <= 0 {
		return body
	}
	wrapped := lipgloss.NewStyle().Width(width).Render(body)
	lines := strings.Split(wrapped, "\n")
	if len(lines) <= height {
		return wrapped
	}
	message := wrapNote(run.Language.text("Full report after exit."), width)
	keep := max(0, height-strings.Count(message, "\n")-1)
	return strings.Join(append(lines[:keep], message), "\n")
}

func (m *model) option(text string, selected bool) string {
	if selected {
		return m.styles.pickOn.Render("[") + text + m.styles.pickOn.Render("]")
	}

	return m.styles.pad(1) + text + m.styles.pad(1)
}

func (m *model) optionText(text string, selected bool) string {
	if selected {
		return m.styles.pickOn.Render(text)
	}

	return m.styles.pick.Render(text)
}

func (m *model) modeOptions() []string {
	light := Mode(m.settings.Mode) == ModeLight

	return []string{
		m.option(m.optionText(m.text.ModeDark(), !light), !light),
		m.option(m.optionText(m.text.ModeLight(), light), light),
	}
}

func (m *model) paletteOptions() []string {
	palettes := Palettes()
	options := make([]string, 0, len(palettes))

	for i := range palettes {
		theme := palettes[i].Dark
		if Mode(m.settings.Mode) == ModeLight {
			theme = palettes[i].Light
		}

		selected := palettes[i].Name == m.settings.Palette
		label := m.optionText(palettes[i].Name+" ", selected) + swatch(theme)
		options = append(options, m.option(label, selected))
	}

	return options
}

func (m *model) finalParts(width int) finalParts {
	report := m.report

	title := m.text.ReportTitle()
	if m.stopper.Stopping() {
		title = m.text.ReportStopped()
	}

	p := finalParts{
		top: []string{
			m.styles.title.Render(title),
			fitStatLine(m.styles, width,
				countField(m.text.Sent(), report.Sent, 1),
				countField(m.text.Failed(), report.Failed, 0),
				statField{label: m.text.Duration(), value: formatDuration(report.Duration)},
			),
		},
	}
	if report.NotSent > 0 {
		p.top = append(p.top, strings.TrimSuffix(m.notSentLine(width, report.NotSent), "\n"))
	}

	// The same words the text report prints: what the target did, what the
	// generator did, and the verdicts. Two renderings of one report must not
	// tell the reader different things. The verdicts stand above the table.
	finished := m.finished
	finished.Report = report
	finished.Target = m.target
	for _, note := range runNotes(finished) {
		block := strings.Split(m.styles.note.Render(wrapNote(note, width)), "\n")
		if isVerdict(note) {
			p.verdicts = append(p.verdicts, block)
		} else {
			p.notes = append(p.notes, block)
		}
	}
	if note := uncheckedNote(m.unchecked); note != "" {
		p.notes = append(p.notes, strings.Split(m.styles.note.Render(wrapNote(note, width)), "\n"))
	}
	if m.stopper.Stopping() {
		p.notes = append(p.notes, strings.Split(m.styles.note.Render(wrapNote(m.text.ReportStoppedNote(), width)), "\n"))
	}
	if m.err != nil && !m.stopper.Stopping() {
		p.verdicts = append(p.verdicts, strings.Split(m.styles.bad.Render(wrapNote(m.err.Error(), width)), "\n"))
	}
	for _, v := range m.shortVerdicts(width) {
		p.short = append(p.short, strings.Split(m.styles.note.Render(wrapNote(v, width)), "\n"))
	}

	p.head, p.groups = m.finalTable(width)
	for i := range m.report.Methods {
		method := &m.report.Methods[i]
		if i >= len(p.groups) {
			break
		}
		for _, line := range streamMetricLines(English, method.Streaming) {
			p.groups[i] = append(p.groups[i], strings.Split(m.styles.note.Render(wrapNote(line, width)), "\n")...)
		}
	}

	return p
}

// finalParts is the final screen in the order it gives way on a short
// terminal: the top and the verdicts never, the notes first, then the rows.
type finalParts struct {
	top      []string
	verdicts [][]string
	// short is the verdicts in one phrase each, for a terminal too short for
	// them in full.
	short  [][]string
	head   []string
	groups [][]string
	notes  [][]string
}

func isVerdict(note string) bool {
	return strings.HasPrefix(note, "invalid run:") || strings.HasPrefix(note, "incomplete:") ||
		strings.HasPrefix(note, "limited by")
}

func (m *model) finalReport(width int) string {
	if m.settings.EffectiveReportLanguage().localized() {
		return m.localizedFinalReport(width, 0)
	}
	p := m.finalParts(width)

	blocks := make([][]string, 0, len(p.verdicts)+len(p.notes)+2)
	blocks = append(blocks, p.top)
	blocks = append(blocks, p.verdicts...)
	table := append([]string{}, p.head...)
	for _, g := range p.groups {
		table = append(table, g...)
	}
	blocks = append(blocks, table)
	blocks = append(blocks, p.notes...)

	out := make([]string, 0, 64)
	for i, block := range blocks {
		if i > 0 {
			out = append(out, "")
		}
		out = append(out, block...)
	}

	return strings.Join(out, "\n")
}

// finalBody is the final screen when the full body is taller than height:
// no blank lines, tabs or progress bar, then the notes go, then rows, each cut counted.
// Below the top, the verdicts, the heading and one method there is nothing
// honest to show but where the report will be.
func (m *model) finalBody(width, height int) string {
	if m.settings.EffectiveReportLanguage().localized() {
		return m.localizedFinalReport(width, height)
	}
	p := m.finalParts(width)

	total := 0
	for _, g := range p.groups {
		total += len(g)
	}
	for _, n := range p.notes {
		total += len(n)
	}

	// A table row takes as many lines as the heading: one, two or three.
	rowLines := len(p.head)
	// The footer and what was cut, sized for the most that can be cut.
	moreLines := func(n int) []string {
		return strings.Split(m.styles.muted.Render(wrapNote(m.text.MoreLines(n), width)), "\n")
	}
	minimum := rowLines
	if len(p.groups) > 1 {
		minimum++ // the "N more methods" line
	}

	var lines []string
	room := 0
	layout := func(verdicts [][]string) {
		// The header's first line: the progress bar under it is over.
		lines = strings.Split(m.header(width), "\n")[:1]
		lines = append(lines, p.top...)
		for _, v := range verdicts {
			lines = append(lines, v...)
		}
		lines = append(lines, p.head...)
		room = height - len(lines) - 1 - len(moreLines(total+notesLen(p.verdicts)))
	}

	// A verdict in full that leaves no room for a row gives way to its short
	// form; the full one is in the report printed after exit.
	layout(p.verdicts)
	if room < minimum {
		layout(p.short)
		total += notesLen(p.verdicts)
	}
	if len(p.groups) == 0 || room < minimum {
		return wrapNote(m.text.TooShort(), width)
	}

	shown := 0
rows:
	for i, g := range p.groups {
		for j := 0; j < len(g); j += rowLines {
			need := rowLines
			if i < len(p.groups)-1 {
				need++ // the "N more methods" line
			}
			if (i > 0 || j > 0) && need > room {
				if left := len(p.groups) - i - 1; left > 0 || j == 0 {
					if j == 0 {
						left++
					}
					lines = append(lines, m.styles.muted.Render(truncate(m.text.MoreMethods(left), width)))
					room--
				}

				break rows
			}
			lines = append(lines, g[j:j+rowLines]...)
			room -= rowLines
			shown += rowLines
		}
	}
	for _, n := range p.notes {
		if len(n) > room || shown < total-notesLen(p.notes) {
			break
		}
		lines = append(lines, n...)
		room -= len(n)
		shown += len(n)
	}

	if total > shown {
		lines = append(lines, moreLines(total-shown)...)
	}
	lines = append(lines, m.footer())

	return strings.Join(lines, "\n")
}

func notesLen(notes [][]string) int {
	n := 0
	for _, note := range notes {
		n += len(note)
	}

	return n
}

// FakeTarget is the target name the CLI passes when -fake is on.
const FakeTarget = "fake target"

// LiveView is the part of a tea program RunLive drives.
type LiveView interface {
	Run() (tea.Model, error)
	Send(msg tea.Msg)
	Quit()
}

// RunLive runs the view and the load side by side and returns the run's error.
// It returns only after the run has: the view can close first, on q, and a
// report built while requests are still being recorded would be a snapshot of
// a moving engine. Once the run returns, it closes the view without waiting for
// input, and a concurrent stop request can only close the same view.
func RunLive(view LiveView, stopper *Stopper, run func() error, cancel func()) error {
	finished := make(chan error, 1)
	// Stopper can request a quit from the view's own event loop.
	quit := sync.OnceFunc(func() { go view.Quit() })

	go func() {
		err := run()
		stopper.Returned(quit)
		finished <- err
		view.Send(doneMsg{err: err})
		quit()
	}()

	_, viewErr := view.Run()

	cancel()
	runErr := <-finished

	if viewErr != nil {
		return viewErr
	}

	return runErr
}

// footer is the key hints with the project name at the right edge, where it
// signs the view without taking the header from the run. It is left out when
// the hints need the room.
func (m *model) footer() string {
	hints := m.footerHints()
	name := m.styles.faint.Render("LeetTest")

	gap := contentWidth(m.viewWidth()) - lipgloss.Width(hints) - lipgloss.Width(name)
	if gap < 2 {
		return hints
	}

	return hints + m.styles.pad(gap) + name
}

// padRight and padLeft pad s with spaces to width columns on screen; fmt
// pads by characters, which a Chinese character or a combining mark defeats.
func padRight(s string, width int) string {
	return s + strings.Repeat(" ", max(width-lipgloss.Width(s), 0))
}

func padLeft(s string, width int) string {
	return strings.Repeat(" ", max(width-lipgloss.Width(s), 0)) + s
}

// wrapNote is a "> " note wrapped to width, its lines after the first indented
// under the text. The final report has the height for it; the live view uses
// a short form instead, so its layout does not jump.
func wrapNote(text string, width int) string {
	return "> " + strings.Join(wrapText(text, width-2), "\n  ")
}

// wrapText breaks text into lines of at most width columns at spaces, and
// breaks a word longer than a line wherever it has to.
func wrapText(text string, width int) []string {
	width = max(width, 1)

	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		for lipgloss.Width(word) > width {
			if line != "" {
				lines = append(lines, line)
				line = ""
			}
			head := []rune(word)
			n := len(head)
			for n > 0 && lipgloss.Width(string(head[:n])) > width {
				n--
			}
			n = max(n, 1)
			lines = append(lines, string(head[:n]))
			word = string(head[n:])
		}

		switch {
		case line == "":
			line = word
		case lipgloss.Width(line)+1+lipgloss.Width(word) <= width:
			line += " " + word
		default:
			lines = append(lines, line)
			line = word
		}
	}

	return append(lines, line)
}

// hint is one key hint of a footer. drop orders what goes when the footer
// does not fit, lowest first; 0 never goes: quitting and leaving a mode must
// stay on screen whatever the width.
type hint struct {
	text string
	drop int
}

// phraseHints splits a phrase that lists its keys three spaces apart and
// gives each its drop order, in the phrase's order.
func phraseHints(phrase string, drops ...int) []hint {
	parts := strings.Split(phrase, "   ")
	hints := make([]hint, len(parts))
	for i, part := range parts {
		hints[i] = hint{part, drops[min(i, len(drops)-1)]}
	}

	return hints
}

// fitKeyHints lays the hints out in width, dropping them by their order
// until the line fits.
func fitKeyHints(s styles, width int, hints ...hint) string {
	for dropped := 0; ; dropped++ {
		var kept []string
		last := true
		for _, h := range hints {
			if h.drop != 0 && h.drop <= dropped {
				continue
			}
			if h.drop > dropped {
				last = false
			}
			kept = append(kept, h.text)
		}

		line := keyHint(s, kept...)
		if lipgloss.Width(line) <= width || last {
			return line
		}
	}
}
