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
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// writePassConfig writes a one-call config for the fake target: rps for
// duration, with the call's own lines (timeout, pass) as given.
func writePassConfig(t *testing.T, rps int, duration, callLines string) string {
	t.Helper()

	host, port, err := net.SplitHostPort(closedPort(t))
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	cfg := fmt.Sprintf(`app:
  target:
    ip: %s
    port: %s
  tls: false
load:
  calls:
    - method: %s
      rps: %d
      duration: %s
%s`, host, port, checkMethod, rps, duration, callLines)

	path := filepath.Join(t.TempDir(), "leettest.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

// runFake runs the config against the fake target with a 200 ms answer and no
// jitter, so the p99 is 200 ms and a bit on any machine. The flags after are
// the test's own and win.
func runFake(t *testing.T, cfg string, flags ...string) (res result, report map[string]any) {
	t.Helper()

	args := append([]string{"-fake", "-fake-delay", "200ms", "-fake-jitter", "0", "-output", "json"}, flags...)
	res = runCLI(t.Context(), t, 30*time.Second, append(args, "-c", cfg)...)
	if res.stdout == "" {
		return res, nil
	}

	return res, decodeOnly(t, res.stdout)
}

// verdicts are the thresholds of the JSON report by key.
func verdicts(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()

	rows, ok := jsonAt(t, out, "thresholds").([]any)
	if !ok {
		t.Fatalf("thresholds = %v, want an array", out["thresholds"])
	}

	byKey := map[string]map[string]any{}
	for _, r := range rows {
		row := r.(map[string]any)
		byKey[row["key"].(string)] = row
	}

	return byKey
}

func wantExit(t *testing.T, res result, code int) {
	t.Helper()

	if got := exitCode(res.err); got != code {
		t.Fatalf("exit code %d (%v), want %d\nstderr: %s", got, res.err, code, res.stderr)
	}
}

func wantVerdict(t *testing.T, rows map[string]map[string]any, key, verdict string) {
	t.Helper()

	row, ok := rows[key]
	if !ok {
		t.Fatalf("no %s threshold in %v", key, rows)
	}
	if row["verdict"] != verdict {
		t.Errorf("%s: verdict %v (reason %v), want %s", key, row["verdict"], row["reason"], verdict)
	}
}

// skipIfTheGeneratorDecided skips the test when the run could not test the
// limit because the generator itself was late (issue #290): the report names
// the generator twice, as the wait behind the tail and as the reason of the
// verdict, so the product was right to call the run undecided and the test's
// premise (a machine that is not loaded) did not hold. The skip is as narrow as
// that: exit 2, an invalid run, the generator named both ways. Any other result
// returns and the asserts after it run as before, a wrong verdict included.
//
// One more case, exit 0: a search that ended early at a step the generator held
// back (searchCutByTheGenerator). Its limit can still pass on the steps held
// before that one, so the verdict is right, but the test's premise (the search
// reaches its last step) did not hold.
func skipIfTheGeneratorDecided(t *testing.T, res result, out map[string]any) {
	t.Helper()

	if out == nil {
		return
	}
	switch exitCode(res.err) {
	case 2:
		if detail, ok := generatorDecided(out); ok {
			t.Skipf("the generator was late, the run could not test the limit: %s", detail)
		}
	case 0:
		if last, report, ok := searchCutByTheGenerator(out); ok {
			t.Skipf("the generator was late, the search ended early: the step at %v rps: start-lag p99 %s, %v sent",
				last["planned_rps"], lagP99(report), report["sent"])
		}
	}
}

// generatorDecided says a report is the one skipIfTheGeneratorDecided skips,
// with the numbers that show it: the start-lag p99, the counts of the verdict.
// A plain run names the generator in `reason`; a search ends at the step the
// generator held back (outcome run_limit, why generator) and its limit is then
// unknown for run_limit.
func generatorDecided(out map[string]any) (detail string, ok bool) {
	rows, _ := out["thresholds"].([]any)

	switch out["mode"] {
	case "run":
		if out["outcome"] != "invalid" || out["tail_wait_cause"] != "generator" {
			return "", false
		}
		for _, r := range rows {
			if row, _ := r.(map[string]any); row["verdict"] == "unknown" && row["reason"] == "generator" {
				counts := ""
				if row["total"] != nil {
					counts = fmt.Sprintf(": bad %v of %v", row["bad"], row["total"])
				}

				return fmt.Sprintf("start-lag p99 %s, %v sent, %v unknown%s", lagP99(out), out["sent"], row["key"], counts), true
			}
		}
	case "breakpoint":
		last, report, cut := searchCutByTheGenerator(out)
		if !cut {
			return "", false
		}
		for _, r := range rows {
			if row, _ := r.(map[string]any); row["verdict"] == "unknown" && row["reason"] == "run_limit" {
				return fmt.Sprintf("the step at %v rps: start-lag p99 %s, %v sent, %v limit not decided",
					last["planned_rps"], lagP99(report), report["sent"], row["key"]), true
			}
		}
	}

	return "", false
}

// searchCutByTheGenerator says the search ended at a step the generator held
// back: outcome run_limit, why generator, and the last step's own report names
// the generator as the wait behind its tail. It returns that step and its
// report.
func searchCutByTheGenerator(out map[string]any) (last, report map[string]any, ok bool) {
	bp, _ := out["breakpoint"].(map[string]any)
	runs, _ := bp["runs"].([]any)
	if bp["outcome"] != "run_limit" || bp["why"] != "generator" || len(runs) == 0 {
		return nil, nil, false
	}
	last, _ = runs[len(runs)-1].(map[string]any)
	report, _ = last["report"].(map[string]any)

	return last, report, report["tail_wait_cause"] == "generator"
}

// optionalJSON is the JSON report of a run that wrote one, nil for a run that
// wrote none, so the exit code is asserted first.
func optionalJSON(t *testing.T, res result) map[string]any {
	t.Helper()

	if res.stdout == "" {
		return nil
	}

	return decodeOnly(t, res.stdout)
}

// lagP99 is the start-lag p99 of a run's report, for a skip message.
func lagP99(report map[string]any) string {
	lag, _ := report["start_lag"].(map[string]any)
	p99, _ := lag["p99"].(map[string]any)
	ns, ok := p99["ns"].(float64)
	if !ok {
		return "n/a"
	}

	return time.Duration(ns).Round(time.Microsecond).String()
}

const (
	p99Within = "      timeout: 2s\n      pass:\n        p99: 1s\n        errors: 1%\n"
	p99Over   = "      timeout: 2s\n      pass:\n        p99: 50ms\n        errors: 1%\n"
)

// Ground: contract — the whole path on the fake target, a p99 of 200 ms and a
// bit: a limit above it passes and the code is 0, with the verdicts in the
// report; a limit below it is exit 4 and the run is still a complete one.
func TestThresholds_AP99WithinTheLimitExits0AndOverItExits4(t *testing.T) {
	t.Run("within the limit", func(t *testing.T) {
		res, out := runFake(t, writePassConfig(t, 250, "600ms", p99Within))
		skipIfTheGeneratorDecided(t, res, out)
		wantExit(t, res, 0)
		rows := verdicts(t, out)
		wantVerdict(t, rows, "p99", "pass")
		wantVerdict(t, rows, "errors", "pass")
		if out["outcome"] != "complete" {
			t.Errorf("outcome = %v, want complete", out["outcome"])
		}
		if us, _ := rows["p99"]["limit_us"].(float64); us != 1e6 {
			t.Errorf("limit_us = %v, want 1000000", rows["p99"]["limit_us"])
		}
	})

	t.Run("over the limit", func(t *testing.T) {
		res, out := runFake(t, writePassConfig(t, 250, "600ms", p99Over))
		skipIfTheGeneratorDecided(t, res, out)
		wantExit(t, res, 4)
		if !errors.Is(res.err, ErrThresholdsFailed) {
			t.Errorf("err = %v, want ErrThresholdsFailed", res.err)
		}
		rows := verdicts(t, out)
		wantVerdict(t, rows, "p99", "fail")
		wantVerdict(t, rows, "errors", "pass")
		if out["outcome"] != "complete" {
			t.Errorf("outcome = %v, want complete: the run finished, the limit was missed", out["outcome"])
		}
		if got := jsonAt(t, out, "invalid_reasons").([]any); len(got) != 0 {
			t.Errorf("invalid_reasons = %v, want none for a missed limit", got)
		}
	})
}

// Ground: contract — the text report ends with the block, with the verdict
// the code stands for, and the error line says which kind of failure it was.
func TestThresholds_TheTextReportEndsWithTheBlock(t *testing.T) {
	cfg := writePassConfig(t, 250, "600ms", "      timeout: 2s\n      pass:\n        errors: 50%\n")
	res := runCLI(t.Context(), t, 30*time.Second, "-fake", "-fake-delay", "50ms", "-fake-fail-ratio", "1", "-c", cfg)

	wantExit(t, res, 4)
	i := strings.Index(res.stdout, "Thresholds:")
	if i < 0 || !strings.Contains(res.stdout[i:], "FAILED") || !strings.Contains(res.stdout[i:], "errors") {
		t.Errorf("stdout lacks the failed Thresholds block:\n%s", res.stdout)
	}
	if i >= 0 && strings.Contains(res.stdout[:i], "FAILED") {
		t.Errorf("FAILED before the block: it is the last thing in the report")
	}
}

// Ground: boundary — a share of failures exactly at the limit passes, one
// over it fails. All the calls fail on the fake target (the share is 100%),
// and none (0%): the limits 100% and 0% are exactly on them, 99.9% is under
// the first.
func TestThresholds_ErrorsExactlyOnTheLimitPass(t *testing.T) {
	for _, tc := range []struct {
		name  string
		fail  string
		limit string
		code  int
		want  string
	}{
		{"all failed, limit 100%", "1", "100%", 0, "pass"},
		{"all failed, limit 99.9%", "1", "99.9%", 4, "fail"},
		{"none failed, limit 0%", "0", "0%", 0, "pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := writePassConfig(t, 250, "600ms", "      timeout: 2s\n      pass:\n        errors: "+tc.limit+"\n")
			res, out := runFake(t, cfg, "-fake-delay", "20ms", "-fake-fail-ratio", tc.fail)

			skipIfTheGeneratorDecided(t, res, out)
			wantExit(t, res, tc.code)
			wantVerdict(t, verdicts(t, out), "errors", tc.want)
			if row := verdicts(t, out)["errors"]; row["limit_percent"] != tc.limit {
				t.Errorf("%s: limit_percent = %v, want %q as written", tc.name, row["limit_percent"], tc.limit)
			}
		})
	}
}

// Ground: contract — calls that timed out are in the tail with a lower bound
// of the timeout: over a 50 ms limit, so the limit is missed (4), not
// undecided; the bound is a lower bound in the report. Every call times out
// here, so errors: 100% is the limit that lets only the latency decide.
func TestThresholds_TimeoutsInTheTailMissTheLimit(t *testing.T) {
	cfg := writePassConfig(t, 250, "600ms", "      timeout: 100ms\n      pass:\n        p99: 50ms\n        errors: 100%\n")
	res, out := runFake(t, cfg, "-fake-delay", "3s")

	wantExit(t, res, 4)
	rows := verdicts(t, out)
	wantVerdict(t, rows, "p99", "fail")
	wantVerdict(t, rows, "errors", "pass")
	if value, _ := rows["p99"]["value"].(map[string]any); value["lower_bound"] != true {
		t.Errorf("value = %v, want a lower bound", rows["p99"]["value"])
	}
}

// Ground: contract — a limit that cannot be decided makes the run invalid,
// exit 2, and the JSON says which: p999 needs 1000 answers, and half the calls
// fail, so a 1500-call run holds about 750 of them. A limit that is missed in
// the same run takes the code to 4: a miss is a finding, an unknown is not.
func TestThresholds_AnUndecidedLimitIsExit2AndAMissOutranksIt(t *testing.T) {
	t.Run("undecided", func(t *testing.T) {
		cfg := writePassConfig(t, 1000, "1500ms", "      timeout: 3s\n      pass:\n        p999: 2s\n        errors: 100%\n")
		res, out := runFake(t, cfg, "-fake-fail-ratio", "0.5")

		skipIfTheGeneratorDecided(t, res, out)
		wantExit(t, res, 2)
		rows := verdicts(t, out)
		wantVerdict(t, rows, "p999", "unknown")
		if rows["p999"]["reason"] != "few_observations" {
			t.Errorf("reason = %v, want few_observations", rows["p999"]["reason"])
		}
		if out["outcome"] != "invalid" {
			t.Errorf("outcome = %v, want invalid", out["outcome"])
		}
		if got := jsonAt(t, out, "invalid_reasons").([]any); !slices.Equal(got, []any{"thresholds_undecided"}) {
			t.Errorf("invalid_reasons = %v, want [thresholds_undecided]", got)
		}
	})

	t.Run("a miss outranks it", func(t *testing.T) {
		cfg := writePassConfig(t, 1000, "1500ms", "      timeout: 3s\n      pass:\n        p999: 2s\n        errors: 10%\n")
		res, out := runFake(t, cfg, "-fake-fail-ratio", "0.5")

		skipIfTheGeneratorDecided(t, res, out)
		wantExit(t, res, 4)
		rows := verdicts(t, out)
		wantVerdict(t, rows, "errors", "fail")
		wantVerdict(t, rows, "p999", "unknown")
		if out["outcome"] != "complete" {
			t.Errorf("outcome = %v, want complete", out["outcome"])
		}
	})
}

// Ground: contract — a run stopped by Ctrl-C is 3 whatever the limits would
// say: they are not checked, each is unknown for that reason, and the run
// is not invalid for it.
func TestThresholds_AStoppedRunChecksNothing(t *testing.T) {
	cfg := writePassConfig(t, 50, "1m", "      timeout: 300ms\n      pass:\n        p99: 200ms\n        errors: 100%\n")
	res := runSignalledOn(t, cfg, func(stops, _ chan<- struct{}) { stops <- struct{}{} },
		"-output", "json", "-label", "case=soft-stop")

	wantExit(t, res, 3)
	out := decodeOnly(t, res.stdout)
	if got, want := passportOf(t, out)["config_sha256"], fileSHA(t, cfg); got != want {
		t.Errorf("passport.config_sha256 = %v, want %s", got, want)
	}
	wantLabels(t, out, map[string]string{"case": "soft-stop"})
	rows := verdicts(t, out)
	for _, key := range []string{"p99", "errors"} {
		wantVerdict(t, rows, key, "unknown")
		if rows[key]["reason"] != "incomplete" {
			t.Errorf("%s: reason = %v, want incomplete", key, rows[key]["reason"])
		}
	}
	if out["outcome"] != "incomplete" {
		t.Errorf("outcome = %v, want incomplete", out["outcome"])
	}
	if got := jsonAt(t, out, "invalid_reasons").([]any); len(got) != 0 {
		t.Errorf("invalid_reasons = %v, want none for a stopped run", got)
	}
}

// Ground: contract — a run with no pass section is as it was: no block in
// the text, and `thresholds` null in the JSON, the same word as for what the
// run did not produce, with exit 0 however the target answered.
func TestThresholds_WithoutPassNothingChanges(t *testing.T) {
	cfg := writePassConfig(t, 250, "600ms", "      timeout: 2s\n")

	res, out := runFake(t, cfg, "-fake-fail-ratio", "1")
	wantExit(t, res, 0)
	if got := jsonAt(t, out, "thresholds"); got != nil {
		t.Errorf("thresholds = %v, want null", got)
	}

	res = runCLI(t.Context(), t, 30*time.Second, "-fake", "-fake-fail-ratio", "1", "-c", cfg)
	wantExit(t, res, 0)
	if strings.Contains(res.stdout, "Thresholds") {
		t.Errorf("a run with no pass section prints a block:\n%s", res.stdout)
	}
}

// Ground: contract — a config that cannot be checked is exit 1 before the run,
// naming the key; no report.
func TestThresholds_ABadPassSectionIsExit1(t *testing.T) {
	for name, tc := range map[string]struct{ lines, word string }{
		"latency without errors": {"      timeout: 2s\n      pass:\n        p99: 200ms\n", "errors"},
		"unknown key":            {"      timeout: 2s\n      pass:\n        p98: 200ms\n        errors: 1%\n", "p98"},
		"limit over the timeout": {"      timeout: 100ms\n      pass:\n        p99: 200ms\n        errors: 1%\n", "timeout"},
		"percent without sign":   {"      timeout: 2s\n      pass:\n        errors: 0.5\n", "errors"},
	} {
		res := runCLI(t.Context(), t, 10*time.Second, "-fake", "-c", writePassConfig(t, 250, "600ms", tc.lines))

		wantExit(t, res, 1)
		if res.err == nil || !strings.Contains(res.err.Error(), tc.word) || res.stdout != "" {
			t.Errorf("%s: err %v stdout %q, want an error naming %q and no report", name, res.err, res.stdout, tc.word)
		}
	}
}

// Ground: contract — in a search the limit is on the rate held. The fake
// target never breaks, so the search holds every step up to 625: a limit at 500
// passes (0); a p99_limit under the fake's latency breaks the first step,
// nothing is held, and the same limit is missed (4). The search's own outcome
// stays what it was.
func TestThresholds_ASearchIsDecidedByWhatItHeld(t *testing.T) {
	section := func(extra string) string {
		return "  breakpoint:\n    from: 400\n    to: 640\n    settle: 50ms\n    hold: 300ms\n" + extra + "    pass:\n      held_rps: 500\n"
	}

	t.Run("held up to the limit", func(t *testing.T) {
		// The steps now measure a p99: a generous p99_limit stands in for the
		// knee, which this test is not about.
		res := runCLI(t.Context(), t, 60*time.Second, "-fake", "-output", "json",
			"-c", writeSearchOf(t, closedPort(t), section("    p99_limit: 1s\n"), "200ms", checkMethod))
		skipIfTheGeneratorDecided(t, res, optionalJSON(t, res))
		wantExit(t, res, 0)
		out := decodeOnly(t, res.stdout)
		rows := verdicts(t, out)
		wantVerdict(t, rows, "held_rps", "pass")
		if got := jsonAt(t, out, "breakpoint", "outcome"); got == "run_limit" {
			// The search ended early (a run limit) and the guard above did not see
			// the generator behind it: its own fields do not show a starved
			// generator, so this test cannot say it was one. What it can still
			// check is that the limit passed on what was held, at 500 or more; the
			// full 625 and held_all are asserted only for a search that went to the end.
			if held, _ := rows["held_rps"]["held_rps"].(float64); held < 500 {
				t.Errorf("held_rps threshold %v after a run limit, want held at least 500", rows["held_rps"])
			}

			return
		}
		if rows["held_rps"]["limit_rps"] != 500.0 || rows["held_rps"]["held_rps"] != 625.0 {
			t.Errorf("held_rps threshold %v, want limit 500, held 625", rows["held_rps"])
		}
		if got := jsonAt(t, out, "breakpoint", "outcome"); got != "held_all" {
			t.Errorf("breakpoint.outcome = %v, want held_all", got)
		}
	})

	t.Run("broke at the first step", func(t *testing.T) {
		res := runCLI(t.Context(), t, 60*time.Second, "-fake", "-fake-delay", "30ms", "-fake-jitter", "0", "-output", "json",
			"-c", writeSearchOf(t, closedPort(t), section("    p99_limit: 5ms\n"), "200ms", checkMethod))
		skipIfTheGeneratorDecided(t, res, optionalJSON(t, res))
		wantExit(t, res, 4)
		out := decodeOnly(t, res.stdout)
		wantVerdict(t, verdicts(t, out), "held_rps", "fail")
		if got := jsonAt(t, out, "breakpoint", "outcome"); got != "broke_at_first" {
			t.Errorf("breakpoint.outcome = %v, want broke_at_first", got)
		}
	})
}

// Ground: boundary — the guard skips a search that passed its limit on an early
// end only when the report names the generator twice (the search's why and the
// last step's tail); a search that ended for another reason, one that went to
// the end, and an invalid run (exit 2) are not skipped by that rule.
func TestSkipIfTheGeneratorDecided_AnEarlyEndedSearchIsSkippedOnlyForTheGenerator(t *testing.T) {
	search := func(outcome, why string, tail any) map[string]any {
		return map[string]any{
			"mode": "breakpoint",
			"breakpoint": map[string]any{
				"outcome": outcome,
				"why":     why,
				"runs": []any{
					map[string]any{"planned_rps": 50.0, "report": map[string]any{"tail_wait_cause": nil}},
					map[string]any{"planned_rps": 79.0, "report": map[string]any{"tail_wait_cause": tail, "sent": 10.0}},
				},
			},
		}
	}

	for name, tc := range map[string]struct {
		out     map[string]any
		err     error
		skipped bool
	}{
		"cut by the generator":                 {search("run_limit", "generator", "generator"), nil, true},
		"cut, the why is not the generator":    {search("run_limit", "connection", "generator"), nil, false},
		"cut, the tail names no generator":     {search("run_limit", "generator", nil), nil, false},
		"cut, the tail names the stream":       {search("run_limit", "generator", "stream"), nil, false},
		"went to the end":                      {search("held_all", "generator", "generator"), nil, false},
		"invalid run, the verdict not unknown": {search("run_limit", "generator", "generator"), ErrInvalidRun, false},
	} {
		t.Run(name, func(t *testing.T) {
			reached := false
			t.Run("guard", func(t *testing.T) {
				skipIfTheGeneratorDecided(t, result{err: tc.err}, tc.out)
				reached = true
			})

			if reached == tc.skipped {
				t.Errorf("the guard let the test go on = %v, want %v", reached, !tc.skipped)
			}
		})
	}
}

// Ground: contract — the code of a plain run is its own result first (an error,
// invalid, stopped), then the limits: a miss is 4 even beside an undecided
// one, an undecided one alone is 2, and a run that is already invalid or
// short is not made 4 by a limit.
func TestRunResult_TheLimitsDecideTheCodeOfAFinishedRun(t *testing.T) {
	res := func(v threshold.Verdict, reason threshold.Reason) threshold.Result {
		return threshold.Result{Method: checkMethod, Key: threshold.P99, Verdict: v, Reason: reason}
	}
	pass := res(threshold.VerdictPass, "")
	miss := res(threshold.VerdictFail, "")
	unknown := res(threshold.VerdictUnknown, threshold.ReasonGenerator)

	for _, tc := range []struct {
		name   string
		report engine.Report
		limits []threshold.Result
		want   error
	}{
		{"no limits", engine.Report{}, nil, nil},
		{"all pass", engine.Report{}, []threshold.Result{pass, pass}, nil},
		{"a miss", engine.Report{}, []threshold.Result{pass, miss}, ErrThresholdsFailed},
		{"a miss beside an undecided", engine.Report{}, []threshold.Result{unknown, miss}, ErrThresholdsFailed},
		{"undecided", engine.Report{}, []threshold.Result{pass, unknown}, ErrInvalidRun},
		{"undecided few observations", engine.Report{}, []threshold.Result{res(threshold.VerdictUnknown, threshold.ReasonFewObservations)}, ErrInvalidRun},
		{"stopped", engine.Report{Incomplete: true}, []threshold.Result{res(threshold.VerdictUnknown, threshold.ReasonIncomplete)}, ErrIncomplete},
		{"invalid", engine.Report{CapHit: &engine.CapHit{Unsent: 1}}, []threshold.Result{res(threshold.VerdictUnknown, threshold.ReasonInvalid)}, ErrInvalidRun},
		{"invalid outranks a miss", engine.Report{CapHit: &engine.CapHit{Unsent: 1}}, []threshold.Result{miss}, ErrInvalidRun},
	} {
		got := runResult(cli.RunReport{Report: tc.report, Thresholds: tc.limits}, nil)
		if !errors.Is(got, tc.want) || (tc.want == nil && got != nil) {
			t.Errorf("%s: err = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Ground: contract — the same for a search, with its outcome in place of the
// report's flags: findings and a run_limit that held enough are decided by the
// limit; a run_limit that held too little is undecided (2); invalid and stopped
// stay 2 and 3.
func TestSearchResult_TheLimitDecidesTheCodeOfAFinishedSearch(t *testing.T) {
	res := func(v threshold.Verdict, reason threshold.Reason) []threshold.Result {
		return []threshold.Result{{Key: threshold.HeldRPS, Verdict: v, Reason: reason}}
	}

	for _, tc := range []struct {
		name    string
		outcome breakpoint.Outcome
		limits  []threshold.Result
		want    error
	}{
		{"held all, no limits", breakpoint.HeldThroughout, nil, nil},
		{"held enough", breakpoint.BrokeBetween, res(threshold.VerdictPass, ""), nil},
		{"held too little", breakpoint.BrokeBetween, res(threshold.VerdictFail, ""), ErrThresholdsFailed},
		{"broke at the first step", breakpoint.BrokeAtFirst, res(threshold.VerdictFail, ""), ErrThresholdsFailed},
		{"run limit, held enough", breakpoint.RunLimit, res(threshold.VerdictPass, ""), nil},
		{"run limit, held too little", breakpoint.RunLimit, res(threshold.VerdictUnknown, threshold.ReasonRunLimit), ErrInvalidRun},
		{"stopped", breakpoint.Stopped, res(threshold.VerdictUnknown, threshold.ReasonIncomplete), ErrIncomplete},
		{"invalid", breakpoint.Invalid, res(threshold.VerdictUnknown, threshold.ReasonInvalid), ErrInvalidRun},
	} {
		got := searchResult(tc.outcome, tc.limits)
		if !errors.Is(got, tc.want) || (tc.want == nil && got != nil) {
			t.Errorf("%s: err = %v, want %v", tc.name, got, tc.want)
		}
	}

	// Without limits the search is what it was.
	for _, outcome := range []breakpoint.Outcome{
		breakpoint.BrokeBetween, breakpoint.BrokeAtFirst, breakpoint.HeldThroughout, breakpoint.RunLimit,
		breakpoint.Invalid, breakpoint.Stopped,
	} {
		if got, want := exitCode(searchResult(outcome, nil)), searchExitCode(outcome); got != want {
			t.Errorf("outcome %d with no limits: exit %d, want %d", outcome, got, want)
		}
	}
}

// Ground: contract — 4 is a finished run that missed a limit, and its JSON
// outcome is complete: the exit code and the outcome stay one fact.
func TestExitCode_AMissedLimitIs4(t *testing.T) {
	for _, err := range []error{ErrThresholdsFailed, fmt.Errorf("run: %w", ErrThresholdsFailed)} {
		if got := exitCode(err); got != 4 {
			t.Errorf("exitCode(%v) = %d, want 4", err, got)
		}
		if outcome, ok := outcomeOf(err); outcome != "complete" || !ok {
			t.Errorf("outcomeOf(%v) = %q (%v), want complete", err, outcome, ok)
		}
	}
	// The codes of the other outcomes stay.
	for err, want := range map[error]int{ErrInvalidRun: 2, ErrIncomplete: 3, errors.New("config"): 1} {
		if got := exitCode(err); got != want {
			t.Errorf("exitCode(%v) = %d, want %d", err, got, want)
		}
	}
}
