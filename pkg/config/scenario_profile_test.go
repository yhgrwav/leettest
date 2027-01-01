package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

const scenarioProfileHead = "      scenario: wallet-flow\n      steps:\n        - method: wallet.v1.WalletService/GetBalance\n"

// Ground: contract — stages are accepted on a scenario head and with a global
// initial warm-up, without adding a schedule to the steps.
func TestParse_ProfileScenarioWarmup(t *testing.T) {
	for _, tc := range []struct{ name, load, head string }{
		{"plain with warmup", "  warmup: 1s\n", ""},
		{"scenario without warmup", "", scenarioProfileHead},
		{"scenario with warmup", "  warmup: 2500ms\n", scenarioProfileHead},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse([]byte(stagesConfig("", tc.load, tc.head+goodStages)))
			if err != nil {
				t.Fatalf("valid profile: %v", err)
			}
			call := cfg.Load.Calls[0]
			if call.Stages == nil || len(*call.Stages) != 2 || (len(call.Steps) != 0) != (tc.head != "") {
				t.Errorf("profile/steps changed: %+v", call)
			}
		})
	}
}

// Ground: boundary — the global warm-up cannot cover every stage of any call,
// including a scenario. Equality is refused, not rounded into a measured run.
func TestParse_ProfileWarmupMustLeaveDuration(t *testing.T) {
	for _, duration := range []string{"3s", "3000000001ns"} {
		_, err := config.Parse([]byte(stagesConfig("", "  warmup: "+duration+"\n", scenarioProfileHead+goodStages)))
		if !errors.Is(err, config.ErrWarmupCoversTheCall) {
			t.Errorf("warmup %s: %v, want the warm-up duration refusal", duration, err)
		}
	}
}

// Ground: boundary — the sample budget for a staged head and each step is
// measured ticks, never full planned ticks or zero legacy rps. The tick at
// the warm-up end is itself measured.
func TestParse_ProfileP999MeasuredBudget(t *testing.T) {
	const plan = "      stages:\n        - {duration: 1s, from: 1000, to: 1000}\n        - {duration: 1s, from: 1000, to: 1000}\n"
	const headPass = "      pass: {p999: 500ms, errors: 1%}\n"
	const stepPass = "          pass: {p999: 500ms, errors: 1%}\n"
	for _, tc := range []struct {
		name, warmup, calls string
		pass                bool
	}{
		{"plain 1000", "1s", plan + headPass, true},
		{"plain 999", "1001ms", plan + headPass, false},
		{"scenario head 1000", "1s", scenarioProfileHead + plan + headPass, true},
		{"scenario head 999", "1001ms", scenarioProfileHead + plan + headPass, false},
		{"scenario step 1000", "1s", scenarioProfileHead + stepPass + plan, true},
		{"scenario step 999", "1001ms", scenarioProfileHead + stepPass + plan, false},
		{"zero measured ticks", "1ns", "      stages:\n        - {duration: 1s, from: 1, to: 1}\n" + headPass, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(stagesConfig("", "  warmup: "+tc.warmup+"\n", tc.calls)))
			if tc.pass {
				if err != nil {
					t.Fatalf("enough measured ticks: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "pass.p999") {
				t.Fatalf("insufficient measured ticks: %v, want a p999 budget refusal", err)
			}
		})
	}
}

// Ground: boundary — p999 validation must be bounded by the stage count,
// not by the number of ticks. This is parsed only; no load is started.
func TestParse_ProfileHugeMeasuredBudget(t *testing.T) {
	const plan = "      stages:\n        - {duration: 1h, from: 1000000000, to: 1000000000}\n      pass: {p999: 500ms, errors: 1%}\n"
	if _, err := config.Parse([]byte(stagesConfig("", "  warmup: 59m\n", plan))); err != nil {
		t.Errorf("large staged plan with enough measured ticks: %v", err)
	}
}
