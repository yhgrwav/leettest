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
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

type StreamLatency struct {
	Count                              int64
	Min, P50, P90, P95, P99, P999, Max metrics.Quantile
}
type StreamActivity struct {
	Max  *int
	Mean *float64
}
type StreamCensored struct{ Count, MaxMessages, MaxDuration, Unfinished, Aborted, TimedOut, CutOff int }
type StreamLimits struct {
	Timeout, MaxDuration, StallTimeout time.Duration
	MaxMessages                        uint64
}
type StreamCountDistribution struct {
	Count    int64
	Min, Max *uint64
	Mean     *float64
}
type StreamReport struct {
	FirstMessage, Duration, Gaps          StreamLatency
	MessagesReceived, BytesReceived       uint64
	MessagesPerStream                     StreamCountDistribution
	MessagesPerSecond                     *float64
	ActiveStreams                         StreamActivity
	UnexpectedBreaks, Stalled, Unfinished int
	Censored                              StreamCensored
	Limits                                StreamLimits
}

// streamTally owns bounded per-method distributions. The sender reports each
// completed gap immediately; no list of message times or bodies is retained.
type streamTally struct {
	limits                            StreamLimits
	first, duration, gaps             *metrics.Latencies
	messages, bytes                   uint64
	calls                             int64
	minMessages, maxMessages          uint64
	unexpected, stalled               int
	censored                          StreamCensored
	active, peak                      int
	activeSince, lastActivity         time.Time
	activityObserved, activityInvalid bool
	activeArea                        float64 // stream-seconds inside the measured sending window
}

func (s *Stats) reserveStream(row string, limits StreamLimits) {
	if s.streams == nil {
		s.streams = make(map[string]*streamTally)
	}
	s.streams[row] = &streamTally{limits: limits, first: metrics.NewUncensoredLatencies(), duration: metrics.NewUncensoredLatencies(), gaps: metrics.NewUncensoredLatencies()}
}

func (s *Stats) streamForTick(row string, tick time.Time) *streamTally {
	if s.startedAt.IsZero() || tick.Before(s.startedAt.Add(s.warmup)) {
		return nil
	}
	return s.streams[row]
}

func (s *Stats) streamWindowEnd(row string, at time.Time) time.Time {
	if !s.sendingEndedAt.IsZero() && s.sendingEndedAt.Before(at) {
		at = s.sendingEndedAt
	}
	start := s.startedAt.Add(s.warmup)
	return start.Add(s.methodWindow(row, max(0, at.Sub(start))))
}

// Active transitions are observations made by the client under its stream-only
// observer lock. If a custom sender supplies out-of-order transitions, report
// no activity statistics rather than inventing a peak or mean. The sending
// window excludes the subsequent drain.
func (m *streamTally) observe(at time.Time) bool {
	m.activityObserved = true
	if !m.lastActivity.IsZero() && at.Before(m.lastActivity) {
		m.activityInvalid = true
		return false
	}
	m.lastActivity = at
	return !m.activityInvalid
}

func (m *streamTally) advance(at time.Time) {
	if m.activeSince.IsZero() {
		m.activeSince = at
		return
	}
	if !at.After(m.activeSince) {
		return
	}
	m.activeArea += float64(m.active) * at.Sub(m.activeSince).Seconds()
	m.activeSince = at
}

func (s *Stats) StreamOpened(row string, tick, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.streamForTick(row, tick)
	if m == nil || !m.observe(at) {
		return
	}
	end := s.streamWindowEnd(row, at)
	m.advance(end)
	m.active++
	if at.Equal(end) && (s.sendingEndedAt.IsZero() || at.Before(s.sendingEndedAt)) {
		m.peak = max(m.peak, m.active)
	}
}

func (s *Stats) StreamClosed(row string, tick, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.streamForTick(row, tick)
	if m == nil || !m.observe(at) {
		return
	}
	m.advance(s.streamWindowEnd(row, at))
	if m.active == 0 {
		m.activityInvalid = true
		return
	}
	m.active--
}

func (s *Stats) StreamGap(row string, tick time.Time, gap time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.streamForTick(row, tick); m != nil {
		m.gaps.Record(gap)
	}
}

func (s *Stats) recordStreamLocked(r Result) {
	m := s.streams[r.Method]
	if m == nil {
		return
	} // an unconfigured sender cannot invent a stream row
	stream := r.Stream
	if !stream.FirstAt.IsZero() {
		m.first.Record(stream.FirstAt.Sub(r.ScheduledAt))
	}
	if m.calls == 0 {
		m.minMessages = stream.Messages
	} else {
		m.minMessages = min(m.minMessages, stream.Messages)
	}
	m.calls++
	m.maxMessages = max(m.maxMessages, stream.Messages)
	m.messages += stream.Messages
	m.bytes += stream.Bytes
	if stream.Stalled {
		m.stalled++
	}
	if stream.UnexpectedBreak {
		m.unexpected++
	}
	// Only terminal statuses have a complete duration. Our aborts and
	// deadlines are separate reasons for censoring, not durations.
	switch {
	case stream.End == StreamMaxMessages:
		m.censored.MaxMessages++
	case stream.End == StreamMaxDuration:
		m.censored.MaxDuration++
	case stream.End == StreamUnfinished:
		m.censored.Unfinished++
	case r.Category == CategoryAborted:
		m.censored.Aborted++
	case stream.End == StreamDeadline:
		m.censored.TimedOut++
	case r.Category == CategoryCutOff || stream.UnexpectedBreak:
		m.censored.CutOff++
	case stream.End == StreamEOF || stream.End == StreamError && r.CodeFromTarget:
		m.duration.Record(r.DoneAt.Sub(r.ScheduledAt))
		return
	default:
		if r.Category == CategoryTimeout {
			m.censored.TimedOut++
		} else {
			return // no observed terminal status
		}
	}
	m.censored.Count++
}

func streamLatency(h *metrics.Latencies) StreamLatency {
	d := h.Snapshot()
	return StreamLatency{Count: d.Count(), Min: d.Percentile(0), P50: d.Percentile(.5), P90: d.Percentile(.9), P95: d.Percentile(.95), P99: p99Of(d), P999: p999Of(d), Max: d.Percentile(1)}
}

func (m *streamTally) report(window time.Duration, end time.Time) *StreamReport {
	out := &StreamReport{FirstMessage: streamLatency(m.first), Duration: streamLatency(m.duration), Gaps: streamLatency(m.gaps),
		MessagesReceived: m.messages, BytesReceived: m.bytes, Stalled: m.stalled, UnexpectedBreaks: m.unexpected, Unfinished: m.censored.Unfinished,
		Censored: m.censored, Limits: m.limits,
		MessagesPerStream: StreamCountDistribution{Count: m.calls}}
	if m.calls > 0 {
		lo, hi, mean := m.minMessages, m.maxMessages, float64(m.messages)/float64(m.calls)
		out.MessagesPerStream.Min = &lo
		out.MessagesPerStream.Max = &hi
		out.MessagesPerStream.Mean = &mean
	}
	if window > 0 {
		rate := float64(m.messages) / window.Seconds()
		out.MessagesPerSecond = &rate
	}
	if window > 0 && m.activityObserved && !m.activityInvalid && !m.activeSince.After(end) {
		area := m.activeArea
		if !m.activeSince.IsZero() && end.After(m.activeSince) {
			area += float64(m.active) * end.Sub(m.activeSince).Seconds()
		}
		mean := area / window.Seconds()
		peak := m.peak
		out.ActiveStreams.Max = &peak
		out.ActiveStreams.Mean = &mean
	}
	return out
}
