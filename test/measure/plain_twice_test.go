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
	"testing"
	"time"

	"google.golang.org/grpc"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/test/stand"
)

// Two plain calls of one method (reviews/one-method-twice.md, assertion 1):
// the stand is the outside source — it counts every call of the method, and
// the sum must be both plans together; the report tells the two rows apart,
// each with its own sent, sent/s and planned rate. The per-entry split the
// stand cannot see is pinned client-side in pkg/engine.
func TestReport_TwoPlainCallsOfOneMethodDeliverBothRates(t *testing.T) {
	const (
		rps1      = 30
		rps2      = 70
		duration1 = 2 * time.Second
		duration2 = time.Second
	)

	target := stand.Start(nil)
	t.Cleanup(target.Stop)

	sender := grpcsender.New(grpcsender.Options{Target: target.Target(), DialOptions: []grpc.DialOption{target.DialOption()}})
	if err := sender.Connect(t.Context()); err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = sender.Close() })

	eng, err := engine.New(engine.Options{
		Calls: []engine.Call{
			load(target.Method(), rps1, duration1, time.Second),
			load(target.Method(), rps2, duration2, time.Second),
		},
		Sender:      sender,
		MaxInFlight: (rps1+rps2)*2 + 20,
	})
	if err != nil {
		t.Fatalf("engine: %v (two plain calls of one method are two rows)", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), ceiling)
	defer cancel()
	if err := eng.Run(ctx); err != nil {
		t.Fatalf("run: %v", err)
	}

	report := eng.Report()
	checkNoSenderDefects(t, report)
	if report.Incomplete {
		t.Fatalf("the run did not finish its plan; it had %v", ceiling)
	}

	// The stand saw both plans together: its count is the outside number.
	planned := rps1*int(duration1/time.Second) + rps2*int(duration2/time.Second)
	if got := len(target.Arrivals()); got < planned-2 || got > planned+2 {
		t.Errorf("the stand saw %d calls, the two plans hold %d", got, planned)
	}

	if len(report.Methods) != 2 {
		t.Fatalf("report covers %d rows, want 2: one per plain call", len(report.Methods))
	}
	method := target.Method()
	for i, w := range []struct {
		key      string
		rps      int
		duration time.Duration
	}{
		{method, rps1, duration1},
		{method + " (call 2)", rps2, duration2},
	} {
		m := report.Methods[i]
		if m.Method != w.key {
			t.Errorf("row %d: key %q, want %q", i, m.Method, w.key)
		}
		if m.GRPCMethod != method {
			t.Errorf("row %d: grpc_method %q, want %q", i, m.GRPCMethod, method)
		}
		want := w.rps * int(w.duration/time.Second)
		if m.Sent < want-1 || m.Sent > want+1 {
			t.Errorf("row %q: sent %d, its plan holds %d", w.key, m.Sent, want)
		}
		if m.RPS < float64(w.rps)*0.96 || m.RPS > float64(w.rps)*1.04 {
			t.Errorf("row %q: sent/s %.2f, want about %d", w.key, m.RPS, w.rps)
		}
		if m.RPSLow != w.rps || m.RPSHigh != w.rps {
			t.Errorf("row %q: planned rates %d-%d, want %d", w.key, m.RPSLow, m.RPSHigh, w.rps)
		}
	}
}
