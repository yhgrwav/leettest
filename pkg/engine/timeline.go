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

import "time"

// Second is one method's counters for one second of the run, counted from its
// start. Begun is by the moment a call began, the outcomes by the moment it
// finished, the lag and the latency terms by the moment it was scheduled for.
type Second struct {
	Begun     int
	Succeeded int
	// Overload and Failure are error statuses that came back, from the target
	// or a proxy in front of it, split by what they say; ClientError and
	// BadResponse are the client refusing to send or to accept.
	Overload    int
	Failure     int
	ClientError int
	BadResponse int
	// TimedOut is calls that went out and got no answer within the timeout.
	TimedOut int
	// RequestFailed is client faults: the request itself was wrong, and the
	// target said so.
	RequestFailed int
	// NotSentGenerator, NotSentStream and NotSentConnection are timeouts whose
	// request never went out, split by notSentCause as the report's totals are.
	NotSentGenerator  int
	NotSentStream     int
	NotSentConnection int
	Unanswered        int
	// CutOff is calls that went out and got no status back.
	CutOff  int
	Aborted int
	// Unclassified is calls the sender left without a category: a defect of
	// the sender, not an observation about the target.
	Unclassified int
	// InFlight is how many calls had begun and not finished by the end of
	// this second. While the run goes on, the last timeout's worth of seconds
	// is not final yet: calls from them are still in flight and unrecorded.
	InFlight int
	// LagSum and LagMax are over every call begun, answered or not: LagCalls.
	LagSum   time.Duration
	LagMax   time.Duration
	LagCalls int
	// The observed sums are over successes only: ObservedCalls. They add up to
	// those calls' latencies. A refusal in 2ms would pass for a faster target,
	// and a timeout's service time is only a lower bound. So a drowning target
	// keeps a fine average here; its signal is Overload and Failure.
	ObservedCalls    int
	ObservedLagSum   time.Duration
	TransportWaitSum time.Duration
	ServiceTimeSum   time.Duration
	// PlannedRPS is the plan's mean rate over the part of this second the
	// schedule covered: 0 past the end of the plan or of the schedule.
	// ScheduledSent is the calls scheduled for this second that went out, and
	// ScheduledFailed those of them that failed (not a success or our own abort):
	// by the moment of scheduling, unlike the outcome counters above, so a call
	// that timed out ten seconds later is counted at the rate it was sent at.
	PlannedRPS      float64
	ScheduledSent   int
	ScheduledFailed int
}

type second struct {
	begun, succeeded, timedOut, requestFailed   int64
	overload, failure, clientError, badResponse int64
	// sentOut, heardOut and silentOut count calls by the second they went
	// out: how many, how many the target was heard on, how many got nothing
	// within their timeout. Silence is the target's, so it is on this axis.
	sentOut, heardOut, silentOut int64

	notSentGenerator, notSentStream, notSentConnection int64
	unanswered, cutOff, aborted, unknown               int64
	// unknownNotSent is an unsent call whose cause nobody set. It is
	// «Unclassified» in the export, like unknown, but kept apart so that
	// Recent can count the unclassified call that went out and leave this
	// one, which says nothing of the target, out.
	unknownNotSent                                      int64
	lagCalls, observedCalls                             int64
	lagSum, lagMax, observedLag, transportWait, service time.Duration
	// scheduledSent and scheduledFailed count by the second a call was
	// scheduled for.
	scheduledSent, scheduledFailed int64
}

// timeline never grows while recording: growing means copying it under the
// lock every worker records behind, at the worst moment — a long drain or a
// lagging generator. Its span is fixed up front, and so is its memory.
type timeline struct {
	secs []second
	// used is how many leading seconds hold anything, so the reserve past the
	// last event is not reported as a run of empty seconds.
	used int
	// outside counts calls with a moment before the start or past the reserved
	// span, or that finished before they began. They are left off whole:
	// counting only one end would leave in flight wrong for good.
	outside    int
	invalidLag int
}

func newTimeline(span int) timeline {
	return timeline{secs: make([]second, span)}
}

func (t *timeline) secondOf(start, at time.Time) (int, bool) {
	d := at.Sub(start)
	if d < 0 {
		return 0, false
	}

	i := int(d / time.Second)

	return i, i < len(t.secs)
}

func (t *timeline) record(start time.Time, r Result) {
	scheduled, okScheduled := t.secondOf(start, r.ScheduledAt)
	begun, okBegun := t.secondOf(start, r.BegunAt)
	done, okDone := t.secondOf(start, r.DoneAt)

	if start.IsZero() || !okScheduled || !okBegun || !okDone || done < begun {
		t.outside++
		return
	}

	t.used = max(t.used, scheduled+1, begun+1, done+1)

	t.secs[begun].begun++

	// SentAt is no later than DoneAt, so it lands within the used span.
	if out, ok := t.secondOf(start, r.SentAt); ok && !r.NotSent && !r.SentAt.IsZero() {
		o := &t.secs[out]
		o.sentOut++
		switch {
		case heard(r):
			o.heardOut++
		case r.Category == CategoryTimeout:
			o.silentOut++
		}
	}

	// The rule of Report.WarmupSent and WarmupFailed, outside the lag's branch.
	sched := &t.secs[scheduled]
	if !r.NotSent {
		sched.scheduledSent++

		if r.Category != CategorySuccess && r.Category != CategoryAborted {
			sched.scheduledFailed++
		}
	}

	lag := r.QueueTime()
	if lag < 0 {
		t.invalidLag++
	} else {
		sched.lagCalls++
		sched.lagSum += lag
		sched.lagMax = max(sched.lagMax, lag)

		if r.Category == CategorySuccess {
			sched.observedCalls++
			sched.observedLag += lag
			sched.transportWait += r.TransportWait()
			sched.service += r.ServiceTime()
		}
	}

	s := &t.secs[done]

	switch r.Category {
	case CategorySuccess:
		s.succeeded++
	case CategoryClientFault:
		s.requestFailed++
	case CategoryClientError:
		s.clientError++
	case CategoryBadResponse:
		s.badResponse++
	case CategoryOverload:
		s.overload++
	case CategoryUnreachable:
		s.unanswered++
	case CategoryCutOff:
		s.cutOff++
	case CategoryAborted:
		s.aborted++
	case CategoryUnknown:
		s.unknown++
	case CategoryTimeout:
		if !r.NotSent {
			s.timedOut++
			break
		}
		switch notSentCause(r) {
		case BlockedOnGenerator:
			s.notSentGenerator++
		case BlockedOnStream:
			s.notSentStream++
		case BlockedOnConnection:
			s.notSentConnection++
		default:
			s.unknownNotSent++
		}
	case CategoryServerFault:
		s.failure++
	default:
		s.unknown++
	}
}

// lateMoreThanQueued reports whether the generator's lag ate more of an unsent
// call's budget than the wait on the connection did. A generator running
// behind starts calls just before their deadline, and a short quota wait
// then finishes them off; blaming the connection would advise more
// connections, which would not help.
func lateMoreThanQueued(r Result) bool {
	if r.Deadline.IsZero() {
		return false
	}

	return r.QueueTime() >= r.Deadline.Sub(r.BegunAt)
}

// notSentCause is what kept an unsent call back, the same for the totals and
// the timeline. The sender's BlockedOnGenerator outranks the timing: it saw a
// ready connection with streams to spare, so only the generator was left to
// hold the call, however short its lag.
//
// An unset NotSentOn stays BlockedUnknown even when the timing would name the
// generator: the timing would hide the sender's defect.
func notSentCause(r Result) Blocker {
	switch {
	case r.NotSentOn == BlockedUnknown:
		return BlockedUnknown
	case lateMoreThanQueued(r), r.NotSentOn == BlockedOnGenerator:
		return BlockedOnGenerator
	case r.NotSentOn == BlockedOnStream:
		return BlockedOnStream
	default:
		return BlockedOnConnection
	}
}

// export copies the seconds out. stages is the method's plan and covered how
// long the schedule ran (min of the schedule's end and the plan's length), for
// PlannedRPS: each second's mean is over the part of it that was covered.
func (t *timeline) export(stages []Stage, covered time.Duration) []Second {
	out := make([]Second, t.used)

	var inFlight int64

	for i := range t.secs[:t.used] {
		s := &t.secs[i]
		inFlight += s.begun - s.succeeded - s.overload - s.failure - s.clientError - s.badResponse - s.timedOut -
			s.requestFailed - s.notSentGenerator -
			s.notSentStream - s.notSentConnection - s.unanswered - s.cutOff - s.aborted - s.unknown - s.unknownNotSent
		out[i] = Second{
			Begun:             int(s.begun),
			Succeeded:         int(s.succeeded),
			Overload:          int(s.overload),
			Failure:           int(s.failure),
			ClientError:       int(s.clientError),
			BadResponse:       int(s.badResponse),
			TimedOut:          int(s.timedOut),
			RequestFailed:     int(s.requestFailed),
			NotSentGenerator:  int(s.notSentGenerator),
			NotSentStream:     int(s.notSentStream),
			NotSentConnection: int(s.notSentConnection),
			Unanswered:        int(s.unanswered),
			CutOff:            int(s.cutOff),
			Aborted:           int(s.aborted),
			Unclassified:      int(s.unknown + s.unknownNotSent),
			InFlight:          int(inFlight),
			LagSum:            s.lagSum,
			LagMax:            s.lagMax,
			LagCalls:          int(s.lagCalls),
			ObservedCalls:     int(s.observedCalls),
			ObservedLagSum:    s.observedLag,
			TransportWaitSum:  s.transportWait,
			ServiceTimeSum:    s.service,
			ScheduledSent:     int(s.scheduledSent),
			ScheduledFailed:   int(s.scheduledFailed),
		}

		from := time.Duration(i) * time.Second
		out[i].PlannedRPS = meanRate(stages, from, min(from+time.Second, covered))
	}

	return out
}

// recent adds up the calls that finished in the whole seconds [from, to) of
// the timeline, clamped to the reserved span: a second past it holds nothing,
// because record leaves such a call out whole. failed is every call that went
// out and was not a success or our own abort; calls that never went out are in
// neither count.
func (t *timeline) recent(from, to int) (failed, total int) {
	from, to = max(from, 0), min(to, len(t.secs))

	for i := from; i < to; i++ {
		s := &t.secs[i]
		bad := s.overload + s.failure + s.clientError + s.badResponse + s.timedOut + s.requestFailed +
			s.unanswered + s.cutOff + s.unknown

		failed += int(bad)
		total += int(bad + s.succeeded)
	}

	return failed, total
}

// silentFrom is the first second, by send, from which to the end the target
// was heard on no call while some went out and timed out. Seconds with nothing
// sent, or whose calls all ended on our side (cut off, stopped, unreachable),
// say nothing about the target and neither break nor start the stretch.
func (t *timeline) silentFrom() (int, bool) {
	from, found := 0, false

	for i := t.used - 1; i >= 0; i-- {
		s := &t.secs[i]
		switch {
		case s.heardOut > 0:
			return from, found
		case s.silentOut > 0:
			from, found = i, true
		}
	}

	return from, found
}

// sentRate is how many calls went out in the second before from, or in
// second 0 when from is 0: there is no second before it.
func (t *timeline) sentRate(from int) int {
	return int(t.secs[max(0, from-1)].sentOut)
}

// A stream row must not publish the unary service-time decomposition. All
// results under this row are streams; the other timeline counters stay intact.
func (t *timeline) clearStreamServiceTime(start, scheduled time.Time) {
	if i, ok := t.secondOf(start, scheduled); ok {
		sec := &t.secs[i]
		sec.observedCalls, sec.observedLag, sec.transportWait, sec.service = 0, 0, 0, 0
	}
}
