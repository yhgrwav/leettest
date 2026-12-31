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

package prometheus

import (
	"strings"
	"testing"
)

// Ground: contract - stream counters and measurements have their own series;
// the existing unary latency has no stream-labelled series.
func TestStreamMetricsRender(t *testing.T) {
	active := 2
	methods := []Method{
		{Name: "a.B/Unary"},
		{Name: "a.B/Stream", Calls: [11]int64{2}, Stream: &Stream{Messages: 3, Bytes: 12, Stalled: 1, Active: &active, FirstMessage: Histogram{Count: 2}, Duration: Histogram{Count: 1}, Gaps: Histogram{Count: 1}, Censored: [6]int{1, 0, 0, 0, 0, 0}}},
	}
	var b strings.Builder
	if err := Render(&b, View{Started: true, Methods: methods}); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	want := []string{
		"leettest_calls_total{method=\"a.B/Stream\",category=\"success\"} 2",
		"leettest_stream_first_message_seconds_count{method=\"a.B/Stream\"} 2",
		"leettest_stream_duration_seconds_count{method=\"a.B/Stream\"} 1",
		"leettest_stream_gap_seconds_count{method=\"a.B/Stream\"} 1",
		"leettest_stream_messages_received_total{method=\"a.B/Stream\"} 3",
		"leettest_stream_bytes_received_total{method=\"a.B/Stream\"} 12",
		"leettest_stream_censored_total{method=\"a.B/Stream\",cause=\"max_messages\"} 1",
		"leettest_stream_active{method=\"a.B/Stream\"} 2",
	}
	for _, line := range want {
		if !strings.Contains(text, line+"\n") {
			t.Errorf("missing %q", line)
		}
	}
	if strings.Contains(text, "leettest_latency_seconds_count{method=\"a.B/Stream\"}") || strings.Contains(text, "leettest_stream_active{method=\"a.B/Unary\"}") {
		t.Error("wrong method in latency or stream family")
	}
	b.Reset()
	if err := Render(&b, View{Started: false, Methods: methods}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "method=\"a.B/Stream\"") {
		t.Error("pre-start scrape contains samples")
	}
}
