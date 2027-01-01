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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/compare"
)

func streamCompareFile(t *testing.T, path string, first, full time.Duration) RunFile {
	t.Helper()
	r := crBase().file(t, path)
	m := &r.Report.Methods[0]
	m.Latency.P99 = nil
	m.Streaming = &jsonStreaming{
		FirstMessage: jsonStreamLatency{Count: 1000, P99: quantile(crExact(first))},
		Duration:     jsonStreamLatency{Count: 1000, P99: quantile(crExact(full))},
	}
	if err := json.Unmarshal([]byte(`{"timeout_us":2000000,"timeout_ns":2000000000,"max_duration_us":1000000,"max_duration_ns":1000000000,"max_messages":0}`), &m.Streaming.Limits); err != nil {
		t.Fatal(err)
	}
	return r
}

// Ground: contract - a stream's first response slowed down while its
// duration got shorter. Compare must judge the former and name it.
func TestCompareServerStreamUsesFirstMessage(t *testing.T) {
	base := streamCompareFile(t, "base", 10*time.Millisecond, 900*time.Millisecond)
	next := streamCompareFile(t, "new", 30*time.Millisecond, 100*time.Millisecond)
	var out bytes.Buffer
	got, result := CompareRunsReport(&out, base, next, crLimit(t, "-max-p99-rise", "5%"), nil)
	if !got.Comparable || got.Verdict != compare.Fail || !strings.Contains(out.String(), "first message p99") {
		t.Fatalf("compare = %+v, want a first-message regression\n%s", got, out.String())
	}
	if len(result.Checks) < 1 || result.Checks[0].Key != "first_message_p99" ||
		result.Checks[0].BaseP99 == nil || result.Checks[0].NewP99 == nil || result.Checks[0].BaseP99.NS != int64(10*time.Millisecond) || result.Checks[0].NewP99.NS != int64(30*time.Millisecond) {
		t.Errorf("compare JSON did not identify first-message measurements: %+v", result.Checks)
	}
}

// Ground: contract - a saved capacity search is comparable only when its
// runs used the same first-message signal and the same bounds throughout.
func TestCompareServerStreamSearchGuards(t *testing.T) {
	makeFile := func(path string) SearchFile {
		r := streamCompareFile(t, path, time.Millisecond, 2*time.Millisecond)
		return SearchFile{Path: path, Report: BreakpointReport{Passport: r.Report.Passport, Method: trimSlash(r.Report.Methods[0].Method), Breakpoint: jsonBreakpoint{LatencyMetric: new("first_message"), Runs: []jsonRunBP{{Report: r.Report}}}}}
	}
	for _, tc := range []struct {
		name      string
		change    func(*BreakpointReport)
		wantEqual bool
	}{
		{"same", func(*BreakpointReport) {}, true},
		{"different timeout", func(r *BreakpointReport) { r.Breakpoint.Runs[0].Report.Methods[0].Streaming.Limits.TimeoutNS++ }, false},
		{"one search no longer records the metric", func(r *BreakpointReport) { r.Breakpoint.LatencyMetric = nil }, false},
		{"an uninstrumented search", func(r *BreakpointReport) {
			r.Breakpoint.LatencyMetric = nil
			r.Breakpoint.Runs[0].Report.Methods[0].Streaming = nil
		}, false},
		{"no step has rules", func(r *BreakpointReport) { r.Breakpoint.Runs = nil }, false},
		{"another step changed bounds", func(r *BreakpointReport) {
			other := makeFile("step")
			other.Report.Breakpoint.Runs[0].Report.Methods[0].Streaming.Limits.MaxMessages++
			r.Breakpoint.Runs = append(r.Breakpoint.Runs, other.Report.Breakpoint.Runs[0])
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b, n := makeFile("base"), makeFile("new")
			tc.change(&n.Report)
			var out bytes.Buffer
			got, _ := CompareSearchesReport(&out, b, n, nil)
			if got.Comparable != tc.wantEqual {
				t.Fatalf("comparable=%v want %v: %s", got.Comparable, tc.wantEqual, out.String())
			}
		})
	}
}

// Ground: contract - one RPC kind and one pair of termination rules; an
// absent cap in a saved file is not proof of an explicit zero (no count cap).
func TestCompareServerStreamRequiresMatchingTermination(t *testing.T) {
	for _, tc := range []struct {
		name, limits string
		unary        bool
	}{
		{name: "unary against streaming", unary: true},
		{name: "different timeout", limits: `{"timeout_us":2000000,"timeout_ns":2000000001,"max_duration_us":1000000,"max_duration_ns":1000000000,"max_messages":0}`},
		{name: "different duration", limits: `{"timeout_us":2000000,"timeout_ns":2000000000,"max_duration_us":1000000,"max_duration_ns":1000000001,"max_messages":0}`},
		{name: "different message cap", limits: `{"timeout_us":2000000,"timeout_ns":2000000000,"max_duration_us":1000000,"max_duration_ns":1000000000,"max_messages":5}`},
		{name: "unknown message cap", limits: `{"timeout_us":2000000,"timeout_ns":2000000000,"max_duration_us":1000000,"max_duration_ns":1000000000}`},
		{name: "unknown rules on both sides", limits: `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := streamCompareFile(t, "base", time.Millisecond, 2*time.Millisecond)
			next := streamCompareFile(t, "new", time.Millisecond, 2*time.Millisecond)
			m := &next.Report.Methods[0]
			if tc.unary {
				m.Streaming = nil
			} else {
				m.Streaming.Limits = jsonStreamLimits{}
				if err := json.Unmarshal([]byte(tc.limits), &m.Streaming.Limits); err != nil {
					t.Fatal(err)
				}
				if tc.limits == "{}" {
					base.Report.Methods[0].Streaming.Limits = m.Streaming.Limits
				}
			}
			var out bytes.Buffer
			got, _ := CompareRunsReport(&out, base, next, nil, crLimit(t, "-max-errors-rise", "5%"))
			if got.Comparable || got.Verdict != compare.Unknown {
				t.Fatalf("compared unlike or unknown termination: %+v\n%s", got, out.String())
			}
		})
	}
}
