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
	"math"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — exact observed extrema, method identity/order, and
// unavailable measurements are not replaced with zeros or partial ranges.
func TestRepeatJSONSpread(t *testing.T) {
	zero := repeatRow("/a.S/A", 0, 0)
	zero.P99.Defined = true
	lower := repeatRow("/a.S/C", 1200, 7.25)
	lower.P99.Exact = false
	nonfinite := repeatRow("/a.S/D", 381, math.Inf(1))
	runs := []RunReport{
		repeatRun(zero, repeatRow("/a.S/B", 0, 10), repeatRow("/a.S/C", 11, 6), nonfinite, repeatRow("step#1", 1, 4)),
		repeatRun(repeatRow("/a.S/D", 123, 5), lower, repeatRow("/a.S/B", 11, 20), repeatRow("/a.S/A", 999, 4.125)),
	}
	var out bytes.Buffer
	err := WriteRepeatJSON(&out, RepeatJSON{Version: "v1.test", Requested: 2, Outcome: OutcomeComplete, RunExitCodes: []int{0, 4}, Runs: runs})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"schema_version":1,"mode":"repeat","leettest_version":"v1.test","requested_runs":2,"completed_runs":2,"outcome":"complete","run_exit_codes":[0,4]`,
		`{"method":"/a.S/A","p99_ns":{"min":0,"max":999},"p99_unavailable":null,"sent_per_second":{"min":0,"max":4.125},"sent_per_second_unavailable":null}`,
		`{"method":"/a.S/B","p99_ns":null,"p99_unavailable":{"run":1,"reason":"too_few_observations"},"sent_per_second":{"min":10,"max":20},"sent_per_second_unavailable":null}`,
		`{"method":"/a.S/C","p99_ns":null,"p99_unavailable":{"run":2,"reason":"lower_bound"},"sent_per_second":{"min":6,"max":7.25},"sent_per_second_unavailable":null}`,
		`{"method":"/a.S/D","p99_ns":{"min":123,"max":381},"p99_unavailable":null,"sent_per_second":null,"sent_per_second_unavailable":{"run":1,"reason":"nonfinite"}}`,
		`{"method":"step#1","p99_ns":null,"p99_unavailable":{"run":2,"reason":"no_method"},"sent_per_second":null,"sent_per_second_unavailable":{"run":2,"reason":"no_method"}}`,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %s from %s", want, out.String())
		}
	}
	var decoded jsonRepeat
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Spread) != 5 || decoded.Spread[0].Method != "/a.S/A" || decoded.Spread[4].Method != "step#1" {
		t.Fatalf("method order: %+v", decoded.Spread)
	}
}

func TestRepeatJSONUnavailableWindow(t *testing.T) {
	runs := []RunReport{repeatRun(repeatRow("/a.S/A", time.Millisecond, 1)),
		{Report: engine.Report{Methods: []engine.MethodReport{repeatRow("/a.S/A", 2*time.Millisecond, math.NaN())}}}}
	var out bytes.Buffer
	if err := WriteRepeatJSON(&out, RepeatJSON{Requested: 2, Outcome: OutcomeComplete, RunExitCodes: []int{0, 0}, Runs: runs}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"sent_per_second":null,"sent_per_second_unavailable":{"run":2,"reason":"no_measured_window"}`) {
		t.Errorf("no window recognized: %s", out.String())
	}
}

func TestRepeatJSONPartial(t *testing.T) {
	for _, outcome := range []string{OutcomeInvalid, OutcomeIncomplete} {
		t.Run(outcome, func(t *testing.T) {
			var out bytes.Buffer
			if err := WriteRepeatJSON(&out, RepeatJSON{Requested: 3, Outcome: outcome, RunExitCodes: []int{0}, Runs: []RunReport{repeatRun(repeatRow("/a.S/A", 1, 10))}}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), `"requested_runs":3,"completed_runs":1,"outcome":"`+outcome+`","run_exit_codes":[0],"spread":null`) {
				t.Errorf("partial report: %s", out.String())
			}
		})
	}
}

func TestRepeatJSONNonfiniteRate(t *testing.T) {
	for _, value := range []float64{math.NaN(), math.Inf(-1), math.Inf(1)} {
		runs := []RunReport{repeatRun(repeatRow("/a.S/A", 1, 0)), repeatRun(repeatRow("/a.S/A", 2, value))}
		var out bytes.Buffer
		if err := WriteRepeatJSON(&out, RepeatJSON{Requested: 2, Outcome: OutcomeComplete, Runs: runs}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), `"sent_per_second":null,"sent_per_second_unavailable":{"run":2,"reason":"nonfinite"}`) {
			t.Errorf("rate %v: %s", value, out.String())
		}
	}
}
