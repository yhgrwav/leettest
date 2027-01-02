package config_test

import (
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

const recoveryStages = "      timeout: 1s\n      stages:\n        - {duration: 30s, from: 200, to: 200}\n        - {duration: 10s, from: 500, to: 500}\n        - {duration: 40s, from: 200, to: 200}\n"
const recoveryBlock = "  recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}\n"

// Ground: contract -- opt-in recovery accepts precisely its explicit stage plan.
func TestRecoveryConfig(t *testing.T) {
	cfg, err := config.Parse([]byte(stagesConfig("", recoveryBlock, recoveryStages)))
	if err != nil {
		t.Fatalf("valid recovery plan: %v", err)
	}
	opts := cfg.Load.Recovery.Options()
	if opts == nil || opts.CallIndex != 1 || opts.SpikeStage != 2 || opts.Window != 10*time.Second || opts.TolerancePercent != "25%" {
		t.Fatalf("recovery options = %+v", opts)
	}
	for _, tc := range []struct{ name, old, new string }{
		{"zero call", "call_index: 1", "call_index: 0"},
		{"outside call", "call_index: 1", "call_index: 2"},
		{"quoted call", "call_index: 1", "call_index: \"1\""},
		{"tagged string call", "call_index: 1", "call_index: !!str 1"},
		{"anchored tagged string", "call_index: 1", "call_index: &id !!str 1"},
		{"fractional stage", "spike_stage: 2", "spike_stage: 2.5"},
		{"first stage", "spike_stage: 2", "spike_stage: 1"},
		{"last stage", "spike_stage: 2", "spike_stage: 3"},
		{"window null", "window: 10s", "window: null"},
		{"window integer", "window: 10s", "window: 10"},
		{"window zero", "window: 10s", "window: 0s"},
		{"window fractional micro", "window: 10s", "window: 1001ns"},
		{"bare tolerance", "tolerance_percent: 25%", "tolerance_percent: 25"},
		{"missing tolerance", ", tolerance_percent: 25%", ""},
		{"null block", "{call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}", "null"},
		{"empty block", "{call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}", "{}"},
		{"duplicate", "call_index: 1", "call_index: 1, call_index: 1"},
		{"unknown field", "call_index: 1", "extra: true, call_index: 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			block := strings.Replace(recoveryBlock, tc.old, tc.new, 1)
			_, err := config.Parse([]byte(stagesConfig("", block, recoveryStages)))
			if err == nil || !strings.Contains(err.Error(), "recovery") {
				t.Fatalf("expected recovery error, got %v", err)
			}
		})
	}
}

func TestRecoveryConfigPlans(t *testing.T) {
	for _, tc := range []struct{ name, app, load, call string }{
		{"no explicit stages", "", recoveryBlock, "      rps: 10\n      duration: 1s\n"},
		{"real", "  mode: real\n", recoveryBlock, recoveryStages},
		{"warmup", "", recoveryBlock + "  warmup: 1s\n", recoveryStages},
		{"ramp", "", recoveryBlock + "  ramp: 1s\n", recoveryStages},
		{"wrong post rate", "", recoveryBlock, strings.Replace(recoveryStages, "40s, from: 200, to: 200", "40s, from: 300, to: 300", 1)},
		{"too many windows", "", recoveryBlock, strings.Replace(recoveryStages, "40s, from", "610s, from", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(stagesConfig(tc.app, tc.load, tc.call)))
			if err == nil || !strings.Contains(err.Error(), "recovery") {
				t.Fatalf("expected recovery refusal, got %v", err)
			}
		})
	}
}

// A merged load must not bypass exact selector types or explicit-null refusal.
func TestRecoveryMergedLoad(t *testing.T) {
	for _, load := range []string{
		"  <<: {recovery: null}\n",
		"  <<: {recovery: {call_index: \"1\", spike_stage: 2, window: 10s, tolerance_percent: 25%}}\n",
		"  <<: &profile\n    recovery: {call_index: !!str 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}\n",
		"  <<: [{recovery: null}]\n",
		"  <<: {recovery: null}\n" + recoveryBlock,
	} {
		if _, err := config.Parse([]byte(stagesConfig("", load, recoveryStages))); err == nil {
			t.Errorf("merged invalid recovery accepted: %s", load)
		}
	}
}

// Ground: boundary -- the raw check follows root merges and aliases of an
// entire load, without changing ordinary merge or valid explicit values.
func TestRecoveryMergedRootAndAlias(t *testing.T) {
	valid := stagesConfig("", recoveryBlock, recoveryStages)
	bad := strings.Replace(valid, "call_index: 1", "call_index: \"1\"", 1)
	wrap := func(raw string) string {
		return "<<:\n  " + strings.ReplaceAll(strings.TrimSuffix(raw, "\n"), "\n", "\n  ") + "\n"
	}
	alias := func(raw string) string {
		return wrap(strings.Replace(raw, "load:\n", "load: &load\n", 1)) + "load: *load\n"
	}
	for _, raw := range []string{wrap(bad), alias(bad)} {
		if _, err := config.Parse([]byte(raw)); err == nil {
			t.Error("invalid recovery inherited from root was accepted")
		}
	}
	for _, raw := range []struct {
		config  string
		enabled bool
	}{
		{wrap(valid), true},
		{stagesConfig("", strings.Replace(recoveryBlock, "  recovery:", "  <<:\n    recovery:", 1), recoveryStages), true},
		{stagesConfig("", strings.Replace(recoveryBlock, "call_index: 1", "call_index: &i 1", 1), recoveryStages), true},
		{stagesConfig("", "  <<: {stop_on_errors: 1%}\n", recoveryStages), false},
	} {
		cfg, err := config.Parse([]byte(raw.config))
		if err != nil {
			t.Errorf("valid merge/anchor refused: %v", err)
			continue
		}
		if (cfg.Load.Recovery != nil) != raw.enabled {
			t.Error("merge changed recovery's opt-in behavior")
		}
	}
}
