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
	"slices"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Indices of ExportMethod.Calls: the eleven categories in the order of the
// contract (CLAUDE.md, categories), the order Prometheus renders them in.
const (
	ExportSuccess = iota
	ExportRequestError
	ExportOverload
	ExportFailure
	ExportTimedOut
	ExportCutOff
	ExportUnreachable
	ExportClientError
	ExportBadResponse
	ExportAborted
	ExportUnclassified
	ExportCategories
)

// Indices of ExportMethod.NotSent: the client-side cause that kept a call
// from leaving the generator.
const (
	ExportCauseGenerator = iota
	ExportCauseConnection
	ExportCauseStream
	ExportCauses
)

// ExportView is the run as a metrics scrape reads it: counters at one moment,
// copied under the locks the recording takes. It is plain data, so a caller
// keeps one and refills it. It knows nothing of Prometheus.
type ExportView struct {
	// Started is false until the run has begun: no clock yet, nothing counted.
	Started bool
	// Warmup is true while the run is inside its warm-up.
	Warmup   bool
	InFlight int64
	// StartLag is how late calls began against their schedule, all methods
	// together, warm-up out, unsent calls in: the distribution the report's
	// start-lag p99 is read from.
	StartLag ExportHistogram
	// Methods are the run's methods, by name.
	Methods []ExportMethod
}

// ExportHistogram is one distribution as cumulative buckets: Cumulative[i] is
// what is at or under the i-th bound the caller gave, Count the total (+Inf),
// Sum the sum of the values read from the buckets.
type ExportHistogram struct {
	Cumulative []int64
	Count      int64
	Sum        time.Duration
}

// ExportStream holds separately observed server-streaming measurements.
// Active is nil for a sender without chronological activity observations.
type ExportStream struct {
	FirstMessage, Duration, Gaps ExportHistogram
	Messages, Bytes              uint64
	Stalled, UnexpectedBreaks    int
	Censored                     StreamCensored
	Active                       *int
}

// ExportMethod is one method's counters. Warm-up is in WarmupSent only.
type ExportMethod struct {
	Stream *ExportStream
	Name   string
	// PlannedRPS is the rate the plan offers now; 0 once the plan is over.
	PlannedRPS float64
	// Calls counts measured calls by category, indexed by the Export*
	// constants. Calls[ExportSuccess] is Count: one copy of the distribution
	// gives both.
	Calls [ExportCategories]int64
	// Cumulative[i] is the measured successes at or under the i-th bound the
	// caller gave; Count is the total (+Inf), Sum the sum of their latencies.
	Cumulative []int64
	Count      int64
	Sum        time.Duration
	// NotSent counts calls that never left the generator, by cause, indexed by
	// the ExportCause* constants; unknown cause is in none of them.
	NotSent    [ExportCauses]int64
	WarmupSent int64
}

type exportMethod struct {
	stream          *ExportStream
	streamLatencies [3]*metrics.Latencies
	streamSuccess   int64
	name            string
	method          *methodStats
	aborted         int
	// timedOut, cutOff, unanswered, unknown and clientError are the method's
	// plain counters; the other categories are read from their distributions.
	timedOut, cutOff, unanswered, unknown, clientError int
	notSentGenerator, notSentStream, notSentConnection int
	warmupSent                                         int
}

// ExportInto fills dst with the run now, reusing its memory and buf's: the
// bounds are the histogram edges, ascending. The counters are copied under
// the lock Record takes, each method's distribution under its own lock, never
// nested; the plan's rate is read at the elapsed time taken under the same
// lock as the counters. The run-wide start lag is copied like a method's
// distribution, after the counters' lock is released. Methods come by name.
// Before Start, Started is false and nothing else is filled.
func (s *Stats) ExportInto(dst *ExportView, buf *metrics.Buffer, bounds []time.Duration, calls []Call) {
	s.mu.Lock()
	if s.startedAt.IsZero() {
		dst.Started = false
		dst.Warmup = false
		dst.InFlight = 0
		dst.Methods = dst.Methods[:0]
		s.mu.Unlock()

		return
	}

	elapsed := s.elapsed()
	warmup := s.endedAt.IsZero() && elapsed < s.warmup
	ended := !s.endedAt.IsZero()
	sendingEnded := !s.sendingEndedAt.IsZero()
	sendingEnd := time.Duration(0)
	if sendingEnded {
		sendingEnd = s.sendingEndedAt.Sub(s.startedAt)
	}

	methods := make([]exportMethod, 0, len(s.byMethod))
	for name, method := range s.byMethod {
		var stream *ExportStream
		var streamLatencies [3]*metrics.Latencies
		var streamSuccess int64
		if st := s.streams[name]; st != nil {
			stream = &ExportStream{Messages: st.messages, Bytes: st.bytes, Stalled: st.stalled, UnexpectedBreaks: st.unexpected, Censored: st.censored}
			if st.activityObserved && !st.activityInvalid {
				n := st.active
				stream.Active = &n
			}
			streamLatencies = [3]*metrics.Latencies{st.first, st.duration, st.gaps}
			streamSuccess = int64(method.sent - method.failed - method.aborted)
		}
		methods = append(methods, exportMethod{
			stream: stream, streamLatencies: streamLatencies, streamSuccess: streamSuccess,
			name: name, method: method,
			aborted:     method.aborted,
			timedOut:    method.timedOut,
			cutOff:      method.cutOff,
			unanswered:  method.unanswered,
			unknown:     method.unknown,
			clientError: method.clientError,

			notSentGenerator:  method.notSentGenerator,
			notSentStream:     method.notSentStream,
			notSentConnection: method.notSentConnection,
			warmupSent:        method.warmupSent,
		})
	}
	s.mu.Unlock()

	slices.SortFunc(methods, func(a, b exportMethod) int { return strings.Compare(a.name, b.name) })

	dst.Started = true
	dst.Warmup = warmup
	dst.InFlight = 0

	if cap(dst.StartLag.Cumulative) < len(bounds) {
		dst.StartLag.Cumulative = make([]int64, len(bounds))
	} else {
		dst.StartLag.Cumulative = dst.StartLag.Cumulative[:len(bounds)]
	}
	s.startLag.CopyInto(buf)
	dst.StartLag.Count, dst.StartLag.Sum = buf.Cumulative(bounds, dst.StartLag.Cumulative)

	if cap(dst.Methods) < len(methods) {
		grown := make([]ExportMethod, len(methods))
		copy(grown, dst.Methods)
		dst.Methods = grown
	} else {
		dst.Methods = dst.Methods[:len(methods)]
	}

	keys := scenarioKeys(calls)

	for i := range methods {
		src := &methods[i]
		m := &dst.Methods[i]

		m.Name = src.name
		m.PlannedRPS = 0
		if !ended && (!sendingEnded || elapsed < sendingEnd) {
			if call := callOf(calls, keys, src.name); call != nil {
				m.PlannedRPS = PlannedRate(call.Stages, elapsed)
			}
		}

		if cap(m.Cumulative) < len(bounds) {
			m.Cumulative = make([]int64, len(bounds))
		} else {
			m.Cumulative = m.Cumulative[:len(bounds)]
		}
		src.method.latency.CopyInto(buf)
		m.Count, m.Sum = buf.Cumulative(bounds, m.Cumulative)

		m.Calls = [ExportCategories]int64{}
		m.Calls[ExportSuccess] = m.Count
		m.Stream = src.stream
		if m.Stream != nil {
			m.Calls[ExportSuccess] = src.streamSuccess
			for i, h := range []*ExportHistogram{&m.Stream.FirstMessage, &m.Stream.Duration, &m.Stream.Gaps} {
				h.Cumulative = make([]int64, len(bounds))
				src.streamLatencies[i].CopyInto(buf)
				h.Count, h.Sum = buf.Cumulative(bounds, h.Cumulative)
			}
		}
		m.Calls[ExportRequestError] = src.method.rejected.Count()
		m.Calls[ExportOverload] = src.method.overload.Count()
		m.Calls[ExportFailure] = src.method.failure.Count()
		m.Calls[ExportTimedOut] = int64(src.timedOut)
		m.Calls[ExportCutOff] = int64(src.cutOff)
		m.Calls[ExportUnreachable] = int64(src.unanswered)
		m.Calls[ExportClientError] = int64(src.clientError)
		m.Calls[ExportBadResponse] = src.method.badResponse.Count()
		m.Calls[ExportAborted] = int64(src.aborted)
		m.Calls[ExportUnclassified] = int64(src.unknown)

		m.NotSent = [ExportCauses]int64{
			ExportCauseGenerator:  int64(src.notSentGenerator),
			ExportCauseConnection: int64(src.notSentConnection),
			ExportCauseStream:     int64(src.notSentStream),
		}
		m.WarmupSent = int64(src.warmupSent)
	}
}

// callOf is the call of the plan whose row is key, or nil when the plan has
// none. keys are the rows of RowKeys(calls), nil for a plan with no scenario,
// whose rows are the methods.
func callOf(calls []Call, keys [][]string, key string) *Call {
	for i := range calls {
		row := calls[i].Method
		if len(keys) > 0 {
			row = keys[i][0]
		}
		if row == key {
			return &calls[i]
		}
	}

	return nil
}

// scenarioKeys is RowKeys(calls) when some call is a scenario or a method
// stands as two plain calls (the second row is keyed "(call 2)"), nil
// otherwise: a plain plan without repeats allocates nothing per scrape.
func scenarioKeys(calls []Call) [][]string {
	for i := range calls {
		if calls[i].Scenario != "" {
			return RowKeys(calls)
		}
		for j := range i {
			if calls[j].Method == calls[i].Method {
				return RowKeys(calls)
			}
		}
	}

	return nil
}

// ExportInto is Stats.ExportInto with the plan of this engine's calls and the
// number of calls in flight.
func (e *Engine) ExportInto(dst *ExportView, buf *metrics.Buffer, bounds []time.Duration) {
	e.stats.ExportInto(dst, buf, bounds, e.opts.Calls)
	dst.InFlight = int64(e.pool.inFlightCount())
}
