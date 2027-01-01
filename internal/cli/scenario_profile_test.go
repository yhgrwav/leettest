package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

func profileScenarioFixture() RunReport {
	zero, two, three := 0, 2, 3
	return RunReport{Report: engine.Report{
		Warmup:    time.Second,
		Methods:   []engine.MethodReport{{Method: "head"}, {Method: "step"}, {Method: "plain"}},
		Scenarios: []engine.ScenarioReport{{Name: "flow", Iterations: 3}, {Name: "ordinary"}},
		Profiles: []engine.ProfileReport{
			{CallIndex: 1, Method: "head", Scenario: "flow", Stages: []engine.StageReport{
				{Index: 1, Duration: time.Second, Planned: 2, MeasuredPlanned: &zero, Iterations: &zero, State: engine.StageComplete},
				{Index: 2, Start: time.Second, Duration: time.Second, FromRPS: 3, ToRPS: 3, Planned: 3,
					MeasuredPlanned: &three, Iterations: &three, Sent: 2, Failed: 1, Samples: 2,
					P95: metrics.Quantile{Value: 200 * time.Millisecond, Defined: true}, State: engine.StageComplete},
			}},
			{CallIndex: 2, Method: "plain", Stages: []engine.StageReport{{Index: 1, Duration: 2 * time.Second, Planned: 4, MeasuredPlanned: &two, Sent: 2, State: engine.StageComplete}}},
		},
	}}
}

// Ground: contract — a scenario's iteration profile belongs only to its
// scenario, with explicit zero measured/iteration counts; plain staged calls
// keep their existing method object, not an iteration count.
func TestJSON_ScenarioAndWarmupProfiles(t *testing.T) {
	out := writeJSON(t, JSONRun{Run: profileScenarioFixture()})
	methods := out["methods"].([]any)
	for _, row := range methods[:2] {
		if row.(map[string]any)["profile"] != nil {
			t.Errorf("scenario's head/step acquired a second profile: %v", row)
		}
	}
	scenarios := out["scenarios"].([]any)
	if _, present := scenarios[1].(map[string]any)["profile"]; present {
		t.Error("an ordinary scenario gained an optional profile")
	}
	profile, ok := scenarios[0].(map[string]any)["profile"].(map[string]any)
	if !ok || profile["call_index"] != float64(1) {
		t.Fatalf("scenario profile absent/incorrect: %v", scenarios[0])
	}
	stages := profile["stages"].([]any)
	for i, want := range []map[string]any{
		{"planned": float64(2), "measured_planned": float64(0), "iterations": float64(0), "sent": float64(0), "samples": float64(0), "p95_us": nil},
		{"planned": float64(3), "measured_planned": float64(3), "iterations": float64(3), "sent": float64(2), "failed": float64(1), "samples": float64(2), "p95_us": float64(200000), "p95_lower_bound": true},
	} {
		row := stages[i].(map[string]any)
		for k, v := range want {
			if got, present := row[k]; !present || got != v {
				t.Errorf("stage %d %s = %v (present %t), want %v", i, k, got, present, v)
			}
		}
	}
	plain := field(t, methods[2], "profile", "stages").([]any)[0].(map[string]any)
	if plain["measured_planned"] != float64(2) || plain["planned"] != float64(4) {
		t.Errorf("plain measured plan missing: %v", plain)
	}
	if _, exists := plain["iterations"]; exists {
		t.Errorf("plain stage emitted iteration count: %v", plain)
	}
}

// Ground: contract — the annotated text tells the unit and warm-up exclusion,
// including a wholly warm-up stage, in every supported report language.
func TestPrintReport_ScenarioAndWarmupProfiles(t *testing.T) {
	for _, lang := range reportLanguages {
		run := profileScenarioFixture()
		run.Language = lang
		var out bytes.Buffer
		PrintReport(&out, "t", run)
		for _, phrase := range []string{
			lang.format("\nstages of scenario %s (call %d), by planned iteration tick\n", "flow", 1),
			lang.text("iterations/s"), lang.text("started"),
			lang.format("    measured planned: %d\n", 0), lang.format("    iteration results: %d\n", 3),
			lang.text("  planned includes warm-up; sent or started, failed and samples exclude it\n"),
			lang.text("  started and failed count whole iterations; an unsent first step counts only in results\n"),
		} {
			if !strings.Contains(out.String(), phrase) {
				t.Errorf("%s: missing %q in scenario/warm-up profile", lang, phrase)
			}
		}
	}
}

// Ground: contract — only the newly optional evidence is ignored by saved
// readers when malformed; the old method profile still validates as before.
func TestJSON_ProfileAdditiveFieldsDoNotBreakReaders(t *testing.T) {
	for _, raw := range []string{
		`{"methods":[{"profile":{"call_index":1,"stages":[{"planned":2,"measured_planned":{"junk":"hidden"},"iterations":false}]}}],"scenarios":[{"profile":"unrelated"}]}`,
		`{"scenarios":[{"profile":{"stages":[false,"arbitrary"]}}],"methods":[{"profile":{"call_index":1,"stages":[{"planned":2,"measured_planned":["ignore"],"iterations":{"not":"count"}}]}}]}`,
	} {
		var out JSONReport
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			t.Errorf("unrelated additive profile evidence broke a saved reader: %v", err)
			continue
		}
		if len(out.Methods) != 1 || out.Methods[0].Profile == nil || out.Methods[0].Profile.Stages[0].Planned != 2 {
			t.Errorf("previous method evidence not retained: %+v", out.Methods)
		}
		// Ignored input also must not be re-emitted as a made-up zero or object.
		encoded, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]any
		if err := json.Unmarshal(encoded, &document); err != nil {
			t.Fatal(err)
		}
		method := document["methods"].([]any)[0].(map[string]any)
		stage := method["profile"].(map[string]any)["stages"].([]any)[0].(map[string]any)
		if _, exists := stage["measured_planned"]; exists {
			t.Errorf("ignored count was re-encoded as fabricated evidence: %v", stage)
		}
		scenario := document["scenarios"].([]any)[0].(map[string]any)
		if _, exists := scenario["profile"]; exists {
			t.Errorf("ignored scenario profile was re-encoded as fabricated evidence: %v", scenario)
		}
	}
	var out JSONReport
	if err := json.Unmarshal([]byte(`{"methods":[{"profile":{"call_index":1,"stages":[{"planned":"not a number"}]}}]}`), &out); err == nil {
		t.Error("old method profile validation was weakened")
	}
}

// Ground: contract — the runnable example compiles to one scenario profile;
// dataset capacity uses all scheduled iterations, even those before warm-up.
func TestCallsFromConfig_ScenarioStagesExample(t *testing.T) {
	cfg, err := config.LoadFile("../../examples/scenario-stages.yaml")
	if err != nil {
		t.Fatal(err)
	}
	calls, err := CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || !calls[0].Profile || calls[0].Scenario != "pay-and-check" || len(calls[0].Next) != 1 || len(calls[0].Stages) != 4 {
		t.Fatalf("scenario or stage wiring wrong: %+v", calls)
	}
	if full, measured := engine.ScheduledAfter(calls[0].Stages, 0), engine.ScheduledAfter(calls[0].Stages, ExcludedWindow(cfg)); full != 150 || measured != 140 {
		t.Errorf("independent plan arithmetic: full %d measured %d, want 150 and 140", full, measured)
	}
	calls[0].Dataset = &engine.DatasetRef{File: "fixture.jsonl", Once: true}
	calls[0].Payloads = make([][]byte, 149)
	if err := CheckDatasetsFit(calls); err == nil || !strings.Contains(err.Error(), "150") {
		t.Errorf("the warm-up still spends dataset rows: %v", err)
	}
	calls[0].Payloads = make([][]byte, 150)
	if err := CheckDatasetsFit(calls); err != nil {
		t.Errorf("full scheduled budget fits: %v", err)
	}
}
