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

package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	testgrpc "google.golang.org/grpc/interop/grpc_testing"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
)

const (
	controlledSlowestCount = 20
	controlledSlowestTick  = 100 * time.Millisecond
	controlledFastDelay    = 5 * time.Millisecond
	controlledSlowDelay    = 200 * time.Millisecond
	controlledReplyMarker  = "controlled-slowest-synthetic-reply"
	controlledStatusMarker = "controlled-slowest-synthetic-refusal"
)

// The independent stand pairs each wire ID with arrival, actual completion,
// the delay it selected and the status it actually returned. No request,
// reply, status detail or other headers are retained.
type controlledSlowestRecord struct {
	ID         string        `json:"id"`
	Arrival    time.Time     `json:"arrival"`
	Completion time.Time     `json:"completion"`
	DelayNS    time.Duration `json:"selected_delay_ns"`
	HoldNS     time.Duration `json:"actual_hold_ns"`
	Category   string        `json:"category"`
	Completed  bool          `json:"completed"`
}

type controlledSlowestTarget struct {
	testgrpc.UnimplementedTestServiceServer
	mu        sync.Mutex
	entries   [controlledSlowestCount]controlledSlowestRecord
	n, excess int
}

func (s *controlledSlowestTarget) UnaryCall(ctx context.Context, _ *testgrpc.SimpleRequest) (*testgrpc.SimpleResponse, error) {
	arrived := time.Now()
	md, _ := metadata.FromIncomingContext(ctx)
	ids := md.Get("x-request-id")
	if len(ids) != 1 || len(ids[0]) != 32 || strings.ToLower(ids[0]) != ids[0] {
		return nil, status.Error(codes.InvalidArgument, "fixture requires one generated lowercase hex ID")
	}
	if _, err := hex.DecodeString(ids[0]); err != nil {
		return nil, status.Error(codes.InvalidArgument, "fixture requires a hexadecimal ID")
	}
	s.mu.Lock()
	if s.n >= len(s.entries) {
		s.excess++
		s.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "fixture capacity exceeded")
	}
	at := s.n
	s.n++
	entry := controlledSlowestRecord{ID: ids[0], Arrival: arrived, DelayNS: controlledFastDelay, Category: "success"}
	if at%2 == 1 {
		entry.DelayNS = controlledSlowDelay
		if at%4 == 3 {
			entry.Category = "request_error"
		}
	}
	s.entries[at] = entry
	s.mu.Unlock()
	timer := time.NewTimer(entry.DelayNS)
	defer timer.Stop()
	select {
	case <-timer.C:
		done := time.Now()
		s.mu.Lock()
		s.entries[at].Completion = done
		s.entries[at].HoldNS = done.Sub(arrived)
		s.entries[at].Completed = true
		s.mu.Unlock()
		if entry.Category == "request_error" {
			return nil, status.Error(codes.PermissionDenied, controlledStatusMarker)
		}
		return &testgrpc.SimpleResponse{Username: controlledReplyMarker}, nil
	case <-ctx.Done():
		done := time.Now()
		s.mu.Lock()
		s.entries[at].Completion = done
		s.entries[at].HoldNS = done.Sub(arrived)
		s.mu.Unlock()
		return nil, status.FromContextError(ctx.Err()).Err()
	}
}

func (s *controlledSlowestTarget) snapshot() (entries []controlledSlowestRecord, excess int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]controlledSlowestRecord(nil), s.entries[:s.n]...), s.excess
}

type controlledSlowestSample struct {
	ID        string `json:"request_id"`
	SentAt    string `json:"sent_at"`
	LatencyNS int64  `json:"latency_ns"`
	Category  string `json:"category"`
}

type controlledSlowestReport struct {
	Mode       string    `json:"mode"`
	Outcome    string    `json:"outcome"`
	StartedAt  time.Time `json:"started_at"`
	Sent       int       `json:"sent"`
	Failed     int       `json:"failed"`
	Aborted    int       `json:"aborted"`
	NotSent    int       `json:"not_sent"`
	WarmupSent int       `json:"warmup_sent"`
	Methods    []struct {
		Slowest []controlledSlowestSample `json:"slowest_calls"`
	} `json:"methods"`
}

func saveControlledSlowest(t *testing.T, dir string, entries []controlledSlowestRecord, excess int, res result, ran bool) {
	t.Helper()
	raw, err := json.MarshalIndent(struct {
		Entries []controlledSlowestRecord `json:"entries"`
		Excess  int                       `json:"excess"`
		Ran     bool                      `json:"run_returned"`
	}{entries, excess, ran}, "", "  ")
	if err != nil {
		t.Error(err)
		return
	}
	code := "not returned"
	if ran {
		code = fmt.Sprint(exitCode(res.err))
	}
	for name, data := range map[string][]byte{
		"wire-ledger.json": raw,
		"cli-report.json":  []byte(res.stdout),
		"cli-stderr.log":   []byte(res.stderr),
		"cli-exit.txt":     []byte(code + "\n"),
	} {
		if writeErr := os.WriteFile(filepath.Join(dir, name), data, 0o600); writeErr != nil {
			t.Error(writeErr)
		}
	}
}

// Ground: signal — independent low-rate loopback acceptance with 10 fast
// and 10 slow handlers (including 5 known refusals). Neither predicted
// latency nor a planned count is used as actual evidence. Only opt in after
// confirming an idle test machine, to avoid a noisy timing premise in CI.
func TestRun_SlowestCallsControlledDelayGroups(t *testing.T) {
	if os.Getenv("LEETTEST_LIVE_SLOWEST_CALLS") != "1" {
		t.Skip("opt in to controlled loopback slowest calls acceptance")
	}
	base := os.Getenv("LEETTEST_SLOWEST_CALLS_EVIDENCE_DIR")
	if !filepath.IsAbs(base) {
		t.Fatal("evidence directory must be absolute and existing")
	}
	stat, statErr := os.Stat(base)
	if statErr != nil || !stat.IsDir() {
		t.Fatal("evidence directory must exist")
	}
	dir := filepath.Join(base, "controlled-slowest")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lis, listenErr := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if listenErr != nil {
		t.Fatal(listenErr)
	}
	target := &controlledSlowestTarget{}
	srv := grpc.NewServer(grpc.WaitForHandlers(true))
	testgrpc.RegisterTestServiceServer(srv, target)
	reflection.Register(srv)
	go func() { _ = srv.Serve(lis) }()
	var res result
	var ran bool
	t.Cleanup(func() {
		srv.Stop()
		entries, excess := target.snapshot()
		saveControlledSlowest(t, dir, entries, excess, res, ran)
	})
	host, port, splitErr := net.SplitHostPort(lis.Addr().String())
	if splitErr != nil {
		t.Fatal(splitErr)
	}
	cfg := filepath.Join(t.TempDir(), "controlled.yaml")
	data := fmt.Sprintf("app:\n  target:\n    ip: %s\n    port: %s\n  tls: false\n  request_id: true\nload:\n  calls:\n    - method: %s\n      rps: 10\n      duration: 2s\n      timeout: 1s\n", host, port, unaryCallMethod)
	if err := os.WriteFile(cfg, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	res = runCLI(t.Context(), t, 10*time.Second, "-c", cfg, "-slowest-calls", "-output", "json")
	ran = true
	entries, excess := target.snapshot()
	if exitCode(res.err) != 0 {
		t.Fatalf("run not complete and valid: exit %d (raw evidence retained)", exitCode(res.err))
	}
	var report controlledSlowestReport
	if err := json.Unmarshal([]byte(res.stdout), &report); err != nil {
		t.Fatal(err)
	}
	if report.Mode != "run" || report.Outcome != "complete" || report.Sent != controlledSlowestCount || report.Failed != 5 ||
		report.Aborted != 0 || report.NotSent != 0 || report.WarmupSent != 0 || report.StartedAt.IsZero() || len(report.Methods) != 1 {
		t.Fatal("run did not meet the controlled premise")
	}
	checkControlledSlowest(t, report, entries, excess)
	if strings.Contains(res.stdout+res.stderr, controlledReplyMarker) || strings.Contains(res.stdout+res.stderr, controlledStatusMarker) {
		t.Error("raw synthetic response body or refusal detail escaped into output")
	}
}

func checkControlledSlowest(t *testing.T, report controlledSlowestReport, entries []controlledSlowestRecord, excess int) {
	t.Helper()
	if len(entries) != controlledSlowestCount || excess != 0 {
		t.Fatalf("independent target recorded %d arrivals, %d excess; want exactly 20", len(entries), excess)
	}
	slow := map[string]controlledSlowestRecord{}
	completionFloor := map[string]time.Duration{}
	fast, refused := 0, 0
	seen := map[string]bool{}
	var maxFast, minSlow time.Duration
	for i, entry := range entries {
		if !entry.Completed || seen[entry.ID] || entry.HoldNS < entry.DelayNS || entry.Completion.Before(entry.Arrival) {
			t.Fatalf("independent record %d missing completion, distinct ID or selected hold", i+1)
		}
		seen[entry.ID] = true
		tick := report.StartedAt.Add(time.Duration(i) * controlledSlowestTick)
		offset := entry.Arrival.Sub(tick)
		// A broad window relative to actual 100ms schedule ticks excludes
		// a collapsed or reordered run without requiring an exact timer.
		if offset < -5*time.Millisecond || offset > 75*time.Millisecond {
			t.Fatalf("arrival %d outside controlled timing premise: %v", i+1, offset)
		}
		if entry.DelayNS == controlledSlowDelay {
			slow[entry.ID] = entry
			completionFloor[entry.ID] = entry.Completion.Sub(tick)
			if len(slow) == 1 || entry.HoldNS < minSlow {
				minSlow = entry.HoldNS
			}
			if entry.Category == "request_error" {
				refused++
			}
		} else {
			fast++
			maxFast = max(maxFast, entry.HoldNS)
		}
	}
	if fast != 10 || len(slow) != 10 || refused != 5 || maxFast+100*time.Millisecond >= minSlow {
		t.Fatalf("known delay groups did not separate: fast=%d slow=%d refused=%d max fast=%v min slow=%v", fast, len(slow), refused, maxFast, minSlow)
	}
	samples := report.Methods[0].Slowest
	if len(samples) != 10 {
		t.Fatalf("expected 10 samples, got %d", len(samples))
	}
	var previous controlledSlowestSample
	var previousAt time.Time
	for i, sample := range samples {
		entry, ok := slow[sample.ID]
		if !ok {
			t.Fatalf("sample %d is duplicate, unknown, or not in the independently observed slow group", i+1)
		}
		delete(slow, sample.ID)
		if sample.Category != entry.Category {
			t.Fatalf("sample %d category %q does not match target %q", i+1, sample.Category, entry.Category)
		}
		sent, err := time.Parse(time.RFC3339Nano, sample.SentAt)
		if err != nil || !strings.HasSuffix(sample.SentAt, "Z") {
			t.Fatalf("sample %d has no UTC send timestamp", i+1)
		}
		delta := entry.Arrival.Sub(sent)
		// Same-machine transport send and handler arrival are distinct
		// events. Require a generous association window, never equality.
		if delta < -75*time.Millisecond || delta > 75*time.Millisecond || sent.After(entry.Completion) {
			t.Fatalf("sample %d timestamp does not associate with independent arrival: %v", i+1, delta)
		}
		// Prefer this ID's arrival to another request's arrival, so a
		// neighboring call's plausible timestamp cannot be swapped in.
		distance := max(delta, -delta)
		for _, other := range entries {
			otherDelta := other.Arrival.Sub(sent)
			if other.ID != entry.ID && max(otherDelta, -otherDelta) <= distance {
				t.Fatalf("sample %d timestamp is not uniquely closest to its observed arrival", i+1)
			}
		}
		latency := time.Duration(sample.LatencyNS)
		floor := completionFloor[sample.ID]
		if sample.LatencyNS < 0 || latency < entry.HoldNS-5*time.Millisecond ||
			latency < floor-5*time.Millisecond || latency > floor+100*time.Millisecond {
			t.Fatalf("sample %d latency %v not plausible for observed server completion offset %v and hold %v", i+1, latency, floor, entry.HoldNS)
		}
		if i > 0 && (sample.LatencyNS > previous.LatencyNS || (sample.LatencyNS == previous.LatencyNS &&
			(sent.Before(previousAt) || (sent.Equal(previousAt) && sample.ID < previous.ID)))) {
			t.Fatalf("sample %d violates latency/earlier timestamp/ID ordering", i+1)
		}
		previous, previousAt = sample, sent
	}
	t.Logf("target arrivals=%d completed=%d fast=%d slow=%d slow refusals=%d reported samples=%d; max fast hold=%v, min slow hold=%v",
		len(entries), len(entries), fast, len(samples), refused, len(samples), maxFast, minSlow)
}
