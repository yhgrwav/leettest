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
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/test/bufconn"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: actual wire evidence from the configured sender reaches the same
// report row, and opting in to request IDs alone does not collect samples.
func TestSlowestCallsWirePairing(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		target := &seeingTarget{}
		opts := listen(t, target)
		opts.RequestID, opts.SlowestCalls = true, enabled
		sender := connected(t, opts)
		eng, err := engine.New(engine.Options{
			Calls: []engine.Call{{Method: checkMethod, Timeout: time.Second,
				Stages: []engine.Stage{{StartRPS: 2, TargetRPS: 2, Duration: time.Second}}}},
			Sender: sender, MaxInFlight: 8, SlowestCalls: enabled,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := eng.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
		target.mu.Lock()
		ids := make(map[string]bool)
		for _, md := range target.metadata {
			if got := md.Get(requestIDHeader); len(got) == 1 {
				ids[got[0]] = true
			}
		}
		target.mu.Unlock()
		if len(ids) != 2 {
			t.Fatalf("expected two distinct wire IDs, got %d", len(ids))
		}
		rep := eng.Report()
		if len(rep.Methods) != 1 || rep.SlowestCallsEnabled != enabled || rep.Methods[0].Failed != 0 {
			t.Fatalf("unexpected report shape (enabled=%t)", enabled)
		}
		m := rep.Methods[0]
		if !enabled {
			if m.SlowestCalls != nil {
				t.Fatal("request ID alone collected samples")
			}
			continue
		}
		if len(m.SlowestCalls) != 2 {
			t.Fatalf("expected two raw completed observations, got %d", len(m.SlowestCalls))
		}
		for _, s := range m.SlowestCalls {
			if !ids[s.RequestID] || s.SentAt.IsZero() || s.Latency < 0 || s.Category != engine.CategorySuccess {
				t.Fatal("wire sample does not match observed logical call")
			}
			delete(ids, s.RequestID)
		}
	}
}

// An enabled direct sender may not silently collect arbitrary or absent
// request IDs; the CLI has the same preflight rule.
func TestSlowestCallsRequiresGeneratedID(t *testing.T) {
	opts := listen(t, &seeingTarget{})
	opts.SlowestCalls = true
	sender := New(opts)
	t.Cleanup(func() { _ = sender.Close() })
	if err := sender.Connect(bounded(t)); err == nil {
		t.Fatal("wire sampling enabled without the request-ID option")
	}
}

// Ground: the final attempt must carry its own raw timestamps and exact
// generated header. Late events for the previous attempt cannot complete it.
func TestSlowestCallsAttemptIdentity(t *testing.T) {
	id := strings.Repeat("a", 32)
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name                           string
		header                         metadata.MD
		payload, end, duplicatePayload bool
		want                           bool
	}{
		{"complete final attempt", metadata.Pairs(requestIDHeader, id), true, true, false, true},
		{"missing final payload", metadata.Pairs(requestIDHeader, id), false, true, false, false},
		{"missing final end", metadata.Pairs(requestIDHeader, id), true, false, false, false},
		{"substituted ID", metadata.Pairs(requestIDHeader, strings.Repeat("b", 32)), true, true, false, false},
		{"duplicate ID", metadata.Pairs(requestIDHeader, id, requestIDHeader, id), true, true, false, false},
		{"alias duplicate", metadata.MD{requestIDHeader: {id}, "X-Request-ID": {id}}, true, true, false, false},
		{"no ID", metadata.MD{}, true, true, false, false},
		{"multiple payload events", metadata.Pairs(requestIDHeader, id), true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tracker := &wireTracker{generated: id}
			ctx := context.WithValue(t.Context(), wireTrackerKey{}, tracker)
			handler := slowestStats{}
			first := handler.TagRPC(ctx, &stats.RPCTagInfo{})
			handler.HandleRPC(first, &stats.Begin{})
			handler.HandleRPC(first, &stats.OutHeader{Header: metadata.Pairs(requestIDHeader, id)})
			handler.HandleRPC(first, &stats.OutPayload{SentTime: now})
			handler.HandleRPC(first, &stats.End{EndTime: now.Add(time.Millisecond)})
			final := handler.TagRPC(ctx, &stats.RPCTagInfo{})
			handler.HandleRPC(final, &stats.Begin{IsTransparentRetryAttempt: true})
			handler.HandleRPC(final, &stats.OutHeader{Header: tc.header})
			sendAt, doneAt := now.Add(time.Second), now.Add(2*time.Second)
			if tc.payload {
				handler.HandleRPC(final, &stats.OutPayload{SentTime: sendAt})
			}
			if tc.duplicatePayload {
				handler.HandleRPC(final, &stats.OutPayload{SentTime: sendAt})
			}
			// Delayed preceding-attempt events must not fill a missing
			// final observation or change a valid one.
			handler.HandleRPC(first, &stats.OutPayload{SentTime: now})
			handler.HandleRPC(first, &stats.End{EndTime: now.Add(time.Millisecond)})
			if tc.end {
				handler.HandleRPC(final, &stats.End{EndTime: doneAt})
			}
			got, ok := tracker.finish()
			if ok != tc.want {
				t.Fatalf("final observation present=%t, want=%t", ok, tc.want)
			}
			if ok && (got.RequestID != id || !got.SentAt.Equal(sendAt) || !got.DoneAt.Equal(doneAt)) {
				t.Fatal("previous attempt's data leaked into final observation")
			}
			if _, ok := tracker.finish(); ok {
				t.Fatal("already sealed sidecar produced another observation")
			}
		})
	}
}

// Ground: gRPC transparent retry uses a single generated logical ID and an
// actual final attempt. This fixture refuses the first stream once and answers
// the next one with NotFound.
func TestSlowestCallsActualTransparentRetry(t *testing.T) {
	lis := bufconn.Listen(1024 * 1024)
	t.Cleanup(func() { _ = lis.Close() })
	go func() {
		for {
			conn, err := lis.Accept()
			if err != nil {
				return
			}
			go refusingOnce(t, conn)
		}
	}()
	log := &requestIDAttempts{}
	opts := Options{
		Target:    "passthrough:///bufnet",
		RequestID: true, SlowestCalls: true,
		DialOptions: []grpc.DialOption{
			grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
			grpc.WithStatsHandler(log),
		},
	}
	sender := connected(t, opts)
	eng, err := engine.New(engine.Options{
		Calls:  []engine.Call{{Method: checkMethod, Timeout: 2 * time.Second, Stages: []engine.Stage{{StartRPS: 1, TargetRPS: 1, Duration: time.Second}}}},
		Sender: sender, MaxInFlight: 8, SlowestCalls: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	rep := eng.Report()
	if len(rep.Methods) != 1 || len(rep.Methods[0].SlowestCalls) != 1 {
		t.Fatal("logical retry did not yield one final observation")
	}
	sample := rep.Methods[0].SlowestCalls[0]
	log.lock.Lock()
	defer log.lock.Unlock()
	if len(log.ids) != 2 || len(log.ids[0]) != 1 || len(log.ids[1]) != 1 || sample.RequestID != log.ids[0][0] || sample.RequestID != log.ids[1][0] {
		t.Fatalf("observed retry ID does not match both attempts (%d attempts)", len(log.ids))
	}
	if sample.Category != engine.CategoryClientFault {
		t.Fatalf("wrong final result category: %s", sample.Category)
	}
}
