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

package threshold

import (
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
)

func iterationSample() engine.Report {
	q := metrics.Quantile{Defined: true, Exact: true, Value: 60 * time.Millisecond}
	return engine.Report{Scenarios: []engine.ScenarioReport{
		{Name: "other", Iterations: 100, ByCategory: map[engine.Category]int{engine.CategorySuccess: 100}},
		{Name: "pay", Iterations: 200, Latencies: 100, P50: q, P99: q, ByCategory: map[engine.Category]int{engine.CategorySuccess: 100, engine.CategoryServerFault: 100}, Steps: []engine.ScenarioStepReport{{Method: "head", Reached: 200}, {Method: "tail", Reached: 200, FailedHere: 100}}},
	}, Methods: []engine.MethodReport{{Method: "head", Sent: 200, P50: metrics.Quantile{Defined: true, Exact: true, Value: 30 * time.Millisecond}}, {Method: "tail", Sent: 200, Failed: 100, P50: metrics.Quantile{Defined: true, Exact: true, Value: 30 * time.Millisecond}}}}
}

func iterationLimit(t *testing.T) Limits {
	t.Helper()
	p, err := share.Parse("40%", "")
	if err != nil {
		t.Fatal(err)
	}
	return Limits{P50: 40 * time.Millisecond, P99: 100 * time.Millisecond, Errors: &p}
}

// Ground: contract — an entire iteration is a single unit, not an RPC or an
// average over step percentiles. Limits only judge their own named scenario.
func TestEvaluateIteration_WholeUnit(t *testing.T) {
	results := EvaluateIteration(iterationSample(), Complete, "pay", iterationLimit(t))
	if len(results) != 3 {
		t.Fatalf("results: %+v", results)
	}
	for i, v := range []Verdict{VerdictFail, VerdictPass, VerdictFail} {
		if r := results[i]; r.Verdict != v || r.Scenario != "pay" || r.Method != "" {
			t.Errorf("result %d: %+v", i, r)
		}
	}
	if got := results[2]; got.Bad != 100 || got.BadClient != 0 || got.Total != 200 {
		t.Errorf("error share: %+v", got)
	}
}

// Ground: boundary — an absent, incomplete, invalid, censored or client-side
// result does not falsely pass a whole-iteration limit.
func TestEvaluateIteration_Unknown(t *testing.T) {
	for _, tt := range []struct {
		name   string
		modify func(*engine.Report)
		state  State
		want   Reason
	}{
		{"absent", func(r *engine.Report) { r.Scenarios = nil }, Complete, ReasonNothingSent},
		{"invalid", func(r *engine.Report) {}, Invalid, ReasonInvalid},
		{"incomplete", func(r *engine.Report) {}, Incomplete, ReasonIncomplete},
		{"aborted", func(r *engine.Report) {
			r.Scenarios[1].ByCategory = map[engine.Category]int{engine.CategorySuccess: 199, engine.CategoryAborted: 1}
		}, Complete, ReasonGenerator},
		{"unsent generator", func(r *engine.Report) {
			r.Scenarios[1].Steps[0].NotSentHere = 1
			r.Methods[0].NotSent = 1
			r.Methods[0].NotSentGenerator = 1
		}, Complete, ReasonGenerator},
	} {
		t.Run(tt.name, func(t *testing.T) {
			report := iterationSample()
			tt.modify(&report)
			got := EvaluateIteration(report, tt.state, "pay", iterationLimit(t))
			if len(got) != 3 {
				t.Fatalf("results: %+v", got)
			}
			for _, r := range got {
				if r.Verdict != VerdictUnknown || r.Reason != tt.want {
					t.Errorf("got %+v, want unknown %s", r, tt.want)
				}
			}
		})
	}
	report := iterationSample()
	report.Scenarios[1].P99.Exact = false
	got := EvaluateIteration(report, Complete, "pay", iterationLimit(t))
	if len(got) != 3 || got[1].Verdict != VerdictUnknown || got[1].Reason != ReasonCensored {
		t.Fatalf("censored: %+v", got)
	}
	report.Scenarios[1].ByCategory = map[engine.Category]int{engine.CategorySuccess: 100, engine.CategoryClientFault: 100}
	got = EvaluateIteration(report, Complete, "pay", iterationLimit(t))
	if len(got) != 3 || got[2].Verdict != VerdictUnknown || got[2].Reason != ReasonClientErrors || got[2].BadClient != 100 {
		t.Fatalf("client failures: %+v", got)
	}
}

// Ground: boundary - a connection loss is still one iteration failure; a
// stream or unclassified unsent result must remain undecidable.
func TestEvaluateIteration_ConnectionVersusRunSide(t *testing.T) {
	report := iterationSample()
	s := &report.Scenarios[1]
	s.ByCategory = map[engine.Category]int{engine.CategorySuccess: 100, engine.CategoryTimeout: 100}
	s.Steps[1].FailedHere, s.Steps[1].NotSentHere = 0, 100
	m := &report.Methods[1]
	m.Sent, m.Failed, m.NotSent, m.NotSentConnection = 100, 0, 100, 100
	got := EvaluateIteration(report, Complete, "pay", iterationLimit(t))
	if len(got) != 3 || got[2].Verdict != VerdictFail || got[2].Bad != 100 || got[2].Total != 200 {
		t.Fatalf("connection loss: %+v", got)
	}
	m.NotSentConnection, m.NotSentStream = 0, 100
	got = EvaluateIteration(report, Complete, "pay", iterationLimit(t))
	if len(got) != 3 || got[2].Verdict != VerdictUnknown || got[2].Reason != ReasonStream {
		t.Fatalf("stream loss: %+v", got)
	}
	m.NotSentStream = 0
	got = EvaluateIteration(report, Complete, "pay", iterationLimit(t))
	if len(got) != 3 || got[2].Verdict != VerdictUnknown {
		t.Fatalf("ambiguous loss: %+v", got)
	}
}
