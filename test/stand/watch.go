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

package stand

import (
	"context"
	"net"
	"slices"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// WatchMessage says what to send and how long after the previous send to
// send it. For the first message the delay starts at the handler's entry.
type WatchMessage struct {
	After  time.Duration
	Status health.HealthCheckResponse_ServingStatus
}

// WatchPlan controls the stand's server stream. After its last message (or
// at the start if empty), wait EndDelay and return Code. HoldOpen instead
// leaves the stream open until the caller cancels or the stand is stopped.
type WatchPlan struct {
	Messages []WatchMessage
	EndDelay time.Duration
	Code     codes.Code
	HoldOpen bool
}

// WatchStats counts what happened in the handler, outside the generator.
// Bytes counts protobuf message bodies, not gRPC envelopes or trailers.
type WatchStats struct {
	Started, Sent, Active, Peak int
	Bytes                       int64
}

type watchOracle struct {
	plan  WatchPlan
	mu    sync.Mutex
	stats WatchStats
}

// StartWatchOn is a stand with a scripted grpc.health.v1.Health/Watch. Each
// new stream starts the script at the beginning. grpc.MaxConcurrentStreams
// limits streams on the wire, independently of these server-side counters.
func StartWatchOn(lis net.Listener, plan WatchPlan, opts ...grpc.ServerOption) *Stand {
	plan.Messages = slices.Clone(plan.Messages)
	return startOn(lis, nil, true, opts, &watchOracle{plan: plan})
}

// WatchStats returns a consistent snapshot; an ordinary stand has none.
func (s *Stand) WatchStats() WatchStats {
	if s.watch == nil {
		return WatchStats{}
	}
	s.watch.mu.Lock()
	defer s.watch.mu.Unlock()
	return s.watch.stats
}

func (s *Stand) Watch(req *health.HealthCheckRequest, stream grpc.ServerStreamingServer[health.HealthCheckResponse]) error {
	w := s.watch
	if w == nil {
		return s.UnimplementedHealthServer.Watch(req, stream)
	}
	w.mu.Lock()
	w.stats.Started++
	w.stats.Active++
	w.stats.Peak = max(w.stats.Peak, w.stats.Active)
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		w.stats.Active--
		w.mu.Unlock()
	}()

	ctx := stream.Context()
	for _, m := range w.plan.Messages {
		if err := waitWatch(ctx, m.After); err != nil {
			return err
		}
		reply := &health.HealthCheckResponse{Status: m.Status}
		if err := stream.Send(reply); err != nil {
			return err
		}
		w.mu.Lock()
		w.stats.Sent++
		w.stats.Bytes += int64(proto.Size(reply))
		w.mu.Unlock()
	}
	if w.plan.HoldOpen {
		<-ctx.Done()
		return ctx.Err()
	}
	if err := waitWatch(ctx, w.plan.EndDelay); err != nil {
		return err
	}
	return status.Error(w.plan.Code, w.plan.Code.String())
}

func waitWatch(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
