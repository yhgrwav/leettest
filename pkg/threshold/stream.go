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
)

const (
	FirstMessageP99   Key = "streaming.first_message_p99_max"
	StreamDurationP99 Key = "streaming.duration_p99_max"
	GapP50            Key = "streaming.gap_p50_max"
	GapP95            Key = "streaming.gap_p95_max"
	GapP99            Key = "streaming.gap_p99_max"
	MessagesPerSecond Key = "streaming.messages_per_second_min"
	UnexpectedBreaks  Key = "streaming.unexpected_breaks_max"
	Stalled           Key = "streaming.stalled_max"
)

// StreamRules contains only explicitly configured limits. Pointers distinguish
// a zero rate or zero tolerated failures from a missing check.
type StreamRules struct {
	FirstMessageP99, DurationP99, GapP50, GapP95, GapP99 time.Duration
	MinMessagesPerSecond                                 *float64
	MaxUnexpectedBreaks, MaxStalled                      *int
}

func appendStream(results []Result, ml MethodLimits, m *engine.MethodReport, held Reason) []Result {
	rules := ml.Limits.Stream
	if rules == nil {
		return results
	}
	s := m.Streaming
	if s == nil {
		s = &engine.StreamReport{}
		if held == "" {
			held = ReasonNothingSent
		}
	}
	if m.Sent == 0 && held == "" {
		held = ReasonNothingSent
	}
	for _, c := range []struct {
		key        Key
		limit      time.Duration
		count      int64
		percentile float64
		value      metrics.Quantile
	}{
		{FirstMessageP99, rules.FirstMessageP99, s.FirstMessage.Count, 0.99, s.FirstMessage.P99},
		{StreamDurationP99, rules.DurationP99, s.Duration.Count, 0.99, s.Duration.P99},
		{GapP50, rules.GapP50, s.Gaps.Count, 0.50, s.Gaps.P50}, {GapP95, rules.GapP95, s.Gaps.Count, 0.95, s.Gaps.P95}, {GapP99, rules.GapP99, s.Gaps.Count, 0.99, s.Gaps.P99},
	} {
		if c.limit == 0 {
			continue
		}
		r := Result{Method: ml.Name, Key: c.key, Limit: c.limit, Value: c.value}
		if c.count < metrics.MinCount(c.percentile) {
			r.Value = metrics.Quantile{}
		}
		if held != "" {
			r.Verdict, r.Reason = VerdictUnknown, held
		} else {
			r.Verdict, r.Reason = latency(c.limit, r.Value)
		}
		results = append(results, r)
	}
	if minRate := rules.MinMessagesPerSecond; minRate != nil {
		r := Result{Method: ml.Name, Key: MessagesPerSecond, LimitRate: minRate, Rate: s.MessagesPerSecond, Verdict: VerdictPass}
		switch {
		case held != "":
			r.Verdict, r.Reason = VerdictUnknown, held
		case r.Rate == nil:
			r.Verdict, r.Reason = VerdictUnknown, ReasonFewObservations
		case *r.Rate < *minRate:
			r.Verdict = VerdictFail
		}
		results = append(results, r)
	}
	for _, c := range []struct {
		key      Key
		limit    *int
		observed int
	}{
		{UnexpectedBreaks, rules.MaxUnexpectedBreaks, s.UnexpectedBreaks}, {Stalled, rules.MaxStalled, s.Stalled},
	} {
		if c.limit == nil {
			continue
		}
		r := Result{Method: ml.Name, Key: c.key, LimitCount: c.limit, Count: new(c.observed), Verdict: VerdictPass}
		switch {
		case held != "":
			r.Verdict, r.Reason = VerdictUnknown, held
		case c.observed > *c.limit:
			r.Verdict = VerdictFail
		}
		results = append(results, r)
	}
	return results
}
