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
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// ErrWrappedStreamSender says a wrapper needs an explicit stream selector.
var ErrWrappedStreamSender = errors.New("wrapped gRPC sender needs an explicit stream selector")

// SelectServerStreams implements engine.StreamSenderSelector. Refuse a promoted
// selector on an outer wrapper rather than discarding its Send or other policy.
func (s *Sender) SelectServerStreams(original engine.Sender, calls []engine.Call) (engine.Sender, error) {
	if native, ok := original.(*Sender); !ok || native != s {
		return nil, ErrWrappedStreamSender
	}
	return s.WithServerStreams(calls), nil
}

// WithServerStreams selects stream handling for exactly calls. For a different
// plan or when constructing an engine, supply the original Sender. With no
// streams this returns the original sender.
func (s *Sender) WithServerStreams(calls []engine.Call) engine.Sender {
	var streams map[string]engine.StreamOptions
	var keys [][]string
	for i := range calls {
		if calls[i].Stream == nil {
			continue
		}
		if streams == nil {
			streams = make(map[string]engine.StreamOptions)
			keys = engine.RowKeys(calls)
		}
		streams[keys[i][0]] = *calls[i].Stream
	}
	if streams == nil {
		return s
	}
	return &streamSender{Sender: s, byRow: streams}
}

type streamSender struct {
	*Sender
	byRow    map[string]engine.StreamOptions
	observer engine.StreamObserver
	draining atomic.Bool
}

// A caller may explicitly choose the native stream transport before engine.New.
// Refresh its row options for this run, without accepting a promoted method
// from an outer wrapper.
func (s *streamSender) SelectServerStreams(original engine.Sender, calls []engine.Call) (engine.Sender, error) {
	if native, ok := original.(*streamSender); !ok || native != s {
		return nil, ErrWrappedStreamSender
	}
	return s.WithServerStreams(calls), nil
}

func (s *streamSender) SetStreamObserver(observer engine.StreamObserver) {
	if observer == nil {
		s.observer = nil
	} else {
		s.observer = &orderedActivity{StreamObserver: observer}
	}
	s.draining.Store(false)
}
func (s *streamSender) BeginStreamDrain() { s.draining.Store(true) }

// Activity is the lifetime observed by the client. A single event clock under the lock
// prevents concurrent RPCs from reporting opens and closes out of timestamp order.
// Message gaps and raw terminal timestamps keep their own per-RPC clocks.
type orderedActivity struct {
	engine.StreamObserver
	mu sync.Mutex
}

func (a *orderedActivity) StreamOpened(row string, tick, _ time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.StreamObserver.StreamOpened(row, tick, time.Now())
}
func (a *orderedActivity) StreamClosed(row string, tick, _ time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.StreamObserver.StreamClosed(row, tick, time.Now())
}

var serverReplies = grpc.StreamDesc{ServerStreams: true}

func (s *streamSender) Send(ctx context.Context, req engine.Request) (engine.Outcome, error) {
	opts, isStream := s.byRow[req.ReportRow()]
	if !isStream {
		return s.Sender.Send(ctx, req)
	}

	s.mu.RLock()
	conn, closed, link, callOpts := s.conn, s.closed, s.link, s.call
	if closed || conn == nil {
		s.mu.RUnlock()
		if closed {
			return engine.Outcome{}, ErrClosed
		}
		return engine.Outcome{}, ErrNotConnected
	}
	index := 0
	if len(s.links) > 1 {
		index = int((s.next.Add(1) - 1) % uint64(len(s.links))) //nolint:gosec // bounded by len
		link = s.links[index]
		conn = link.client.Load()
	}
	// A DNS refresh can retire an old connection only after every RPC on it returns.
	// Take its gate under the same lock that replaces the connection/gate pair.
	gate := link.gate
	if gate != nil && !gate.enter() {
		s.mu.RUnlock()
		return engine.Outcome{}, ErrClosed
	}
	s.mu.RUnlock()
	if gate != nil {
		defer gate.calls.Add(-1)
	}

	call := &callStats{}
	out := exchangeStream(ctx, req, opts, call, s.observer, s.draining.Load, func(callCtx context.Context, finish func(error)) (grpc.ClientStream, error) {
		localOpts := make([]grpc.CallOption, 0, len(callOpts)+1)
		localOpts = append(localOpts, callOpts...)
		localOpts = append(localOpts, grpc.OnFinish(finish))
		return conn.NewStream(callCtx, &serverReplies, req.Method, localOpts...)
	})
	out.Link = index
	if out.NotSent {
		ts := call.read()
		if ts.invokedAt.IsZero() {
			out.NotSentOn = engine.BlockedOnGenerator
		} else {
			out.NotSentOn = link.blocker(conn, ts)
		}
	}
	return out, nil
}
