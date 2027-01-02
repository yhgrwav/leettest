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

package config_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — iteration limits are a distinct opt-in; a whole-iteration
// limit may exceed the timeout of an individual RPC. The old limits stay put.
func TestIterationPass_Config(t *testing.T) {
	cfg, err := config.Parse(passScenario("100", "2s", "      timeout: 500ms\n      pass:\n        errors: 2%\n      iteration_pass:\n        p50: 600ms\n        p99: 1s\n        errors: 1%\n", transferStep("          timeout: 500ms\n          pass:\n            errors: 3%\n")))
	if err != nil {
		t.Fatal(err)
	}
	c := cfg.Load.Calls[0]
	if c.IterationPass.P50 != 600*time.Millisecond || c.IterationPass.P99 != time.Second || c.IterationPass.Errors == nil || c.IterationPass.Errors.Text != "1%" {
		t.Fatalf("iteration limits: %+v", c.IterationPass)
	}
	if c.Pass.Errors == nil || c.Pass.Errors.Text != "2%" || c.Steps[0].Pass.Errors == nil || c.Steps[0].Pass.Errors.Text != "3%" {
		t.Fatal("legacy head/step limits changed")
	}
}

// Ground: boundary — no silent ignored limits, no per-step or search limits,
// no unsupported quantile, no malformed/exactly-too-large latency.
func TestIterationPass_RejectsInvalidConfig(t *testing.T) {
	for _, tt := range []struct {
		name string
		raw  []byte
	}{
		{"plain", []byte(scenarioCall("      iteration_pass:\n        errors: 1%\n"))},
		{"step", passScenario("10", "1s", "", transferStep("          iteration_pass:\n            errors: 1%\n"))},
		{"search", scenarioSearch("      iteration_pass:\n        errors: 1%\n", "", "")},
		{"null", passScenario("10", "1s", "      iteration_pass: null\n", transferStep(""))},
		{"null limit", passScenario("10", "1s", "      iteration_pass:\n        errors: null\n", transferStep(""))},
		{"empty", passScenario("10", "1s", "      iteration_pass: {}\n", transferStep(""))},
		{"latency without errors", passScenario("10", "1s", "      iteration_pass:\n        p50: 1ms\n", transferStep(""))},
		{"unsupported", passScenario("10", "1s", "      iteration_pass:\n        p95: 1ms\n        errors: 1%\n", transferStep(""))},
		{"fractional", passScenario("10", "1s", "      iteration_pass:\n        p50: 1ns\n        errors: 1%\n", transferStep(""))},
		{"too large", passScenario("10", "1s", "      iteration_pass:\n        p99: 1h\n        errors: 1%\n", transferStep(""))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Parse(tt.raw)
			if err == nil || !strings.Contains(err.Error(), "iteration_pass") {
				t.Fatalf("wanted iteration_pass rejection, got %v", err)
			}
		})
	}
}

// Ground: contract - inherited declarations cannot silently lose a limit.
// This includes merged calls/root mappings and aliases of the whole call.
func TestIterationPass_InheritedNull(t *testing.T) {
	rootMerge := func(raw []byte) []byte {
		return []byte("<<:\n  " + strings.ReplaceAll(strings.TrimSuffix(string(raw), "\n"), "\n", "\n  ") + "\n")
	}
	for _, tc := range []struct {
		name           string
		raw            []byte
		valid, enabled bool
	}{
		{"merge null", passScenario("10", "1s", "      <<: {iteration_pass: null}\n", transferStep("")), false, false},
		{"merged null alias", passScenario("10", "1s", "      data: &defaults {iteration_pass: null}\n      <<: *defaults\n", transferStep("")), false, false},
		{"merged sequence null", passScenario("10", "1s", "      <<: [{iteration_pass: ~}]\n", transferStep("")), false, false},
		{"null behind merged root", rootMerge(passScenario("10", "1s", "      iteration_pass: null\n", transferStep(""))), false, false},
		{"null override", passScenario("10", "1s", "      <<: {iteration_pass: null}\n      iteration_pass: {errors: 1%}\n", transferStep("")), false, false},
		{"merged null limit", passScenario("10", "1s", "      iteration_pass:\n        <<: {p99: null}\n        p99: 1ms\n        errors: 1%\n", transferStep("")), false, false},
		{"direct valid", passScenario("10", "1s", "      iteration_pass: {errors: 1%}\n", transferStep("")), true, true},
		{"merged valid", passScenario("10", "1s", "      <<: {iteration_pass: {errors: 1%}}\n", transferStep("")), true, true},
		{"valid root merge", rootMerge(passScenario("10", "1s", "      iteration_pass: {errors: 1%}\n", transferStep(""))), true, true},
		{"payload not a declaration", passScenario("10", "1s", "      data: {iteration_pass: null}\n", transferStep("")), true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse(tc.raw)
			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}
				if (cfg.Load.Calls[0].IterationPass.Errors != nil) != tc.enabled {
					t.Fatalf("unexpected opt-in: %+v", cfg.Load.Calls[0].IterationPass)
				}
			} else if err == nil || !errors.Is(err, config.ErrThreshold) || !strings.Contains(err.Error(), "iteration_pass") {
				t.Fatalf("want iteration_pass error, got %v", err)
			}
		})
	}
}
