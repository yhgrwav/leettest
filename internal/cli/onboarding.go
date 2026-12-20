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
	"bufio"
	"fmt"
	"io"
	"strings"

	shr "github.com/yhgrwav/leettest/pkg/share"
)

const trainingCommands = `Try the same examples yourself (all reports are invented):

  leettest onboarding -save ./leettest-lesson
  leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/new.json
  leettest compare -max-p99-rise 30% leettest-lesson/base.json leettest-lesson/new.json
  leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/different.json
  leettest compare -max-capacity-drop 10% leettest-lesson/late.json leettest-lesson/capacity.json

For your own method, use the local run and comparison guides in the documentation.`

// Onboarding is a self-contained, offline lesson. Only a supplied stream is
// read, and a nil theme keeps scripted transcripts plain.
func Onboarding(input io.Reader, output io.Writer, theme *Theme) error {
	lesson := onboardingLesson{input: bufio.NewScanner(input), output: output, theme: theme}
	lesson.heading("LeetTest | Interactive onboarding")
	fmt.Fprintln(output, "Training data - no live requests. Choose a goal and practice reading results.")
	for !lesson.done {
		fmt.Fprintln(output, "\n  1  Check a release\n  2  Find a limit\n  s  Show reproducible commands\n  q  Quit")
		switch lesson.read() {
		case "1":
			lesson.release()
		case "2":
			lesson.capacity()
		case "s":
			fmt.Fprintln(output, trainingCommands)
		default:
			if !lesson.done {
				fmt.Fprintln(output, "Choose 1, 2, s or q.")
			}
		}
	}
	return lesson.input.Err()
}

type onboardingLesson struct {
	input  *bufio.Scanner
	output io.Writer
	theme  *Theme
	done   bool
}

func (l *onboardingLesson) heading(title string) {
	if l.theme != nil {
		title = newStyles(*l.theme).title.Render(title)
	}
	fmt.Fprintln(l.output, "\n"+title)
}

func (l *onboardingLesson) read() string {
	fmt.Fprint(l.output, "Choice > ")
	if !l.input.Scan() {
		l.done = true
		return ""
	}
	answer := strings.ToLower(strings.TrimSpace(l.input.Text()))
	if answer == "q" {
		l.done = true
	}
	return answer
}

func (l *onboardingLesson) question(prompt, expected, feedback string) bool {
	fmt.Fprintln(l.output, prompt)
	fmt.Fprintln(l.output, "  s  Skip to commands   q  Quit")
	for !l.done {
		answer := l.read()
		if l.done {
			return false
		}
		switch answer {
		case "s":
			fmt.Fprintln(l.output, trainingCommands)
			return false
		case expected:
			message := "Correct."
			if l.theme != nil {
				message = newStyles(*l.theme).good.Render(message)
			}
			fmt.Fprintln(l.output, message)
			return true
		default:
			message := "Try again. " + feedback
			if l.theme != nil {
				message = newStyles(*l.theme).warn.Render(message)
			}
			fmt.Fprintln(l.output, message)
		}
	}
	return false
}

func (l *onboardingLesson) compareRuns(base, nw RunFile, percent string) {
	limit, _ := shr.Parse(percent, "training limit")
	fmt.Fprintln(l.output)
	CompareRunsReport(l.output, base, nw, &limit, nil)
	fmt.Fprintln(l.output)
}

func (l *onboardingLesson) release() {
	l.heading("Release check | 1 of 2")
	base, revised, different := trainingRuns()
	fmt.Fprintln(l.output, "GET ITEM   base p99: 80 ms   new p99: 104 ms   allowed rise: 20%")
	if !l.question("Does this latency check pass?\n  1  Pass\n  2  Fail\n  3  No decision", "2", "The increase is measured relative to 80 ms.") {
		return
	}
	l.compareRuns(base, revised, "20%")
	fmt.Fprintln(l.output, "The p99 check fails. A latency check alone cannot decide overall release safety.")
	if !l.question("Keep the measurements. Which changed threshold will allow this exact increase?\n  1  20%\n  2  30%", "2", "The increase is (104 - 80) / 80, or 30%.") {
		return
	}
	l.compareRuns(base, revised, "30%")
	fmt.Fprintln(l.output, "At 30%, the configured check passes. The measured latency stayed the same.")
	l.heading("Release check | 2 of 2")
	fmt.Fprintln(l.output, "A third report has the same p99 but a different config fingerprint.")
	if !l.question("What should you do?\n  1  Roll back the release\n  2  Ignore the difference\n  3  Repeat with identical test conditions", "3", "A changed test configuration prevents a trustworthy comparison.") {
		return
	}
	l.compareRuns(base, different, "20%")
	fmt.Fprintln(l.output, "The comparison is unknown. Use a comparable pair to obtain a meaningful check again:")
	l.compareRuns(base, revised, "20%")
	l.finish()
}

func (l *onboardingLesson) capacity() {
	l.heading("Capacity check | 1 of 2")
	late, valid := trainingSearches()
	fmt.Fprintln(l.output, "Search step: 100 rps planned, 75 rps sent. The search is limited by the generator (analogous to generator_late in a plain run).")
	if !l.question("What is your next step?\n  1  Report the service limit as 75 rps\n  2  Fix generator conditions and repeat the search\n  3  Assume the service is overloaded", "2", "The generator missed its own schedule; the test cannot establish the service limit.") {
		return
	}
	limit, _ := shr.Parse("10%", "training limit")
	CompareSearchesReport(l.output, late, valid, &limit)
	fmt.Fprintln(l.output, "The generator-limited search confirmed no passing step. Its result cannot support a capacity claim about the target.")
	l.heading("Capacity check | 2 of 2")
	fmt.Fprintln(l.output, "A new valid teaching report has these steps (allowed failed calls: 1%):")
	for i := range valid.Report.Breakpoint.Runs {
		step := &valid.Report.Breakpoint.Runs[i]
		fmt.Fprintf(l.output, "  %-6s %3d rps   %d/%d calls failed\n", step.Kind, step.PlannedRPS, step.Report.Failed, step.Report.Sent)
	}
	fmt.Fprintln(l.output, "The probe confirmed recovery at 100 rps. The 300 rps step broke again on repeat.")
	if !l.question("Which is the last confirmed step that met the limit?\n  1  100 rps\n  2  200 rps\n  3  300 rps", "2", "Look for the highest step whose failed share stays within the limit.") {
		return
	}
	fmt.Fprintf(l.output, "Confirmed capacity: %s. The next tested step broke; the true transition may lie between the tested steps.\n", capacityText(reportCapacity(valid.Report)))
	l.finish()
}

func (l *onboardingLesson) finish() {
	title := "Lesson complete. Repeat any lesson or take the commands with you."
	if l.theme != nil {
		title = newStyles(*l.theme).good.Render(title)
	}
	fmt.Fprintln(l.output, "\n"+title)
	fmt.Fprintln(l.output, trainingCommands)
}
