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
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const requestIDTestHeader = "x-request-id"

func TestRequestIDSenderOptIn(t *testing.T) {
	target := &seeingTarget{}
	opts := listen(t, target)
	opts.Metadata = map[string]string{"authorization": "Bearer fixture", "x-test": "other"}
	opts.RequestID = true
	sender := connected(t, opts)

	for range 2 {
		out, err := sender.Send(bounded(t), request(time.Now()))
		if err != nil || out.Code != "OK" {
			t.Fatalf("send: code %q, err=%v", out.Code, err)
		}
	}
	// A non-workload call on the same connection must not get a generated ID.
	if _, err := grpc_health_v1.NewHealthClient(sender.Conn()).Check(bounded(t), &grpc_health_v1.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.metadata) != 3 {
		t.Fatalf("target saw %d calls, want 3", len(target.metadata))
	}
	var ids []string
	pattern := regexp.MustCompile("^[0-9a-f]{32}$")
	for i, md := range target.metadata {
		if got := md.Get("authorization"); len(got) != 1 || got[0] != "Bearer fixture" {
			t.Fatal("authentication metadata changed")
		}
		if got := md.Get("x-test"); len(got) != 1 || got[0] != "other" {
			t.Fatal("ordinary metadata changed")
		}
		got := md.Get(requestIDTestHeader)
		if i == 2 {
			if len(got) != 0 {
				t.Fatal("non-workload call has generated request id")
			}
			continue
		}
		if len(got) != 1 || !pattern.MatchString(got[0]) {
			t.Fatalf("call %d has %d IDs or wrong ID format", i, len(got))
		}
		ids = append(ids, got[0])
	}
	if ids[0] == ids[1] {
		t.Fatal("logical calls share an ID")
	}
}

func TestRequestIDSenderOffKeepsStaticHeader(t *testing.T) {
	target := &seeingTarget{}
	opts := listen(t, target)
	opts.Metadata = map[string]string{requestIDTestHeader: "configured-id"}
	sender := connected(t, opts)
	if out, err := sender.Send(bounded(t), request(time.Now())); err != nil || out.Code != "OK" {
		t.Fatalf("send: code %s err=%v", out.Code, err)
	}
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.metadata) != 1 {
		t.Fatal("missing call")
	}
	if values := target.metadata[0].Get(requestIDTestHeader); len(values) != 1 || values[0] != "configured-id" {
		t.Fatal("off does not preserve the configured header")
	}
}

func TestRequestIDSenderRejectsCollisions(t *testing.T) {
	t.Run("static before dial", func(t *testing.T) {
		opts := Options{Target: "passthrough:///unused", Metadata: map[string]string{"X-Request-ID": "fixture-secret"}}
		opts.RequestID = true
		var dials atomic.Int64
		opts.DialOptions = []grpc.DialOption{grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			dials.Add(1)
			return nil, context.Canceled
		})}
		sender := New(opts)
		t.Cleanup(func() { _ = sender.Close() })
		err := sender.Connect(bounded(t))
		if err == nil || !strings.Contains(err.Error(), "x-request-id") || strings.Contains(err.Error(), "fixture-secret") || dials.Load() != 0 {
			t.Fatalf("configured conflict was not rejected before dial: dials=%d", dials.Load())
		}
	})
	t.Run("outgoing context", func(t *testing.T) {
		target := &seeingTarget{}
		opts := listen(t, target)
		opts.RequestID = true
		sender := connected(t, opts)
		for _, ctx := range []context.Context{
			metadata.AppendToOutgoingContext(bounded(t), "X-Request-Id", "fixture-secret"),
			metadata.NewOutgoingContext(bounded(t), metadata.MD{"X-Request-ID": nil}),
		} {
			out, err := sender.Send(ctx, request(time.Now()))
			target.mu.Lock()
			calls := len(target.metadata)
			target.mu.Unlock()
			if err != nil || out.Err == nil || !strings.Contains(out.Err.Error(), "x-request-id") ||
				strings.Contains(out.Err.Error(), "fixture-secret") || calls != 0 {
				t.Fatalf("context conflict was not refused without reaching target: calls=%d", calls)
			}
		}
	})
}

type requestIDAttempts struct {
	eventLog
	lock sync.Mutex
	ids  [][]string
}

func (l *requestIDAttempts) HandleRPC(ctx context.Context, event stats.RPCStats) {
	l.eventLog.HandleRPC(ctx, event)
	if h, ok := event.(*stats.OutHeader); ok {
		l.lock.Lock()
		l.ids = append(l.ids, h.Header.Get(requestIDTestHeader))
		l.lock.Unlock()
	}
}

func TestRequestIDTransparentRetryKeepsID(t *testing.T) {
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
	opts := Options{Target: "passthrough:///bufnet", DialOptions: []grpc.DialOption{
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithStatsHandler(log),
	}}
	opts.RequestID = true
	sender := connected(t, opts)
	req := request(time.Now())
	req.Deadline = req.ScheduledAt.Add(2 * time.Second)
	out, err := sender.Send(bounded(t), req)
	if err != nil || out.Code != "NotFound" {
		t.Fatalf("retry did not return target's NotFound: code=%q err=%v", out.Code, err)
	}
	log.lock.Lock()
	defer log.lock.Unlock()
	if len(log.ids) != 2 || len(log.ids[0]) != 1 || len(log.ids[1]) != 1 || log.ids[0][0] != log.ids[1][0] {
		t.Fatalf("two attempts did not carry one stable ID each: attempts=%d", len(log.ids))
	}
}

// Ground: refreshed metadata has a fixed key set; a new request ID header
// cannot enter it or replace the generated header, and valid token rotation
// still reaches subsequent logical calls.
func TestRequestIDWithMetadataRefresh(t *testing.T) {
	target := &seeingTarget{}
	opts := listen(t, target)
	opts.RequestID = true
	opts.Metadata = map[string]string{"authorization": "Bearer before"}
	var collide atomic.Bool
	opts.MetadataRefresh = &MetadataRefresh{Every: 10 * time.Millisecond, Read: func() (map[string]string, error) {
		md := map[string]string{"authorization": "Bearer after"}
		if collide.Load() {
			md[requestIDTestHeader] = "fixture-secret"
		}
		return md, nil
	}}
	sender := connected(t, opts)
	eventually(t, "a valid metadata refresh", func() bool {
		st, _ := sender.MetadataRefresh()
		return st.Changed > 0
	})
	sendOne(t, sender)
	collide.Store(true)
	eventually(t, "a refused metadata change", func() bool {
		st, _ := sender.MetadataRefresh()
		return st.Failures > 0
	})
	sendOne(t, sender)
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.metadata) != 2 {
		t.Fatalf("target saw %d calls, want 2", len(target.metadata))
	}
	var prev string
	for _, md := range target.metadata {
		if got := md.Get("authorization"); len(got) != 1 || got[0] != "Bearer after" {
			t.Fatal("valid token refresh was not preserved")
		}
		got := md.Get(requestIDTestHeader)
		if len(got) != 1 || len(got[0]) != 32 || got[0] == prev {
			t.Fatal("metadata refresh collided with generated ID")
		}
		prev = got[0]
	}
}

// The real connection diagnostic probe sets callKey but is not a workload
// request. Even if it reaches a live in-memory target, it gets no generated ID.
func TestRequestIDConnectionProbeHasNoID(t *testing.T) {
	seen := make(chan metadata.MD, 1)
	opts := listen(t, &seeingTarget{}, grpc.UnknownServiceHandler(func(_ any, stream grpc.ServerStream) error {
		md, _ := metadata.FromIncomingContext(stream.Context())
		seen <- md
		return status.Error(codes.Unimplemented, "probe")
	}))
	opts.RequestID = true
	sender := connected(t, opts)
	if err := transportCause(bounded(t), sender.conn); err != nil {
		t.Fatal(err)
	}
	select {
	case md := <-seen:
		if len(md.Get(requestIDTestHeader)) != 0 {
			t.Fatal("connection probe had generated request ID")
		}
	case <-bounded(t).Done():
		t.Fatal("probe did not reach memory target")
	}
}

// Stable metadata belongs to the sender after opt-in Connect; mutating the
// caller's map afterwards cannot inject a duplicate ID or replace auth.
func TestRequestIDFreezesStaticMetadata(t *testing.T) {
	target := &seeingTarget{}
	opts := listen(t, target)
	opts.RequestID = true
	opts.Metadata = map[string]string{"authorization": "Bearer before"}
	sender := connected(t, opts)
	opts.Metadata["authorization"] = "Bearer after"
	opts.Metadata[requestIDTestHeader] = "fixture-secret"
	sendOne(t, sender)
	target.mu.Lock()
	defer target.mu.Unlock()
	if len(target.metadata) != 1 {
		t.Fatal("missing call")
	}
	md := target.metadata[0]
	if auth := md.Get("authorization"); len(auth) != 1 || auth[0] != "Bearer before" {
		t.Fatal("caller changed metadata after Connect")
	}
	if ids := md.Get(requestIDTestHeader); len(ids) != 1 || len(ids[0]) != 32 {
		t.Fatal("caller introduced a duplicate or replaced the ID")
	}
}
