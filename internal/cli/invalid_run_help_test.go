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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// Ground: contract - two causes can both give exit 2 but call for different changes.
func TestInvalidRunHelp_NextActionFollowsTheEvidence(t *testing.T) {
	flow := func(f FlowReport) RunReport { return RunReport{Flows: []FlowReport{f}} }
	method := func(m engine.MethodReport) RunReport {
		return RunReport{Report: engine.Report{RequestRejected: true, Methods: []engine.MethodReport{m}}}
	}
	limit := func(reason threshold.Reason) RunReport {
		r := threshold.Result{Key: threshold.P99, Verdict: threshold.VerdictUnknown, Reason: reason}
		if reason == threshold.ReasonClientErrors || reason == threshold.ReasonNothingSent {
			r.Key, r.LimitPercent = threshold.Errors, "5%"
		}
		return RunReport{Thresholds: []threshold.Result{r}}
	}
	q := metrics.Quantile{Defined: true, Exact: true, Value: time.Microsecond}
	changed := RunReport{ClockStepBefore: time.Microsecond, ClockStep: 2 * time.Microsecond}
	coarse := changed
	coarse.Methods = []engine.MethodReport{{P50: q}}
	methods := invalidNotesReport().Methods
	for _, tc := range []struct {
		name         string
		run          RunReport
		want, absent string
	}{
		{"cap", RunReport{Report: engine.Report{CapHit: &engine.CapHit{Unsent: 1}}}, "Retry on an idle generator", "raise the cap"},
		{"clock changed", changed, "Repeat on a host with a stable clock", ""},
		{"coarse clock already has advice", coarse, "Run on a host with a finer clock", "Repeat on a host with a stable clock"},
		{"client", method(methods[1]), "Check one request against the method schema", ""},
		{"unsupported compression", method(methods[3]), "Configure the target or proxy to use an encoding the client accepts", ""},
		{"mixed errors", method(methods[4]), "Check one failing call and its reported code before repeating the run", ""},
		{"rejected already has advice", method(methods[0]), "fix the request and run again", "Check one failing call"},
		{"empty pool", flow(FlowReport{Pools: []PoolReport{{Name: "p", Empty: 2}}}), "Check that the producing step succeeds", "Compare the number of records"},
		{"starved part", flow(FlowReport{Pools: []PoolReport{{Name: "p", Put: 1, Empty: 1}}, Starved: []StarvedPart{{Part: 2}}}), "Compare the number of records", "Check that the producing step succeeds"},
		{"few observations", limit(threshold.ReasonFewObservations), "Run longer at the same rate", ""},
		{"client failures decide", limit(threshold.ReasonClientErrors), "Resolve the client-side failures", ""},
		{"nothing sent", limit(threshold.ReasonNothingSent), "Check the not-sent counts", ""},
		{"healthy", RunReport{}, "", "Retry on an idle generator"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b strings.Builder
			PrintReport(&b, "localhost", tc.run)
			out := b.String()
			if (tc.want != "" && !strings.Contains(out, tc.want)) || (tc.absent != "" && strings.Contains(out, tc.absent)) {
				t.Errorf("want %q, exclude %q; report:\n%s", tc.want, tc.absent, out)
			}
		})
	}
}
