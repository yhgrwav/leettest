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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

func recoveryReportFixture() RunReport {
	q := func(d time.Duration) metrics.Quantile {
		return metrics.Quantile{Low: d, Value: d, Defined: true, Exact: true}
	}
	e := &engine.RecoveryEvidence{
		Options:               engine.RecoveryOptions{CallIndex: 1, SpikeStage: 2, Window: 10 * time.Second, TolerancePercent: "25%"},
		ToleranceMilliPercent: 25000, Method: "wallet.v1.WalletService/GetBalance", SpikeStart: 30 * time.Second,
		SpikeEnd: 40 * time.Second, PostEnd: 80 * time.Second, PlanDone: true, SpikePlanned: 2000, SpikeSeen: 2000, SpikeSent: 2000,
		BaselineSamples: 3000, BaselineP50: q(20 * time.Millisecond), BaselineP99: q(20 * time.Millisecond), Terminal: true,
	}
	for i := range 7 {
		phase, idx, start, latency := "baseline", i+1, time.Duration(i)*10*time.Second, 20*time.Millisecond
		if i >= 3 {
			phase, idx, start = "post", i-2, time.Duration(i+1)*10*time.Second
			if i < 5 {
				latency = 80 * time.Millisecond
			}
		}
		e.Windows = append(e.Windows, engine.RecoveryWindowEvidence{Phase: phase, Index: idx, Start: start, Width: 10 * time.Second, Planned: 1000, Seen: 1000, Sent: 1000, Samples: 1000, P50: q(latency), P99: q(latency)})
	}
	return RunReport{Report: engine.Report{Recovery: e, Planned: 80 * time.Second, SendingEnded: 80 * time.Second}, ClockStep: time.Nanosecond, ClockStepBefore: time.Nanosecond, ClockStepAfter: time.Nanosecond}
}

// Ground: contract -- the additive report includes exact bounds, units, all
// keys and explicit nulls without impacting old report readers.
func TestRecoveryReportJSON(t *testing.T) {
	run := recoveryReportFixture()
	input := jsonRun(run.Report)
	input.Run = run
	root := writeJSON(t, input)
	got := root["recovery"].(map[string]any)
	for k, want := range map[string]any{"call_index": float64(1), "spike_stage": float64(2), "window_us": float64(10000000), "tolerance_percent": "25%",
		"baseline_samples": float64(3000), "baseline_p99_low_ns": float64(19999999), "baseline_p99_high_ns": float64(20000001),
		"spike_planned": float64(2000), "spike_sent": float64(2000), "spike_failed": float64(0), "post_tail_ns": float64(0),
		"status": "confirmed", "reason": "confirmed_within_tolerance", "confirmation_us": float64(40000000)} {
		if got[k] != want {
			t.Errorf("%s=%v, want %v", k, got[k], want)
		}
	}
	windows := got["windows"].([]any)
	if len(windows) != 7 {
		t.Fatalf("window count %d", len(windows))
	}
	first := windows[0].(map[string]any)
	if v, ok := first["relation"]; !ok || v != nil {
		t.Errorf("baseline relation must be explicit null")
	}
	if last := windows[6].(map[string]any); last["relation"] != "within" || last["phase"] != "post" || last["start_ns"] != float64(70000000000) {
		t.Errorf("last window: %+v", last)
	}
	run.Recovery = nil
	input.Run = run
	if _, present := writeJSON(t, input)["recovery"]; present {
		t.Fatal("disabled field present")
	}
}

// Ground: contract -- enablement, not a successful verdict, controls omission.
// A stopped run with no data must retain the recovery block and all nullable
// fields in the block and its planned windows.
func TestRecoveryReportJSONIncompleteKeepsKeys(t *testing.T) {
	run := recoveryReportFixture()
	run.Incomplete = true
	run.SendingEnded = 0
	e := run.Recovery
	e.PlanDone = false
	e.SpikeSeen, e.SpikeSent = 0, 0
	e.BaselineSamples = 0
	e.BaselineP50, e.BaselineP99 = metrics.Quantile{}, metrics.Quantile{}
	for i := range e.Windows {
		w := &e.Windows[i]
		w.Seen, w.Sent, w.Samples = 0, 0, 0
		w.P50, w.P99 = metrics.Quantile{}, metrics.Quantile{}
	}
	input := jsonRun(run.Report)
	input.Run = run
	input.Outcome = OutcomeIncomplete
	out := writeJSON(t, input)
	got, ok := out["recovery"].(map[string]any)
	if !ok {
		t.Fatal("enabled incomplete recovery must be an object")
	}
	want := map[string]any{
		"call_index": float64(1), "method": e.Method, "spike_stage": float64(2),
		"window_us": float64(10000000), "tolerance_percent": "25%", "baseline_samples": float64(0),
		"baseline_p99_low_ns": nil, "baseline_p99_high_ns": nil, "spike_planned": float64(2000),
		"spike_sent": float64(0), "spike_failed": float64(0), "post_tail_ns": float64(0),
		"status": "insufficient_data", "confirmation_us": nil, "reason": "baseline_incomplete",
	}
	for k, expected := range want {
		if v, present := got[k]; !present || v != expected {
			t.Errorf("recovery.%s = %v (present %t), want %v", k, v, present, expected)
		}
	}
	windows, ok := got["windows"].([]any)
	if !ok || len(windows) != len(e.Windows) {
		t.Fatalf("expected %d planned windows, got %v", len(e.Windows), got["windows"])
	}
	for i, raw := range windows {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("window %d is not an object", i)
		}
		w := e.Windows[i]
		wantRow := map[string]any{
			"phase": w.Phase, "index": float64(w.Index), "start_ns": float64(w.Start.Nanoseconds()),
			"width_ns": float64(w.Width.Nanoseconds()), "planned": float64(w.Planned),
			"sent": float64(0), "failed": float64(0), "samples": float64(0),
			"p99_low_ns": nil, "p99_high_ns": nil, "quality": "incomplete", "relation": nil,
		}
		for k, expected := range wantRow {
			if v, present := row[k]; !present || v != expected {
				t.Errorf("window %d.%s = %v (present %t), want %v", i, k, v, present, expected)
			}
		}
	}
	run.Recovery = nil
	input.Run = run
	if _, present := writeJSON(t, input)["recovery"]; present {
		t.Fatal("disabled recovery field present on an incomplete run")
	}
}

func TestRecoveryReportUnknownAfterAndThreshold(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		edit         func(*RunReport)
	}{
		{"unknown after", "clock_unreliable", func(r *RunReport) { r.ClockStepAfter = 0 }},
		{"fatal", "invalid_run", func(r *RunReport) { r.Recovery.Fatal = true }},
		{"undecided pass", "invalid_run", func(r *RunReport) { r.Thresholds = []threshold.Result{{Verdict: threshold.VerdictUnknown}} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := recoveryReportFixture()
			tc.edit(&run)
			input := jsonRun(run.Report)
			input.Run = run
			got := writeJSON(t, input)["recovery"].(map[string]any)
			if got["status"] != "insufficient_data" || got["reason"] != tc.reason || got["confirmation_us"] != nil {
				t.Errorf("invented recovery: %+v", got)
			}
			if _, ok := got["confirmation_us"]; !ok {
				t.Error("confirmation_us must be present")
			}
		})
	}
}

func TestRecoveryReportTextLanguages(t *testing.T) {
	for _, lang := range reportLanguages {
		var buf bytes.Buffer
		run := recoveryReportFixture()
		printRecovery(reportWriter(&buf, lang), run)
		text := buf.String()
		for _, want := range []string{"[19999999, 20000001] ns", "wallet.v1.WalletService/GetBalance", lang.text("recovery confirmed"), lang.text("two consecutive post-spike windows are proven within tolerance")} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: missing %q in %s", lang, want, text)
			}
		}
		for _, word := range recoveryWords {
			if lang.localized() && lang.text(word) == word {
				t.Errorf("%s: untranslated %s", lang, word)
			}
		}
	}
}

func TestRecoverySavedReaderIgnoresUnexpectedShape(t *testing.T) {
	for _, raw := range []string{`{"recovery":{"call_index":[{"not_an_integer":"fixture-secret"}]}}`, `{"recovery":"fixture-secret"}`, `{"recovery":[true]}`, `{"recovery":null}`} {
		var report JSONReport
		if err := json.Unmarshal([]byte(raw), &report); err != nil {
			t.Fatal(err)
		}
		if !report.Recovery.IsZero() {
			t.Fatal("saved reader retained evidence")
		}
		b, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(`"recovery"`)) || bytes.Contains(b, []byte("fixture-secret")) {
			t.Fatal("saved reader re-emitted ignored evidence")
		}
	}
}
