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
	"fmt"
	"io"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type jsonStreamLatency struct {
	Count int64         `json:"count"`
	Min   *jsonQuantile `json:"min"`
	P50   *jsonQuantile `json:"p50"`
	P90   *jsonQuantile `json:"p90"`
	P95   *jsonQuantile `json:"p95"`
	P99   *jsonQuantile `json:"p99"`
	P999  *jsonQuantile `json:"p999"`
	Max   *jsonQuantile `json:"max"`
}

type jsonStreamCounts struct {
	Count int64    `json:"count"`
	Min   *uint64  `json:"min"`
	Max   *uint64  `json:"max"`
	Mean  *float64 `json:"mean"`
}

type jsonStreamActivity struct {
	Max  *int     `json:"max"`
	Mean *float64 `json:"mean"`
}

type jsonStreamCensored struct {
	Count       int `json:"count"`
	MaxMessages int `json:"max_messages"`
	MaxDuration int `json:"max_duration"`
	Unfinished  int `json:"unfinished"`
	Aborted     int `json:"aborted"`
	TimedOut    int `json:"timed_out"`
	CutOff      int `json:"cut_off"`
}

type jsonStreamLimits struct {
	missing        bool
	TimeoutNS      int64  `json:"timeout_ns"`
	TimeoutUS      int64  `json:"timeout_us"`
	MaxDurationNS  int64  `json:"max_duration_ns"`
	MaxDurationUS  int64  `json:"max_duration_us"`
	MaxMessages    uint64 `json:"max_messages"`
	StallTimeoutNS int64  `json:"stall_timeout_ns"`
	StallTimeoutUS int64  `json:"stall_timeout_us"`
}

type jsonStreaming struct {
	FirstMessage      jsonStreamLatency  `json:"first_message"`
	Duration          jsonStreamLatency  `json:"duration"`
	Gaps              jsonStreamLatency  `json:"gaps"`
	MessagesReceived  uint64             `json:"messages_received"`
	BytesReceived     uint64             `json:"bytes_received"`
	MessagesPerStream jsonStreamCounts   `json:"messages_per_stream"`
	MessagesPerSecond *float64           `json:"messages_per_second"`
	ActiveStreams     jsonStreamActivity `json:"active_streams"`
	UnexpectedBreaks  int                `json:"unexpected_breaks"`
	Stalled           int                `json:"stalled"`
	Unfinished        int                `json:"unfinished"`
	Censored          jsonStreamCensored `json:"censored"`
	Limits            jsonStreamLimits   `json:"limits"`
}

func streamLatencyJSON(d engine.StreamLatency) jsonStreamLatency {
	return jsonStreamLatency{Count: d.Count, Min: quantile(d.Min), P50: quantile(d.P50), P90: quantile(d.P90), P95: quantile(d.P95), P99: quantile(d.P99), P999: quantile(d.P999), Max: quantile(d.Max)}
}

func streamingJSON(s *engine.StreamReport) *jsonStreaming {
	if s == nil {
		return nil
	}
	return &jsonStreaming{
		FirstMessage:     streamLatencyJSON(s.FirstMessage),
		Duration:         streamLatencyJSON(s.Duration),
		Gaps:             streamLatencyJSON(s.Gaps),
		MessagesReceived: s.MessagesReceived, BytesReceived: s.BytesReceived,
		MessagesPerStream: jsonStreamCounts(s.MessagesPerStream), MessagesPerSecond: s.MessagesPerSecond,
		ActiveStreams: jsonStreamActivity(s.ActiveStreams), UnexpectedBreaks: s.UnexpectedBreaks, Stalled: s.Stalled, Unfinished: s.Unfinished,
		Censored: jsonStreamCensored(s.Censored),
		Limits:   jsonStreamLimits{TimeoutNS: s.Limits.Timeout.Nanoseconds(), MaxDurationNS: s.Limits.MaxDuration.Nanoseconds(), StallTimeoutNS: s.Limits.StallTimeout.Nanoseconds(), TimeoutUS: micros(s.Limits.Timeout), MaxDurationUS: micros(s.Limits.MaxDuration), MaxMessages: s.Limits.MaxMessages, StallTimeoutUS: micros(s.Limits.StallTimeout)},
	}
}

func streamMetricLines(l ReportLanguage, s *engine.StreamReport) []string {
	if s == nil {
		return nil
	}
	rate, mean, peak := "-", "-", "-"
	lo, hi, perStream := "-", "-", "-"
	if s.MessagesPerSecond != nil {
		rate = fmt.Sprintf("%.2f", *s.MessagesPerSecond)
	}
	if s.ActiveStreams.Max != nil {
		peak = fmt.Sprint(*s.ActiveStreams.Max)
	}
	if s.ActiveStreams.Mean != nil {
		mean = fmt.Sprintf("%.2f", *s.ActiveStreams.Mean)
	}
	if s.MessagesPerStream.Min != nil {
		lo = fmt.Sprint(*s.MessagesPerStream.Min)
	}
	if s.MessagesPerStream.Max != nil {
		hi = fmt.Sprint(*s.MessagesPerStream.Max)
	}
	if s.MessagesPerStream.Mean != nil {
		perStream = fmt.Sprintf("%.2f", *s.MessagesPerStream.Mean)
	}
	return []string{
		l.format("  first message: %d observations, p50 %s, p90 %s, p95 %s, p99 %s, max %s", s.FirstMessage.Count, formatQuantile(s.FirstMessage.P50), formatQuantile(s.FirstMessage.P90), formatQuantile(s.FirstMessage.P95), formatQuantile(s.FirstMessage.P99), formatQuantile(s.FirstMessage.Max)),
		l.format("  stream duration: %d observations, p50 %s, p90 %s, p95 %s, p99 %s, max %s", s.Duration.Count, formatQuantile(s.Duration.P50), formatQuantile(s.Duration.P90), formatQuantile(s.Duration.P95), formatQuantile(s.Duration.P99), formatQuantile(s.Duration.Max)),
		l.format("  message gaps: %d observations, p50 %s, p90 %s, p95 %s, p99 %s, max %s", s.Gaps.Count, formatQuantile(s.Gaps.P50), formatQuantile(s.Gaps.P90), formatQuantile(s.Gaps.P95), formatQuantile(s.Gaps.P99), formatQuantile(s.Gaps.Max)),
		l.format("  received %d messages (%s/s), %d bytes; active streams max %s, mean %s", s.MessagesReceived, rate, s.BytesReceived, peak, mean),
		l.format("  messages per stream: min %s, mean %s, max %s", lo, perStream, hi),
		l.format("  stalled %d, unexpected breaks %d, unfinished %d", s.Stalled, s.UnexpectedBreaks, s.Unfinished),
		l.format("  censored %d: max_messages %d, max_duration %d, unfinished %d, aborted %d, timed_out %d, cut_off %d", s.Censored.Count, s.Censored.MaxMessages, s.Censored.MaxDuration, s.Censored.Unfinished, s.Censored.Aborted, s.Censored.TimedOut, s.Censored.CutOff),
	}
}

func printStreamLines(w io.Writer, s *engine.StreamReport) {
	for _, line := range streamMetricLines(reportLang(w), s) {
		fmt.Fprintln(w, line)
	}
}
