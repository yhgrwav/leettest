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
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

func streamPassConfig(limits string) []byte {
	return []byte(fmt.Sprintf(`app:
  target: {ip: 127.0.0.1, port: 50051}
  tls: false
load:
  calls:
    - method: grpc.health.v1.Health/Watch
      rps: 100
      duration: 10s
      timeout: 3s
      stream: {max_duration: 2s, stall_timeout: 50ms}
      pass:
        streaming: {%s}
`, limits))
}

// Ground: contract - parsing and deciding an explicit limit consume
// separate measurements; having no terminal sample cannot imply success.
func TestStreamPassLimitsAreIndependent(t *testing.T) {
	cfg, err := config.Parse(streamPassConfig("first_message_p99_max: 20ms, duration_p99_max: 20ms, gap_p50_max: 10ms, gap_p95_max: 10ms, gap_p99_max: 10ms, messages_per_second_min: 5.5, unexpected_breaks_max: 0, stalled_max: 0"))
	if err != nil {
		t.Fatalf("explicit stream limits rejected: %v", err)
	}
	q := func(d time.Duration) metrics.Quantile {
		return metrics.Quantile{Defined: true, Exact: true, Value: d}
	}
	rate := 5.5
	stream := &engine.StreamReport{
		FirstMessage:      engine.StreamLatency{Count: 1000, P99: q(20 * time.Millisecond)},
		Duration:          engine.StreamLatency{Count: 0, P99: q(time.Millisecond)},
		Gaps:              engine.StreamLatency{Count: 1000, P50: q(5 * time.Millisecond), P95: q(10 * time.Millisecond), P99: q(20 * time.Millisecond)},
		MessagesPerSecond: &rate, UnexpectedBreaks: 1,
	}
	m := engine.MethodReport{Method: "/svc/Watch", Streaming: stream, Sent: 1000}
	rep := engine.Report{Methods: []engine.MethodReport{m}}
	results := threshold.Evaluate(rep, threshold.Complete, []threshold.MethodLimits{{Name: m.Method, Limits: cfg.Load.Calls[0].Pass}})
	want := map[string]threshold.Verdict{
		"first_message_p99_max": threshold.VerdictPass, "duration_p99_max": threshold.VerdictUnknown,
		"gap_p50_max": threshold.VerdictPass, "gap_p95_max": threshold.VerdictPass, "gap_p99_max": threshold.VerdictFail,
		"messages_per_second_min": threshold.VerdictPass, "unexpected_breaks_max": threshold.VerdictFail, "stalled_max": threshold.VerdictPass,
	}
	for _, r := range results {
		key := strings.TrimPrefix(string(r.Key), "streaming.")
		if got, ok := want[key]; !ok || r.Verdict != got {
			t.Errorf("%s = %s (%s), want %s", key, r.Verdict, r.Reason, got)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Errorf("missing stream verdicts: %v", want)
	}
}

// Ground: contract - unary and streaming thresholds cannot be silently interchanged.
func TestStreamPassBinding(t *testing.T) {
	base := string(streamPassConfig("stalled_max: 0"))
	for _, tc := range []struct{ name, config, want string }{
		{"no stall rule", strings.Replace(base, ", stall_timeout: 50ms", "", 1), "stream.stall_timeout"},
		{"unary call", strings.Replace(base, "      stream: {max_duration: 2s, stall_timeout: 50ms}\n", "", 1), "pass.streaming"},
		{"bare unary latency", strings.Replace(base, "streaming: {stalled_max: 0}", "p99: 1ms", 1), "pass.streaming"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.config))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %s, got %v", tc.want, err)
			}
		})
	}
}

// Ground: boundary - malformed thresholds must not become disabled checks.
func TestStreamPassLimitsRejectBadValues(t *testing.T) {
	for _, raw := range []string{
		"first_message_p99_max: -1ms", "duration_p99_max: nope", "gap_p99_max: 0s",
		"messages_per_second_min: -1", "unexpected_breaks_max: 1.5", "stalled_max: -1", "gap_max: 4ms", "",
	} {
		if _, err := config.Parse(streamPassConfig(raw)); err == nil || !strings.Contains(err.Error(), "pass.streaming") {
			t.Errorf("pass.streaming {%s}: wrong error %v", raw, err)
		}
	}
}
