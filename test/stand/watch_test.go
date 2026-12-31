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

package stand_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	health "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/yhgrwav/leettest/test/stand"
)

func watchClient(t *testing.T, plan stand.WatchPlan, opts ...grpc.ServerOption) (*stand.Stand, health.HealthClient) {
	t.Helper()
	var lc net.ListenConfig
	lis, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := stand.StartWatchOn(lis, plan, opts...)
	t.Cleanup(s.Stop)
	conn, err := grpc.NewClient(s.Target(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return s, health.NewHealthClient(conn)
}

// Ground: contract - distinguish an empty stream, an early error, and an
// error after a body, with independent counts of the messages actually sent.
func TestScriptedWatch(t *testing.T) {
	const serve = health.HealthCheckResponse_SERVING
	for _, tc := range []struct {
		name string
		plan stand.WatchPlan
	}{
		{"empty OK", stand.WatchPlan{}},
		{"early error", stand.WatchPlan{Code: codes.Unavailable}},
		{"late error", stand.WatchPlan{Messages: []stand.WatchMessage{{Status: serve}}, Code: codes.Aborted}},
		{"multiple bodies then delayed EOF", stand.WatchPlan{
			Messages: []stand.WatchMessage{{After: 15 * time.Millisecond}, {After: 5 * time.Millisecond, Status: serve}, {After: 10 * time.Millisecond, Status: serve}},
			EndDelay: 20 * time.Millisecond,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, client := watchClient(t, tc.plan)
			ctx, cancel := context.WithTimeout(t.Context(), ceiling)
			defer cancel()
			start := time.Now()
			stream, err := client.Watch(ctx, &health.HealthCheckRequest{})
			if err != nil {
				t.Fatal(err)
			}
			var held time.Duration
			var size int64
			for i, m := range tc.plan.Messages {
				got, recvErr := stream.Recv()
				if recvErr != nil || got.GetStatus() != m.Status {
					t.Fatalf("message %d = %v, %v; want %v", i, got, recvErr, m.Status)
				}
				held += m.After
				if time.Since(start) < held {
					t.Fatalf("message %d arrived before the scripted %v", i, held)
				}
				size += int64(proto.Size(got))
			}
			_, err = stream.Recv()
			if (tc.plan.Code == codes.OK && !errors.Is(err, io.EOF)) ||
				(tc.plan.Code != codes.OK && status.Code(err) != tc.plan.Code) {
				t.Fatalf("terminal status = %v, want %s", err, tc.plan.Code)
			}
			if time.Since(start) < held+tc.plan.EndDelay {
				t.Error("stream ended before its terminal delay")
			}
			want := stand.WatchStats{Started: 1, Sent: len(tc.plan.Messages), Peak: 1, Bytes: size}
			if got := s.WatchStats(); got != want {
				t.Errorf("server counters = %+v, want %+v", got, want)
			}
		})
	}
}

// Ground: concurrency - a held stream occupies the single advertised slot.
// A second caller's deadline expires before it can enter the handler.
func TestHeldWatchOwnsTheOnlyStreamSlot(t *testing.T) {
	s, client := watchClient(t, stand.WatchPlan{
		Messages: []stand.WatchMessage{{Status: health.HealthCheckResponse_SERVING}}, HoldOpen: true,
	}, grpc.MaxConcurrentStreams(1), grpc.WaitForHandlers(true))
	ctx, cancel := context.WithTimeout(t.Context(), ceiling)
	defer cancel()
	first, err := client.Watch(ctx, &health.HealthCheckRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = first.Recv(); err != nil {
		t.Fatal(err)
	}
	wait, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	next, err := client.Watch(wait, &health.HealthCheckRequest{})
	if err == nil {
		_, err = next.Recv()
	}
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("second stream = %v, want deadline while waiting for the first", err)
	}
	if got := s.WatchStats(); got.Started != 1 || got.Active != 1 || got.Peak != 1 || got.Sent != 1 {
		t.Fatalf("second call entered the handler or first disappeared: %+v", got)
	}
	cancel()
	s.Stop()
	if got := s.WatchStats(); got.Active != 0 {
		t.Fatalf("active streams after stop = %d", got.Active)
	}
}
