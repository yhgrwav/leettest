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
)

func streamReportFixture() engine.Report {
	q := func(ms int) metrics.Quantile {
		return metrics.Quantile{Value: time.Duration(ms) * time.Millisecond, Exact: true, Defined: true}
	}
	rate, mean, peak := 14.0, 1.5, 2
	return engine.Report{Sent: 6, Failed: 1, Methods: []engine.MethodReport{
		{Method: "a.B/Unary", Sent: 1, P50: q(2)},
		{Method: "a.B/Stream", Sent: 5, Failed: 1, Streaming: &engine.StreamReport{
			FirstMessage:     engine.StreamLatency{Count: 4, P50: q(5), Max: q(20)},
			Duration:         engine.StreamLatency{Count: 2, P50: q(50), Max: q(100)},
			Gaps:             engine.StreamLatency{Count: 10, Max: q(15)},
			MessagesReceived: 14, MessagesPerSecond: &rate, Stalled: 1, Unfinished: 1, UnexpectedBreaks: 1,
			ActiveStreams: engine.StreamActivity{Max: &peak, Mean: &mean},
			Censored:      engine.StreamCensored{Count: 3, MaxMessages: 1, Unfinished: 1, CutOff: 1},
			Limits:        engine.StreamLimits{Timeout: time.Second, MaxDuration: time.Second / 2, MaxMessages: 10},
		}},
	}}
}

// Ground: contract - optional block on a streaming-only row; times are not
// copied into unary latency, and censoring is not hidden in failed.
func TestStreamReportJSON(t *testing.T) {
	out := writeJSON(t, jsonRun(streamReportFixture()))
	methods := field(t, out, "methods").([]any)
	if _, exists := methods[0].(map[string]any)["streaming"]; exists {
		t.Error("unary report gained a streaming block")
	}
	m := methods[1]
	if field(t, m, "latency", "p50") != nil {
		t.Error("stream latency reused unary field")
	}
	st := field(t, m, "streaming")
	for _, c := range []struct {
		path []string
		want any
	}{
		{[]string{"first_message", "count"}, float64(4)},
		{[]string{"first_message", "p50", "ns"}, float64(5e6)},
		{[]string{"duration", "count"}, float64(2)},
		{[]string{"duration", "max", "ns"}, float64(100e6)},
		{[]string{"gaps", "count"}, float64(10)},
		{[]string{"gaps", "max", "ns"}, float64(15e6)},
		{[]string{"first_message", "p99"}, nil},
		{[]string{"censored", "count"}, float64(3)},
		{[]string{"censored", "max_messages"}, float64(1)},
		{[]string{"censored", "unfinished"}, float64(1)},
		{[]string{"unexpected_breaks"}, float64(1)},
		{[]string{"stalled"}, float64(1)},
		{[]string{"unfinished"}, float64(1)},
		{[]string{"messages_received"}, float64(14)},
		{[]string{"messages_per_second"}, float64(14)},
		{[]string{"active_streams", "max"}, float64(2)},
		{[]string{"active_streams", "mean"}, 1.5},
		{[]string{"limits", "timeout_us"}, float64(1e6)},
		{[]string{"limits", "max_duration_us"}, float64(5e5)},
	} {
		if got := field(t, st, c.path...); got != c.want {
			t.Errorf("%v = %v, want %v", c.path, got, c.want)
		}
	}
	if field(t, m, "failed") != float64(1) {
		t.Error("censored stream added to failed")
	}
}

// Ground: contract - the block is omitted on a unary method, not when a
// configured server-streaming method has zero measured calls.
func TestStreamReportEmptyJSON(t *testing.T) {
	r := engine.Report{Methods: []engine.MethodReport{
		{Method: "a.B/Unary"},
		{Method: "a.B/Stream", Streaming: &engine.StreamReport{
			Limits: engine.StreamLimits{Timeout: time.Second, MaxDuration: time.Second / 2},
		}},
	}}
	out := writeJSON(t, jsonRun(r))
	methods := field(t, out, "methods").([]any)
	if _, exists := methods[0].(map[string]any)["streaming"]; exists {
		t.Error("unary report gained a streaming block")
	}
	st := field(t, methods[1], "streaming")
	for _, path := range [][]string{
		{"first_message", "count"}, {"duration", "count"}, {"gaps", "count"},
		{"censored", "count"}, {"messages_received"},
	} {
		if got := field(t, st, path...); got != float64(0) {
			t.Errorf("%v = %v, want explicit zero", path, got)
		}
	}
	if got := field(t, st, "first_message", "p99"); got != nil {
		t.Errorf("unmeasured p99 = %v, want null", got)
	}
	if got := field(t, st, "limits", "timeout_ns"); got != float64(time.Second) {
		t.Errorf("timeout = %v, want %d", got, time.Second)
	}
}

// Ground: contract - the method row makes clear which latency is shown; the
// other measurements and the unfinished count must remain visible.
func TestStreamReportText(t *testing.T) {
	var b strings.Builder
	PrintReport(&b, "localhost:50051", RunReport{Report: streamReportFixture()})
	s := strings.Join(strings.Fields(b.String()), " ")
	for _, word := range []string{"first message", "stream duration", "message gaps", "unfinished 1", "stalled 1", "unexpected breaks 1", "max_messages 1"} {
		if !strings.Contains(s, word) {
			t.Errorf("missing %q in %s", word, s)
		}
	}
}

// Ground: contract - configured limits differing below one microsecond must
// remain distinguishable for comparing streams.
func TestStreamReportExactLimits(t *testing.T) {
	r := streamReportFixture()
	r.Methods[1].Streaming.Limits.MaxDuration = 1900 * time.Nanosecond
	r.Methods[1].Streaming.Limits.StallTimeout = time.Nanosecond
	out := writeJSON(t, jsonRun(r))
	m := field(t, out, "methods").([]any)[1]
	if got := field(t, m, "streaming", "limits", "max_duration_ns"); got != float64(1900) {
		t.Errorf("rounded max_duration: %v", got)
	}
	if got := field(t, m, "streaming", "limits", "stall_timeout_ns"); got != float64(1) {
		t.Errorf("lost stall_timeout: %v", got)
	}
}

// Ground: contract - the existing clock accuracy guard also applies to the
// independent stream distributions, without populating unary latency.
func TestStreamReportCoarseClock(t *testing.T) {
	r := streamReportFixture()
	r.Methods[0].P50.Value = 30 * time.Millisecond
	run := RunReport{Report: r, ClockStep: 2 * time.Millisecond}
	if !ClockTooCoarse(run) {
		t.Error("stream first message median ignored by clock guard")
	}
	run.ClockStep = time.Millisecond
	if ClockTooCoarse(run) {
		t.Error("clock incorrectly marked coarse for stream median")
	}
}
