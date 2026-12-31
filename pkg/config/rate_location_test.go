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
				t.Error("error contains the contents of the invalid mapping")
			}
		})
	}
}
