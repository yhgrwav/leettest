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
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

type Snapshot struct {
	Elapsed time.Duration
	Total   time.Duration
	Sent    int
	Failed  int
	// NotSent counts calls that timed out before going out: absent from Sent
	// and Failed, which are about the target.
	NotSent int
	// Warmup is the planned warmup; WarmupSent counts its calls that went out,
	// so a live view has something to show while Sent is still zero.
	Warmup     time.Duration
	WarmupSent int
	InFlight   int
	RPS        float64
	P50        metrics.Quantile
	P90        metrics.Quantile
	P99        metrics.Quantile
	Methods    []MethodSnapshot
}

type MethodSnapshot struct {
	Method    string
	Sent      int
	Failed    int
	RPS       float64
	TargetRPS int
	P50       metrics.Quantile
	P90       metrics.Quantile
	P99       metrics.Quantile
}

// CodeCount is how many calls failed with one transport code from one source.
type CodeCount struct {
	Code  string
	Count int
	// FromTarget is true for a code that came back over the wire, false for one
	// the client's transport set. The same code from both is two entries.
	FromTarget bool
}

type codeKey struct {
	code       string
	fromTarget bool
}

// failureCodes lists the codes that came back first, then those the client
// set, each by count, the commonest first, a tie by name; nil when nothing
// failed.
func failureCodes(codes map[codeKey]int) []CodeCount {
	if len(codes) == 0 {
		return nil
	}

	out := make([]CodeCount, 0, len(codes))
	for k, n := range codes {
		out = append(out, CodeCount{Code: k.code, Count: n, FromTarget: k.fromTarget})
	}

	slices.SortFunc(out, func(a, b CodeCount) int {
		if a.FromTarget != b.FromTarget {
			if a.FromTarget {
				return -1
			}

			return 1
		}
		if a.Count != b.Count {
			return b.Count - a.Count
		}

		return strings.Compare(a.Code, b.Code)
	})

	return out
}

// DatasetReport is how a dataset call used its file: the records it holds, how
// many of them went out at least once, and how many times the most used one was
// handed out. All of it from S, the requests handed out in the whole process
// to that moment, warm-up included.
type DatasetReport struct {
	File string
	// SHA256 is the sha256 of the file as it is on disk, hex.
	SHA256  string
	Records int
	// Used is min(S, Records).
	Used int
	// UsedMax is ceil(S / Records).
	UsedMax int
	// Random is set when the records went out in a random order; Seed is then
	// the seed of that order.
	Random bool
	Seed   uint64
	// Choice names how every request picked its own record — "weighted" or
	// "zipf"; empty when the records went out in an order. Seed is then the
	// seed of the picking.
	Choice string
	// Draws is how many requests picked a record, with Choice; Used and UsedMax
	// are then counted record by record.
	Draws int
	// Once is set when the call's records go out at most once each.
	Once bool
}

// DatasetExhausted says which call's file ran out and so ended the run.
type DatasetExhausted struct {
	// Method is the row key of the call or step (RowKeys): its gRPC path, with
	// the scenario and step when the method repeats in the run.
	Method string
	// File is the dataset path as the config wrote it.
	File string
}

// SeqOverflow says which call's seq reached the limit of its field and so
// ended the run.
type SeqOverflow struct {
	// Method is the row key of the call (RowKeys): its gRPC path, with the
	// scenario and step when the method repeats in the run.
	Method string
	// Limit is the largest seq the field can hold.
	Limit uint64
	// LimitAt is Template.MaxAt: the step whose field sets Limit, as
	// "<method> (steps[k])"; empty when it is the call's own.
	LimitAt string
}

type MethodReport struct {
	// Method is the row's key (RowKeys): the call's gRPC method for a plain call
	// and for a method that appears once in the run, otherwise the method with
	// the scenario and step that tell the rows apart. Unique among the rows.
	Method string
	// Scenario is the scenario a row of a head or step belongs to; empty for a
	// plain call. Step is its number in the scenario from 1, the head being 1;
	// 0 for a plain call. GRPCMethod is the method the row called: Method, when
	// the method is not repeated.
	Scenario   string
	Step       int
	GRPCMethod string
	Sent       int
	Failed     int
	RPS        float64
	Min        metrics.Quantile
	P50        metrics.Quantile
	P90        metrics.Quantile
	P95        metrics.Quantile
	P99        metrics.Quantile
	// P999 is Defined only when Latencies >= metrics.MinCount(0.999): with
	// fewer observations p99.9 is the max.
	P999 metrics.Quantile
	Max  metrics.Quantile
	// Dataset is nil for a call without a dataset.
	Dataset *DatasetReport
	// Templates is nil for a call without templates.
	Templates *TemplatesReport
	// P99WithoutClientWaits is P99 of the same calls with each one's
	// client-side waits taken out — start lag, the wait for a connection and
	// for a stream: the time the target had them. After a resolver wait
	// ConnWait also holds the caller's interceptors, so this can read a little
	// low.
	P99WithoutClientWaits metrics.Quantile
	// FailureCodes counts the failed calls by the transport's own code, such
	// as Unavailable, and by whether it came back over the wire or the client
	// set it: the category says whose fault a failure is, the code is what the
	// target's logs call it. A call whose transport gives no code is not listed.
	FailureCodes []CodeCount
	// ErrorSamples holds the masked failure examples by category, in the order
	// they were accepted; nil without Options.ErrorSamples or without failures.
	ErrorSamples map[Category][]ErrorSample
	// The percentiles above are the service time: successes, with timeouts and
	// aborted calls as lower bounds of it. Refusals — the other end answering it
	// will not serve — are a different quantity, often far faster, and are in
	// Overload, Failure, Rejected and BadResponse instead.
	//
	// Latencies counts the observations behind the percentiles, Censored how
	// many of them only have a lower bound, and Invalid how many were rejected
	// as impossible — a negative latency means the time arithmetic is wrong.
	Latencies int
	Censored  int
	Invalid   int
	// Unanswered counts calls that never reached the target, so they are absent
	// from the distribution rather than recorded as very fast replies.
	Unanswered int
	// CutOff counts calls that went out and got no status back: counted as
	// failed, absent from every latency, and not an answer.
	CutOff int
	// Unclassified counts calls the sender left without a category: a defect
	// of the sender, kept apart so it does not pass for an unreachable target.
	// They are absent from the distribution too.
	Unclassified int
	// The method's share of the run's totals, by the same rules: Aborted is
	// among Sent, NotSent* are out of it, Warmup* are out of all of them.
	Aborted           int
	NotSent           int
	NotSentGenerator  int
	NotSentStream     int
	NotSentConnection int
	WarmupSent        int
	WarmupFailed      int
	WarmupNotSent     int
	// Rejected is the target answering that the request itself is wrong —
	// no such method, bad argument, a message over a size limit. Such a call
	// says nothing about the load: it would fail the same way at any rate.
	Rejected RefusalLatency
	// ClientError counts calls the client stack refused to send.
	ClientError int
	// Overload and Failure are statuses from the target or a proxy in front of
	// it, split by what they say: out of capacity or unavailable, or broken.
	Overload RefusalLatency
	Failure  RefusalLatency
	// BadResponse is how long until a reply came that the client refused.
	BadResponse RefusalLatency
	// Seconds covers the whole run, warmup included, up to the last second
	// anything happened in. Unlike the totals it keeps every call.
	Seconds []Second
	// OutsideTimeline counts calls left off Seconds because a moment of theirs
	// could not be placed on it; InvalidLag, calls begun before their schedule.
	OutsideTimeline int
	InvalidLag      int
	// Windows is the measured part of the run cut into slices, see Window; nil
	// when the run did not ask for them (Options.Windows) or nothing was
	// covered. Display only: no total, threshold or verdict reads it.
	Windows []Window
	// OutsideWindows counts measured calls scheduled outside every window. A
	// call is never moved into the nearest one; a normal run has none.
	OutsideWindows int
	// TimedOut counts calls that went out and got no answer within their
	// timeout; UnsentTimedOut, timeouts of calls that never went out, which
	// say nothing about the target.
	TimedOut int
	// TimedOutAfterWait counts the TimedOut calls that went out with less
	// than half their timeout left: the target had the smaller part of it.
	// A deadline that ran out before sending is not here: that call is
	// NotSent, in UnsentTimedOut.
	TimedOutAfterWait int
	UnsentTimedOut    int
	// AnsweredEarly counts the TimedOut calls the target answered itself with
	// DEADLINE_EXCEEDED well before our deadline: recorded at the latency seen,
	// not as a lower bound. TimedOut minus AnsweredEarly is the calls we
	// stopped waiting for. Measured part only; a warm-up call is not counted.
	AnsweredEarly int
	// TimedOutAfterWaitStopped counts the calls we stopped waiting for that
	// went out with less than half their timeout left: the «of them» line of
	// the no-answer note. An early answer sent late is not here.
	TimedOutAfterWaitStopped int
	// SilentFrom is the first second, by when calls went out and counting
	// warmup, from which on the target was heard on no call sent, and at
	// least one sent then timed out. Calls never sent, or cut off by the
	// stop, count neither way. Nil if there is none.
	SilentFrom *int
	// SentRPS is how many calls went out in the second before SilentFrom, or
	// in second 0 when the silence starts there: the rate the target was
	// sent as it fell silent. 0 without SilentFrom.
	SentRPS int
	// LastAnswerAt is when the last call the target was heard on went out
	// (Outcome.Heard, or a status from the target), measured from the start
	// of the run: where the silence begins. The send, not the schedule: the
	// target's moment, not the generator's. Nil when nothing was heard.
	LastAnswerAt *time.Duration
	// RPSLow and RPSHigh are the lowest and highest planned rates of the
	// measured part of the plan: from the end of the excluded window, so a
	// ramp that fits in it is not in them.
	RPSLow, RPSHigh int
	// SilentPlannedLow and SilentPlannedHigh are the planned rates of the
	// stages in the second SentRPS counts. 0 when there is no silence, or no
	// stage with a rate in that second.
	SilentPlannedLow, SilentPlannedHigh int
	// Timeout is the method's timeout, the T of "no answer within T".
	Timeout time.Duration
	// PlannedDuration is the method's own planned length: its stages summed,
	// not the longest of the run's calls.
	PlannedDuration time.Duration
	// StartAfter is the idle offset before this method's first active stage.
	StartAfter time.Duration
	// RequestBytes is the mean request body of the measured calls that went
	// out, before and after compression; nil when none did.
	RequestBytes *RequestBytes
	// ResponseBytes is the mean reply body, in bytes as the client's codec got
	// it (after decompression), of the measured successful calls: a success
	// always carried a body, an empty one counts as 0. Nil when no measured
	// call succeeded. Warm-up is not in it.
	ResponseBytes *float64
	// Warmup is what the warm-up's calls measured, apart from the measured
	// part; nil when no warm-up call left an observation, a censored one
	// included.
	Warmup *WarmupReport
	// ExpectFailures lists only breached reply rules; nil when none was configured.
	ExpectFailures []ExpectFailure
	// SlowestCalls is nil when disabled, empty when enabled without observations.
	SlowestCalls []SlowCall
}

// RequestBytes is a mean request size in bytes: Raw is the message, Wire the
// body on the wire without the 5-byte frame. Equal without compression.
type RequestBytes struct {
	Raw, Wire float64
}

// WarmupReport is a method's warm-up in its own histogram: the same latency
// as the measured part (from scheduledAt, 3 significant digits), kept out of
// every number about the measured part.
type WarmupReport struct {
	// Calls is the observations behind P50 and P99: the successes, and the
	// timed-out and aborted calls as censored ones, by the rule of the
	// measured latency.
	Calls int
	P50   metrics.Quantile
	// P99 is Defined only when Calls >= metrics.MinCount(0.99). Either may be
	// a lower bound (Exact false) when a censored observation reaches it.
	P99 metrics.Quantile
	// ResponseBytes is the mean reply body of the warm-up's successful calls;
	// nil when none succeeded.
	ResponseBytes *float64
}

// Traffic is the message bodies the measured calls moved, in bits per second
// of the window the rates use: requests that went out by their wire size,
// replies of successful calls by their size before decompression
// (Outcome.ResponseWireBytes). Without HTTP/2 frames, headers and TLS, so a
// lower bound of what went over the wire.
type Traffic struct {
	SentBitsPerSecond, ReceivedBitsPerSecond float64
}

// CapHit is how a run stopped on the in-flight cap. In a run the budget
// accepted, only slots held past their deadline by more than the budget's
// margin fill the cap: the generator's side, not the target's.
type CapHit struct {
	// At is when the cap was hit, from the start of the run.
	At time.Duration
	// Unsent is the calls the cap refused: they were never sent.
	Unsent int
	// OverDeadline is the calls in flight at that moment whose deadline had
	// already passed.
	OverDeadline int
}

// RefusalLatency is how long the target took to refuse: server faults and
// overload, or, in Rejected, a request it would never serve. A slow refusal is worse than a fast one.
type RefusalLatency struct {
	Count int
	P50   metrics.Quantile
	P90   metrics.Quantile
	P95   metrics.Quantile
	P99   metrics.Quantile
	Max   metrics.Quantile
}

// ScenarioReport is a scenario's iterations as a unit. Latency runs from the
// iteration's tick to the end of its last step, by the rule of a call:
// successes and a timeout the target answered early are measured; a timed-out
// or aborted iteration is a lower bound; so is an iteration whose later step
// never went out, clamped to the moment that step gave up, while one whose
// first step never went out is not timed; any other failure is counted in
// ByCategory and not timed. Warm-up iterations are in none of it.
type ScenarioReport struct {
	Name string
	// Iterations counts the measured iterations that ended; ByCategory splits
	// them by how they ended, success included.
	Iterations int
	ByCategory map[Category]int
	P50        metrics.Quantile
	P99        metrics.Quantile
	// Latencies counts the observations behind the percentiles, Censored how
	// many of them only have a lower bound.
	Latencies int
	Censored  int
	// Steps is one entry per step, in order.
	Steps []ScenarioStepReport
}

// ScenarioStepReport is how far the iterations got. Reached counts those that
// launched the step, or were aborted just before it; FailedHere those it
// ended in a failure of the target or the client; AbortedHere those our abort
// ended there; NotSentHere those where the step was never sent; NotReached
// those that never got to it. Reached(k+1) is Reached(k) − FailedHere(k) −
// AbortedHere(k) − NotSentHere(k), and Reached(k) + NotReached(k) is
// Iterations.
type ScenarioStepReport struct {
	Method      string
	Reached     int
	FailedHere  int
	AbortedHere int
	NotSentHere int
	NotReached  int
}

type Report struct {
	// StartedAt is when the schedule began, warmup included: the moment every
	// offset in the report counts from.
	StartedAt time.Time
	Duration  time.Duration
	// Warmup is the leading span of the run whose calls are on Seconds but not
	// in the totals: a call is warmup by the moment it was scheduled for.
	Warmup time.Duration
	// WarmupSent and WarmupFailed count the warmup's calls by the rule of Sent
	// and Failed: Sent plus WarmupSent is every call that went out.
	WarmupSent   int
	WarmupFailed int
	Sent         int
	Failed       int
	// NotSent counts calls that timed out before going out: absent from Sent
	// and Failed, which are about the target.
	NotSent int
	// WarmupNotSent counts the warmup's calls that timed out before going out.
	WarmupNotSent int
	Methods       []MethodReport
	// Profiles is one entry per call with Call.Profile, in the order of the
	// calls; nil without one.
	Profiles []ProfileReport
	// Scenarios is one entry per scenario of the run, in the order of the
	// calls: the iteration as a unit, apart from the calls of its steps, which
	// are in Methods.
	Scenarios []ScenarioReport
	// WindowsOmitted names the planned methods the windows cap left without
	// windows; nil when the cap cut nothing.
	WindowsOmitted []string
	// Aborted counts calls cut off by an abort of the run. They are no fault
	// of the target, so they are not in Failed; each is censored at the abort.
	Aborted int
	// Planned is how long the schedule was meant to run; Duration how long it
	// did.
	Planned time.Duration
	// SendingEnded is how long after StartedAt the schedule stopped handing out
	// calls: Planned for a run that ran its plan, the moment of Stop for one
	// stopped early. Calls still in flight after it are waited for and counted
	// in Duration, not here.
	SendingEnded time.Duration
	// Scheduled is how many calls the plan schedules after the warmup: the
	// window Sent, Failed and NotSent count in, whatever the run managed.
	Scheduled int
	// CapHit is set when the run stopped on the in-flight cap.
	CapHit *CapHit
	// StartLagP99 and StartLagMax are how late calls started against their
	// schedule. They do not see a generator late to pick up an answer.
	StartLagP99 metrics.Quantile
	StartLagMax time.Duration
	// ScheduleNotExact is why the dispatcher did not wait to each moment
	// exactly (the Schedule* names, in a fixed order); empty when it did.
	ScheduleNotExact []string
	// LateCancelMax is how far past its deadline a timed-out call returned
	// on its own: how late cancellation ran.
	LateCancelMax time.Duration
	// Traffic is what the measured calls' message bodies came to per second of
	// the window MethodReport.RPS divides by; nil when that window is empty.
	Traffic *Traffic

	// NotSentGenerator, NotSentStream and NotSentConnection split NotSent by what
	// kept a call from going out: the generator's lag, a ready connection
	// with no free stream, or a connection that was not ready. They add up
	// to NotSent.
	NotSentGenerator  int
	NotSentStream     int
	NotSentConnection int
	// StreamWaited counts calls that went out after waiting for a stream
	// longer than StreamWaitFloor; StreamWaitP99 is over those calls.
	StreamWaited  int
	StreamWaitP99 metrics.Quantile
	// GeneratorCauseCalls, ConnectionCauseCalls and StreamCauseCalls count the
	// measured calls, sent or not, that waited over StreamWaitFloor for each
	// cause: start lag behind the schedule, a connection that was not ready, a
	// free stream. An unsent call counts only for the cause that kept it back,
	// so StreamCauseCalls is StreamWaited + NotSentStream. A sent call can
	// count for several causes. They rank the causes; they do not decide
	// whether there is a verdict.
	GeneratorCauseCalls  int
	ConnectionCauseCalls int
	StreamCauseCalls     int
	// WaitFloor is the wait a call had to exceed to count as waiting.
	WaitFloor time.Duration
	// GeneratorTailCalls, ConnectionTailCalls and StreamTailCalls count the
	// same, but only among the calls that set each method's printed p99 — at
	// or above it — plus the unsent calls kept back by the cause. They say
	// which cause made the tail, and name the verdict.
	GeneratorTailCalls  int
	ConnectionTailCalls int
	StreamTailCalls     int
	// Connections is what the sender said about its connections; nil when it
	// does not tell.
	Connections *Connections

	// RequestRejected says every measured call of some method came back as a
	// request the target will never serve: the run tested nothing about load.
	RequestRejected bool
	// Incomplete says the run ended before its plan, by Stop or by an abort.
	// Every number is honest, but it covers less than was asked for.
	Incomplete bool
	// DatasetExhausted is set when a call with Once needed a record and its
	// file had none left: the run ended gently there. Nil otherwise.
	DatasetExhausted *DatasetExhausted
	// SeqOverflow is set when a templated call's seq reached the limit of its
	// field and the run was stopped there. Nil otherwise.
	SeqOverflow         *SeqOverflow
	SlowestCallsEnabled bool
	// Recovery is bounded final-run evidence, nil unless explicitly selected.
	Recovery *RecoveryEvidence
}

type Stats struct {
	mu sync.Mutex
	// floor is the wait a call must exceed to count as waiting.
	floor     time.Duration
	startedAt time.Time
	// sendingEndedAt is when the schedule stopped handing out calls: its
	// planned end or an earlier stop. Zero until reported.
	sendingEndedAt time.Time
	endedAt        time.Time
	warmup         time.Duration
	// warmupSent, warmupFailed and warmupNotSent count the warmup's calls by
	// the rule of sent, failed and notSent.
	warmupSent, warmupFailed, warmupNotSent int
	sent                                    int
	failed                                  int
	notSent                                 int
	aborted                                 int
	reserve                                 int
	// lag holds the per-second counters the early warning reads, by the second
	// a call was done in; reserved with the timeline, never grown.
	lag      []lagSecond
	byMethod map[string]*methodStats
	// errorMessage is Options.ErrorSamples, set before the run; nil is off.
	errorMessage func(error) string
	// windowWidth and windowCount are the shared axis of the windows; 0 when
	// nobody asked for them. windowPlans is where each method's own measured
	// plan ends, absent for a method that keeps the whole measured part.
	windowWidth time.Duration
	windowCount int
	windowPlans map[string]time.Duration
	// windowKept names the methods the windows cap left with windows (nil: no
	// cap, everyone gets them); windowOmitted is the cut names in config order.
	windowKept    map[string]bool
	windowOmitted []string
	// methodStages is each method's load plan, for the planned rate per second.
	methodStages map[string][]Stage
	// profiles is by row key; nil without a profile call.
	profiles map[string]*profileTally
	// windowMeasured is the planned measured part the windows were cut for;
	// planDone says the schedule walked all of it.
	windowMeasured time.Duration
	planDone       bool
	// startLag is how late calls began against their schedule, startLagMax
	// its exact maximum; lateCancelMax how far past its deadline a timeout
	// returned.
	startLag      *metrics.Latencies
	startLagMax   time.Duration
	lateCancelMax time.Duration
	// notSentGenerator, notSentStream and notSentConnection split notSent by reason;
	// streamWait is the wait of sent calls that waited over StreamWaitFloor.
	notSentGenerator  int
	notSentStream     int
	notSentConnection int
	streamWait        *metrics.Latencies
	// waited counts calls over the floor for each cause: generator,
	// connection, stream.
	waited [3]int
	// links is what each connection of several carried, set once before the
	// run; nil with one connection, and then nothing is counted per
	// connection.
	links []*linkStats
	// scenarios holds the iterations of each scenario by name, scenarioOrder
	// the names in the order of the calls.
	scenarios     map[string]*scenarioTally
	scenarioOrder []string
	// stepHeads maps each later step of a scenario to the method that opens it.
	stepHeads map[string]string
}

// linkStats is what one connection carried, counted by the rules of the run's
// totals.
type linkStats struct {
	calls, failed, streamWaited, notSentStream int
	// latency is the run's percentile rule over the connection's own calls that
	// have one.
	latency *metrics.Latencies
}

// SetLinks turns on the count per connection for n of them, numbered as
// Result.Link. Before the run; fewer than two leave it off.
func (s *Stats) SetLinks(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.links = nil
	if n < 2 {
		return
	}

	s.links = make([]*linkStats, n)
	for i := range s.links {
		s.links[i] = &linkStats{latency: metrics.NewLatencies()}
	}
}

// LinkCounts is what each connection carried so far, by index; its address and
// limits are not known here. Nil when the count per connection is off.
func (s *Stats) LinkCounts() []LinkReport {
	s.mu.Lock()
	links := s.links
	out := make([]LinkReport, len(links))

	for i, l := range links {
		out[i] = LinkReport{Calls: l.calls, Failed: l.failed, StreamWaited: l.streamWaited, NotSentStream: l.notSentStream}
	}
	s.mu.Unlock()

	if links == nil {
		return nil
	}

	for i, l := range links {
		out[i].P99 = l.latency.Snapshot().Percentile(0.99)
	}

	return out
}

type methodStats struct {
	// bodies counts the measured calls that handed a request body to the
	// transport; rawBytes and wireBytes sum their sizes.
	bodies, rawBytes, wireBytes int64
	// replies counts the measured successful calls; replyBytes sums their
	// reply bodies after decompression and replyWire before it.
	replies, replyBytes, replyWire int64
	// warmupLat is the warm-up's own latency distribution; nil in a run without
	// a warm-up. warmupReplies and warmupReplyBytes are replies and replyBytes
	// of the warm-up's successes.
	warmupLat                       *metrics.Latencies
	warmupReplies, warmupReplyBytes int64
	sent                            int
	failed                          int
	unanswered                      int
	cutOff                          int
	unknown                         int
	timedOut                        int
	// timedOutLate counts timeouts sent with less than half the deadline left.
	timedOutLate int
	// answeredEarly counts the timeouts the target answered itself before our
	// deadline: in timedOut, but recorded as measured.
	answeredEarly int
	// timedOutLateStopped is timedOutLate without the early answers: the late
	// sends among the calls we stopped waiting for.
	timedOutLateStopped int
	unsentOut           int
	aborted             int
	// The method's share of the run's split of unsent calls and of warmup.
	notSentGenerator, notSentStream, notSentConnection int
	warmupSent, warmupFailed, warmupNotSent            int
	latency                                            *metrics.Latencies
	// served is latency with each call's client-side waits taken out: start
	// lag, the wait for a connection and for a stream.
	served *metrics.Latencies
	// waited is the latency of the calls that waited over StreamWaitFloor for
	// each cause — generator, connection, stream — to count them in the tail;
	// nil until one does.
	waited [3]*metrics.Latencies
	// overload, failure, rejected and badResponse time the answers that were
	// not a success, each apart: a fast refusal is not a fast service.
	overload    *metrics.Latencies
	failure     *metrics.Latencies
	rejected    *metrics.Latencies
	badResponse *metrics.Latencies
	clientError int
	timeline    timeline
	// codes counts failed calls by the transport's code and its source; nil
	// until one fails.
	codes map[codeKey]int
	// samples is nil until a failure is offered to it.
	samples errorSamples
	// lastAnswer is the latest send among the calls the target was heard on,
	// as an offset from the start of the run; -1 until one is.
	lastAnswer time.Duration
	// windows is nil when windows are off; outsideWindows counts measured
	// calls scheduled outside every window.
	windows        []window
	outsideWindows int
}

// heard reports whether anything of the target's came back for r: the
// sender says so, or the category is a status only the target sends.
func heard(r Result) bool {
	switch r.Category {
	case CategorySuccess, CategoryServerFault, CategoryOverload, CategoryClientFault, CategoryBadResponse:
		return true
	}

	return r.Heard
}

func NewStats() *Stats {
	return &Stats{
		byMethod:   make(map[string]*methodStats),
		startLag:   metrics.NewUncensoredLatencies(),
		streamWait: metrics.NewUncensoredLatencies(),
		floor:      StreamWaitFloor,
	}
}

// setScenario tells the stats a scenario's steps, in order, before any of its
// results is recorded: the entry is made from them.
func (s *Stats) setScenario(name string, methods []string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.scenarios == nil {
		s.scenarios = make(map[string]*scenarioTally)
	}
	if _, ok := s.scenarios[name]; !ok {
		s.scenarioOrder = append(s.scenarioOrder, name)
	}

	if s.stepHeads == nil {
		s.stepHeads = make(map[string]string)
	}
	for _, step := range methods[min(1, len(methods)):] {
		s.stepHeads[step] = methods[0]
	}

	s.scenarios[name] = &scenarioTally{
		steps:      slices.Clone(methods),
		counters:   make([][4]int, len(methods)),
		byCategory: make(map[Category]int),
		latency:    metrics.NewLatencies(),
	}
}

// scenarioTally is one scenario's iterations. counters holds, per step, the
// iterations that reached it and ended in a failure, an abort and a step never
// sent there. The latency has a lock of its own, like a method's.
type scenarioTally struct {
	steps      []string
	counters   [][4]int
	iterations int
	byCategory map[Category]int
	latency    *metrics.Latencies
}

const (
	stepReached = iota
	stepFailed
	stepAborted
	stepNotSent
)

// recordIteration files the result of a whole iteration. Locked on entry,
// unlocks before the distribution is written.
func (s *Stats) recordIteration(r Result) {
	sc := s.scenarios[r.Method]
	if sc == nil {
		s.mu.Unlock()

		return
	}
	var stage *stageTally
	if s.profiles != nil {
		if p := s.profiles[r.Method]; p != nil {
			if stage = p.of(r.IterationTick.Sub(s.startedAt)); stage != nil {
				stage.seen++
			}
		}
	}
	if r.IterationTick.Before(s.startedAt.Add(s.warmup)) {
		s.mu.Unlock()

		return
	}

	if stage != nil {
		stage.iterations++
		// A later step can be not sent even though the iteration started.
		if !r.NotSent || r.IterationStep > 0 {
			stage.sent++
			if r.Category != CategorySuccess && r.Category != CategoryAborted {
				stage.failed++
			}
		}
	}
	sc.iterations++
	sc.byCategory[r.Category]++

	for k := range sc.counters {
		switch {
		case k < r.IterationStep:
			sc.counters[k][stepReached]++
		case k == r.IterationStep:
			sc.counters[k][stepReached]++

			switch {
			case r.NotSent:
				sc.counters[k][stepNotSent]++
			case r.Category == CategoryAborted:
				sc.counters[k][stepAborted]++
			case r.Category != CategorySuccess:
				sc.counters[k][stepFailed]++
			}
		}
	}
	s.mu.Unlock()

	recordIterationLatency(sc.latency, r)
	if stage != nil {
		recordIterationLatency(stage.latency, r)
	}
}

// recordIterationLatency is shared by the scenario total and its stage,
// keeping the same eligibility and censoring rules for whole iterations.
func recordIterationLatency(dist *metrics.Latencies, r Result) {
	switch {
	case r.NotSent && r.IterationStep > 0:
		// The iteration went out (step 1 was answered) and a later step gave up
		// before going out: a lower bound, clamped to the moment it gave up as an
		// abort's is — nothing was in flight past it, so the full budget would
		// claim more than was observed.
		dist.RecordCensored(min(r.CensorThreshold(), r.Latency()))
	case r.NotSent:
		// The first step never went out: the iteration tells nothing of the target.
	case r.Category == CategorySuccess || r.answeredEarly():
		dist.Record(r.Latency())
	case r.Category == CategoryTimeout || r.Category == CategoryAborted:
		dist.RecordCensored(r.CensorThreshold())
	}
}

// scenarioReports copies the scenario entries, in the order of the calls.
func (s *Stats) scenarioReports() []ScenarioReport {
	s.mu.Lock()
	type copied struct {
		name       string
		sc         *scenarioTally
		iterations int
		byCategory map[Category]int
		counters   [][4]int
	}

	all := make([]copied, 0, len(s.scenarioOrder))
	for _, name := range s.scenarioOrder {
		sc := s.scenarios[name]
		all = append(all, copied{name, sc, sc.iterations, maps.Clone(sc.byCategory), slices.Clone(sc.counters)})
	}
	s.mu.Unlock()

	if len(all) == 0 {
		return nil
	}

	out := make([]ScenarioReport, 0, len(all))
	for _, c := range all {
		dist := c.sc.latency.Snapshot()
		entry := ScenarioReport{
			Name: c.name, Iterations: c.iterations, ByCategory: c.byCategory,
			P50: dist.Percentile(0.50), P99: p99Of(dist),
			Latencies: int(dist.Count()), Censored: int(dist.CensoredCount()),
		}
		for k, method := range c.sc.steps {
			n := c.counters[k]
			entry.Steps = append(entry.Steps, ScenarioStepReport{
				Method: method, Reached: n[stepReached], FailedHere: n[stepFailed],
				AbortedHere: n[stepAborted], NotSentHere: n[stepNotSent],
				NotReached: c.iterations - n[stepReached],
			})
		}
		out = append(out, entry)
	}

	return out
}

// Reserve fixes the span of the timeline: calls with a moment past it are
// counted in OutsideTimeline instead. The space for the named methods is
// taken here rather than on their first call, which records under the lock.
// Without Reserve the timeline is empty and every call is outside it.
func (s *Stats) Reserve(span time.Duration, methods ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.reserve = int(span/time.Second) + 1
	s.lag = make([]lagSecond, s.reserve)
	for _, name := range methods {
		if _, ok := s.byMethod[name]; !ok {
			s.byMethod[name] = s.newMethod(name)
		}
	}
}

func (s *Stats) newMethod(name string) *methodStats {
	method := &methodStats{
		latency:     metrics.NewLatencies(),
		served:      metrics.NewLatencies(),
		overload:    metrics.NewUncensoredLatencies(),
		failure:     metrics.NewUncensoredLatencies(),
		badResponse: metrics.NewUncensoredLatencies(),
		rejected:    metrics.NewUncensoredLatencies(),
		lastAnswer:  -1,
		timeline:    newTimeline(s.reserve),
	}
	if s.warmup > 0 {
		method.warmupLat = metrics.NewLatencies()
	}
	s.allocateWindows(name, method)

	return method
}

// Start fixes the run's clock and warm-up. The methods Reserve made before it
// get their warm-up distribution here, the ones born later in newMethod: a run
// without a warm-up makes none, and Record only checks for nil.
func (s *Stats) Start(at time.Time, warmup time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.startedAt = at
	s.warmup = warmup

	if warmup <= 0 {
		return
	}

	for _, method := range s.byMethod {
		if method.warmupLat == nil {
			method.warmupLat = metrics.NewLatencies()
		}
	}
}

// EndSending reports a moment the schedule stopped handing out calls; the
// earliest reported one counts. Rates divide by the time up to it: what comes
// after is waiting for answers, not sending.
func (s *Stats) EndSending(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.sendingEndedAt.IsZero() || at.Before(s.sendingEndedAt) {
		s.sendingEndedAt = at
	}
}

func (s *Stats) Finish(at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.endedAt = at
}

// Record files one finished call. Requests inside the warmup window are left
// out of the counters as much as of the distribution — only the timeline keeps
// them — because the report describes the measured part of the run, and
// counting them would skew the reported rate and hide the cold-start failures
// warmup exists to absorb.
func (s *Stats) Record(r Result) {
	s.mu.Lock()

	if r.Iteration {
		s.recordIteration(r)

		return
	}

	method, ok := s.byMethod[r.Method]
	if !ok {
		method = s.newMethod(r.Method)
		s.byMethod[r.Method] = method
	}

	// The timeline keeps warmup: a target failing on the way up is exactly
	// what it should show, and the report says which seconds were warmup.
	method.timeline.record(s.startedAt, r)
	// Before the warm-up branch below: the early warning counts the warm-up too.
	s.countLag(r)

	if heard(r) {
		// The send, not the schedule: a generator behind its schedule would
		// otherwise pass its own lag off as the target's silence.
		method.lastAnswer = max(method.lastAnswer, r.SentAt.Sub(s.startedAt))
	}

	// A step of an iteration is warm-up by the iteration's tick: its own
	// schedule is the end of the step before it.
	scheduled := r.ScheduledAt
	if !r.IterationTick.IsZero() {
		scheduled = r.IterationTick
	}

	if scheduled.Before(s.startedAt.Add(s.warmup)) {
		if s.profiles != nil {
			if p := s.profiles[r.Method]; p != nil {
				if stage := p.of(scheduled.Sub(s.startedAt)); stage != nil {
					stage.seen++
				}
			}
		}
		// The distribution has a lock of its own: written after this one is
		// released, as the measured one is.
		var observed *metrics.Latencies
		if r.NotSent {
			s.warmupNotSent++
			method.warmupNotSent++
		} else {
			s.warmupSent++
			method.warmupSent++
			observed = method.warmupLat
			if r.Category == CategorySuccess {
				method.warmupReplies++
				method.warmupReplyBytes += int64(r.ResponseBytes)
			}
			if r.Category != CategorySuccess && r.Category != CategoryAborted {
				s.warmupFailed++
				method.warmupFailed++
			}
		}
		s.mu.Unlock()

		recordWarmup(observed, r)

		return
	}

	// The stage is the one of the planned tick, whenever it went or ended.
	var stage *stageTally
	if s.profiles != nil {
		if profile := s.profiles[r.Method]; profile != nil {
			if stage = profile.of(r.ScheduledAt.Sub(s.startedAt)); stage != nil {
				stage.seen++
			}
		}
	}

	// Only with links: a result's Link means nothing to a run of one
	// connection.
	var link *linkStats
	if r.Link >= 0 && r.Link < len(s.links) {
		link = s.links[r.Link]
		link.calls++
	}

	if lag := r.QueueTime(); lag >= 0 {
		s.startLag.Record(lag)
		s.startLagMax = max(s.startLagMax, lag)
	}

	if r.Category == CategoryTimeout && !r.Deadline.IsZero() {
		s.lateCancelMax = max(s.lateCancelMax, r.DoneAt.Sub(r.Deadline))
	}

	// A call that never went out tells nothing about the target: it is in
	// none of the counts or distributions that are about it.
	gen, conn, stream := r.QueueTime() > s.floor, r.ConnWait > s.floor, r.StreamWait > s.floor
	if r.NotSent {
		s.notSent++
		method.unsentOut++
		// Only the cause that kept it back: its other waits are cut short.
		gen, conn, stream = false, false, false
		switch notSentCause(r) {
		case BlockedOnGenerator:
			s.notSentGenerator++
			method.notSentGenerator++
			gen = true
		case BlockedOnStream:
			s.notSentStream++
			method.notSentStream++
			stream = true

			if link != nil {
				link.notSentStream++
			}
		case BlockedOnConnection:
			s.notSentConnection++
			method.notSentConnection++
			conn = true

			// A call that waited in vain for its connection is that
			// connection's failure. Held back by the generator or a stream it
			// is not: the first says nothing of the connection, the second is
			// a limit of the run, not a broken backend.
			if link != nil {
				link.failed++
			}
		}
		s.countWaits(gen, conn, stream)
		s.mu.Unlock()

		return
	}

	s.sent++
	failed := r.Category != CategorySuccess && r.Category != CategoryAborted
	if failed {
		s.failed++

		if link != nil {
			link.failed++
		}
	}
	if r.Category == CategoryAborted {
		s.aborted++
		method.aborted++
	}

	method.sent++
	if stage != nil {
		stage.sent++
		if failed {
			stage.failed++
		}
	}
	if r.Category == CategorySuccess {
		method.replies++
		method.replyBytes += int64(r.ResponseBytes)
		method.replyWire += int64(r.ResponseWireBytes)
	}
	if r.RawBytes > 0 || r.WireBytes > 0 {
		method.bodies++
		method.rawBytes += int64(r.RawBytes)
		method.wireBytes += int64(r.WireBytes)
	}
	if failed {
		method.failed++
		if r.Code != "" {
			if method.codes == nil {
				method.codes = make(map[codeKey]int)
			}
			method.codes[codeKey{r.Code, r.CodeFromTarget}]++
		}
		if s.errorMessage != nil {
			if method.samples == nil {
				method.samples = make(errorSamples)
			}
			method.samples.offer(r, s.errorMessage)
		}
	}

	var win *window
	if s.windowWidth > 0 {
		at := r.ScheduledAt.Sub(s.startedAt.Add(s.warmup))
		index := int(at / s.windowWidth)
		if at < 0 || index >= len(method.windows) {
			method.outsideWindows++
		} else {
			win = &method.windows[index]
			win.sent++
			if failed {
				win.failed++
			}
		}
	}

	if stream {
		s.streamWait.Record(r.StreamWait)

		if link != nil {
			link.streamWaited++
		}
	}
	s.countWaits(gen, conn, stream)

	early := r.answeredEarly()
	if r.Category == CategoryTimeout {
		method.timedOut++
		if early {
			method.answeredEarly++
		}
		if !r.Deadline.IsZero() && r.Deadline.Sub(r.SentAt) < r.Deadline.Sub(r.ScheduledAt)/2 {
			method.timedOutLate++
			if !early {
				method.timedOutLateStopped++
			}
		}
	}

	// A call that never reached the target has no latency to record: a refused
	// connection comes back in microseconds and would pull both the median and
	// the tail down while the target is in fact unreachable. A cut-off call has
	// no status to time either.
	unanswered := r.Category == CategoryUnknown || r.Category == CategoryUnreachable || r.Category == CategoryCutOff ||
		r.Category == CategoryClientError
	switch r.Category {
	case CategoryUnreachable:
		method.unanswered++
	case CategoryCutOff:
		method.cutOff++
	case CategoryClientError:
		method.clientError++
	case CategoryUnknown:
		method.unknown++
	}

	var waited [3]*metrics.Latencies
	if !unanswered {
		for i, w := range [3]bool{gen, conn, stream} {
			if !w {
				continue
			}
			if method.waited[i] == nil {
				method.waited[i] = metrics.NewLatencies()
			}
			waited[i] = method.waited[i]
		}
	}

	s.mu.Unlock()

	if unanswered {
		return
	}

	// The three waits follow one another before the request goes out, so they
	// never add up past the latency; if they do, the arithmetic is wrong and
	// the difference is held at zero rather than recorded as negative.
	clientWait := max(0, r.QueueTime()) + r.ConnWait + r.StreamWait

	// An abandoned call is known only to have lasted at least as long as its
	// deadline, so it is recorded as a bound rather than as a measurement. A
	// timeout the target answered well before the deadline is not abandoned:
	// it is a measurement, and goes the way of a success below.
	if (r.Category == CategoryTimeout || r.Category == CategoryAborted) && !early {
		threshold := r.CensorThreshold()
		method.latency.RecordCensored(threshold)
		if stage != nil {
			stage.latency.RecordCensored(threshold)
		}
		if win != nil {
			win.latency.RecordCensored(threshold)
		}
		method.served.RecordCensored(max(0, threshold-clientWait))
		if link != nil {
			link.latency.RecordCensored(threshold)
		}
		for _, w := range waited {
			if w != nil {
				w.RecordCensored(threshold)
			}
		}

		return
	}

	if r.Category == CategorySuccess || early {
		for _, w := range waited {
			if w != nil {
				w.Record(r.Latency())
			}
		}
	}

	switch r.Category {
	case CategorySuccess, CategoryTimeout:
		method.latency.Record(r.Latency())
		if stage != nil {
			stage.latency.Record(r.Latency())
		}
		if win != nil {
			win.latency.Record(r.Latency())
		}
		method.served.Record(max(0, r.Latency()-clientWait))
		if link != nil {
			link.latency.Record(r.Latency())
		}
	case CategoryOverload:
		method.overload.Record(r.Latency())
	case CategoryServerFault:
		method.failure.Record(r.Latency())
	case CategoryBadResponse:
		method.badResponse.Record(r.Latency())
	case CategoryClientFault:
		method.rejected.Record(r.Latency())
	}
}

// recordWarmup puts a warm-up call in the warm-up distribution by the rule of
// the measured one: a success, and a timeout the target answered before our
// deadline, as measured; a timed-out or aborted call we stopped waiting for as
// a lower bound; any other answer not at all. A nil distribution is a run
// without a warm-up.
func recordWarmup(dist *metrics.Latencies, r Result) {
	if dist == nil {
		return
	}

	switch {
	case r.Category == CategorySuccess || r.answeredEarly():
		dist.Record(r.Latency())
	case r.Category == CategoryTimeout || r.Category == CategoryAborted:
		dist.RecordCensored(r.CensorThreshold())
	}
}

// methodView is one method's counters taken under the lock together with a
// snapshot of its distribution, so percentiles can be computed without holding
// anything.
type methodView struct {
	name string
	// window is the time the method was sending, what its rate divides by.
	window      time.Duration
	sent        int
	failed      int
	unanswered  int
	cutOff      int
	unknown     int
	lastAnswer  time.Duration
	dist        *metrics.Snapshot
	served      *metrics.Snapshot
	overload    *metrics.Snapshot
	failure     *metrics.Snapshot
	badResponse *metrics.Snapshot
	clientError int
	rejected    *metrics.Snapshot
	waited      [3]*metrics.Snapshot
	codes       []CodeCount
	samples     map[Category][]ErrorSample
	// warmupLat is the warm-up distribution, nil without a warm-up; warmup its
	// snapshot.
	warmupLat *metrics.Latencies
	warmup    *metrics.Snapshot
}

// views copies the counters under the lock and takes each distribution's
// snapshot outside it: every snapshot briefly locks its own distribution, and
// nesting those under the Stats lock would stall recording for as long as all
// methods together take to copy. Only Report uses it: it allocates, and the
// live view goes through SnapshotInto instead.
func (s *Stats) views() (elapsed, measured time.Duration, sent, failed int, out []methodView) {
	s.mu.Lock()
	elapsed, sent, failed = s.elapsed(), s.sent, s.failed

	measured = s.sendingWindow(elapsed)

	out = make([]methodView, 0, len(s.byMethod))
	sources := make([]*methodStats, 0, len(s.byMethod))

	for name, method := range s.byMethod {
		out = append(out, methodView{
			name: name, window: s.methodWindow(name, measured), sent: method.sent, failed: method.failed, unanswered: method.unanswered, cutOff: method.cutOff,
			unknown: method.unknown, clientError: method.clientError, lastAnswer: method.lastAnswer,
			codes: failureCodes(method.codes), warmupLat: method.warmupLat, samples: method.samples.cloned(),
		})
		sources = append(sources, method)
	}
	s.mu.Unlock()

	for i, src := range sources {
		out[i].dist = src.latency.Snapshot()
		out[i].served = src.served.Snapshot()
		out[i].overload = src.overload.Snapshot()
		out[i].failure = src.failure.Snapshot()
		out[i].badResponse = src.badResponse.Snapshot()
		out[i].rejected = src.rejected.Snapshot()
		if out[i].warmupLat != nil {
			out[i].warmup = out[i].warmupLat.Snapshot()
		}
		for c, w := range src.waited {
			if w != nil {
				out[i].waited[c] = w.Snapshot()
			}
		}
	}

	slices.SortFunc(out, func(a, b methodView) int { return strings.Compare(a.name, b.name) })

	return elapsed, measured, sent, failed, out
}

// Snapshot is SnapshotInto with fresh memory: for an occasional look. A reader
// that looks several times a second keeps a LiveBuffer and calls SnapshotInto.
func (s *Stats) Snapshot() Snapshot {
	var snapshot Snapshot
	s.SnapshotInto(&snapshot, NewLiveBuffer(), true)

	return snapshot
}

// LiveBuffer is the memory repeated snapshots reuse, so that looking at a run
// does not feed the collector in the generator's process. It belongs to
// whoever made it: not safe for concurrent use, two readers need two.
type LiveBuffer struct {
	names   []string
	methods []*methodStats
	dists   []*metrics.Buffer
	merged  *metrics.Buffer
}

func NewLiveBuffer() *LiveBuffer {
	return &LiveBuffer{merged: metrics.NewBuffer()}
}

// SnapshotInto fills dst, reusing its memory and buf's. The counters are
// always taken. The percentiles only when asked: copying a distribution holds
// its lock while recording waits, so they are recomputed about once a second,
// not on every frame. Without them dst keeps the percentiles it had; the
// methods are always in the same order, by name.
func (s *Stats) SnapshotInto(dst *Snapshot, buf *LiveBuffer, percentiles bool) {
	s.mu.Lock()
	if len(buf.methods) != len(s.byMethod) {
		buf.track(s.byMethod)
	}

	elapsed, sent, failed := s.elapsed(), s.sent, s.failed
	dst.NotSent = s.notSent
	dst.Warmup, dst.WarmupSent = s.warmup, s.warmupSent
	measured := s.sendingWindow(elapsed)

	if len(dst.Methods) != len(buf.names) {
		dst.Methods = make([]MethodSnapshot, len(buf.names))
	}
	for i, method := range buf.methods {
		m := &dst.Methods[i]
		m.Method, m.Sent, m.Failed = buf.names[i], method.sent, method.failed

		m.RPS = 0
		if window := s.methodWindow(buf.names[i], measured); window > 0 {
			m.RPS = float64(method.sent) / window.Seconds()
		}
	}
	s.mu.Unlock()

	dst.Elapsed, dst.Sent, dst.Failed, dst.RPS = elapsed, sent, failed, 0
	if measured > 0 {
		dst.RPS = float64(sent) / measured.Seconds()
	}

	if !percentiles {
		return
	}

	// Each distribution is copied under its own lock, never nested under the
	// Stats lock: that would stall recording for all methods at once.
	for i, method := range buf.methods {
		method.latency.CopyInto(buf.dists[i])

		m := &dst.Methods[i]
		m.P50 = buf.dists[i].Percentile(0.50)
		m.P90 = buf.dists[i].Percentile(0.90)
		m.P99 = buf.dists[i].Percentile(0.99)
	}

	// Distributions are merged rather than their percentiles averaged: the mean
	// of two p99s is not the p99 of anything.
	metrics.MergeInto(buf.merged, buf.dists...)
	dst.P50 = buf.merged.Percentile(0.50)
	dst.P90 = buf.merged.Percentile(0.90)
	dst.P99 = buf.merged.Percentile(0.99)
}

// track rebuilds the buffer for the methods there are now. It allocates, but
// only when a method appears; the planned ones are all there from Reserve.
func (b *LiveBuffer) track(byMethod map[string]*methodStats) {
	b.names = b.names[:0]
	for name := range byMethod {
		b.names = append(b.names, name)
	}
	slices.Sort(b.names)

	b.methods = b.methods[:0]
	for _, name := range b.names {
		b.methods = append(b.methods, byMethod[name])
	}

	for len(b.dists) < len(b.names) {
		b.dists = append(b.dists, metrics.NewBuffer())
	}
	b.dists = b.dists[:len(b.names)]
}

// Report copies every method's timeline under the lock Record takes: call it
// once the run is over. For live data use Snapshot.
func (s *Stats) Report() Report {
	elapsed, measured, sent, failed, views := s.views()

	// The timelines are copied only here, once a run is over, never for the
	// snapshots the interface takes several times a second.
	s.mu.Lock()
	aborted, warmup, notSent := s.aborted, s.warmup, s.notSent
	warmupSent, warmupFailed, warmupNotSent := s.warmupSent, s.warmupFailed, s.warmupNotSent
	late, stream, connection := s.notSentGenerator, s.notSentStream, s.notSentConnection
	waited := s.waited
	timelines := make(map[string]MethodReport, len(s.byMethod))
	windowViews := s.windowViewsLocked()
	var sendingEnded time.Duration
	if !s.sendingEndedAt.IsZero() {
		sendingEnded = s.sendingEndedAt.Sub(s.startedAt)
	}
	// Bytes of the measured part that went out and came back, for the traffic.
	var sentBytes, receivedBytes int64
	warmupReplyMean := make(map[string]float64, len(s.byMethod))
	for name, method := range s.byMethod {
		sentBytes += method.wireBytes
		receivedBytes += method.replyWire
		if method.warmupReplies > 0 {
			warmupReplyMean[name] = float64(method.warmupReplyBytes) / float64(method.warmupReplies)
		}
		stages := s.methodStages[name]
		entry := MethodReport{
			Seconds:                  method.timeline.export(stages, min(sendingEnded, planLength(stages))),
			OutsideTimeline:          method.timeline.outside,
			InvalidLag:               method.timeline.invalidLag,
			TimedOut:                 method.timedOut,
			TimedOutAfterWait:        method.timedOutLate,
			AnsweredEarly:            method.answeredEarly,
			TimedOutAfterWaitStopped: method.timedOutLateStopped,
			UnsentTimedOut:           method.unsentOut,

			Aborted:           method.aborted,
			NotSent:           method.unsentOut,
			NotSentGenerator:  method.notSentGenerator,
			NotSentStream:     method.notSentStream,
			NotSentConnection: method.notSentConnection,
			WarmupSent:        method.warmupSent,
			WarmupFailed:      method.warmupFailed,
			WarmupNotSent:     method.warmupNotSent,
		}
		if method.bodies > 0 {
			n := float64(method.bodies)
			entry.RequestBytes = &RequestBytes{Raw: float64(method.rawBytes) / n, Wire: float64(method.wireBytes) / n}
		}
		if method.replies > 0 {
			mean := float64(method.replyBytes) / float64(method.replies)
			entry.ResponseBytes = &mean
		}
		if from, ok := method.timeline.silentFrom(); ok {
			entry.SilentFrom = &from
			entry.SentRPS = method.timeline.sentRate(from)
		}
		if method.lastAnswer >= 0 {
			at := method.lastAnswer
			entry.LastAnswerAt = &at
		}
		timelines[name] = entry
	}
	startLag := s.startLag.Snapshot()
	streamWait := s.streamWait.Snapshot()
	startLagMax, lateCancelMax := s.startLagMax, s.lateCancelMax
	s.mu.Unlock()

	report := Report{
		WindowsOmitted: slices.Clone(s.windowOmitted),
		Duration:       elapsed,
		SendingEnded:   sendingEnded,
		Warmup:         warmup,

		WarmupSent:    warmupSent,
		WarmupFailed:  warmupFailed,
		WarmupNotSent: warmupNotSent,
		Sent:          sent,
		Failed:        failed,
		NotSent:       notSent,
		Aborted:       aborted,

		StartLagP99:   startLag.Percentile(0.99),
		StartLagMax:   startLagMax,
		LateCancelMax: lateCancelMax,

		NotSentGenerator:     late,
		NotSentStream:        stream,
		NotSentConnection:    connection,
		StreamWaited:         int(streamWait.Count()),
		StreamWaitP99:        streamWait.Percentile(0.99),
		GeneratorCauseCalls:  waited[0],
		ConnectionCauseCalls: waited[1],
		StreamCauseCalls:     waited[2],
		WaitFloor:            s.floor,
	}

	var tail [3]int
	for i := range views {
		v := &views[i]
		// Nothing about load was measured: every call failed the same way it
		// would at any rate — a wrong request, one the client could not send,
		// or replies the client would not accept.
		if v.sent > 0 && int(v.rejected.Count())+v.clientError+int(v.badResponse.Count()) == v.sent {
			report.RequestRejected = true
		}
		entry := MethodReport{
			Method:       v.name,
			Sent:         v.sent,
			Failed:       v.failed,
			Latencies:    int(v.dist.Count()),
			Censored:     int(v.dist.CensoredCount()),
			Invalid:      int(v.dist.InvalidCount()),
			Unanswered:   v.unanswered,
			CutOff:       v.cutOff,
			Unclassified: v.unknown,
			Min:          v.dist.Percentile(0),
			P50:          v.dist.Percentile(0.50),
			P90:          v.dist.Percentile(0.90),
			P95:          v.dist.Percentile(0.95),
			P99:          p99Of(v.dist),
			Max:          v.dist.Percentile(1),

			P999: p999Of(v.dist),

			P99WithoutClientWaits: v.served.Percentile(0.99),
			FailureCodes:          v.codes,
			ErrorSamples:          v.samples,
			Overload:              refusalOf(v.overload),
			Failure:               refusalOf(v.failure),
			BadResponse:           refusalOf(v.badResponse),
			ClientError:           v.clientError,
			Rejected:              refusalOf(v.rejected),

			Seconds:                  timelines[v.name].Seconds,
			OutsideTimeline:          timelines[v.name].OutsideTimeline,
			InvalidLag:               timelines[v.name].InvalidLag,
			TimedOut:                 timelines[v.name].TimedOut,
			TimedOutAfterWait:        timelines[v.name].TimedOutAfterWait,
			AnsweredEarly:            timelines[v.name].AnsweredEarly,
			TimedOutAfterWaitStopped: timelines[v.name].TimedOutAfterWaitStopped,
			UnsentTimedOut:           timelines[v.name].UnsentTimedOut,

			Aborted:           timelines[v.name].Aborted,
			NotSent:           timelines[v.name].NotSent,
			NotSentGenerator:  timelines[v.name].NotSentGenerator,
			NotSentStream:     timelines[v.name].NotSentStream,
			NotSentConnection: timelines[v.name].NotSentConnection,
			WarmupSent:        timelines[v.name].WarmupSent,
			WarmupFailed:      timelines[v.name].WarmupFailed,
			WarmupNotSent:     timelines[v.name].WarmupNotSent,
			RequestBytes:      timelines[v.name].RequestBytes,
			ResponseBytes:     timelines[v.name].ResponseBytes,
			Warmup:            warmupOf(v.warmup, warmupReplyMean, v.name),
			SilentFrom:        timelines[v.name].SilentFrom,
			SentRPS:           timelines[v.name].SentRPS,
			LastAnswerAt:      timelines[v.name].LastAnswerAt,
			Windows:           windowsOfView(windowViews[v.name]),
			OutsideWindows:    windowViews[v.name].outside,
		}
		if v.window > 0 {
			entry.RPS = float64(v.sent) / v.window.Seconds()
		}

		// The tail is the calls at or above the printed p99: the ones that set
		// it. Calls just above p99 without the waits are not all among them.
		if entry.P99.Defined {
			for c, w := range v.waited {
				if w != nil {
					tail[c] += int(w.CountAtOrAbove(entry.P99.Value))
				}
			}
		}

		report.Methods = append(report.Methods, entry)
	}

	report.GeneratorTailCalls = tail[0] + late
	report.ConnectionTailCalls = tail[1] + connection
	report.StreamTailCalls = tail[2] + stream

	if measured > 0 {
		bits := 8 / measured.Seconds()
		report.Traffic = &Traffic{
			SentBitsPerSecond:     float64(sentBytes) * bits,
			ReceivedBitsPerSecond: float64(receivedBytes) * bits,
		}
	}

	report.Scenarios = s.scenarioReports()

	return report
}

// warmupOf is a method's warm-up from its distribution's snapshot; nil when the
// distribution is missing or holds no observation. mean is the replies' mean
// by method name.
func warmupOf(dist *metrics.Snapshot, mean map[string]float64, name string) *WarmupReport {
	if dist == nil || dist.Count() == 0 {
		return nil
	}

	w := &WarmupReport{Calls: int(dist.Count()), P50: dist.Percentile(0.50)}
	if dist.Count() >= metrics.MinCount(0.99) {
		w.P99 = dist.Percentile(0.99)
	}
	if m, ok := mean[name]; ok {
		w.ResponseBytes = &m
	}

	return w
}

// sendingWindow is what rates divide by: from the end of warmup to the end of
// sending, or to now while sending goes on. The counters exclude warmup and
// the drain after sending sends nothing, so either in the window would report
// a rate lower than the one driven.
func (s *Stats) sendingWindow(elapsed time.Duration) time.Duration {
	window := elapsed
	if !s.sendingEndedAt.IsZero() {
		window = min(window, s.sendingEndedAt.Sub(s.startedAt))
	}

	return max(0, window-s.warmup)
}

// methodWindow is what a method's rate divides by: the run's sending window
// common, cut at the end of the method's own plan less the warm-up, so a short
// plan beside a long one is not shown at a fraction of its rate. A scenario
// step has no plan of its own and runs at its head's pace; a method Stats was
// given no plan for keeps common. Never negative. Callers hold Stats.mu.
func (s *Stats) methodWindow(method string, common time.Duration) time.Duration {
	stages := s.methodStages[method]
	if len(stages) == 0 {
		stages = s.methodStages[s.stepHeads[method]]
	}
	if len(stages) == 0 {
		return common
	}

	// A flow delay is represented by a leading, tick-free stage. It is
	// outside the method's active window, but remains part of the run clock.
	start := s.warmup
	if len(stages) > 1 && stages[0].StartRPS == 0 && stages[0].TargetRPS == 0 {
		start = max(start, stages[0].Duration)
	}
	return max(0, min(common-(start-s.warmup), planLength(stages)-start))
}

// p99Of is p99 of the observations, undefined while it would be the max.
func p99Of(dist *metrics.Snapshot) metrics.Quantile {
	if dist.Count() < metrics.MinCount(0.99) {
		return metrics.Quantile{}
	}

	return dist.Percentile(0.99)
}

// p999Of is p99.9 of the observations, undefined while it would be the max.
func p999Of(dist *metrics.Snapshot) metrics.Quantile {
	if dist.Count() < metrics.MinCount(0.999) {
		return metrics.Quantile{}
	}

	return dist.Percentile(0.999)
}

func refusalOf(dist *metrics.Snapshot) RefusalLatency {
	return RefusalLatency{
		Count: int(dist.Count()),
		P50:   dist.Percentile(0.50),
		P90:   dist.Percentile(0.90),
		P95:   dist.Percentile(0.95),
		P99:   dist.Percentile(0.99),
		Max:   dist.Percentile(1),
	}
}

func (s *Stats) elapsed() time.Duration {
	if s.startedAt.IsZero() {
		return 0
	}
	if s.endedAt.IsZero() {
		return time.Since(s.startedAt)
	}

	return s.endedAt.Sub(s.startedAt)
}

// countWaits adds a measured call to each cause it waited for. Callers hold mu.
func (s *Stats) countWaits(gen, conn, stream bool) {
	for i, w := range [3]bool{gen, conn, stream} {
		if w {
			s.waited[i]++
		}
	}
}

// StreamWaitFloor is the wait below which a call is not counted as having
// waited — for a stream, and for the generator and the connection alike. A hypothesis: a stream granted at once still takes a few
// microseconds between picking the connection and writing headers.
const StreamWaitFloor = time.Millisecond

// ClockStepRatio is how many clock steps fit in what the step measures: a
// wait counts from that many steps, and a step over 1/ClockStepRatio of a
// method's p50 makes the run invalid. Either way the measured value is off by
// at most 100/ClockStepRatio percent. The report and the docs say it in
// words: "four steps", "a quarter", "25%" (internal/cli/notes.go; README.md,
// docs/*/README.md, docs/*/quickstart.md).
const ClockStepRatio = 4

// WaitFloorFor is the floor on a clock of this step: StreamWaitFloor, or
// ClockStepRatio steps when that is more.
func WaitFloorFor(step time.Duration) time.Duration {
	return max(StreamWaitFloor, ClockStepRatio*step)
}

// SetWaitFloor replaces StreamWaitFloor for the calls recorded after it.
func (s *Stats) SetWaitFloor(floor time.Duration) {
	s.mu.Lock()
	s.floor = floor
	s.mu.Unlock()
}

// Histograms is each row's call latency and each scenario's iteration latency,
// warm-up excluded, in the JSON report's order: rows by name, scenarios as
// configured. The snapshots are taken outside the lock, as Report takes them.
func (s *Stats) Histograms() []metrics.Histogram {
	type source struct {
		kind metrics.Kind
		name string
		lat  *metrics.Latencies
	}

	s.mu.Lock()
	sources := make([]source, 0, len(s.byMethod)+len(s.scenarioOrder))
	for name, method := range s.byMethod {
		sources = append(sources, source{metrics.KindMethod, name, method.latency})
	}
	slices.SortFunc(sources, func(a, b source) int { return strings.Compare(a.name, b.name) })
	for _, name := range s.scenarioOrder {
		sources = append(sources, source{metrics.KindScenario, name, s.scenarios[name].latency})
	}
	s.mu.Unlock()

	out := make([]metrics.Histogram, len(sources))
	for i, src := range sources {
		out[i] = metrics.Histogram{Kind: src.kind, Name: src.name, Snapshot: src.lat.Snapshot()}
	}

	return out
}

// Histograms is Stats.Histograms: what Report's percentiles are computed
// from, to save and merge with another run's.
func (e *Engine) Histograms() []metrics.Histogram {
	return e.stats.Histograms()
}
