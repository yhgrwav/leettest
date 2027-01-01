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

package engine

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"
)

// replySender answers every call with a success and a reply of a few bytes,
// kept only when the request asks for it, as the gRPC sender does.
type replySender struct{ reply []byte }

func (s replySender) Send(_ context.Context, req Request) (Outcome, error) {
	out := Outcome{Category: CategorySuccess, Code: "OK", CodeFromTarget: true}
	if req.KeepResponse {
		out.Response = s.reply
	}

	return out, nil
}

// benchIterate runs b.N iterations of call through the pool: the engine's cost
// of a scenario iteration, the sender answering at once.
func benchIterate(b *testing.B, call *Call) {
	b.Helper()

	stats := NewStats()
	stats.Start(time.Now(), 0)

	pool := NewWorkerPool(replySender{reply: []byte("w-0123456789abcdef")}, 64)
	b.ReportAllocs()
	b.ResetTimer()

	if err := runBenchIterations(b.Context(), b.N, call, pool, stats); err != nil {
		b.Fatal(err)
	}
}

func runBenchIterations(ctx context.Context, n int, call *Call, pool *WorkerPool, stats *Stats) error {
	in := make(chan Request)
	out := make(chan Result, 64)
	// The production pool refuses an arrival when full; an unpaced benchmark
	// must not mistake that refusal for an iteration. The plain call's only
	// result and the scenario's final result both follow slot release.
	pending := make(chan struct{}, pool.MaxInFlight)
	collected := make(chan int, 1)
	plain := len(call.Next) == 0
	go func() {
		completed := 0
		for r := range out {
			stats.Record(r)
			if plain || r.Iteration {
				completed++
				<-pending
			}
		}
		collected <- completed
	}()

	runDone := make(chan struct{})
	var runErr error
	go func() {
		runErr = pool.Run(ctx, in, out)
		close(out)
		close(runDone)
	}()

submit:
	for i := range n {
		select {
		case pending <- struct{}{}:
		case <-runDone:
			break submit
		}
		select {
		case in <- Request{
			Method: call.Method, scenario: call, ScheduledAt: time.Now(), Seq: uint64(i) + 1, //nolint:gosec // i >= 0
			KeepResponse: call.KeepResponse,
		}:
		case <-runDone:
			break submit
		}
	}
	close(in)
	<-runDone
	completed := <-collected
	if runErr != nil {
		return runErr
	}
	if completed != n {
		return fmt.Errorf("completed %d of %d benchmark iterations", completed, n)
	}

	return nil
}

// A failed pool must wake the driver whether or not another send is pending.
func TestBenchIterationsReturnsPoolError(t *testing.T) {
	for _, tc := range []struct {
		name string
		n    int
	}{{"last", 1}, {"early", 3}} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				want := errors.New("sender stopped")
				pool := NewWorkerPool(senderFunc(func(context.Context, Request) (Outcome, error) {
					return Outcome{}, want
				}), 1)
				stats := NewStats()
				stats.Start(time.Now(), 0)
				call := &Call{Method: "a/One", Scenario: "flow", Next: []Step{{Method: "a/Two"}}}
				if err := runBenchIterations(t.Context(), tc.n, call, pool, stats); !errors.Is(err, want) {
					t.Fatalf("got %v, want sender error", err)
				}
			})
		})
	}
}

// A slow two-step scenario cannot overrun even a one-slot real pool. All
// results have reached Stats when the helper returns, not just the first step.
func TestBenchIterationsWaitsForWholeIterations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const n = 3
		call := &Call{Method: "a/One", Scenario: "flow", Next: []Step{{Method: "a/Two"}}}
		pool := NewWorkerPool(senderFunc(func(context.Context, Request) (Outcome, error) {
			time.Sleep(time.Second) // virtual time, no network
			return Outcome{Category: CategorySuccess}, nil
		}), 1)
		stats := NewStats()
		stats.setScenario(call.Scenario, []string{call.Method, call.Next[0].Method})
		stats.Start(time.Now(), 0)
		if err := runBenchIterations(t.Context(), n, call, pool, stats); err != nil {
			t.Fatal(err)
		}
		report := stats.Report()
		if report.Sent != 2*n || len(report.Scenarios) != 1 || report.Scenarios[0].Iterations != n {
			t.Fatalf("collected %d step calls, scenarios %+v; want %d calls and %d iterations", report.Sent, report.Scenarios, 2*n, n)
		}
	})
}

// A plain call has one step result and no separate scenario-completion row.
func TestBenchIterationsWaitsForPlainCalls(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const n = 2
		call := &Call{Method: "a/One"}
		pool := NewWorkerPool(replySender{}, 1)
		stats := NewStats()
		stats.Start(time.Now(), 0)
		if err := runBenchIterations(t.Context(), n, call, pool, stats); err != nil {
			t.Fatal(err)
		}
		if report := stats.Report(); report.Sent != n || len(report.Scenarios) != 0 {
			t.Fatalf("collected %d calls and %d scenarios, want %d calls only", report.Sent, len(report.Scenarios), n)
		}
	})
}

// BenchmarkIterate_Plain is a scenario iteration of two steps that extracts
// nothing: the baseline of BenchmarkIterate_Extract, and the gate of a scenario
// with no extract (benchstat against main: p<0.05 and >5% is a regression).
func BenchmarkIterate_Plain(b *testing.B) {
	benchIterate(b, &Call{
		Method: "a/One", Scenario: "flow",
		Next: []Step{{Method: "a/Two"}},
	})
}

// BenchmarkIterate_Extract is the same iteration with a value taken from step
// 1's reply and written into step 2's body. The functions are text only (the
// engine knows no proto); what the CLI's decode and build cost on top is
// BenchmarkExtract_DecodeAndBuild in internal/cli. A number for the report,
// not a gate.
func BenchmarkIterate_Extract(b *testing.B) {
	benchIterate(b, &Call{
		Method: "a/One", Scenario: "flow", KeepResponse: true, Values: 1,
		Extract: func(resp []byte, vals []string) error {
			vals[0] = string(resp)

			return nil
		},
		Next: []Step{{
			Method: "a/Two",
			Build:  func(_ uint64, vals []string) []byte { return []byte("from:" + vals[0]) },
		}},
	})
}

// BenchmarkCall_Plain measures an ordinary call without retaining or decoding its reply.
func BenchmarkCall_Plain(b *testing.B) {
	benchIterate(b, &Call{Method: "a/One"})
}
