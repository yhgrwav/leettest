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
	"fmt"
	"time"
)

// The paired path is selected once, before the pool starts. Keep ordinary
// send/iterate/call unchanged: no optional evidence branch, larger result
// value, or metadata lookup is added to their per-call path. These paired
// counterparts use the same release, abort and scenario semantics, including
// dropping every unreported observation on fatal failure.

func (p *WorkerPool) runSampled(ctx context.Context, in <-chan Request, out chan<- sampledResult) error {
	if p.Sender == nil {
		return ErrNoSender
	}
	if p.MaxInFlight < 1 {
		return fmt.Errorf("%w: %d", ErrInvalidInFlightCap, p.MaxInFlight)
	}

	r := newPoolRun(ctx, p.MaxInFlight)
	defer r.close()

	return r.dispatchSampled(p, in, out)
}

func (r *poolRun) dispatchSampled(p *WorkerPool, in <-chan Request, out chan<- sampledResult) error {
	for {
		select {
		case <-r.sendCtx.Done():
			return r.finish(r.sendCtx.Err())
		case req, ok := <-in:
			if !ok {
				return r.finish(nil)
			}
			if err := r.launchSampled(p, req, out); err != nil {
				return r.finish(err)
			}
		}
	}
}

func (r *poolRun) launchSampled(p *WorkerPool, req Request, out chan<- sampledResult) error {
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
			p.iterateSampled(r, req, out)

			return
		}

		release := func() { p.release(r, req) }

		p.sendSampled(r, req, out, release)
	})

	return nil
}

func (p *WorkerPool) sendSampled(r *poolRun, req Request, out chan<- sampledResult, release func()) {
	pair, ok := p.callSampled(r, req, release)
	if !ok {
		return
	}
	result := &pair.Result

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
	case out <- pair:
	case <-r.failed:
	}
}

func (p *WorkerPool) iterateSampled(r *poolRun, first Request, out chan<- sampledResult) {
	sc := first.scenario
	results := make([]sampledResult, 0, len(sc.Next)+2)
	req := first

	// What the steps extracted, of this iteration alone: no slice when the
	// scenario extracts nothing.
	var vals []string
	if sc.Values > 0 {
		vals = make([]string, sc.Values)
	}

	var end Result

	for k := 0; ; k++ {
		pair, ok := p.callSampled(r, req, nil)
		if !ok {
			p.release(r, req)

			return
		}
		step := &pair.Result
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
		results = append(results, pair)

		if step.Category != CategorySuccess || k == len(sc.Next) {
			end = iterationResult(first, results[0].Result, pair.Result, k)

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

	results = append(results, sampledResult{Result: end})
	for i := range results {
		select {
		case out <- results[i]:
		case <-r.failed:
			return
		}
	}
}

func (p *WorkerPool) callSampled(r *poolRun, req Request, release func()) (sampledResult, bool) {
	sendCtx, capture := withSlowCallCapture(r.sendCtx)
	begunAt := time.Now()

	outcome, err := p.Sender.Send(sendCtx, req)
	wire := capture.take()
	if release != nil {
		release()
	}

	if err != nil {
		at, aborted := r.aborted()
		if !aborted {
			if r.sendCtx.Err() == nil {
				r.fail(err)
			}
			return sampledResult{}, false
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
		wire = SlowCallWire{}
		outcome = Outcome{Category: CategoryAborted, Err: err, SentAt: begunAt, DoneAt: at, Link: outcome.Link}
	}

	if outcome.SentAt.IsZero() {
		outcome.SentAt = begunAt
	}
	if outcome.DoneAt.IsZero() {
		outcome.DoneAt = time.Now()
	}

	return sampledResult{Result: Result{
		Method:      req.Method,
		ScheduledAt: req.ScheduledAt,
		BegunAt:     begunAt,
		Deadline:    req.Deadline,
		Outcome:     outcome,
	}, Wire: wire}, true
}
