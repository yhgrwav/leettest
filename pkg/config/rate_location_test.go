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

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — diagnostics identify the rate, not an identical number in request data.
func TestRateErrorLocation(t *testing.T) {
	for _, tt := range []struct{ name, raw, path, line string }{
		{"second call", "load:\n  calls:\n    - {method: a.B/C, rps: 1, data: {rps: 0.5}}\n    - method: a.B/D\n      rps: 0.5\n", "load.calls[1].rps", "line 5"},
		{"stage endpoint", "load:\n  calls:\n    - stages: [{from: 1, to: '0.5'}]\n", "load.calls[0].stages[0].to", "line 3"},
		{"search step", "load:\n  breakpoint:\n    step: 0.5\n", "load.breakpoint.step", "line 3"},
		{"flow part", "load:\n  flows:\n    - parts:\n        - {rps: 0.5}\n", "load.flows[0].parts[0].rps", "line 4"},
		{"alias use", "load:\n  calls:\n    - data: {ratio: &rate '0.5'}\n      rps: *rate\n", "load.calls[0].rps", "line 4"},
		{"invalid collection", "load:\n  calls:\n    - rps: {header: do-not-print}\n", "load.calls[0].rps", "line 3"},
		{"invalid block collection", "load:\n  calls:\n    - rps:\n        header: do-not-print\n", "load.calls[0].rps", "line 3"},
		{"invalid sequence alias", "load:\n  calls:\n    - data: {wrong: &rate [do-not-print]}\n      rps: *rate\n", "load.calls[0].rps", "line 4"},
		{"incorrect text alias", "load:\n  calls:\n    - data: {wrong: &rate 'do-not-print'}\n      rps: *rate\n", "load.calls[0].rps", "line 4"},
		{"quoted path", "'load':\n  'calls':\n    - 'rps': 0.5\n", "load.calls[0].rps", "line 3"},
		{"tagged scalar", "load:\n  calls:\n    - rps: !!str 0.5\n", "load.calls[0].rps", "line 3"},
		{"tagged scalar alias", "load:\n  calls:\n    - data: {wrong: &rate !!str 0.5}\n      rps: *rate\n", "load.calls[0].rps", "line 4"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tt.raw))
			if !errors.Is(err, config.ErrFractionalRPS) || !errors.Is(err, config.ErrReadConfig) {
				t.Fatalf("error = %v, want invalid rate and config read error", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, tt.path) || !strings.Contains(msg, tt.line) {
				t.Errorf("error %q lacks %s or %s", msg, tt.path, tt.line)
			}
			if strings.Contains(msg, "do-not-print") {
				t.Error("error contains arbitrary request data")
			}
		})
	}
}

// Ground: contract — diagnostics may not change accepted whole rates or data.
func TestRateLocationKeepsValidScalars(t *testing.T) {
	raw := `app:
  target: {ip: localhost, port: 50051}
load:
  calls:
    - method: a.B/C
      rps: &rate '3'
      duration: 1s
      data: {rps: 0.5, from: 0.7}
    - method: a.B/D
      rps: *rate
      duration: 1s
    - method: a.B/E
      rps: "+3"
      duration: 1s
`
	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	for i, call := range cfg.Load.Calls {
		if call.RPS != 3 {
			t.Errorf("call %d: rps = %d, want 3", i, call.RPS)
		}
	}
}

// Ground: contract — diagnostics may quote a numeric rate written at the
// rate key, but must never copy values from request data referenced by alias.
func TestRateLocationRedactsNumericAlias(t *testing.T) {
	const canary = "73168429.125"
	for _, tc := range []struct {
		name, raw, line string
		wantValue       bool
	}{
		{"literal", "load:\n  calls:\n    - rps: " + canary + "\n", "line 3", true},
		{"anchored literal", "load:\n  calls:\n    - rps: &rate '" + canary + "'\n", "line 3", true},
		{"alias", "load:\n  calls:\n    - data: {number: &rate '" + canary + "'}\n      rps: *rate\n", "line 4", false},
		{"tagged alias source", "load:\n  calls:\n    - data: {number: &rate !!str " + canary + "}\n      rps: *rate\n", "line 4", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.raw))
			if !errors.Is(err, config.ErrFractionalRPS) || !errors.Is(err, config.ErrReadConfig) {
				t.Fatalf("want invalid rate and config read error, got %v", err)
			}
			msg := err.Error()
			if !strings.Contains(msg, tc.line) || !strings.Contains(msg, "load.calls[0].rps") {
				t.Error("rate path or line missing")
			}
			if strings.Contains(msg, canary) != tc.wantValue {
				t.Errorf("rate diagnostic displays numeric value = %t; want %t", !tc.wantValue, tc.wantValue)
			}
		})
	}
}
