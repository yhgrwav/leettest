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
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
)

const slowCallFirstID = "0123456789abcdef0123456789abcdef"
const slowCallOtherID = "ffeeddccbbaa99887766554433221100"

func slowCallFixture() engine.Report {
	sent := time.Date(2027, 1, 1, 12, 0, 0, 123456789, time.FixedZone("fixture", 2*60*60))
	return engine.Report{
		SlowestCallsEnabled: true,
		Methods: []engine.MethodReport{
			{
				Method: "/pkg.S/M (s, step 1)", GRPCMethod: "/pkg.S/M", Scenario: "s", Step: 1,
				SlowestCalls: []engine.SlowCall{
					{SentAt: sent, Latency: 9007199254740993 * time.Nanosecond, Category: engine.CategoryServerFault, RequestID: slowCallFirstID},
					{SentAt: sent.Add(time.Second), Latency: 0, Category: engine.CategorySuccess, RequestID: slowCallOtherID},
				},
			},
			{Method: "/pkg.S/M (s, step 2)", GRPCMethod: "/pkg.S/M", Scenario: "s", Step: 2, SlowestCalls: []engine.SlowCall{}},
			{Method: "/pkg.S/NoCalls"},
		},
	}
}

// Ground: contract - absence and empty are different. Values retain precise
// integer nanoseconds even beyond the exact range of a JSON float, with an
// observed send time in UTC and a canonical category.
func TestSlowestCallsJSON(t *testing.T) {
	r := slowCallFixture()
	var buf bytes.Buffer
	if err := WriteJSON(&buf, jsonRun(r)); err != nil {
		t.Fatal(err)
	}
	d := json.NewDecoder(&buf)
	d.UseNumber()
	var out map[string]any
	if err := d.Decode(&out); err != nil {
		t.Fatal(err)
	}
	methods := field(t, out, "methods").([]any)
	want := []any{
		map[string]any{"sent_at": "2027-01-01T10:00:00.123456789Z", "latency_ns": json.Number("9007199254740993"), "category": "failure", "request_id": slowCallFirstID},
		map[string]any{"sent_at": "2027-01-01T10:00:01.123456789Z", "latency_ns": json.Number("0"), "category": "success", "request_id": slowCallOtherID},
	}
	if got := field(t, methods[0], "slowest_calls"); !reflect.DeepEqual(got, want) {
		t.Errorf("samples = %#v, want %#v", got, want)
	}
	for i := 1; i < len(methods); i++ {
		if got := field(t, methods[i], "slowest_calls"); !reflect.DeepEqual(got, []any{}) {
			t.Errorf("empty row %d = %#v, want []", i, got)
		}
	}
	off := r
	off.SlowestCallsEnabled = false
	disabled := writeJSON(t, jsonRun(off))
	for _, m := range field(t, disabled, "methods").([]any) {
		if _, ok := m.(map[string]any)["slowest_calls"]; ok {
			t.Error("disabled run disclosed samples")
		}
	}
	r.SlowestCallsEnabled = false
	for i := range r.Methods {
		r.Methods[i].SlowestCalls = nil
	}
	if old := writeJSON(t, jsonRun(r)); !reflect.DeepEqual(old, disabled) {
		t.Error("disabling the feature changed the existing JSON")
	}
}

// Ground: contract - renderers do not print arbitrary text from a malformed
// report object. Reject invalid ID shape, clocks, category and negative time.
func TestSlowestCallsOutputRejectsInvalidEvidence(t *testing.T) {
	r := slowCallFixture()
	r.Methods = r.Methods[:1]
	valid := r.Methods[0].SlowestCalls[0]
	r.Methods[0].SlowestCalls = []engine.SlowCall{
		{SentAt: valid.SentAt, Latency: 1, Category: engine.CategorySuccess, RequestID: "fixture-secret"},
		{SentAt: valid.SentAt, Latency: 1, Category: engine.CategorySuccess, RequestID: strings.Repeat("a", 31) + "\n"},
		{SentAt: valid.SentAt, Latency: 1, Category: engine.CategorySuccess, RequestID: strings.Repeat("A", 32)},
		{SentAt: time.Time{}, Latency: 1, Category: engine.CategorySuccess, RequestID: slowCallOtherID},
		{SentAt: time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC), Latency: 1, Category: engine.CategorySuccess, RequestID: slowCallOtherID},
		{SentAt: valid.SentAt, Latency: -1, Category: engine.CategorySuccess, RequestID: slowCallOtherID},
		{SentAt: valid.SentAt, Latency: 1, Category: engine.CategoryAborted, RequestID: slowCallOtherID},
		valid,
	}
	out := writeJSON(t, jsonRun(r))
	got := field(t, field(t, out, "methods").([]any)[0], "slowest_calls").([]any)
	if len(got) != 1 || field(t, got[0], "request_id") != valid.RequestID {
		t.Fatalf("malformed evidence rendered: %#v", got)
	}
	var text bytes.Buffer
	PrintReport(&text, "localhost:1", RunReport{Report: r})
	if strings.Contains(text.String(), "fixture-secret") || strings.Contains(text.String(), slowCallOtherID) || !strings.Contains(text.String(), slowCallFirstID) {
		t.Error("human output did not reject malformed evidence")
	}
}

// Ground: boundary - even a manually assembled method report cannot produce
// more than ten entries in a slow-call list.
func TestSlowestCallsOutputCap(t *testing.T) {
	r := slowCallFixture()
	r.Methods = r.Methods[:1]
	sample := r.Methods[0].SlowestCalls[0]
	r.Methods[0].SlowestCalls = nil
	for i := 1; i <= 11; i++ {
		sample.RequestID = fmt.Sprintf("%032x", i)
		r.Methods[0].SlowestCalls = append(r.Methods[0].SlowestCalls, sample)
	}
	out := writeJSON(t, jsonRun(r))
	if got := field(t, field(t, out, "methods").([]any)[0], "slowest_calls").([]any); len(got) != 10 {
		t.Errorf("sample count = %d, want 10", len(got))
	}
	var text bytes.Buffer
	PrintReport(&text, "localhost:1", RunReport{Report: r})
	if strings.Contains(text.String(), fmt.Sprintf("%032x", 11)) {
		t.Error("human output exceeded the ten-sample cap")
	}
}

// Ground: contract - the final text report keeps row identity, evidence
// timestamps and exact durations, and clearly says when no sample exists.
func TestSlowestCallsText(t *testing.T) {
	report := slowCallFixture()
	heading := "slowest observed calls (client-side, completed only; up to 10 per row):"
	var buf bytes.Buffer
	PrintReport(&buf, "localhost:1", RunReport{Report: report})
	out := buf.String()
	for _, want := range []string{
		heading,
		"scenario s, step 1:",
		"scenario s, step 2:",
		"2027-01-01T10:00:00.123456789Z",
		report.Methods[0].SlowestCalls[0].Latency.String(),
		slowCallFirstID, slowCallOtherID, "no qualifying calls",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Index(out, slowCallFirstID) >= strings.Index(out, slowCallOtherID) {
		t.Error("text lost the ranked order")
	}
	buf.Reset()
	report.SlowestCallsEnabled = false
	PrintReport(&buf, "localhost:1", RunReport{Report: report})
	if strings.Contains(buf.String(), heading) || strings.Contains(buf.String(), slowCallFirstID) {
		t.Error("disabled text exposed evidence")
	}
	buf.Reset()
	PrintReport(&buf, "localhost:1", RunReport{Report: engine.Report{SlowestCallsEnabled: true}})
	if !strings.Contains(buf.String(), heading) || !strings.Contains(buf.String(), "no qualifying calls") {
		t.Error("enabled empty report failed to show explicit absence")
	}
}

// Ground: contract - each completed search step gets its own list, including
// the fallback when the CLI has no extra per-step observations.
func TestSlowestCallsSearchReports(t *testing.T) {
	steps := []breakpoint.Step{
		bpRun(breakpoint.RateStep, 100, 400, 21*time.Millisecond, false, breakpoint.NoCause, ""),
		bpRun(breakpoint.RateStep, 125, 400, 21*time.Millisecond, true, breakpoint.CauseGenerator, "the generator fell behind"),
	}
	steps[0].Report = slowCallFixture()
	steps[1].Report = engine.Report{SlowestCallsEnabled: true, Methods: []engine.MethodReport{{Method: "/pkg.S/NoCalls"}}}
	res := breakpoint.Result{Outcome: breakpoint.RunLimit, Held: 100, Broke: 125, Cause: breakpoint.CauseGenerator, Steps: steps}
	run := BreakpointRun{Target: "localhost:1", Method: "pkg.S/M", Plan: bpPlan, Result: res}
	out := searchJSONOf(t, run)
	runs := field(t, out, "breakpoint", "runs").([]any)
	if got := field(t, field(t, runs[0], "report", "methods").([]any)[0], "slowest_calls").([]any); len(got) != 2 {
		t.Errorf("first search step samples: %#v", got)
	}
	if got := field(t, field(t, runs[1], "report", "methods").([]any)[0], "slowest_calls"); !reflect.DeepEqual(got, []any{}) {
		t.Errorf("second search step samples: %#v", got)
	}
	var text bytes.Buffer
	PrintBreakpoint(&text, run)
	for _, want := range []string{"slowest observed calls, run 1", "slowest observed calls, run 2", slowCallFirstID, "no qualifying calls"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("search text missing %q", want)
		}
	}
}

// Ground: contract - all non-English report languages localize the new
// heading and empty state, while IDs and exact timestamps stay unchanged.
func TestSlowestCallsReportLanguage(t *testing.T) {
	for _, tc := range []struct {
		lang           ReportLanguage
		heading, empty string
	}{
		{Russian, "самые медленные наблюдавшиеся вызовы", "нет подходящих вызовов"},
		{German, "langsamste beobachtete Aufrufe", "keine passenden Aufrufe"},
		{SimplifiedChinese, "观测到的最慢调用", "没有符合条件的调用"},
	} {
		var buf bytes.Buffer
		PrintReport(&buf, "localhost:1", RunReport{Report: slowCallFixture(), Language: tc.lang})
		out := buf.String()
		if !strings.Contains(out, tc.heading) || !strings.Contains(out, tc.empty) ||
			strings.Contains(out, "slowest observed calls") || strings.Contains(out, "no qualifying calls") ||
			!strings.Contains(out, slowCallFirstID) || !strings.Contains(out, "2027-01-01T10:00:00.123456789Z") {
			t.Errorf("incomplete localization: %s", tc.lang)
		}
	}
}

// Ground: contract - typed report readers use this output-only list neither as
// input data nor as retained memory. Other known fields still decode normally.
func TestSlowestCallsTypedReaderDiscardsEvidence(t *testing.T) {
	for _, raw := range []string{
		`{"sent":3,"slowest_calls":[{"sent_at":"2027-01-01T10:00:00Z","latency_ns":12,"category":"success","request_id":"0123456789abcdef0123456789abcdef"}]}`,
		`{"sent":3,"slowest_calls":{"unrelated":"fixture-secret"}}`,
		`{"sent":3,"SLOWEST_CALLS":true}`,
		`{"sent":3,"slowest_calls":null}`,
	} {
		m := jsonMethod{SlowestCalls: []jsonSlowCall{{RequestID: slowCallFirstID}}}
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Errorf("reader consumed ignored evidence: %v", err)
		}
		if m.SlowestCalls != nil || m.Sent != 3 {
			t.Errorf("reader retained optional evidence or lost the existing sent count")
		}
	}
}
