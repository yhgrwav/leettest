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

package report_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/report"
	"github.com/yhgrwav/leettest/pkg/share"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

const (
	htmlMethod  = "/pkg.Svc/Do"
	htmlTarget  = "10.0.0.1:50051"
	htmlVersion = "v0.3.0"
)

var htmlStarted = time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)

// htmlPassport is a passport that does not depend on the machine the test runs on.
func htmlPassport() *cli.Passport {
	p := cli.NewPassport(strings.Repeat("a", 64), map[string]string{"secret-label": "do-not-share"}, nil)
	p.OS, p.Arch, p.NumCPU, p.GOMAXPROCS, p.GoVersion = "linux", "amd64", 8, 8, "go1.27.1"

	return p
}

// htmlRun is a complete run of one method: 1000 sent, 10 failed, exact p99
// 100ms, warm-up apart, no limits set.
func htmlRun() cli.JSONRun {
	return cli.JSONRun{
		Target: htmlTarget, Name: "svc", Version: htmlVersion, Outcome: cli.OutcomeComplete,
		StartedAt: htmlStarted,
		Run: cli.RunReport{
			Report: engine.Report{
				Duration: 10 * time.Second, Planned: 10 * time.Second, Warmup: time.Second,
				Sent: 1000, Failed: 10, NotSent: 3, NotSentGenerator: 2, NotSentStream: 1,
				WarmupSent: 50, WarmupFailed: 1,
				Methods: []engine.MethodReport{{
					Method: htmlMethod, GRPCMethod: htmlMethod, Sent: 1000, Failed: 10,
					RPS: 100, Timeout: 500 * time.Millisecond, RPSLow: 100, RPSHigh: 100,
					PlannedDuration: 10 * time.Second, Latencies: 990,
					P50: metrics.Quantile{Value: 10 * time.Millisecond, Exact: true, Defined: true},
					P99: metrics.Quantile{Value: 100 * time.Millisecond, Exact: true, Defined: true},
					Max: metrics.Quantile{Value: 120 * time.Millisecond, Exact: true, Defined: true},
					Warmup: &engine.WarmupReport{Calls: 49,
						P50: metrics.Quantile{Value: 9 * time.Millisecond, Exact: true, Defined: true}},
				}},
			},
			Passport: htmlPassport(),
		},
	}
}

// writeHTMLFixture puts raw bytes in dir/name and returns the path.
func writeHTMLFixture(t *testing.T, dir, name string, raw []byte) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}

	return path
}

// marshalFixture writes v as JSON into dir/name and returns the path.
func marshalFixture(t *testing.T, dir, name string, v any) string {
	t.Helper()

	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal %s: %v", name, err)
	}

	return writeHTMLFixture(t, dir, name, raw)
}

// convert runs ToHTML on path into a buffer and fails the test on an error.
func convert(t *testing.T, path string) string {
	t.Helper()

	var buf bytes.Buffer
	if err := report.ToHTML(&buf, path); err != nil {
		t.Fatalf("ToHTML(%s): %v", path, err)
	}

	return buf.String()
}

// wantIn fails unless out contains every wanted substring.
func wantIn(t *testing.T, out string, wants ...string) {
	t.Helper()

	for _, want := range wants {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q\n%s", want, out)
		}
	}
}

// wantOut fails when out contains any forbidden substring.
func wantOut(t *testing.T, out string, forbids ...string) {
	t.Helper()

	for _, forbid := range forbids {
		if strings.Contains(out, forbid) {
			t.Errorf("output must not contain %q\n%s", forbid, out)
		}
	}
}

// Ground: contract — a valid run converts to a self-contained UTF-8 page
// whose head leads with mode, start time, generator version and validity.
func TestToHTML_RunSkeletonAndHeader(t *testing.T) {
	path := marshalFixture(t, t.TempDir(), "run.json", cli.NewJSONReport(htmlRun()))
	out := convert(t, path)

	wantIn(t, out,
		"<!DOCTYPE html>", `<html lang="en">`, `charset="utf-8"`, "<style>", "</html>",
		"<h1", "<h2", "<table", "<caption",
		"run", htmlStarted.Format(time.RFC3339Nano), htmlVersion, "complete",
	)
	wantOut(t, out, "<script", "http://", "https://")
}

// Ground: contract — the allowlist: target addresses, machine passport, raw
// settings, metadata refresh and free-form notes never reach the page.
func TestToHTML_ExcludesTargetPassportSettingsNotes(t *testing.T) {
	run := htmlRun()
	run.Run.MetadataRefresh = &cli.MetadataRefresh{Every: time.Minute, Reads: 3, Failures: 1, LastError: "secret-refresh-error"}
	path := marshalFixture(t, t.TempDir(), "run.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantOut(t, out,
		htmlTarget, "10.0.0.1", "50051",
		"config_sha256", "do-not-share", "secret-label", "go1.27.1",
		"max_in_flight", `"settings"`, "secret-refresh-error",
		`"schema_version"`, // no embedded JSON
	)
}

// Ground: contract — all displayed data is escaped: a markup-like method
// name renders literally and cannot execute.
func TestToHTML_EscapesHostileNames(t *testing.T) {
	run := htmlRun()
	hostile := `/pkg.<script>alert(1)</script>/Do&"x"`
	run.Name = `<img src=x onerror=alert(1)>`
	run.Run.Report.Methods[0].Method = hostile
	run.Run.Report.Methods[0].GRPCMethod = hostile
	path := marshalFixture(t, t.TempDir(), "run.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantOut(t, out, "<script", "<img", "onerror=")
	wantIn(t, out, "&lt;script&gt;", "&lt;img", "&amp;")
}

// Ground: contract — counts stay integers past binary64's exact range:
// 9007199254740993 (2^53+1) prints digit-exact, never rounded through float64.
func TestToHTML_BigCounterSurvivesDigitExact(t *testing.T) {
	raw := `{
		"schema_version": 1, "mode": "run", "leettest_version": "v0.3.0",
		"name": "big", "outcome": "complete", "invalid_reasons": [],
		"started_at": "2026-10-01T10:00:00Z",
		"sent": 9007199254740993, "failed": 0, "aborted": 0, "not_sent": 0,
		"methods": [], "scenarios": [], "thresholds": null
	}`
	path := writeHTMLFixture(t, t.TempDir(), "big.json", []byte(raw))
	out := convert(t, path)

	wantIn(t, out, "9007199254740993")
	wantOut(t, out, "9007199254740992", "9007199254741000")
}

// Ground: contract — zero and unavailable are different facts: a measured 0
// prints as 0, a null percentile prints as unavailable, never as 0.
func TestToHTML_ZeroIsNotUnavailable(t *testing.T) {
	raw := `{
		"schema_version": 1, "mode": "run", "leettest_version": "v0.3.0",
		"name": "zero", "outcome": "complete", "invalid_reasons": [],
		"started_at": "2026-10-01T10:00:00Z",
		"sent": 0, "failed": 0, "aborted": 0, "not_sent": 0,
		"methods": [{
			"method": "/pkg.Svc/Zero", "grpc_method": "/pkg.Svc/Zero",
			"sent": 0, "failed": 0, "observations": 0,
			"latency": {"min": null, "p50": {"us": 0, "ns": 0, "lower_bound": false},
				"p90": null, "p95": null, "p99": null, "p999": null, "max": null}
		}],
		"scenarios": [], "thresholds": null
	}`
	path := writeHTMLFixture(t, t.TempDir(), "zero.json", []byte(raw))
	out := convert(t, path)

	wantIn(t, out, "unavailable")
	if !strings.Contains(out, ">0<") && !strings.Contains(out, ">0 ") && !strings.Contains(out, "0us") {
		t.Errorf("a measured zero must print as 0 somewhere:\n%s", out)
	}
}

// Ground: contract — a lower-bound percentile keeps its qualifier: the real
// tail lies above the printed value, and the page says so in words.
func TestToHTML_LowerBoundKeepsQualifier(t *testing.T) {
	run := htmlRun()
	run.Run.Report.Methods[0].P99 = metrics.Quantile{Value: 500 * time.Millisecond, Exact: false, Defined: true}
	run.Run.Report.Methods[0].Censored = 5
	path := marshalFixture(t, t.TempDir(), "bound.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "at least")
}

// Ground: contract — omitted windows are named, not silently dropped.
func TestToHTML_WindowsOmittedNamed(t *testing.T) {
	run := htmlRun()
	run.Run.WindowsOmitted = []string{"/pkg.Svc/Cut"}
	path := marshalFixture(t, t.TempDir(), "omitted.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "windows omitted", "pkg.Svc/Cut")
}

// Ground: contract — a complete run that missed a limit shows the miss
// visibly in words, and conversion still succeeds (exit 0 belongs to the
// conversion, not to the measurement).
func TestToHTML_CompleteRunWithFailedLimitShowsMiss(t *testing.T) {
	run := htmlRun()
	run.Run.Thresholds = []threshold.Result{{
		Method: htmlMethod, Key: threshold.P99, Verdict: threshold.VerdictFail,
		Limit: 50 * time.Millisecond,
		Value: metrics.Quantile{Value: 100 * time.Millisecond, Exact: true, Defined: true},
	}}
	path := marshalFixture(t, t.TempDir(), "fail.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "FAIL", "missed", "50ms", "100ms")
}

// Ground: contract — an undecidable limit is shown as unknown with its
// reason in words, never as pass.
func TestToHTML_UnknownThresholdKeepsReason(t *testing.T) {
	run := htmlRun()
	run.Run.Thresholds = []threshold.Result{{
		Method: htmlMethod, Key: threshold.Errors, Verdict: threshold.VerdictUnknown,
		Reason: threshold.ReasonClientErrors, LimitPercent: "1%", Bad: 30, BadClient: 30, Total: 1000,
	}}
	path := marshalFixture(t, t.TempDir(), "unknown.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "unknown", "client")
}

// Ground: contract — an invalid measurement still renders, with its outcome
// and reasons; ToHTML returns nil (the conversion succeeded).
func TestToHTML_InvalidMeasurementStillRenders(t *testing.T) {
	run := htmlRun()
	run.Outcome = cli.OutcomeInvalid
	run.Run.CapHit = &engine.CapHit{At: 2 * time.Second, Unsent: 7, OverDeadline: 9}
	path := marshalFixture(t, t.TempDir(), "invalid.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "invalid", "in_flight_cap")
}

// Ground: contract — a stopped run keeps its stop reason and the numbers the
// stop was judged on.
func TestToHTML_StoppedRunKeepsStopEvidence(t *testing.T) {
	run := htmlRun()
	run.Outcome = cli.OutcomeIncomplete
	run.Run.Incomplete = true
	limit, err := share.Parse("5%", "load.stop_on_errors")
	if err != nil {
		t.Fatalf("parse limit: %v", err)
	}
	run.Run.Stop = &errstop.Trip{Method: htmlMethod, Failed: 60, Total: 1000, Limit: limit, At: 4 * time.Second, InFlight: 12}
	path := marshalFixture(t, t.TempDir(), "stopped.json", cli.NewJSONReport(run))
	out := convert(t, path)

	wantIn(t, out, "incomplete", "error_spike", "5%")
}

// Ground: contract — additive unknown fields are ignored, surrounding
// whitespace is allowed.
func TestToHTML_UnknownFieldsIgnored(t *testing.T) {
	raw := " \n\t" + `{"schema_version":1,"mode":"run","leettest_version":"v0.3.0","name":"svc",
		"outcome":"complete","invalid_reasons":[],"started_at":"2026-10-01T10:00:00Z",
		"sent":1,"failed":0,"aborted":0,"not_sent":0,"methods":[],"scenarios":[],
		"thresholds":null,"future_field":{"anything":[1,2,3]}}` + "\n "
	path := writeHTMLFixture(t, t.TempDir(), "additive.json", []byte(raw))
	out := convert(t, path)

	wantIn(t, out, "<!DOCTYPE html>")
	wantOut(t, out, "future_field")
}

// Ground: contract — a search that held X and broke at Y states the bounds
// both ways and never an exact capacity; the step evidence is kept.
func TestToHTML_BreakpointBrokeBounds(t *testing.T) {
	res := breakpoint.Result{
		Outcome: breakpoint.BrokeBetween, Held: 1000, Broke: 1250, Cause: breakpoint.CauseErrors,
		Steps: []breakpoint.Step{
			{RPS: 1000, Report: engine.Report{Sent: 4000, Methods: []engine.MethodReport{{Method: htmlMethod, Sent: 4000}}}},
			{RPS: 1250, Broken: true, Cause: breakpoint.CauseErrors,
				Report: engine.Report{Sent: 5000, Failed: 100, Methods: []engine.MethodReport{{Method: htmlMethod, Sent: 5000, Failed: 100}}}},
		},
	}
	rep := cli.NewBreakpointReport(cli.BreakpointRun{
		Target: htmlTarget, Version: htmlVersion, Method: "pkg.Svc/Do", Name: "svc", StartedAt: htmlStarted,
		Plan:   breakpoint.Plan{From: 1000, To: 100000, Settle: time.Second, Hold: 5 * time.Second, Timeout: 500 * time.Millisecond},
		Result: res, Passport: htmlPassport(),
	})
	path := marshalFixture(t, t.TempDir(), "bp.json", rep)
	out := convert(t, path)

	wantIn(t, out, "breakpoint", "held", "broke", "1000", "1250", "errors_limit", "step")
	wantOut(t, out, htmlTarget, "<script")
}

// Ground: contract — an inconclusive search (run_limit) never invents a
// capacity: it says the run gave out, not the target.
func TestToHTML_BreakpointRunLimitInconclusive(t *testing.T) {
	res := breakpoint.Result{
		Outcome: breakpoint.RunLimit, Held: 800, Broke: 1000, Cause: breakpoint.CauseInFlightCap,
		Steps: []breakpoint.Step{
			{RPS: 800, Report: engine.Report{Sent: 3200, Methods: []engine.MethodReport{{Method: htmlMethod, Sent: 3200}}}},
			{RPS: 1000, Cause: breakpoint.CauseInFlightCap,
				Report: engine.Report{Sent: 3000, Methods: []engine.MethodReport{{Method: htmlMethod, Sent: 3000}}}},
		},
	}
	rep := cli.NewBreakpointReport(cli.BreakpointRun{
		Target: htmlTarget, Version: htmlVersion, Method: "pkg.Svc/Do", Name: "svc", StartedAt: htmlStarted,
		Plan:   breakpoint.Plan{From: 800, To: 100000, Settle: time.Second, Hold: 5 * time.Second, Timeout: 500 * time.Millisecond},
		Result: res,
	})
	path := marshalFixture(t, t.TempDir(), "rl.json", rep)
	out := convert(t, path)

	wantIn(t, out, "run_limit", "gave out")
	wantOut(t, out, "capacity is 1000", "capacity: 1000")
}

// Ground: contract — every rejection leaves the writer untouched and returns
// an error naming the file without echoing its content.
func TestToHTML_Rejections(t *testing.T) {
	valid := `{"schema_version":1,"mode":"run","leettest_version":"v0.3.0","name":"svc","outcome":"complete","invalid_reasons":[],"started_at":"2026-10-01T10:00:00Z","sent":1,"failed":0,"aborted":0,"not_sent":0,"methods":[],"scenarios":[],"thresholds":null}`
	cases := map[string]string{
		"empty":            "",
		"whitespace":       " \n\t ",
		"malformed":        `{"schema_version":`,
		"array":            `[1,2]`,
		"concatenated":     valid + valid,
		"duplicate keys":   `{"schema_version":1,"schema_version":1,"mode":"run"}`,
		"nested duplicate": `{"schema_version":1,"mode":"run","methods":[{"sent":1,"sent":2}]}`,
		"wrong version":    `{"schema_version":2,"mode":"run"}`,
		"missing version":  `{"mode":"run"}`,
		"unknown mode":     `{"schema_version":1,"mode":"histogram"}`,
		"wrong type":       `{"schema_version":1,"mode":"run","sent":"many"}`,
		"scalar":           `42`,
		"utf16":            "\xff\xfe{\x00}\x00",
	}
	dir := t.TempDir()
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			path := writeHTMLFixture(t, dir, strings.ReplaceAll(name, " ", "_")+".json", []byte(raw))

			var buf bytes.Buffer
			err := report.ToHTML(&buf, path)
			if err == nil {
				t.Fatalf("ToHTML accepted %s input", name)
			}
			if buf.Len() != 0 {
				t.Errorf("rejected input wrote %d bytes to stdout", buf.Len())
			}
			if !strings.Contains(err.Error(), path) {
				t.Errorf("error %q does not name the file %s", err, path)
			}
		})
	}
}

// Ground: contract — a missing file is an error naming the path, nothing written.
func TestToHTML_MissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.json")

	var buf bytes.Buffer
	err := report.ToHTML(&buf, path)
	if err == nil || buf.Len() != 0 || !strings.Contains(err.Error(), path) {
		t.Fatalf("err %v, wrote %d bytes; want an error naming %s and no output", err, buf.Len(), path)
	}
}

// Ground: contract — a failing writer surfaces as an error (partial output
// allowed), never as success.
type brokenWriter struct{}

func (brokenWriter) Write(p []byte) (int, error) { return 0, os.ErrClosed }

func TestToHTML_WriterFailureIsAnError(t *testing.T) {
	path := marshalFixture(t, t.TempDir(), "run.json", cli.NewJSONReport(htmlRun()))
	if err := report.ToHTML(brokenWriter{}, path); err == nil {
		t.Fatal("a failing writer must surface as an error")
	}
}

// Ground: boundary — bytes after the document, a second schema_version under
// another case, a fraction in a count and a wrong type deep inside are all
// refused, and the error never quotes the input.
func TestToHTML_RejectsWithoutEcho(t *testing.T) {
	head := `{"schema_version":1,"mode":"run","leettest_version":"v","started_at":"t","outcome":"complete",` +
		`"invalid_reasons":[],"sent":1,"failed":0,"aborted":0,"not_sent":0,`
	valid := head + `"methods":[]}`
	cases := map[string]string{
		"trailing bytes":  valid + " zzsecret",
		"trailing brace":  valid + "}",
		"other case":      strings.Replace(valid, `"schema_version":1`, `"schema_version":2,"Schema_Version":1`, 1),
		"fraction":        strings.Replace(valid, `"sent":1`, `"sent":1.5`, 1),
		"nested type":     head + `"methods":[{"method":"/a/B","sent":"zzsecret","failed":0}]}`,
		"missing count":   strings.Replace(valid, `"sent":1,`, "", 1),
		"huge version":    strings.Replace(valid, `"schema_version":1`, `"schema_version":99999999999999999999`, 1),
		"search no block": `{"schema_version":1,"mode":"breakpoint","leettest_version":"v","started_at":"t"}`,
	}

	for name, raw := range cases {
		path := writeHTMLFixture(t, t.TempDir(), "bad.json", []byte(raw))

		var buf bytes.Buffer
		err := report.ToHTML(&buf, path)
		if err == nil || buf.Len() != 0 {
			t.Errorf("%s: err %v, wrote %d bytes; want a refusal", name, err, buf.Len())

			continue
		}
		wantOut(t, err.Error(), "zzsecret", "99999999999999999999")
	}

	convert(t, writeHTMLFixture(t, t.TempDir(), "bom.json", []byte("\xEF\xBB\xBF"+valid)))
}

// Ground: contract — nothing a run recorded is dropped from its column: the
// planned duration, every scenario category, and an unchecked method without
// its error text, which can quote the target.
func TestToHTML_RunFieldsUnderTheirSchemaNames(t *testing.T) {
	raw := `{"schema_version":1,"mode":"run","leettest_version":"v","started_at":"t","outcome":"complete",
		"invalid_reasons":[],"sent":1,"failed":0,"aborted":0,"not_sent":0,"planned_us":7000000,"methods":[],
		"scenarios":[{"name":"buy","iterations":9,"categories":{"overload":4242}}],
		"unchecked":[{"method":"/a/B","reason":"reflection_off","error":"dial 10.9.8.7:1"}]}`
	out := convert(t, writeHTMLFixture(t, t.TempDir(), "run.json", []byte(raw)))

	wantIn(t, out, "7000ms", "4242", "overload", "reflection_off")
	wantOut(t, out, "10.9.8.7")
}

// Ground: contract — a step that did not break is not thereby held, and a
// search that did not end in a break names no upper bound.
func TestToHTML_BreakpointStepsAndOutcomesKeepTheirClaims(t *testing.T) {
	raw := `{"schema_version":1,"mode":"breakpoint","leettest_version":"v","started_at":"t",
		"breakpoint":{"outcome":"stopped","held_rps":500,"broke_rps":900,"rate_unit":"calls","runs":[
		{"kind":"probe","planned_rps":500,"broken":false,"recovered":false},
		{"kind":"step","planned_rps":900,"broken":false}]}}`
	out := convert(t, writeHTMLFixture(t, t.TempDir(), "bp.json", []byte(raw)))

	wantIn(t, out, "not recovered", ">stopped<", "no breaking point is established")
	wantOut(t, out, ">held<", "broke at")
}

// Ground: contract — each search row uses its own recorded p99, never another
// step, warm-up, or method in place of a whole scenario iteration.
func TestToHTML_SearchStepLatency(t *testing.T) {
	const prefix = `{"schema_version":1,"mode":"breakpoint","leettest_version":"v","started_at":"t","breakpoint":{"outcome":"held_all",`
	const unary = `"rate_unit":"calls",`
	const scenario = `"rate_unit":"iterations","scenario":"checkout",`
	const methods = `"methods":[{"latency":{"p99":{"us":9,"ns":9876,"lower_bound":false}}}]`
	const row = `{"kind":"step","planned_rps":10,"broken":false,"report":{`
	for _, tc := range []struct{ name, mode, evidence, title, cell string }{
		{"call", unary, methods, "p99", "9.876µs"},
		{"iteration", scenario, methods + `,"scenarios":[{"latency":{"p99":{"us":0,"ns":980,"lower_bound":true}}}]`, "Iteration p99", "at least 980ns"},
		{"no iteration", scenario, methods, "Iteration p99", "unavailable"},
		{"null", unary, `"methods":[{"latency":{"p99":null}}]`, "p99", "unavailable"},
		{"zero", unary, `"methods":[{"latency":{"p99":{"us":0,"ns":0,"lower_bound":false}}}]`, "p99", "0s"},
		{"legacy", unary, `"methods":[{"latency":{"p99":{"us":12345,"lower_bound":true}}}]`, "p99", "at least 12.345ms"},
		{"different metric", unary + `"latency_metric":"other",`, methods, "p99", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := prefix + tc.mode + `"runs":[` + row + tc.evidence + `}}]}}`
			out := convert(t, writeHTMLFixture(t, t.TempDir(), "steps.json", []byte(raw)))
			wantIn(t, out, ">"+tc.title+"</th>", "<td>"+tc.cell+"</td>")
		})
	}
	raw := prefix + unary + `"runs":[` + row + methods + `}},` + row +
		`"methods":[{"latency":{"p99":{"us":1000,"ns":1000000}}}]}}]}}`
	out := convert(t, writeHTMLFixture(t, t.TempDir(), "two.json", []byte(raw)))
	one, two := strings.Index(out, "<td>9.876µs</td>"), strings.Index(out, "<td>1ms</td>")
	if one < 0 || two <= one {
		t.Fatal("search steps lost their distinct recorded p99 or changed order")
	}
}

// Ground: contract — malformed evidence is refused before writing any HTML,
// without quoting the unsupported value.
func TestToHTML_SearchStepBadLatency(t *testing.T) {
	raw := `{"schema_version":1,"mode":"breakpoint","leettest_version":"v","started_at":"t",
"breakpoint":{"outcome":"held_all","runs":[{"kind":"step","planned_rps":1,"broken":false,
"report":{"methods":[{"latency":{"p99":{"us":1,"ns":"private value"}}}]}}]}}`
	path := writeHTMLFixture(t, t.TempDir(), "bad.json", []byte(raw))
	var out bytes.Buffer
	err := report.ToHTML(&out, path)
	if err == nil || out.Len() != 0 || strings.Contains(err.Error(), "private value") {
		t.Fatalf("malformed latency: error %v, output bytes %d", err, out.Len())
	}
}

// Ground: contract — the offline page preserves measured counts, method row
// identities and the origin of gRPC codes without showing raw error data.
func TestToHTML_MethodFailureEvidence(t *testing.T) {
	const raw = `{"schema_version":1,"mode":"run","leettest_version":"v","started_at":"t","outcome":"complete",
"invalid_reasons":[],"sent":100,"failed":33,"aborted":1,"not_sent":2,"methods":[{"method":"/shop.Svc/Get (call 2)",
"sent":100,"failed":33,"request_error":{"count":2},"overload":{"count":3},"failure":{"count":4},
"bad_response":{"count":5},"client_error":6,"timed_out":7,"unreachable":1,"cut_off":2,"unclassified":3,
"failure_codes":[{"code":"UNAVAILABLE","count":11,"from_target":true},{"code":"UNAVAILABLE","count":12,"from_target":false},
{"code":"secret detail","count":13}],"error_samples":{"unreachable":[{"text":"private detail"}]}}]}`
	out := convert(t, writeHTMLFixture(t, t.TempDir(), "codes.json", []byte(raw)))
	wantIn(t, out, ">shop.Svc/Get (call 2)</td>", "Failed calls by category", "Failed calls by gRPC code")
	for _, pair := range []string{
		"request error</td><td>2", "overload</td><td>3", "failure</td><td>4", "bad response</td><td>5",
		"client error</td><td>6", "timed out</td><td>7", "unreachable</td><td>1", "cut off</td><td>2",
		"unclassified</td><td>3", "UNAVAILABLE</td><td>target</td><td>11",
		"UNAVAILABLE</td><td>client</td><td>12", "unrecognized status</td><td>unavailable</td><td>13",
	} {
		wantIn(t, out, "<td>"+pair+"</td>")
	}
	wantOut(t, out, "secret detail", "private detail", ">/shop.Svc/Get")
	// A method labels its status group once, regardless of how many codes the report retained.
	_, group, ok := strings.Cut(out, "<h2>Failed calls by gRPC code</h2>")
	if !ok || strings.Count(group, "shop.Svc/Get (call 2)") != 1 {
		t.Fatal("expected one method label for all rows of its status group")
	}

	legacy := strings.Replace(raw, `"overload":{"count":3}`, `"overload":null`, 1)
	wantOut(t, convert(t, writeHTMLFixture(t, t.TempDir(), "old.json", []byte(legacy))), "<td>overload</td>")
	for _, mutation := range []string{
		strings.Replace(raw, `"count":2`, `"count":-2`, 1),
		strings.Replace(raw, `"from_target":true`, `"from_target":"secret detail"`, 1),
		strings.Replace(raw, `"client_error":6`, `"client_error":"secret detail"`, 1),
	} {
		var buf bytes.Buffer
		err := report.ToHTML(&buf, writeHTMLFixture(t, t.TempDir(), "bad.json", []byte(mutation)))
		if err == nil || buf.Len() != 0 || strings.Contains(err.Error(), "secret detail") {
			t.Fatalf("malformed breakdown: error %v, output bytes %d", err, buf.Len())
		}
	}
}

// Ground: contract — window coordinates come from the saved evidence, not the
// schedule. The chart doesn't invent a point or a line in a gap.
func TestToHTML_LatencyCharts(t *testing.T) {
	const head = `{"schema_version":1,"mode":"run","leettest_version":"v","started_at":"t","outcome":"complete",
"invalid_reasons":[],"sent":3,"failed":0,"aborted":0,"not_sent":0,"methods":[`
	const row = `{"method":"/svc/<M>","sent":3,"failed":0,"windows":[`
	const window = `{"start_us":10,"p99_us":0,"p99_bound":false}`
	const gap = `{"start_us":20,"p99_us":null}`
	const bound = `{"start_us":30,"p99_us":92,"p99_bound":true}`
	toPage := func(doc string) string {
		t.Helper()
		return convert(t, writeHTMLFixture(t, t.TempDir(), "chart.json", []byte(doc)))
	}
	out := toPage(head + row + window + "," + gap + "," + bound + "]}]}")
	wantIn(t, out, "Window p99", "svc/&lt;M&gt;", "prefers-color-scheme:dark", "10 µs: 0 µs", "30 µs: at least 92 µs", "Recorded coordinates")
	wantOut(t, out, "<polyline", "20 µs: 0 µs", "<script", "<M>")
	if strings.Count(out, "<circle ") != 1 || strings.Count(out, "<polygon ") != 1 {
		t.Fatal("expected a measured dot, a distinct lower-bound mark, and no mark in the gap")
	}
	wantIn(t, toPage(head+row+gap+"]}]}"), "No plottable samples")
	for _, tc := range []struct {
		n    int
		want string
	}{{128, "<svg "}, {129, "Chart omitted"}} {
		rows := strings.TrimSuffix(strings.Repeat(window+",", tc.n), ",")
		wantIn(t, toPage(head+row+rows+"]}]}"), tc.want)
	}
	for _, tc := range []struct{ n, figures int }{{8, 8}, {9, 8}} {
		rows := strings.TrimSuffix(strings.Repeat(row+window+"]},", tc.n), ",")
		out := toPage(head + rows + "]}")
		if got := strings.Count(out, "<svg "); got != tc.figures || (tc.n > 8) != strings.Contains(out, "Additional window charts omitted") {
			t.Fatalf("%d methods: figures = %d, want %d with explicit omissions", tc.n, got, tc.figures)
		}
	}
}

// Ground: contract — a search chart uses sent rate, not planned rate, and the
// scenario iteration's p99 rather than that of one of its methods.
func TestToHTML_SearchLatencyChart(t *testing.T) {
	const raw = `{"schema_version":1,"mode":"breakpoint","leettest_version":"v","started_at":"t","breakpoint":{"outcome":"held_all",
"rate_unit":"iterations","scenario":"cart","runs":[{"kind":"step","planned_rps":999,"sent_rps":64,"broken":false,
"report":{"scenarios":[{"latency":{"p99":{"us":9,"ns":9234,"lower_bound":true}}}],"methods":[{"latency":{"p99":{"us":7}}}]}}]}}`
	out := convert(t, writeHTMLFixture(t, t.TempDir(), "bp.json", []byte(raw)))
	wantIn(t, out, "Iteration p99 against sent rate", "64 iterations/s: at least 9234 ns")
	wantOut(t, out, "999 iterations/s:", "64 iterations/s: 7000 ns")
	other := strings.Replace(raw, `"scenario":"cart"`, `"scenario":"cart","latency_metric":"other"`, 1)
	wantOut(t, convert(t, writeHTMLFixture(t, t.TempDir(), "other.json", []byte(other))), "<svg ")
}

// Ground: contract — wide data stays in a labelled keyboard-focusable region,
// never clipped out of the report. Table headings and values remain semantic.
func TestToHTML_WideTableRemainsReachable(t *testing.T) {
	out := convert(t, marshalFixture(t, t.TempDir(), "run.json", cli.NewJSONReport(htmlRun())))
	wantIn(t, out, `class="table-scroll" tabindex="0" role="region" aria-label="Methods"><table><caption>`,
		`<th scope="col">max</th>`, "</table></div>", "overflow-x:auto", ":focus-visible")
}

// Ground: contract - the whole-iteration limit has its scenario identity in
// HTML, not the method's row. Scenario names are escaped like other labels.
func TestIterationPass_HTMLIdentity(t *testing.T) {
	run := htmlRun()
	run.Run.Thresholds = []threshold.Result{{Scenario: "<checkout>", Key: threshold.Errors, Verdict: threshold.VerdictFail, LimitPercent: "0%", Bad: 1, Total: 2}}
	out := convert(t, marshalFixture(t, t.TempDir(), "iteration.json", cli.NewJSONReport(run)))
	wantIn(t, out, "scenario &lt;checkout&gt;")
	wantOut(t, out, "scenario <checkout>")
}
