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

package main

import (
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// capHitFixture makes a run invalid through the in-flight cap.
var capHitFixture = engine.CapHit{At: 2 * time.Second, Unsent: 7, OverDeadline: 9}

// Ground: contract — -report-html converts one local JSON report to HTML on
// stdout, exit 0, without a config or a target.
func TestHTMLReport_ConvertsRunExit0(t *testing.T) {
	path := okRun().write(t, t.TempDir(), "run.json")

	res := runCLI(t.Context(), t, 10*time.Second, "-report-html", path)

	wantExit(t, res, 0)
	if !strings.Contains(res.stdout, "<!DOCTYPE html>") || !strings.Contains(res.stdout, "</html>") {
		t.Errorf("stdout is not an HTML page:\n%s", res.stdout)
	}
	if strings.Contains(res.stdout, cmpTarget) {
		t.Errorf("the page names the target %s", cmpTarget)
	}
}

// Ground: contract — a search report converts too, in its own layout.
func TestHTMLReport_ConvertsBreakpointExit0(t *testing.T) {
	path := brokeAt(1000).write(t, t.TempDir(), "bp.json")

	res := runCLI(t.Context(), t, 10*time.Second, "-report-html", path)

	wantExit(t, res, 0)
	if !strings.Contains(res.stdout, "<!DOCTYPE html>") || !strings.Contains(res.stdout, "breakpoint") {
		t.Errorf("stdout is not a breakpoint HTML page:\n%s", res.stdout)
	}
}

// Ground: contract — a missing file is exit 1 with empty stdout and a stderr
// diagnostic naming the path.
func TestHTMLReport_MissingFileExit1EmptyStdout(t *testing.T) {
	res := runCLI(t.Context(), t, 10*time.Second, "-report-html", "no-such-report.json")

	wantExit(t, res, 1)
	if res.stdout != "" {
		t.Errorf("stdout must stay empty, got:\n%s", res.stdout)
	}
	if !strings.Contains(res.stderr, "no-such-report.json") {
		t.Errorf("stderr does not name the file: %s", res.stderr)
	}
}

// Ground: contract — malformed input is exit 1, empty stdout, a short stderr
// diagnostic that does not echo the input.
func TestHTMLReport_MalformedExit1EmptyStdout(t *testing.T) {
	dir := t.TempDir()
	path := writeReportFile(t, dir, "bad.json", nil) // writes "null"
	res := runCLI(t.Context(), t, 10*time.Second, "-report-html", path)

	wantExit(t, res, 1)
	if res.stdout != "" {
		t.Errorf("stdout must stay empty, got:\n%s", res.stdout)
	}
	if res.stderr == "" {
		t.Error("stderr must carry a diagnostic")
	}
}

// Ground: contract — conversion refuses load/config/output flags before any
// configuration is read: they would change nothing and nothing would say so.
func TestHTMLReport_ConflictingFlagsRefused(t *testing.T) {
	path := okRun().write(t, t.TempDir(), "run.json")
	conflicts := [][]string{
		{"-c", "whatever.yaml"},
		{"-output", "json"},
		{"-json-file", "out.json"},
		{"-histograms-file", "out.hg"},
		{"-plain"},
		{"-fake"},
		{"-dry-run"},
		{"-label", "k=v"},
		{"-lang", "ru"},
		{"-max-in-flight", "10"},
		{"-connect-timeout", "1s"},
		{"-metrics-listen", "127.0.0.1:9090"},
		{"-yes"},
	}
	for _, conflict := range conflicts {
		t.Run(conflict[0], func(t *testing.T) {
			args := append([]string{"-report-html", path}, conflict...)
			res := runCLI(t.Context(), t, 10*time.Second, args...)

			wantExit(t, res, 1)
			if res.stdout != "" {
				t.Errorf("stdout must stay empty, got:\n%s", res.stdout)
			}
			if !strings.Contains(res.stderr, conflict[0]) || !strings.Contains(res.stderr, "-report-html") {
				t.Errorf("stderr must name both flags: %s", res.stderr)
			}
		})
	}
}

// Ground: contract — an invalid measurement still converts with exit 0: the
// conversion's status never speaks for the measurement's.
func TestHTMLReport_InvalidMeasurementStillExit0(t *testing.T) {
	run := cli.JSONRun{
		Target: cmpTarget, Name: "svc", Version: cmpVersion, Outcome: cli.OutcomeInvalid,
		StartedAt: time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC),
		Run:       cli.RunReport{},
	}
	run.Run.CapHit = &capHitFixture
	path := writeReportFile(t, t.TempDir(), "invalid.json", cli.NewJSONReport(run))

	res := runCLI(t.Context(), t, 10*time.Second, "-report-html", path)

	wantExit(t, res, 0)
	if !strings.Contains(res.stdout, "invalid") {
		t.Errorf("the page must show the invalid outcome:\n%s", res.stdout)
	}
}

// Ground: contract — the conversion is asked for by either spelling of the
// flag, and an empty path is an error rather than an ordinary run.
func TestHTMLReport_FlagSpellings(t *testing.T) {
	path := okRun().write(t, t.TempDir(), "run.json")

	wantExit(t, runCLI(t.Context(), t, 10*time.Second, "--report-html="+path), 0)

	res := runCLI(t.Context(), t, 10*time.Second, "-report-html=")
	wantExit(t, res, 1)
	if !strings.Contains(res.stderr, "-report-html") {
		t.Errorf("stderr does not name the flag: %s", res.stderr)
	}
}
