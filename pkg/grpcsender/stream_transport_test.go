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
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/yhgrwav/leettest/pkg/engine"
)

type scriptedServerStream struct {
	grpc.ClientStream
	ctx             context.Context
	bodies          []int
	terminal        error
	waits           bool
	calls, received int
	finish          func(error)
}

func (s *scriptedServerStream) SendMsg(any) error { s.calls++; return nil }
func (s *scriptedServerStream) CloseSend() error  { return nil }
func (s *scriptedServerStream) RecvMsg(dst any) error {
	if s.received < len(s.bodies) {
		dst.(*reply).size = s.bodies[s.received]
		s.received++
		return nil
	}
	if s.waits {
		<-s.ctx.Done()
		return status.FromContextError(s.ctx.Err()).Err()
	}
	if s.terminal != nil {
		s.finish(s.terminal)
		return s.terminal
	}
	s.finish(nil)
	return io.EOF
}

type finalWithBody struct {
	*scriptedServerStream
	body func(any) error
}

func (s finalWithBody) RecvMsg(dst any) error { return s.body(dst) }

// Ground: contract - a status already observed by the transport takes precedence over the local message cap.
func TestServerStreamExchangeKnownStatusAtMessageLimit(t *testing.T) {
	tick := time.Now()
	call := &callStats{times: callTimes{sentAt: tick}}
	out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: tick},
		engine.StreamOptions{MaxDuration: time.Hour, MaxMessages: 1}, call, nil, nil,
		func(ctx context.Context, finish func(error)) (grpc.ClientStream, error) {
			base := &scriptedServerStream{ctx: ctx}
			return finalWithBody{base, func(dst any) error {
				dst.(*reply).size = 3
				call.times.answered = true
				finish(status.Error(codes.NotFound, "absent"))
				return nil
			}}, nil
		})
	if out.Stream == nil || out.Stream.End != engine.StreamError || out.Stream.Messages != 1 || !out.CodeFromTarget || out.Code != "NotFound" {
		t.Fatalf("already observed final status was replaced: %+v", out)
	}
}

// Ground: contract - a rejected body is neither a received message nor a transport error from the target.
func TestServerStreamExchangeRefusedBodyAfterOneMessage(t *testing.T) {
	tick := time.Now()
	call := &callStats{times: callTimes{sentAt: tick}}
	reads := 0
	out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: tick},
		engine.StreamOptions{MaxDuration: time.Hour}, call, nil, nil,
		func(ctx context.Context, _ func(error)) (grpc.ClientStream, error) {
			return finalWithBody{&scriptedServerStream{ctx: ctx}, func(dst any) error {
				reads++
				r := dst.(*reply)
				r.size = 4
				if reads == 1 {
					return nil
				}
				r.over = true
				return ErrResponseTooLarge
			}}, nil
		})
	if out.Stream == nil || out.Stream.Messages != 1 || out.Stream.Bytes != 4 || out.Category != engine.CategoryBadResponse || out.CodeFromTarget {
		t.Fatalf("rejected body: %+v stream: %+v", out, out.Stream)
	}
}

// Ground: contract - exactly one terminal reason; an OK status is observed only at a natural end.
func TestServerStreamExchangeRecognizesTerminalReason(t *testing.T) {
	for _, tc := range []struct {
		name         string
		bodies       []int
		term         error
		limit        uint64
		want         engine.StreamEnd
		category     engine.Category
		count, bytes uint64
	}{
		{"empty EOF", nil, nil, 0, engine.StreamEOF, engine.CategorySuccess, 0, 0},
		{"two messages", []int{0, 7}, nil, 0, engine.StreamEOF, engine.CategorySuccess, 2, 7},
		{"remote error before data", nil, status.Error(codes.NotFound, "absent"), 0, engine.StreamError, engine.CategoryClientFault, 0, 0},
		{"remote error after message", []int{4}, status.Error(codes.Internal, "nope"), 0, engine.StreamError, engine.CategoryServerFault, 1, 4},
		{"limit on an active stream", []int{12, 14}, nil, 1, engine.StreamMaxMessages, engine.CategoryAborted, 1, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			start := time.Now()
			call := &callStats{}
			stream := &scriptedServerStream{bodies: tc.bodies, terminal: tc.term}
			open := func(ctx context.Context, finish func(error)) (grpc.ClientStream, error) {
				stream.ctx = ctx
				stream.finish = func(err error) {
					call.mu.Lock()
					call.times.answered = true
					call.times.answeredAt = time.Now()
					call.mu.Unlock()
					finish(err)
				}
				call.times.sentAt = start
				return stream, nil
			}
			out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: start, Deadline: start.Add(time.Minute)},
				engine.StreamOptions{MaxDuration: 30 * time.Second, MaxMessages: tc.limit}, call, nil, nil, open)
			if out.Stream == nil {
				t.Fatal("missing stream observation")
			}
			s := out.Stream
			if s.End != tc.want || out.Category != tc.category || s.Messages != tc.count || s.Bytes != tc.bytes || s.FirstAt.IsZero() != (tc.count == 0) || stream.calls != 1 {
				t.Errorf("outcome: %+v stream: %+v sends: %d", out, s, stream.calls)
			}
			if tc.want == engine.StreamMaxMessages && (out.Code != "" || out.CodeFromTarget) {
				t.Errorf("client stop claimed transport status %s", out.Code)
			}
		})
	}
}

// Ground: contract - cancelling an active run and forcing its drain closed are different censored outcomes.
func TestServerStreamExchangeCancelled(t *testing.T) {
	for _, tc := range []struct {
		name     string
		draining bool
		want     engine.StreamEnd
	}{
		{"manual abort", false, engine.StreamAborted}, {"forced end of drain", true, engine.StreamUnfinished},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			start := time.Now()
			call := &callStats{times: callTimes{sentAt: start}}
			out := exchangeStream(ctx, engine.Request{Method: "test/Watch", ScheduledAt: start, Deadline: start.Add(time.Minute)},
				engine.StreamOptions{MaxDuration: 30 * time.Second}, call, nil, func() bool { return tc.draining }, func(ctx context.Context, fn func(error)) (grpc.ClientStream, error) {
					cancel()
					return &scriptedServerStream{ctx: ctx, waits: true, finish: fn}, nil
				})
			if out.Stream == nil || out.Stream.End != tc.want || out.Category != engine.CategoryAborted || out.CodeFromTarget || out.Code != "" {
				t.Fatalf("cancelled open RPC: %+v stream: %+v", out, out.Stream)
			}
		})
	}
}

// Ground: boundary - late scheduling cannot grant a new duration budget or turn a local cap into a failed deadline.
func TestServerStreamExchangeLimitsUseScheduledTick(t *testing.T) {
	tick := time.Now().Add(-time.Hour)
	for _, tc := range []struct {
		name          string
		max, deadline time.Duration
		end           engine.StreamEnd
		category      engine.Category
	}{
		{"duration expires first", time.Second, 2 * time.Second, engine.StreamMaxDuration, engine.CategoryAborted},
		{"deadline expires first", 2 * time.Second, time.Second, engine.StreamDeadline, engine.CategoryTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: tick, Deadline: tick.Add(tc.deadline)},
				engine.StreamOptions{MaxDuration: tc.max}, &callStats{}, nil, nil, func(context.Context, func(error)) (grpc.ClientStream, error) {
					t.Fatal("late call opened a stream")
					return nil, nil
				})
			if out.Stream == nil || out.Stream.End != tc.end || !out.NotSent || out.Category != tc.category || out.CodeFromTarget {
				t.Fatalf("outcome=%+v", out)
			}
		})
	}
}

// Ground: contract - max_duration bounds a silent read; stall is reported, not used as a second cancellation.
func TestServerStreamExchangeSilentRead(t *testing.T) {
	tick := time.Now()
	out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: tick, Deadline: tick.Add(time.Minute)},
		engine.StreamOptions{MaxDuration: 100 * time.Millisecond, StallTimeout: time.Millisecond}, &callStats{}, nil, nil,
		func(ctx context.Context, fn func(error)) (grpc.ClientStream, error) {
			return &scriptedServerStream{ctx: ctx, waits: true, finish: fn}, nil
		})
	if out.Stream == nil || out.Stream.End != engine.StreamMaxDuration || !out.Stream.Stalled || !out.Stream.FirstAt.IsZero() || out.CodeFromTarget || out.Code != "" {
		t.Fatalf("silent stream: %+v", out.Stream)
	}
}

// Ground: hot path - a unary-only run does not go through the streaming dispatcher.
func TestUnaryOnlyKeepsOriginalSender(t *testing.T) {
	s := New(Options{})
	if got := s.WithServerStreams([]engine.Call{{Method: "a/Get"}}); got != s {
		t.Fatalf("unary wrapped by %T", got)
	}
	mixed := s.WithServerStreams([]engine.Call{{Method: "a/Watch", Stream: &engine.StreamOptions{MaxMessages: 1}},
		{Method: "a/Watch", Stream: &engine.StreamOptions{MaxMessages: 2}}})
	w, ok := mixed.(*streamSender)
	if !ok || w.byRow["a/Watch"].MaxMessages != 1 || w.byRow["a/Watch (call 2)"].MaxMessages != 2 {
		t.Fatal("limits of repeated calls were mixed")
	}
}

// Ground: compatibility - a caller's wrapper must not be silently replaced
// by a promoted selection method for a mixed or streaming run.
func TestStreamTransportRejectsImplicitWrappedSender(t *testing.T) {
	s := New(Options{})
	wrapper := &lateSender{Sender: s}
	call := engine.Call{Method: "test/Watch", Stream: &engine.StreamOptions{MaxDuration: time.Second}, Timeout: 2 * time.Second,
		Stages: []engine.Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
	unary := engine.Call{Method: "test/Get", Timeout: 2 * time.Second, Stages: call.Stages}
	for _, calls := range [][]engine.Call{{call}, {unary, call}} {
		if _, err := engine.New(engine.Options{Calls: calls, Sender: wrapper, MaxInFlight: 8}); !errors.Is(err, ErrWrappedStreamSender) {
			t.Fatalf("promoted selector did not reject the wrapped sender: %v", err)
		}
	}
}

// Ground: contract - selecting a native sender directly (including a native
// stream sender selected explicitly) is supported; an embedded selector is not.
func TestStreamTransportSelectsNativeSender(t *testing.T) {
	s := New(Options{})
	call := engine.Call{Method: "test/Watch", Stream: &engine.StreamOptions{MaxDuration: time.Second}, Timeout: 2 * time.Second,
		Stages: []engine.Stage{{TargetRPS: 1, Duration: time.Millisecond}}}
	calls := []engine.Call{call}
	for _, sender := range []engine.Sender{s, s.WithServerStreams(calls)} {
		if _, err := engine.New(engine.Options{Calls: calls, Sender: sender, MaxInFlight: 8}); err != nil {
			t.Fatal(err)
		}
	}
	type wrappedStream struct{ *streamSender }
	chosen, ok := s.WithServerStreams(calls).(*streamSender)
	if !ok {
		t.Fatal("native stream selection failed")
	}
	if _, err := engine.New(engine.Options{Calls: calls, Sender: &wrappedStream{chosen}, MaxInFlight: 8}); !errors.Is(err, ErrWrappedStreamSender) {
		t.Fatalf("promoted selector did not reject the wrapped stream sender: %v", err)
	}
}

// Ground: contract - EOF denotes success only on a natural read; a lost final status is not OK.
func TestServerStreamExchangeEOFNeedsACompletedRead(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		openEOF, retried, answered bool
		want                       engine.Category
	}{
		{"failed to open", true, false, false, engine.CategoryClientError},
		{"lost status after retry", false, true, false, engine.CategoryCutOff},
		{"valid empty response after retry", false, true, true, engine.CategorySuccess},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tick := time.Now()
			call := &callStats{times: callTimes{retried: tc.retried, answered: tc.answered}}
			out := exchangeStream(t.Context(), engine.Request{Method: "test/Watch", ScheduledAt: tick}, engine.StreamOptions{MaxDuration: time.Hour}, call, nil, nil, func(ctx context.Context, finish func(error)) (grpc.ClientStream, error) {
				if tc.openEOF {
					return nil, io.EOF
				}
				call.times.sentAt = tick
				return &scriptedServerStream{ctx: ctx, finish: finish}, nil
			})
			if out.Category != tc.want || out.Stream.UnexpectedBreak != (tc.want == engine.CategoryCutOff) || out.CodeFromTarget != tc.answered || (out.Stream.End == engine.StreamEOF) != (tc.want == engine.CategorySuccess) {
				t.Fatalf("outcome: %+v stream: %+v", out, out.Stream)
			}
		})
	}
}
