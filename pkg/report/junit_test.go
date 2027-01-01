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

package report

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
)

type observedJUnitSuite struct {
	XMLName  xml.Name            `xml:"testsuite"`
	Tests    int                 `xml:"tests,attr"`
	Failures int                 `xml:"failures,attr"`
	Errors   int                 `xml:"errors,attr"`
	Skipped  int                 `xml:"skipped,attr"`
	Cases    []observedJUnitCase `xml:"testcase"`
}

type observedJUnitCase struct {
	Name    string                `xml:"name,attr"`
	Failure *observedJUnitProblem `xml:"failure"`
	Error   *observedJUnitProblem `xml:"error"`
	Skipped *struct{}             `xml:"skipped"`
}

type observedJUnitProblem struct {
	Type    string `xml:"type,attr"`
	Message string `xml:"message,attr"`
	Body    string `xml:",chardata"`
}

func junitRun(outcome, limits string) string {
	return `{"schema_version":1,"mode":"run","outcome":"` + outcome + `","thresholds":` + limits + `}`
}

func junitSearch(outcome, limits string) string {
	return `{"schema_version":1,"mode":"breakpoint","breakpoint":{"outcome":"` + outcome + `"},"thresholds":` + limits + `}`
}

func readJUnit(t *testing.T, raw []byte) observedJUnitSuite {
	t.Helper()
	out, err := RenderJUnit(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte(xml.Header)) || !bytes.HasSuffix(out, []byte("\n")) {
		t.Errorf("missing XML header or final newline")
	}
	var suite observedJUnitSuite
	if err := xml.Unmarshal(out, &suite); err != nil {
		t.Fatalf("output is not a JUnit testsuite: %v", err)
	}
	if suite.Tests != len(suite.Cases) {
		t.Errorf("tests=%d, cases=%d", suite.Tests, len(suite.Cases))
	}
	failures, errs, skipped := 0, 0, 0
	for _, c := range suite.Cases {
		if c.Failure != nil {
			failures++
		}
		if c.Error != nil {
			errs++
		}
		if c.Skipped != nil {
			skipped++
		}
	}
	if failures != suite.Failures || errs != suite.Errors || skipped != suite.Skipped {
		t.Errorf("counts disagree with test cases: %#v", suite)
	}
	return suite
}

// Ground: contract — each stored verdict is one distinct test case, including
// two limits of the same kind; undecided is an error, not success or a breach.
func TestJUnitVerdictsAndCounts(t *testing.T) {
	const limits = `[{"method":"/secret.a/A","key":"p99","verdict":"pass","reason":null},{"method":"/secret.a/A","key":"p99","verdict":"fail","reason":null},{"method":"/private/B","key":"p999","verdict":"unknown","reason":"few_observations"}]`
	raw := []byte(junitRun("complete", limits))
	s := readJUnit(t, raw)
	if s.Tests != 3 || s.Failures != 1 || s.Errors != 1 || s.Skipped != 0 {
		t.Fatalf("want 3 tests, 1 failure, 1 error, no skip: %#v", s)
	}
	p, f, u := s.Cases[0], s.Cases[1], s.Cases[2]
	if p.Failure != nil || p.Error != nil || p.Skipped != nil || f.Failure == nil || f.Error != nil || u.Failure != nil ||
		u.Error == nil || u.Error.Type != "undecided" || u.Skipped != nil || !strings.Contains(u.Error.Message, "few_observations") {
		t.Fatalf("wrong verdict mapping: %#v", s.Cases)
	}
	if p.Name == f.Name || !strings.Contains(p.Name, "p99") || !strings.Contains(f.Name, "p99") || !strings.Contains(u.Name, "p999") {
		t.Error("identical keys did not produce distinct named test cases")
	}
	first, err := RenderJUnit(raw)
	second, err2 := RenderJUnit(raw)
	if err != nil || err2 != nil || !bytes.Equal(first, second) {
		t.Error("JUnit conversion was nondeterministic")
	}
}

// CI publishers may display character data rather than the message attribute.
func TestJUnitProblemTextForPublishers(t *testing.T) {
	suite := readJUnit(t, []byte(junitRun("invalid", `[{"key":"p99","verdict":"fail"},{"key":"errors","verdict":"unknown"}]`)))
	if len(suite.Cases) != 3 {
		t.Fatalf("got %d cases, want 3", len(suite.Cases))
	}
	for _, tc := range []struct {
		problem *observedJUnitProblem
		want    string
	}{
		{suite.Cases[0].Error, "measurement invalid"},
		{suite.Cases[1].Failure, "the configured limit was missed"},
		{suite.Cases[2].Error, "the limit could not be decided"},
	} {
		if tc.problem == nil || tc.problem.Message != tc.want || tc.problem.Body != tc.want {
			t.Errorf("want %q in attribute and body; got %#v", tc.want, tc.problem)
		}
	}
}

// Ground: contract — a missing limit isn't a passed test. Invalid or stopped
// measurements are nonpassing regardless of whether a limit was configured.
func TestJUnitRunOutcomeAndNoLimits(t *testing.T) {
	for _, tc := range []struct {
		outcome, limits string
		tests, errors   int
	}{
		{"complete", "null", 0, 0},
		{"complete", "[]", 0, 0},
		{"invalid", "null", 1, 1},
		{"incomplete", "[]", 1, 1},
		{"invalid", `[{"key":"p50","verdict":"pass"}]`, 2, 1},
		{"unrecognized-new-outcome", "null", 1, 1},
	} {
		t.Run(tc.outcome+"/"+tc.limits, func(t *testing.T) {
			s := readJUnit(t, []byte(junitRun(tc.outcome, tc.limits)))
			if s.Tests != tc.tests || s.Errors != tc.errors || s.Failures != 0 || s.Skipped != 0 {
				t.Errorf("got %#v, want tests=%d errors=%d", s, tc.tests, tc.errors)
			}
		})
	}
}

// Ground: contract — breakpoint's own outcome is not a pass-limit verdict;
// only invalid/stopped searches fail on outcome, while held_rps has its verdict.
func TestJUnitSearchThresholds(t *testing.T) {
	for _, outcome := range []string{"broke", "broke_at_first", "held_all", "run_limit", "invalid", "stopped", "unrecognized-new-outcome"} {
		t.Run(outcome, func(t *testing.T) {
			s := readJUnit(t, []byte(junitSearch(outcome, `[{"method":null,"key":"held_rps","verdict":"unknown","reason":"run_limit"}]`)))
			want := 1
			if outcome == "invalid" || outcome == "stopped" || outcome == "unrecognized-new-outcome" {
				want++
			}
			if s.Tests != want || s.Errors != want || s.Failures != 0 || s.Skipped != 0 || !strings.Contains(s.Cases[want-1].Name, "held_rps") {
				t.Errorf("unexpected search verdict: %#v", s)
			}
		})
	}
	s := readJUnit(t, []byte(junitSearch("broke", `[{"key":"held_rps","verdict":"fail"}]`)))
	if s.Tests != 1 || s.Failures != 1 || s.Errors != 0 {
		t.Errorf("search missed limit not represented: %#v", s)
	}
}

// Ground: boundary — new enum words are not success and neither their values
// nor arbitrary user data are copied into XML (including attributes).
func TestJUnitDoesNotEchoInput(t *testing.T) {
	const raw = `{"schema_version":1,"mode":"run","outcome":"complete","target":"target-SECRET-CANARY","notes":["<raw>SECRET-CANARY</raw>"],"thresholds":[{"key":"p99","method":"/SECRET-CANARY/Method","verdict":"pass","reason":"secret-REASON-CANARY"},{"key":"SECRET-KEY-CANARY","verdict":"pass"},{"key":"errors","verdict":"SECRET-VERDICT-CANARY"},{"key":"p95","verdict":"unknown","reason":"SECRET-UNKNOWN-CANARY"}]}`
	s := readJUnit(t, []byte(raw))
	if s.Tests != 4 || s.Errors != 3 || s.Failures != 0 || s.Skipped != 0 {
		t.Fatalf("unknown enums must not pass: %#v", s)
	}
	out, err := RenderJUnit([]byte(raw))
	if err != nil || strings.Contains(string(out), "CANARY") || strings.Contains(string(out), "<raw>") {
		t.Fatal("unexpected input data in XML or conversion failed")
	}
}

// Ground: boundary — refuse ambiguous or malformed report structure before
// producing any XML; diagnostics don't quote the untrusted file.
func TestJUnitRejectsMalformed(t *testing.T) {
	for _, raw := range []string{
		`{}`, `null`, `[]`, `{"schema_version":1,"mode":"run","outcome":"complete"}`,
		`{"schema_version":2,"mode":"run","outcome":"complete","thresholds":null}`,
		`{"schema_version":1,"mode":"compare","outcome":"complete","thresholds":null}`,
		`{"schema_version":"1","mode":"run","outcome":"complete","thresholds":null}`,
		`{"schema_version":1,"mode":"run","outcome":null,"thresholds":null}`,
		`{"schema_version":1,"mode":"run","outcome":"complete","thresholds":null,"thresholds":[]}`,
		`{"schema_version":1,"mode":"breakpoint","breakpoint":null,"thresholds":null}`,
		`{"schema_version":1,"mode":"breakpoint","breakpoint":{"outcome":"broke","outcome":"invalid"},"thresholds":null}`,
		junitRun("complete", `{}`), junitRun("complete", `false`), junitRun("complete", `[null]`),
		junitRun("complete", `[{"key":"p99","verdict":null}]`),
		junitRun("complete", `[{"key":"p99","verdict":"pass","reason":17}]`),
		junitRun("complete", `[{"Key":"p99","verdict":"pass"}]`),
		junitRun("complete", `[{"key":"p99","verdict":"unknown","verdict":"pass"}]`),
		junitRun("complete", "null") + ` {"SECRET-CANARY": true}`,
		`{ "note": "SECRET-CANARY"`,
		string([]byte{0xff, 0xfe, '{', 0}), string([]byte{0xff, 0xfe, 0xff}),
		junitRun("complete", "null") + "\x00",
		`{"schema_version":1,"mode":"run","outcome":"complete","thresholds":null,"note":"` + string([]byte{0xff}) + `"}`,
	} {
		out, err := RenderJUnit([]byte(raw))
		if err == nil || len(out) != 0 {
			t.Errorf("invalid input produced XML: %q", raw[:min(64, len(raw))])
		}
		if err != nil && strings.Contains(err.Error(), "CANARY") {
			t.Error("diagnostic copied input")
		}
	}
}

// Ground: boundary — the projector has explicit byte, row and depth caps.
func TestJUnitBoundsAndBOM(t *testing.T) {
	bom := []byte("\xef\xbb\xbf" + junitRun("complete", "null"))
	if s := readJUnit(t, bom); s.Tests != 0 {
		t.Fatal("BOM changed semantics")
	}
	const row = `{"key":"p99","verdict":"pass"}`
	atLimit := "[" + strings.Repeat(row+",", maxJUnitThresholds-1) + row + "]"
	if s := readJUnit(t, []byte(junitRun("complete", atLimit))); s.Tests != maxJUnitThresholds {
		t.Errorf("row limit is exclusive: %d", s.Tests)
	}
	limits := "[" + strings.Repeat(row+",", maxJUnitThresholds) + row + "]"
	deep := `{"schema_version":1,"mode":"run","outcome":"complete","thresholds":null,"deep":` + strings.Repeat("[", 101) + "0" + strings.Repeat("]", 101) + "}"
	for _, tc := range []struct {
		raw  []byte
		want error
	}{
		{make([]byte, maxJUnitBytes+1), errJUnitSize},
		{[]byte(junitRun("complete", limits)), errJUnitRows},
		{[]byte(deep), errJUnitReport},
	} {
		if out, err := RenderJUnit(tc.raw); !errors.Is(err, tc.want) || len(out) != 0 {
			t.Errorf("resource bound ignored for %d bytes: %v", len(tc.raw), err)
		}
	}
}
