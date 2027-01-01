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

package grpcsender

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type openServerStream func(context.Context, func(error)) (grpc.ClientStream, error)

var errDurationLimit = errors.New("stream duration limit reached")

// A status already observed by grpc-go takes precedence over a local stop. Do not fetch
// an extra body to discover a possible status beyond the user's message limit.
type streamStatus struct {
	mu    sync.Mutex
	known bool
	err   error
}

func (s *streamStatus) get() (bool, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.known, s.err }
func (s *streamStatus) set(err error)      { s.mu.Lock(); s.err, s.known = err, true; s.mu.Unlock() }

func exchangeStream(parent context.Context, req engine.Request, opts engine.StreamOptions, call *callStats, observer engine.StreamObserver, draining func() bool, open openServerStream) engine.Outcome {
	headCtx := context.WithValue(parent, callKey{}, call)
	if !req.Deadline.IsZero() {
		var cancelDeadline context.CancelFunc
		headCtx, cancelDeadline = context.WithDeadline(headCtx, req.Deadline)
		defer cancelDeadline()
	}
	// max_duration is a local observation limit, not a deadline advertised to the target.
	wireCtx, cancel := context.WithCancelCause(headCtx)
	defer cancel(nil)
	until := req.ScheduledAt.Add(opts.MaxDuration)
	sample := streamSample{row: req.ReportRow(), tick: req.ScheduledAt, deadline: req.Deadline, stall: opts.StallTimeout, observer: observer}
	if time.Until(until) <= 0 && (req.Deadline.IsZero() || !req.Deadline.Before(until)) {
		return stoppedStream(&sample, call, until, engine.StreamMaxDuration)
	}
	if !req.Deadline.IsZero() && time.Until(req.Deadline) <= 0 {
		return stoppedStream(&sample, call, req.Deadline, engine.StreamDeadline)
	}
	timer := time.AfterFunc(time.Until(until), func() { cancel(errDurationLimit) })
	defer timer.Stop()

	terminal := &streamStatus{}
	call.times.invokedAt = time.Now()
	receivedEOF := false
	stream, err := open(wireCtx, func(err error) {
		if wireCtx.Err() == nil {
			terminal.set(err)
		}
	})
	if err == nil {
		at := call.read().headerAt
		if at.IsZero() {
			at = time.Now()
		}
		sample.open(at)
		payload := req.Payload
		err = stream.SendMsg(&payload)
		if err == nil {
			err = stream.CloseSend()
		}
		// SendMsg can return EOF for a refused call: only RecvMsg provides the final server status.
		if err == nil || errors.Is(err, io.EOF) {
			for {
				err = stream.RecvMsg(&call.reply)
				if err != nil {
					receivedEOF = errors.Is(err, io.EOF)
					break
				}
				sample.message(time.Now(), uint64(call.reply.size)) //nolint:gosec // size comes from len(decoded bytes)
				if opts.MaxMessages > 0 && sample.Messages >= opts.MaxMessages {
					if ok, received := terminal.get(); ok {
						return observedStream(&sample, call, received)
					}
					return stoppedStream(&sample, call, time.Now(), engine.StreamMaxMessages)
				}
				if wireCtx.Err() != nil {
					err = wireCtx.Err()
					break
				}
			}
		}
	}

	if call.reply.over {
		return observedStream(&sample, call, err)
	}
	if receivedEOF {
		// grpc-go can surface an unqualified EOF after a transparent retry without a final
		// trailer. In that case even OnFinish(nil) has no target status to stand for.
		if t := call.read(); t.retried && !t.answered {
			return observedStream(&sample, call, io.EOF)
		}
		return observedStream(&sample, call, nil)
	}
	if ok, received := terminal.get(); ok {
		return observedStream(&sample, call, received)
	}
	// A definitive non-cancellation status was read from the peer, even if a local
	// cancellation became visible at the same instant.
	if code := status.Code(err); call.read().answered && code != codes.Canceled && code != codes.DeadlineExceeded {
		return observedStream(&sample, call, err)
	}
	switch {
	case errors.Is(context.Cause(wireCtx), errDurationLimit):
		return stoppedStream(&sample, call, until, engine.StreamMaxDuration)
	case errors.Is(wireCtx.Err(), context.Canceled):
		end := engine.StreamAborted
		if draining != nil && draining() {
			end = engine.StreamUnfinished
		}
		return stoppedStream(&sample, call, time.Now(), end)
	case errors.Is(wireCtx.Err(), context.DeadlineExceeded):
		return stoppedStream(&sample, call, time.Now(), engine.StreamDeadline)
	}
	return observedStream(&sample, call, err)
}

func streamFacts(s *streamSample, c *callStats, at time.Time, category engine.Category) engine.Outcome {
	times := c.read()
	sent, _, notSent := timestamps(times, category)
	if sent.IsZero() && times.headerAt.IsZero() && s.OpenedAt.IsZero() {
		notSent = true
	}
	return engine.Outcome{Stream: &s.StreamOutcome, SentAt: sent, DoneAt: at, NotSent: notSent,
		StreamWait: times.streamWait(), ConnWait: times.connWait, RawBytes: times.rawBytes, WireBytes: times.wireBytes,
		Category: category, Heard: times.heard || times.answered || s.Messages > 0}
}

func stoppedStream(s *streamSample, c *callStats, at time.Time, end engine.StreamEnd) engine.Outcome {
	s.finish(at, end)
	if end == engine.StreamDeadline {
		out := streamFacts(s, c, at, engine.CategoryTimeout)
		out.Code, out.Err = codes.DeadlineExceeded.String(), context.DeadlineExceeded
		return out
	}
	return streamFacts(s, c, at, engine.CategoryAborted)
}

func observedStream(s *streamSample, c *callStats, err error) engine.Outcome {
	times := c.read()
	at := times.doneAt
	if at.IsZero() {
		at = time.Now()
	}
	end := engine.StreamError
	if err == nil {
		end = engine.StreamEOF
	}
	category := categorize(err, times.answered, !times.sentAt.IsZero())
	code := status.Code(err)
	fromTarget := (times.answered && !refusedReply(err, times.answered)) || refusedStream(err)
	if c.reply.over {
		err, category, code, fromTarget = ErrResponseTooLarge, engine.CategoryBadResponse, codes.ResourceExhausted, false
		end = engine.StreamError
	}
	if echoOfOurDeadline(code, times, s.deadline) {
		category, fromTarget, end = engine.CategoryTimeout, false, engine.StreamDeadline
	}
	s.finish(at, end)
	s.UnexpectedBreak = category == engine.CategoryCutOff
	out := streamFacts(s, c, at, category)
	out.Code, out.CodeFromTarget, out.Err = code.String(), fromTarget, err
	out.Heard = times.heard || s.Messages > 0 || c.reply.over || refusedStream(err) || times.refusedBefore || (times.answered && !expiredCopy(code, times, s.deadline) && !echoOfOurDeadline(code, times, s.deadline))
	return out
}
