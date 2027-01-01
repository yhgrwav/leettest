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
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// ErrSlowestCallsRequiresRequestID is returned before connecting if wire
// evidence was requested without also enabling generated request IDs.
var ErrSlowestCallsRequiresRequestID = errors.New("slowest calls require generated request IDs")

type wireTrackerKey struct{}
type wireAttemptKey struct{}

// The interceptor owns this sidecar for one logical unary RPC. A new gRPC
// attempt has its own identity and cannot inherit any timestamp from an
// earlier attempt. Nothing from bodies, status details or other headers is
// retained here.
type wireTracker struct {
	mu        sync.Mutex
	generated string
	current   *wireAttempt
	closed    bool
}

type wireAttempt struct {
	owner                                            *wireTracker
	begun, headerSeen, payloadSeen, endSeen, invalid bool
	sent, done                                       time.Time
}

func attachRequestIDWithEvidence(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn,
	invoke grpc.UnaryInvoker, opts ...grpc.CallOption,
) error {
	capture := engine.SlowCallCaptureFromContext(ctx)
	if capture == nil {
		return attachRequestID(ctx, method, req, reply, cc, invoke, opts...)
	}
	id, err := generatedRequestID(ctx)
	if err != nil {
		return err
	}
	if id == "" {
		return invoke(ctx, method, req, reply, cc, opts...)
	}
	tracker := &wireTracker{generated: id}
	ctx = context.WithValue(ctx, wireTrackerKey{}, tracker)
	ctx = metadata.AppendToOutgoingContext(ctx, requestIDHeader, id)
	err = invoke(ctx, method, req, reply, cc, opts...)
	// gRPC has returned and the final attempt must already have ended.
	// Missing raw events stay missing: never substitute the ordinary
	// sender's fallback timestamps.
	if observation, ok := tracker.finish(); ok {
		capture.Publish(observation)
	}
	return err
}

func (w *wireTracker) finish() (engine.SlowCallWire, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	a := w.current
	w.current = nil
	if a == nil || !a.begun || a.invalid || !a.headerSeen || !a.payloadSeen || !a.endSeen ||
		a.sent.IsZero() || a.done.IsZero() {
		return engine.SlowCallWire{}, false
	}
	return engine.SlowCallWire{RequestID: w.generated, SentAt: a.sent, DoneAt: a.done}, true
}

type slowestStats struct{}

func (slowestStats) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context {
	w, _ := ctx.Value(wireTrackerKey{}).(*wireTracker)
	if w == nil {
		return ctx
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return ctx
	}
	// grpc-go calls TagRPC once for each attempt, immediately before Begin.
	// Carry the identity in that attempt's context, not in the RPC context.
	a := &wireAttempt{owner: w}
	w.current = a
	return context.WithValue(ctx, wireAttemptKey{}, a)
}

func (slowestStats) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context {
	return ctx
}

func (slowestStats) HandleConn(context.Context, stats.ConnStats) {}

func (slowestStats) HandleRPC(ctx context.Context, event stats.RPCStats) {
	a, _ := ctx.Value(wireAttemptKey{}).(*wireAttempt)
	if a == nil {
		return
	}
	w := a.owner
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.current != a {
		return
	}
	switch e := event.(type) {
	case *stats.Begin:
		if a.begun {
			a.invalid = true
			return
		}
		a.begun = true
	case *stats.OutHeader:
		if !a.begun || a.endSeen || a.headerSeen {
			a.invalid = true
			return
		}
		a.headerSeen = true
		a.invalid = a.invalid || !soleGeneratedHeader(e.Header, w.generated)
	case *stats.OutPayload:
		if !a.begun || !a.headerSeen || a.endSeen || a.payloadSeen {
			a.invalid = true
			return
		}
		a.payloadSeen, a.sent = true, e.SentTime
	case *stats.End:
		if !a.begun || a.endSeen {
			a.invalid = true
			return
		}
		a.endSeen, a.done = true, e.EndTime
	}
}

func soleGeneratedHeader(md metadata.MD, generated string) bool {
	// Match the exact generated value and exactly one occurrence, including
	// aliases in the outgoing context. Custom credentials must not add
	// this reserved header: grpc-go OutHeader does not include them.
	found := false
	for key, values := range md {
		if !strings.EqualFold(key, requestIDHeader) {
			continue
		}
		if found || len(values) != 1 || values[0] != generated {
			return false
		}
		found = true
	}
	return found
}
