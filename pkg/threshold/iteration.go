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
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
)

// EvaluateIteration checks the limits of one named scenario on its whole
// measured iterations, using the report's own quantiles and terminal outcomes.
// A step is never counted as a separate iteration.
func EvaluateIteration(report engine.Report, state State, name string, limits Limits) []Result {
	var s *engine.ScenarioReport
	for i := range report.Scenarios {
		if report.Scenarios[i].Name == name {
			s = &report.Scenarios[i]
			break
		}
	}
	reason := iterationReason(report, state, s)
	if s == nil {
		s = &engine.ScenarioReport{}
	}
	var results []Result
	for _, item := range []struct {
		key   Key
		limit time.Duration
		q     metrics.Quantile
	}{
		{P50, limits.P50, s.P50}, {P99, limits.P99, s.P99},
	} {
		if item.limit <= 0 {
			continue
		}
		r := Result{Scenario: name, Key: item.key, Limit: item.limit, Value: item.q}
		if reason != "" {
			r.Verdict, r.Reason = VerdictUnknown, reason
		} else {
			r.Verdict, r.Reason = latency(item.limit, item.q)
		}
		results = append(results, r)
	}
	if limits.Errors != nil {
		r := Result{Scenario: name, Key: Errors, LimitPercent: limits.Errors.Text}
		if reason != "" {
			r.Verdict, r.Reason = VerdictUnknown, reason
		} else {
			r.Total = s.Iterations
			r.Bad = r.Total - s.ByCategory[engine.CategorySuccess]
			r.BadClient = s.ByCategory[engine.CategoryClientFault] + s.ByCategory[engine.CategoryClientError] + s.ByCategory[engine.CategoryBadResponse] + s.ByCategory[engine.CategoryUnknown]
			switch share.Decide(r.Bad, r.BadClient, r.Total, *limits.Errors) {
			case share.Holds:
				r.Verdict = VerdictPass
			case share.Breaks:
				r.Verdict = VerdictFail
			default:
				r.Verdict, r.Reason = VerdictUnknown, ReasonClientErrors
			}
		}
		results = append(results, r)
	}
	return results
}

// An iteration has at most one terminal failed/unsent step. Its report splits
// those results by category but not the reason a step was unsent. Only accept
// unsent results when the corresponding method row proves all were lost to
// the connection. A generator/stream loss or ambiguous counts prove nothing
// about the complete iteration, even if other rows have valid samples.
func iterationReason(report engine.Report, state State, s *engine.ScenarioReport) Reason {
	if state == Invalid && report.GeneratorDecidedTail() {
		return ReasonGenerator
	}
	if state != Complete {
		return notComplete(state)
	}
	if s == nil || s.Iterations == 0 {
		return ReasonNothingSent
	}
	if side, reason := runSideOf(report, &engine.MethodReport{}); side {
		return reason
	}
	if s.ByCategory[engine.CategoryAborted] > 0 {
		return ReasonGenerator
	}
	total := 0
	for _, count := range s.ByCategory {
		if count < 0 || count > s.Iterations-total {
			return ReasonInvalid
		}
		total += count
	}
	if total != s.Iterations {
		return ReasonInvalid
	}
	for _, step := range s.Steps {
		if step.AbortedHere > 0 {
			return ReasonGenerator
		}
		if step.NotSentHere == 0 {
			continue
		}
		found := false
		for i := range report.Methods {
			m := &report.Methods[i]
			if m.Method != step.Method {
				continue
			}
			if m.NotSentStream > 0 {
				return ReasonStream
			}
			if m.NotSentGenerator > 0 {
				return ReasonGenerator
			}
			if m.NotSent != step.NotSentHere || m.NotSentConnection != step.NotSentHere {
				return ReasonGenerator
			}
			found = true
			break
		}
		if !found {
			return ReasonGenerator
		}
	}
	return ""
}
