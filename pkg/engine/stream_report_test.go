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

package engine

import (
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract - these observations are the oracle's exact counts and
// intervals. Warmup, a client limit, a timeout and an unfinished call cannot
// contaminate the legacy unary histograms or add phantom durations.
func TestStreamStats_SeparateDistributions(t *testing.T) {
	s := NewStats()
	origin := time.Now()
	at := func(ms int) time.Time { return origin.Add(time.Duration(ms) * time.Millisecond) }
	s.Reserve(10*time.Second, "stream", "unary")
	s.reserveStream("stream", StreamLimits{Timeout: 2 * time.Second, MaxDuration: time.Second})
	s.Start(origin, time.Second)
	record := func(tick, opened, first, done int, messages uint64, category Category, end StreamEnd, stalled, broken bool) {
		r := Result{Method: "stream", ScheduledAt: at(tick), BegunAt: at(opened), Outcome: Outcome{SentAt: at(opened), DoneAt: at(done), Category: category,
			Stream: &StreamOutcome{OpenedAt: at(opened), Messages: messages, Bytes: messages * 5, End: end, Stalled: stalled, UnexpectedBreak: broken}}}
		if first >= 0 {
			r.Stream.FirstAt = at(first)
		}
		s.StreamOpened(r.Method, r.ScheduledAt, r.Stream.OpenedAt)
		for i := uint64(1); i < messages; i++ {
			s.StreamGap(r.Method, r.ScheduledAt, 10*time.Millisecond)
		}
		s.StreamClosed(r.Method, r.ScheduledAt, r.DoneAt)
		s.recordStreamResult(r)
	}
	record(0, 0, 10, 20, 2, CategorySuccess, StreamEOF, false, false)
	record(1000, 1000, 1010, 1040, 3, CategorySuccess, StreamEOF, false, false)
	record(1100, 1100, 1110, 1120, 2, CategoryAborted, StreamMaxMessages, false, false)
	record(1200, 1200, -1, 1250, 0, CategorySuccess, StreamEOF, false, false)
	record(1300, 1300, 1310, 1350, 1, CategoryTimeout, StreamDeadline, true, false)
	record(1400, 1400, 1410, 1500, 1, CategoryAborted, StreamUnfinished, false, false)
	record(1600, 1600, -1, 1650, 0, CategoryCutOff, StreamError, false, true)
	s.Record(Result{Method: "unary", ScheduledAt: at(1700), BegunAt: at(1700), Outcome: Outcome{Category: CategorySuccess, SentAt: at(1700), DoneAt: at(1702)}})
	s.EndSending(at(2000))
	s.Finish(at(2000))
	got := s.Report()
	if got.Sent != 7 || got.Failed != 2 || got.WarmupSent != 1 {
		t.Errorf("totals sent %d failed %d warmup %d", got.Sent, got.Failed, got.WarmupSent)
	}
	m := got.Methods[0]
	if m.Method != "stream" || m.Streaming == nil {
		t.Fatalf("missing stream report: %+v", m)
	}
	if m.Latencies != 0 || m.P50.Defined || m.Warmup != nil {
		t.Error("stream leaked into unary distribution")
	}
	st := m.Streaming
	if st.FirstMessage.Count != 4 || st.Duration.Count != 2 || st.Gaps.Count != 3 || st.MessagesReceived != 7 || st.BytesReceived != 35 {
		t.Errorf("wrong stream distributions: %+v", st)
	}
	if !st.FirstMessage.P50.Defined || st.FirstMessage.P50.Value < 10*time.Millisecond || st.FirstMessage.P50.Value > 10100*time.Microsecond {
		t.Errorf("first message should retain 10ms, got %+v", st.FirstMessage.P50)
	}
	if st.FirstMessage.P99.Defined || !st.Duration.Max.Defined || st.Duration.Max.Value < 50*time.Millisecond || st.Duration.Max.Value > 51*time.Millisecond {
		t.Errorf("invented or wrong latency: %+v", st.Duration)
	}
	if st.Censored.Count != 4 || st.Censored.MaxMessages != 1 || st.Censored.TimedOut != 1 || st.Censored.CutOff != 1 || st.Unfinished != 1 || st.Stalled != 1 || st.UnexpectedBreaks != 1 {
		t.Errorf("wrong censoring: %+v", st)
	}
	if st.MessagesPerSecond == nil || *st.MessagesPerSecond != 7 || st.MessagesPerStream.Count != 6 {
		t.Error("wrong rate or per-RPC denominator")
	}
	if got.Methods[1].Streaming != nil || got.Methods[1].Latencies != 1 {
		t.Error("unary report changed")
	}
	// Export the same three distributions, not the intentionally empty
	// unary histogram for this row. Round-trip through the file reader.
	hist := s.Histograms()
	raw, err := metrics.MarshalHistograms(hist)
	if err != nil {
		t.Fatal(err)
	}
	hist, err = metrics.UnmarshalHistograms(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		kind  metrics.Kind
		name  string
		count int64
		p50   metrics.Quantile
	}{
		{"stream_first_message", "stream", st.FirstMessage.Count, st.FirstMessage.P50},
		{"stream_duration", "stream", st.Duration.Count, st.Duration.P50},
		{"stream_gap", "stream", st.Gaps.Count, st.Gaps.P50},
		{metrics.KindMethod, "unary", 1, got.Methods[1].P50},
	}
	if len(hist) != len(want) {
		t.Fatalf("got %d histograms, want %d", len(hist), len(want))
	}
	for i, w := range want {
		h := hist[i]
		if h.Kind != w.kind || h.Name != w.name || h.Snapshot.Count() != w.count || h.Snapshot.Percentile(.5) != w.p50 {
			t.Errorf("histogram %d: %s %s count=%d p50=%+v, want %+v", i, h.Kind, h.Name, h.Snapshot.Count(), h.Snapshot.Percentile(.5), w)
		}
	}
}

// Ground: contract - overlap contributes twice to activity, idle time zero;
// the drain is not included in the measured window.
func TestStreamStats_Activity(t *testing.T) {
	s := NewStats()
	origin := time.Now()
	at := func(ms int) time.Time { return origin.Add(time.Duration(ms) * time.Millisecond) }
	s.Reserve(time.Second*3, "s")
	s.reserveStream("s", StreamLimits{})
	s.Start(origin, 0)
	s.StreamOpened("s", at(0), at(0))
	s.StreamOpened("s", at(200), at(200))
	s.StreamClosed("s", at(0), at(600))
	s.EndSending(at(1000))
	s.StreamClosed("s", at(200), at(1500))
	s.Finish(at(1500))
	st := s.Report().Methods[0].Streaming
	if st == nil || st.ActiveStreams.Max == nil || *st.ActiveStreams.Max != 2 || st.ActiveStreams.Mean == nil || *st.ActiveStreams.Mean != 1.4 {
		t.Fatalf("unexpected activity %+v, want peak 2 and mean 1.4", st)
	}
}

// Ground: concurrency - a custom sender violating the chronological observer
// contract must not produce an invented peak or mean from reordered events.
func TestStreamStats_OutOfOrderActivity(t *testing.T) {
	s := NewStats()
	origin := time.Now()
	at := func(ms int) time.Time { return origin.Add(time.Duration(ms) * time.Millisecond) }
	s.Reserve(time.Second*3, "s")
	s.reserveStream("s", StreamLimits{})
	s.Start(origin, 0)
	s.StreamOpened("s", at(0), at(0))
	s.StreamOpened("s", at(200), at(200))
	s.StreamClosed("s", at(0), at(100))
	s.StreamClosed("s", at(200), at(300))
	s.EndSending(at(1000))
	s.Finish(at(1000))
	st := s.Report().Methods[0].Streaming
	if st == nil || st.ActiveStreams.Mean != nil || st.ActiveStreams.Max != nil {
		t.Fatalf("out-of-order activity was reported as a known measurement: %+v", st)
	}
}

// Ground: contract - a successful stream must remain a successful RPC in the
// existing counters even though the ordinary latency histogram is empty.
func TestStreamStats_ExportEOFSucceedsWithoutUnaryLatency(t *testing.T) {
	s, start := startedStats(0, "s")
	s.reserveStream("s", StreamLimits{})
	s.recordStreamResult(Result{Method: "s", ScheduledAt: start, BegunAt: start, Outcome: Outcome{SentAt: start, DoneAt: start.Add(time.Millisecond), Category: CategorySuccess, Stream: &StreamOutcome{OpenedAt: start, End: StreamEOF}}})
	m := onlyMethod(t, exportOf(s))
	if m.Calls[ExportSuccess] != 1 || m.Count != 0 {
		t.Errorf("stream export success %d, unary hist count %d", m.Calls[ExportSuccess], m.Count)
	}
}

// Ground: contract - choosing the streaming collector must not turn off
// content checks on a different unary row in the same run.
func TestStreamStats_MixedCollectorPreservesReplyChecks(t *testing.T) {
	calls := []Call{{Method: "unary", CheckedReplies: map[int]bool{0: true}}, {Method: "stream", Stream: &StreamOptions{MaxDuration: time.Second}}}
	tick := time.Now()
	e := &Engine{stats: NewStats(), opts: Options{Calls: calls}, checks: checksFor(calls), startedAt: tick}
	e.stats.Reserve(time.Second*2, "unary", "stream")
	e.stats.reserveStream("stream", StreamLimits{})
	e.stats.Start(tick, 0)
	results := make(chan Result, 2)
	results <- Result{Method: "unary", ScheduledAt: tick, BegunAt: tick, Outcome: Outcome{SentAt: tick, DoneAt: tick.Add(time.Millisecond), Category: CategoryBadResponse, Code: "OK", CodeFromTarget: true, Err: ExpectMismatch{{Path: "id", Operator: "equal"}}}}
	results <- Result{Method: "stream", ScheduledAt: tick, BegunAt: tick, Outcome: Outcome{SentAt: tick, DoneAt: tick.Add(time.Millisecond), Category: CategorySuccess, Stream: &StreamOutcome{OpenedAt: tick, End: StreamEOF}}}
	close(results)
	e.collectStreams(results)
	r := e.Report()
	if r.Sent != 2 || r.Failed != 1 {
		t.Errorf("mixed totals %d/%d", r.Sent, r.Failed)
	}
	stream, unary := r.Methods[0], r.Methods[1]
	if stream.Streaming == nil || stream.Streaming.Duration.Count != 1 || stream.Latencies != 0 || unary.Streaming != nil {
		t.Errorf("stream was not separated from unary")
	}
	if len(unary.ExpectFailures) != 1 || unary.ExpectFailures[0].Count != 1 || len(unary.FailureCodes) != 0 || unary.BadResponse.Count != 1 {
		t.Errorf("unary expectations not counted: %+v", unary.ExpectFailures)
	}
}
