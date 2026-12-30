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
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

var (
	ErrNoSender            = errors.New("worker pool has no sender")
	ErrInvalidInFlightCap  = errors.New("in-flight cap must be positive")
	ErrInFlightCapExceeded = errors.New("in-flight cap exceeded")
)

// InFlightCapError is how a run ended on the in-flight cap: the calls in
// flight are cut off at At, as in an abort, and recorded rather than lost.
type InFlightCapError struct {
	Cap int
	At  time.Time
	// OverDeadline is the calls that were holding a slot when the cap was hit
	// and whose deadline had already passed. It is what puts the hit on the
	// generator, so it counts every such call, whatever it came back as: a
	// call resolved by its own deadline held its slot exactly as long as one
	// the cap cut off. Filled in once every call has returned.
	OverDeadline int
}

func (e *InFlightCapError) Error() string {
	return fmt.Sprintf("%v: %d", ErrInFlightCapExceeded, e.Cap)
}

func (e *InFlightCapError) Unwrap() error { return ErrInFlightCapExceeded }

type Result struct {
	Method      string
	ScheduledAt time.Time
	BegunAt     time.Time
	// Deadline is the instant this call was to be abandoned at, carried over
	// from the request. A call that hit it is known only to have lasted at
	// least this long, and the bound comes from here rather than from DoneAt:
	// past the deadline nobody was listening, so a later DoneAt would claim
	// more than was observed. Zero when the call had no deadline.
	Deadline time.Time
	// IterationTick is the tick of the scenario iteration this result belongs
	// to, on the result of each of its steps and on the iteration's own; zero
	// for a plain call. Warm-up is decided by it when set.
	IterationTick time.Time
	// Iteration marks the result of a whole scenario iteration, filed under
	// the scenario's name in its own entry and never as a call. ScheduledAt is
	// the tick; SentAt, Deadline, DoneAt and the category are the ending step's.
	Iteration bool
	// IterationStep is the index of the step an iteration ended at, 0 for
	// step 1: the one that failed, was aborted, or the last on success. An
	// abort between steps names the step that was not launched.
	IterationStep int
	Outcome
}

// CensorThreshold reports the latency below which an abandoned call is known
// not to have finished.
func (r Result) CensorThreshold() time.Duration {
	if r.Deadline.IsZero() {
		return r.Latency()
	}

	threshold := r.Deadline.Sub(r.ScheduledAt)
	// An aborted call was watched only until the abort, which may come well
	// before its deadline.
	if r.Category == CategoryAborted {
		threshold = max(0, min(threshold, r.Latency()))
	}

	return threshold
}

// earlyAnswerPercent is how far into a call's budget, in percent, a
// DEADLINE_EXCEEDED from the target must arrive to be its copy of our deadline
// and not its own answer. The one definition of the line: grpcsender's
// expiredCopy classifies the outcome's Heard by the same EarlyAnswer.
const earlyAnswerPercent = 90

// EarlyAnswer reports whether doneAt arrived before earlyAnswerPercent of the
// budget the call went out with (sentAt..deadline): the target's own answer,
// not a copy of our deadline. Zero sentAt or deadline: false.
func EarlyAnswer(sentAt, deadline, doneAt time.Time) bool {
	if sentAt.IsZero() || deadline.IsZero() {
		return false
	}

	budget := deadline.Sub(sentAt)

	return doneAt.Before(sentAt.Add(budget * earlyAnswerPercent / 100))
}

// answeredEarly reports whether a timeout is the target's own answer, given
// well before our deadline, rather than a call we stopped watching: a status
// the target sent, arriving before earlyAnswerPercent of the budget the call
// went out with. Such a call has a latency, not a bound. A timeout with no
// status, with no deadline or with no send time is never early.
func (r Result) answeredEarly() bool {
	return r.Category == CategoryTimeout && r.CodeFromTarget && EarlyAnswer(r.SentAt, r.Deadline, r.DoneAt)
}

func (r Result) Latency() time.Duration {
	return r.DoneAt.Sub(r.ScheduledAt)
}

func (r Result) QueueTime() time.Duration {
	return r.BegunAt.Sub(r.ScheduledAt)
}

func (r Result) TransportWait() time.Duration {
	return r.SentAt.Sub(r.BegunAt)
}

func (r Result) ServiceTime() time.Duration {
	return r.DoneAt.Sub(r.SentAt)
}

type WorkerPool struct {
	Sender      Sender
	MaxInFlight int

	inFlight atomic.Int64
}

func NewWorkerPool(sender Sender, maxInFlight int) *WorkerPool {
	return &WorkerPool{
		Sender:      sender,
		MaxInFlight: maxInFlight,
	}
}

func (p *WorkerPool) inFlightCount() int {
	return int(p.inFlight.Load())
}

// Run sends every request from in until it closes, the context is cancelled
// or a send fails fatally. Cancelling ctx aborts the calls in flight, and each
// is still delivered to out as CategoryAborted: the caller must keep reading
// out until Run returns, or Run will not return.
func (p *WorkerPool) Run(ctx context.Context, in <-chan Request, out chan<- Result) error {
	if p.Sender == nil {
		return ErrNoSender
	}
	if p.MaxInFlight < 1 {
		return fmt.Errorf("%w: %d", ErrInvalidInFlightCap, p.MaxInFlight)
	}

	r := newPoolRun(ctx, p.MaxInFlight)
	defer r.close()

	return r.dispatch(p, in, out)
}

// poolRun tracks the state of a single Run call: the context sends are made
// under, the in-flight slots, and the first fatal error seen by any worker.
type poolRun struct {
	parent  context.Context
	sendCtx context.Context
	abort   context.CancelFunc
	// stopWatch detaches the watcher that records the abort moment.
	stopWatch func() bool
	slots     chan struct{}

	// overDeadline counts the slots held past their deadline at the cap.
	overDeadline atomic.Int64

	// abortedAt is the one moment the caller aborted the run, stored before
	// sendCtx is cancelled, so every call that sees the cancellation finds it.
	// Taking time.Now() in each goroutine instead would add however long the
	// cancellation took to reach it.
	abortedAt atomic.Pointer[time.Time]

	wg sync.WaitGroup

	mu       sync.Mutex
	fatalErr error
	failed   chan struct{}
}

func newPoolRun(ctx context.Context, maxInFlight int) *poolRun {
	sendCtx, abort := context.WithCancel(context.WithoutCancel(ctx))

	r := &poolRun{
		parent:  ctx,
		sendCtx: sendCtx,
		abort:   abort,
		slots:   make(chan struct{}, maxInFlight),
		failed:  make(chan struct{}),
	}
	r.stopWatch = context.AfterFunc(ctx, r.abortByCaller)

	return r
}

func (r *poolRun) abortByCaller() {
	now := time.Now()
	// A cap hit may have cut the calls off first: the moment stays its.
	r.abortedAt.CompareAndSwap(nil, &now)
	r.abort()
}

func (r *poolRun) close() {
	r.stopWatch()
	r.abort()
}

// aborted reports the moment the caller aborted the run, if it did.
func (r *poolRun) aborted() (time.Time, bool) {
	at := r.abortedAt.Load()
	if at == nil {
		return time.Time{}, false
	}

	return *at, true
}

// fail records err as the run's outcome unless one was already recorded, and
// stops every in-flight and future send.
func (r *poolRun) fail(err error) {
	r.mu.Lock()
	if r.fatalErr == nil {
		r.fatalErr = err
		close(r.failed)
	}
	r.mu.Unlock()

	r.abort()
}

func (r *poolRun) finish(err error) error {
	if capErr := (*InFlightCapError)(nil); errors.As(err, &capErr) {
		// Not a failure: the results of the calls cut off still reach out.
		// Once they have, every slot that was held is accounted for.
		r.wg.Wait()
		capErr.OverDeadline = int(r.overDeadline.Load())

		return err
	}
	if err != nil && r.parent.Err() == nil {
		r.fail(err)
	}
	r.wg.Wait()

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.fatalErr != nil {
		return r.fatalErr
	}
	if abortErr := r.parent.Err(); abortErr != nil {
		return abortErr
	}
	if err != nil {
		return err
	}

	// A send may have swallowed its own error as a side effect of this same
	// cancellation; make sure the cancellation still surfaces here.
	return r.sendCtx.Err()
}

func (r *poolRun) dispatch(p *WorkerPool, in <-chan Request, out chan<- Result) error {
	for {
		select {
		case <-r.sendCtx.Done():
			return r.finish(r.sendCtx.Err())
		case req, ok := <-in:
			if !ok {
				return r.finish(nil)
			}
			if err := r.launch(p, req, out); err != nil {
				return r.finish(err)
			}
		}
	}
}

func (r *poolRun) launch(p *WorkerPool, req Request, out chan<- Result) error {
	if err := r.sendCtx.Err(); err != nil {
		return err
	}

	select {
	case r.slots <- struct{}{}:
	default:
		// Cut the calls in flight off at this moment, as an abort does: each
		// is recorded as lasting until now instead of being dropped.
		now := time.Now()
		r.abortedAt.CompareAndSwap(nil, &now)
		r.abort()

		return &InFlightCapError{Cap: cap(r.slots), At: *r.abortedAt.Load()}
	}

	p.inFlight.Add(1)

	r.wg.Go(func() {
		if req.scenario != nil && len(req.scenario.Next) > 0 {
			p.iterate(r, req, out)

			return
		}

		release := func() { p.release(r, req) }

		p.send(r, req, out, release)
	})

	return nil
}

// release gives a slot back; held is the request that was holding it.
func (p *WorkerPool) release(r *poolRun, held Request) {
	// The slot first: a reader that sees inFlight at 0 (a test, a progress line) must find the slot free.
	<-r.slots
	p.inFlight.Add(-1)
	// Held means the slot was still taken, not that Send had not
	// returned: the cap sees slots, so a call that left Send before
	// the hit but gave its slot back at or after it did hold one.
	r.countIfHeldPastDeadline(held, time.Now())
}

// countIfHeldPastDeadline records a slot that was still held when the cap was
// hit, past this call's deadline. releasedAt is when the slot went back.
func (r *poolRun) countIfHeldPastDeadline(req Request, releasedAt time.Time) {
	at := r.abortedAt.Load()
	if at == nil || req.Deadline.IsZero() {
		return
	}
	if releasedAt.Before(*at) || !req.Deadline.Before(*at) {
		return
	}

	r.overDeadline.Add(1)
}

// send delivers one request and releases its in-flight slot as soon as Send
// returns, before the result is handed to out, so a slow result consumer
// never holds a slot open.
func (p *WorkerPool) send(r *poolRun, req Request, out chan<- Result, release func()) {
	result, ok := p.call(r, req, release)
	if !ok {
		return
	}

	// A repeated plain call carries its call here (it has no steps): the
	// report row is its key, set after Send as iterate sets a step's. The
	// sender saw the real method; a call whose key is its method carries nil.
	if req.scenario != nil {
		result.Method = req.scenario.rowKey()

		if put := req.scenario.Put; put != nil {
			// A flow call keeps its reply for the pool and for nothing else.
			if result.Category == CategorySuccess {
				if err := put(result.Response); err != nil {
					// The target answered and the client could not use the answer.
					result.Category, result.Err = CategoryBadResponse, err
				}
			}

			result.Response = nil
		}
	}

	// Delivered after an abort too: the collector reads until the pool has
	// returned. Only a fatal failure, after which nobody may read, drops it.
	select {
	case out <- result:
	case <-r.failed:
	}
}

// iterate runs a scenario iteration: step 1 is first, the steps after it follow
// one at a time, each when the one before ended in success and scheduled at
// that step's end. The iteration holds one slot from its start to its end, and
// its results go to out only after the slot is back, so a slow collector never
// delays a step. A fatal failure anywhere drops the whole iteration.
func (p *WorkerPool) iterate(r *poolRun, first Request, out chan<- Result) {
	sc := first.scenario
	results := make([]Result, 0, len(sc.Next)+2)
	req := first

	// What the steps extracted, of this iteration alone: no slice when the
	// scenario extracts nothing.
	var vals []string
	if sc.Values > 0 {
		vals = make([]string, sc.Values)
	}

	var end Result

	for k := 0; ; k++ {
		step, ok := p.call(r, req, nil)
		if !ok {
			p.release(r, req)

			return
		}
		// The sender saw the RPC method; the report row is the call's or step's key.
		step.Method = sc.keyAt(k)
		step.IterationTick = first.ScheduledAt

		if extract := sc.extractOf(k); extract != nil && step.Category == CategorySuccess {
			if err := extract(step.Response, vals); err != nil {
				// The target answered and the client could not use the answer.
				step.Category, step.Err = CategoryBadResponse, err
			}
		}
		// No reply body goes on to the collector: the next body is the only place it went.
		step.Response = nil
		results = append(results, step)

		if step.Category != CategorySuccess || k == len(sc.Next) {
			end = iterationResult(first, results[0], step, k)

			break
		}

		if r.sendCtx.Err() != nil {
			// Aborted between two steps: the iteration is censored at the abort
			// moment, and no step is in flight to carry a deadline.
			at, aborted := r.aborted()
			if !aborted {
				p.release(r, req)

				return
			}
			end = Result{
				Method: sc.Scenario, ScheduledAt: first.ScheduledAt, BegunAt: results[0].BegunAt,
				IterationTick: first.ScheduledAt, Iteration: true, IterationStep: k + 1,
				Outcome: Outcome{
					Category: CategoryAborted, Err: r.sendCtx.Err(),
					SentAt: results[0].SentAt, DoneAt: laterOf(at, step.DoneAt),
				},
			}

			break
		}

		next := sc.Next[k]
		req = Request{Method: next.Method, Payload: next.Payload, ScheduledAt: step.DoneAt}
		if k < len(first.StepRows) && len(next.Payloads) > 0 {
			// The row was taken when the iteration was handed out, by its own
			// number: the worker keeps no position.
			req.Payload = next.Payloads[first.StepRows[k]]
		}
		if next.Build != nil {
			// The body is built here, in the worker, with the seq of the iteration:
			// its cost is step start lag, and the seq is the one of step 1.
			req.Payload = next.Build(first.Seq, vals)
		}
		req.KeepResponse = next.Extract != nil
		if next.Timeout > 0 {
			req.Deadline = req.ScheduledAt.Add(next.Timeout)
		}
	}

	p.release(r, req)

	results = append(results, end)
	for i := range results {
		select {
		case out <- results[i]:
		case <-r.failed:
			return
		}
	}
}

// iterationResult is the result of an iteration that ended at step index k with
// last, the result of the step that ended it: the tick as its schedule, and the
// send, deadline, end and outcome of that step. The send is the last step's, so
// the early-answer rule budgets from the step that ended the iteration, not from
// step 1.
func iterationResult(first Request, one, last Result, k int) Result {
	return Result{
		Method:        first.scenario.Scenario,
		ScheduledAt:   first.ScheduledAt,
		BegunAt:       one.BegunAt,
		Deadline:      last.Deadline,
		IterationTick: first.ScheduledAt,
		Iteration:     true,
		IterationStep: k,
		Outcome: Outcome{
			Category: last.Category, Err: last.Err, SentAt: last.SentAt, DoneAt: last.DoneAt,
			NotSent: last.NotSent, NotSentOn: last.NotSentOn,
			Code: last.Code, CodeFromTarget: last.CodeFromTarget,
		},
	}
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}

	return a
}

// call sends req and returns its result, or false when the call is lost to a
// fatal failure. release, when set, gives the slot back as soon as Send returns.
func (p *WorkerPool) call(r *poolRun, req Request, release func()) (Result, bool) {
	begunAt := time.Now()

	outcome, err := p.Sender.Send(r.sendCtx, req)
	if release != nil {
		release()
	}

	if err != nil {
		at, aborted := r.aborted()
		if !aborted {
			if r.sendCtx.Err() == nil {
				r.fail(err)
			}
			return Result{}, false
		}

		// The caller aborted the run: the call is not lost, it is known to
		// have lasted until the abort.
		// A request launched in the instant between the abort moment and the
		// cancellation would otherwise end before it began.
		if at.Before(begunAt) {
			at = begunAt
		}
		// The connection the sender had picked stays: an abort ends every call in
		// flight at once, and without it all of them would be the first
		// connection's.
		outcome = Outcome{Category: CategoryAborted, Err: err, SentAt: begunAt, DoneAt: at, Link: outcome.Link}
	}

	if outcome.SentAt.IsZero() {
		outcome.SentAt = begunAt
	}
	if outcome.DoneAt.IsZero() {
		outcome.DoneAt = time.Now()
	}

	return Result{
		Method:      req.Method,
		ScheduledAt: req.ScheduledAt,
		BegunAt:     begunAt,
		Deadline:    req.Deadline,
		Outcome:     outcome,
	}, true
}
