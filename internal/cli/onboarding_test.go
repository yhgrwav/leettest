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
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/compare"
	shr "github.com/yhgrwav/leettest/pkg/share"
)

// Ground: contract — all tutorial cases remain available in scripted sessions.
func TestOnboardingPaths(t *testing.T) {
	var output bytes.Buffer
	input := strings.NewReader("1\n1\n2\n2\n1\n3\n2\n3\n1\n2\n2\nq\n")
	if err := Onboarding(input, &output, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Training data", "Try again", "30", "FAIL", "pass", "config_sha256", "unknown", "generator_late", "200 rps", "leettest onboarding -save"} {
		if !strings.Contains(output.String(), want) {
			t.Errorf("missing %q in %s", want, output.String())
		}
	}
}

// Ground: boundary — exit/EOF and skip must work without any further input.
func TestOnboardingExitAndSkip(t *testing.T) {
	for _, input := range []string{"", "q\n", "s\n", "1\ns\nq\n"} {
		var output bytes.Buffer
		if err := Onboarding(strings.NewReader(input), &output, nil); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(input, "s") && !strings.Contains(output.String(), "leettest compare") {
			t.Errorf("skip did not offer commands: %s", output.String())
		}
	}
}

// Ground: contract — saved reports are read by the actual comparison code and
// produce the promised verdicts, including equality at the permitted rise.
func TestOnboardingSavedExamples(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lesson")
	if err := SaveOnboarding(dir); err != nil {
		t.Fatal(err)
	}
	read := func(name string) ComparedReport {
		report, err := ReadReport(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	base, revised, mismatched := read("base.json"), read("new.json"), read("different.json")
	limit20, _ := shr.Parse("20%", "limit")
	limit30, _ := shr.Parse("30%", "limit")
	var output bytes.Buffer
	for _, item := range []struct {
		report     ComparedReport
		limit      *shr.Percent
		verdict    compare.Verdict
		comparable bool
	}{
		{revised, &limit20, compare.Fail, true}, {revised, &limit30, compare.Pass, true}, {mismatched, &limit20, compare.Unknown, false},
	} {
		result, _ := CompareRunsReport(&output, RunFile{Path: "base", Report: base.Run}, RunFile{Path: "candidate", Report: item.report.Run}, item.limit, nil)
		if result.Verdict != item.verdict || result.Comparable != item.comparable {
			t.Errorf("unexpected verdict: %+v", result)
		}
	}
	invalid, valid := read("late.json"), read("capacity.json")
	if capacity := reportCapacity(invalid.Search); capacity.Bound != compare.None {
		t.Errorf("invalid search yielded capacity: %+v", capacity)
	}
	if capacity := reportCapacity(valid.Search); capacity.Bound != compare.Exact || capacity.RPS != 200 {
		t.Errorf("valid search capacity: %+v", capacity)
	}
	step := invalid.Search.Breakpoint.Runs[0].Report
	if invalid.Search.Breakpoint.Outcome != "run_limit" || slices.Contains(invalid.Search.InvalidReasons, reasonGeneratorLate) || slices.Contains(step.InvalidReasons, reasonGeneratorLate) ||
		step.Outcome != OutcomeComplete || step.TailWaitCause == nil || *step.TailWaitCause != "generator" || step.NotSentGenerator != 250 || step.Methods[0].NotSentGenerator != 250 {
		t.Error("generator-limited search must carry the complete step and generator counters")
	}
	runs := valid.Search.Breakpoint.Runs
	if len(runs) != 5 || runs[3].Kind != "probe" || runs[3].PlannedRPS != 100 || runs[3].Recovered == nil || !*runs[3].Recovered || runs[4].Kind != "repeat" || runs[4].PlannedRPS != 300 || !runs[4].Broken {
		t.Error("broken step must be confirmed by recovery and repeat")
	}
	prior, err := os.ReadFile(filepath.Join(dir, "base.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = SaveOnboarding(dir); err == nil {
		t.Fatal("overwrote existing directory")
	}
	after, err := os.ReadFile(filepath.Join(dir, "base.json"))
	if err != nil || !bytes.Equal(prior, after) {
		t.Fatal("existing report changed")
	}
}
