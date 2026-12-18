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
	"strconv"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// p99JSON mirrors p999JSON for the plain p99 field.
func p99JSON(t *testing.T, m engine.MethodReport) any {
	t.Helper()

	out := writeJSON(t, jsonRun(engine.Report{Sent: m.Sent, Methods: []engine.MethodReport{m}}))
	method := field(t, out, "methods").([]any)[0]

	return field(t, method, "latency", "p99")
}

// Ground: contract — below the minimum count p99 is not the maximum: the JSON
// field is null and the text says why, with the observations behind it.
func TestP99BelowTheThresholdIsNullAndExplained(t *testing.T) {
	for _, n := range []int{0, 99} {
		m := p999Method(t, n, 0)
		if m.P99.Defined {
			t.Errorf("n=%d: the engine still prints a percentile at the max: %+v", n, m.P99)
		}
		if v := p99JSON(t, m); v != nil {
			t.Errorf("n=%d: latency.p99 = %v, want null", n, v)
		}
		want := "  p99: too few observations (" + strconv.Itoa(n) + " of 100)"
		if text := p999Text(m); !strings.Contains(text, want+"\n") {
			t.Errorf("n=%d: report has no line %q:\n%s", n, want, text)
		}
	}
}

// Ground: contract — at one hundred observations p99 is the percentile rule's
// value, exact, and text and JSON agree on it.
func TestP99AtTheThresholdIsTheRulesValue(t *testing.T) {
	m := p999Method(t, 100, 0)

	if !m.P99.Defined || !m.P99.Exact {
		t.Fatalf("p99 = %+v, want an exact defined value at the minimum", m.P99)
	}
	if v := p99JSON(t, m); v == nil {
		t.Fatal("latency.p99 = null, want the value at the minimum")
	}
	if text := p999Text(m); strings.Contains(text, "  p99: too few observations") {
		t.Errorf("the note stays at the minimum:\n%s", text)
	}
}
