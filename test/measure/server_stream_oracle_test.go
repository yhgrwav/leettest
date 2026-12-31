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

package measure

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	health "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

// Ground: contract - one scheduled RPC, independently counted messages,
// a first body at most once, gaps only between bodies, and a distinct EOF.
func TestServerStreamReportMatchesTheStand(t *testing.T) {
	const serve = health.HealthCheckResponse_SERVING
	for _, tc := range []struct {
		name, limits                           string
		plan                                   stand.WatchPlan
		failed, first, duration, gaps, stalled int
		messageLimit, durationLimit            int
	}{
		{name: "natural EOF", limits: "max_duration: 2s", plan: stand.WatchPlan{
			Messages: []stand.WatchMessage{{After: 30 * time.Millisecond, Status: serve}, {After: 15 * time.Millisecond}, {After: 45 * time.Millisecond, Status: serve}},
			EndDelay: 100 * time.Millisecond,
		}, first: 1, duration: 1, gaps: 2},
		{name: "empty OK", limits: "max_duration: 2s", duration: 1},
		{name: "error before first", limits: "max_duration: 2s", plan: stand.WatchPlan{Code: codes.Aborted}, failed: 1, duration: 1},
		{name: "error after one", limits: "max_duration: 2s", plan: stand.WatchPlan{
			Messages: []stand.WatchMessage{{Status: serve}}, Code: codes.Aborted,
		}, failed: 1, first: 1, duration: 1},
		{name: "message limit keeps the first but no EOF", limits: "max_messages: 1, max_duration: 2s", plan: stand.WatchPlan{
			Messages: []stand.WatchMessage{{Status: serve}}, HoldOpen: true,
		}, first: 1, messageLimit: 1},
		{name: "own duration limit in silence", limits: "max_duration: 100ms", plan: stand.WatchPlan{HoldOpen: true}, durationLimit: 1},
		{name: "stall is a warning not a cancellation", limits: "max_duration: 2s, stall_timeout: 20ms", plan: stand.WatchPlan{
			Messages: []stand.WatchMessage{{After: 100 * time.Millisecond, Status: serve}, {After: 100 * time.Millisecond, Status: serve}},
		}, first: 1, duration: 1, gaps: 1, stalled: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			report, observed := singleWatchReport(t, tc.plan, tc.limits)
			if observed.Started != 1 || observed.Peak != 1 || observed.Active != 0 || observed.Sent != len(tc.plan.Messages) {
				t.Fatalf("stand counters = %+v, want exactly one finished handler and %d bodies", observed, len(tc.plan.Messages))
			}
			if report.SchemaVersion != 1 || report.Sent != observed.Started || report.Failed != tc.failed || len(report.Methods) != 1 {
				t.Fatalf("one stream is one RPC: %+v, stand %+v", report, observed)
			}
			row := report.Methods[0]
			successful := 0
			for _, second := range row.Seconds {
				successful += second.Succeeded
			}
			if want := 1 - tc.failed - tc.messageLimit - tc.durationLimit; successful != want {
				t.Errorf("timeline counted %d successes, want %d naturally completed OK streams", successful, want)
			}
			for _, key := range []string{"min", "p50", "p90", "p95", "p99", "p999", "max"} {
				if q, exists := row.Latency[key]; !exists || string(q) != "null" {
					t.Errorf("stream needs an explicit null unary latency.%s: got %s", key, q)
				}
			}
			m := row.Streaming
			if m == nil {
				t.Fatal("streaming measurements missing from the method")
			}
			if m.UnexpectedBreaks == nil || *m.UnexpectedBreaks != 0 || m.Unfinished == nil || *m.Unfinished != 0 {
				t.Errorf("known terminal status or local limit is not a transport break or unfinished RPC: %+v", m)
			}
			if m.Censored.Count == nil || *m.Censored.Count != tc.messageLimit+tc.durationLimit || m.Censored.MaxMessages == nil || *m.Censored.MaxMessages != tc.messageLimit ||
				m.Censored.MaxDuration == nil || *m.Censored.MaxDuration != tc.durationLimit ||
				m.Censored.Unfinished == nil || *m.Censored.Unfinished != 0 {
				t.Errorf("censoring = %+v, want max_messages=%d max_duration=%d unfinished=0", m.Censored, tc.messageLimit, tc.durationLimit)
			}
			if m.Messages == nil || *m.Messages != observed.Sent || m.Stalled == nil || *m.Stalled != tc.stalled {
				t.Errorf("messages_received=%v, stalled=%v; want %d and %d", m.Messages, m.Stalled, observed.Sent, tc.stalled)
			}
			for _, metric := range []struct {
				name  string
				got   streamDistribution
				count int
			}{
				{"first message", m.First, tc.first}, {"duration", m.Duration, tc.duration}, {"gaps", m.Gaps, tc.gaps},
			} {
				if metric.got.Count == nil || *metric.got.Count != metric.count {
					t.Errorf("%s count=%v, want %d", metric.name, metric.got.Count, metric.count)
				}
			}
			if tc.plan.EndDelay != 0 {
				// Only the fully observed duration includes the scripted wait for EOF.
				// Use a lower bound with slack for HDR bucket rounding.
				if m.Duration.Max == nil || m.First.Max == nil ||
					m.Duration.Max.NS-m.First.Max.NS < (tc.plan.EndDelay/2).Nanoseconds() {
					t.Errorf("delayed EOF did not separate duration from first message: duration=%+v first=%+v", m.Duration.Max, m.First.Max)
				}
			}
		})
	}
}

type streamDistribution struct {
	Count *int
	Max   *struct{ NS int64 }
}

type watchReport struct {
	SchemaVersion int `json:"schema_version"`
	Sent, Failed  int
	Methods       []struct {
		Seconds   []struct{ Succeeded int }
		Latency   map[string]json.RawMessage
		Streaming *struct {
			First            streamDistribution `json:"first_message"`
			Duration, Gaps   streamDistribution
			Messages         *int `json:"messages_received"`
			Stalled          *int
			UnexpectedBreaks *int `json:"unexpected_breaks"`
			Unfinished       *int
			Censored         struct {
				Count       *int
				MaxMessages *int `json:"max_messages"`
				MaxDuration *int `json:"max_duration"`
				Unfinished  *int
			}
		}
	}
}

// Use the same config, resolver, sender and report builder as the CLI. The
// plan has one tick; no subprocess or external target is needed.
func singleWatchReport(t *testing.T, plan stand.WatchPlan, limits string) (report watchReport, observed stand.WatchStats) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), ceiling)
	defer cancel()
	var lc net.ListenConfig
	lis, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := stand.StartWatchOn(lis, plan, grpc.MaxConcurrentStreams(1), grpc.WaitForHandlers(true))
	t.Cleanup(s.Stop)
	_, port, err := net.SplitHostPort(s.Target())
	if err != nil {
		t.Fatal(err)
	}
	raw := fmt.Sprintf(`app:
  target: {ip: 127.0.0.1, port: %s}
  tls: false
load:
  calls:
    - method: grpc.health.v1.Health/Watch
      rps: 1
      duration: 250ms
      timeout: 3s
      stream: {%s}
`, port, limits)
	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("valid bounded server stream refused, stand starts=%d: %v", s.WatchStats().Started, err)
	}
	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sender := grpcsender.New(grpcsender.Options{Target: s.Target()})
	t.Cleanup(func() { _ = sender.Close() })
	if err = sender.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	unchecked, _, err := cli.AttachMethods(ctx, descriptor.NewReflectionResolver(sender.Conn()), cfg, calls)
	if err != nil || len(unchecked) != 0 {
		t.Fatalf("reflected server stream not resolved: %v, %v", err, unchecked)
	}
	e, err := engine.New(engine.Options{Calls: calls, Sender: sender, MaxInFlight: engine.InFlightNeed(calls)})
	if err != nil {
		t.Fatal(err)
	}
	if err = e.Run(ctx); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(cli.NewJSONReport(cli.JSONRun{Run: cli.RunReport{Report: e.Report()}}))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(out, &report); err != nil {
		t.Fatal(err)
	}
	s.Stop() // wait for the handler even if the client stopped reading first
	return report, s.WatchStats()
}
