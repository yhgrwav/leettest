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
	"encoding/json"
	"fmt"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// An omitted max_messages in somebody else's JSON is unknown, not an
// explicit zero. Exact durations avoid equating two sub-microsecond limits.
func (l *jsonStreamLimits) UnmarshalJSON(data []byte) error {
	type limits jsonStreamLimits
	var v struct {
		limits
		Timeout  *int64  `json:"timeout_ns"`
		Duration *int64  `json:"max_duration_ns"`
		Messages *uint64 `json:"max_messages"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*l = jsonStreamLimits(v.limits)
	l.missing = v.Timeout == nil || v.Duration == nil || v.Messages == nil
	if v.Timeout != nil {
		l.TimeoutNS = *v.Timeout
	}
	if v.Duration != nil {
		l.MaxDurationNS = *v.Duration
	}
	if v.Messages != nil {
		l.MaxMessages = *v.Messages
	}
	return nil
}

func streamRules(m *jsonMethod) (description string, known bool) {
	if m.Streaming == nil {
		return "unary", true
	}
	l := m.Streaming.Limits
	if l.missing || l.TimeoutNS <= 0 || l.MaxDurationNS <= 0 || l.MaxDurationNS >= l.TimeoutNS {
		return "server stream, unknown termination rules", false
	}
	return fmt.Sprintf("server stream, timeout %dns, max_duration %dns, max_messages %d", l.TimeoutNS, l.MaxDurationNS, l.MaxMessages), true
}

func streamDifferences(out []CompareDiff, pair methodPair) []CompareDiff {
	if pair.side[0].Streaming == nil && pair.side[1].Streaming == nil {
		return out
	}
	b, bok := streamRules(pair.side[0])
	n, nok := streamRules(pair.side[1])
	field := "RPC and termination " + pair.name
	if !bok || !nok {
		return append(out, CompareDiff{Field: field, Base: b, New: n, lines: []string{"not comparable: " + field + ": " + b + " -> " + n}})
	}
	return differ(out, field, b, n, "")
}

func comparisonP99(m *jsonMethod) *jsonQuantile {
	if m.Streaming == nil {
		return m.Latency.P99
	}
	if m.Streaming.FirstMessage.Count < metrics.MinCount(0.99) {
		return nil
	}
	return m.Streaming.FirstMessage.P99
}
