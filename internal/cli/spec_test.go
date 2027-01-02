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

package cli_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/descriptorpb"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
)

func TestCallsFromConfig(t *testing.T) {
	cfg := &config.MasterConfig{
		Load: config.Load{
			Calls: []config.Call{
				{Method: "a.B/One", RPS: 800, Duration: time.Minute},
				{Method: "a.B/Two", RPS: 50, Duration: 30 * time.Second},
			},
		},
	}

	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		t.Fatalf("calls: %v", err)
	}

	if len(calls) != 2 {
		t.Fatalf("calls = %d, want 2", len(calls))
	}

	first := calls[0]
	// The config writes a.B/One; gRPC sends /a.B/One. The slash is added here,
	// once, so the sender takes the path as given.
	if first.Method != "/a.B/One" {
		t.Errorf("method = %q, want the gRPC path /a.B/One", first.Method)
	}
	if len(first.Stages) != 1 {
		t.Fatalf("stages = %d, want 1", len(first.Stages))
	}
	if first.Stages[0].StartRPS != 800 || first.Stages[0].TargetRPS != 800 {
		t.Errorf("stage rates = %d and %d, want 800 for both",
			first.Stages[0].StartRPS, first.Stages[0].TargetRPS)
	}
	if first.Stages[0].Duration != time.Minute {
		t.Errorf("duration = %s, want 1m", first.Stages[0].Duration)
	}
}

// Ground: contract — load.ramp is a stage before the rate (Spec 2): 0 to rps
// over the ramp, then rps for duration, per call; the window the statistics
// leave out is the ramp and then the warm-up, 30s + 2s. Without a ramp the
// call is one stage and the window is the warm-up, as before.
func TestSpec_ARampComesBeforeTheRate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		ramp       time.Duration
		warmup     time.Duration
		wantStages []engine.Stage
		wantWindow time.Duration
	}{
		{
			name: "a ramp and a warm-up", ramp: 30 * time.Second, warmup: 2 * time.Second,
			wantStages: []engine.Stage{
				{StartRPS: 0, TargetRPS: 800, Duration: 30 * time.Second},
				{StartRPS: 800, TargetRPS: 800, Duration: 20 * time.Second},
			},
			wantWindow: 32 * time.Second,
		},
		{
			name: "a ramp without a warm-up", ramp: 30 * time.Second, warmup: 0,
			wantStages: []engine.Stage{
				{StartRPS: 0, TargetRPS: 800, Duration: 30 * time.Second},
				{StartRPS: 800, TargetRPS: 800, Duration: 20 * time.Second},
			},
			wantWindow: 30 * time.Second,
		},
		{
			name: "no ramp", ramp: 0, warmup: 2 * time.Second,
			wantStages: []engine.Stage{{StartRPS: 800, TargetRPS: 800, Duration: 20 * time.Second}},
			wantWindow: 2 * time.Second,
		},
	} {
		cfg := &config.MasterConfig{Load: config.Load{
			Ramp: tc.ramp, Warmup: tc.warmup,
			Calls: []config.Call{
				{Method: "a.B/One", RPS: 800, Duration: 20 * time.Second},
				{Method: "a.B/Two", RPS: 800, Duration: 20 * time.Second},
			},
		}}
		calls, err := cli.CallsFromConfig(cfg)
		if err != nil {
			t.Fatalf("%s: calls: %v", tc.name, err)
		}
		for _, call := range calls {
			if !slices.Equal(call.Stages, tc.wantStages) {
				t.Errorf("%s: %s stages = %+v, want %+v", tc.name, call.Method, call.Stages, tc.wantStages)
			}
		}
		if got := cli.ExcludedWindow(cfg); got != tc.wantWindow {
			t.Errorf("%s: the excluded window is %s, want %s", tc.name, got, tc.wantWindow)
		}
	}
}

func TestServiceLabel(t *testing.T) {
	call := func(method string) config.Call { return config.Call{Method: method} }

	tests := []struct {
		name  string
		cfg   config.MasterConfig
		path  string
		label string
	}{
		{
			name:  "one service gives its short name",
			cfg:   config.MasterConfig{Load: config.Load{Calls: []config.Call{call("wallet.v1.WalletService/Get"), call("wallet.v1.WalletService/Put")}}},
			path:  "configs/leettest.yaml",
			label: "WalletService",
		},
		{
			name:  "several services fall back to the config file name",
			cfg:   config.MasterConfig{Load: config.Load{Calls: []config.Call{call("a.v1.One/Get"), call("b.v1.Two/Get")}}},
			path:  "configs/checkout.yaml",
			label: "checkout",
		},
		{
			name:  "an explicit name wins over the service",
			cfg:   config.MasterConfig{Name: new("wallet smoke"), Load: config.Load{Calls: []config.Call{call("wallet.v1.WalletService/Get")}}},
			path:  "leettest.yaml",
			label: "wallet smoke",
		},
		{
			name:  "a file with nothing before its extension keeps its whole name",
			cfg:   config.MasterConfig{Load: config.Load{Calls: []config.Call{call("a.v1.One/Get"), call("b.v1.Two/Get")}}},
			path:  "configs/.yaml",
			label: ".yaml",
		},
		{
			name:  "a dot file with an extension drops only the extension",
			cfg:   config.MasterConfig{Load: config.Load{Calls: []config.Call{call("a.v1.One/Get"), call("b.v1.Two/Get")}}},
			path:  "configs/.checkout.yaml",
			label: ".checkout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cli.ServiceLabel(&tt.cfg, tt.path); got != tt.label {
				t.Errorf("ServiceLabel = %q, want %q", got, tt.label)
			}
		})
	}
}

func TestRequestBody_Uint64AboveTwoToTheFiftyThreeIsExact(t *testing.T) {
	// No service in grpc-go takes a uint64 in a unary request, so the path is
	// checked on a descriptor message that has one (positive_int_value), and
	// short of the network: YAML through the config into the body.
	// The rounding, if any, would happen here.
	const want uint64 = 18_446_744_073_709_551_615

	cfg, err := config.Parse([]byte("app:\n  target:\n    ip: localhost\n    port: 1\nload:\n  calls:\n" +
		"    - method: a.B/C\n      rps: 1\n      duration: 1s\n      data:\n        positive_int_value: 18446744073709551615\n"))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	body, err := cli.RequestBody((&descriptorpb.UninterpretedOption{}).ProtoReflect().Descriptor(), cfg.Load.Calls[0].Data)
	if err != nil {
		t.Fatalf("body: %v", err)
	}

	var got descriptorpb.UninterpretedOption
	if err := proto.Unmarshal(body, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.GetPositiveIntValue() != want {
		t.Errorf("positive_int_value = %d, want exactly %d", got.GetPositiveIntValue(), want)
	}
}

// Ground: contract — use the config and real dispatcher, compare planned timestamps (not wall-clock jitter).
func TestFlowStartAfterSchedule(t *testing.T) {
	raw := `app:
  target: {ip: localhost, port: 50051}
load:
  flows:
    - name: wallets
      parts:
        - {method: a.B/Immediate, rps: 100, duration: 1ms}
        - {method: a.B/Delayed, rps: 100, duration: 20ms, start_after: DELAY}
`
	for _, delay := range []time.Duration{0, 7 * time.Millisecond} {
		cfg, err := config.Parse([]byte(strings.ReplaceAll(raw, "DELAY", delay.String())))
		if err != nil {
			t.Fatalf("parse delay %v: %v", delay, err)
		}
		calls, err := cli.CallsFromConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		asked := 0
		calls[1].Gate = func() bool { asked++; return true }
		reqs := make(chan engine.Request, 4)
		if err := engine.NewDispatcher(calls).Run(t.Context(), reqs); err != nil {
			t.Fatal(err)
		}
		close(reqs)
		var zero time.Time
		var moments []time.Time
		for req := range reqs {
			if req.Method == "/a.B/Immediate" {
				zero = req.ScheduledAt
			} else {
				moments = append(moments, req.ScheduledAt)
			}
		}
		if zero.IsZero() || asked != 2 || len(moments) != 2 || moments[0].Sub(zero) != delay || moments[1].Sub(zero) != delay+10*time.Millisecond {
			t.Errorf("delay %s: zero=%v gate=%d ticks=%v", delay, zero, asked, moments)
		}
		if got := engine.ScheduledAfter(calls[1].Stages, delay+10*time.Millisecond); got != 1 {
			t.Errorf("on boundary measured %d, want 1", got)
		}
	}
}

// Ground: boundary — the global warm-up ends at 1.5s, halfway through the delayed ramp.
func TestFlowStartAfterRampAndWarmup(t *testing.T) {
	raw := `app:
  target: {ip: localhost, port: 1}
load:
  ramp: 1s
  warmup: 500ms
  flows:
    - name: f
      parts:
        - {method: a.B/Delay, rps: 4, duration: 1s, start_after: 1s}
`
	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	stages := calls[0].Stages
	// Ramp places two ticks (at its start and after 0.5s); the hold places four.
	if engine.PlannedRate(stages, 500*time.Millisecond) != 0 || engine.PlannedRate(stages, 1500*time.Millisecond) != 2 || engine.PlannedRate(stages, 2*time.Second) != 4 || engine.PlannedRate(stages, 3*time.Second) != 0 {
		t.Errorf("wrong delayed ramp timeline %v", stages)
	}
	if got := engine.ScheduledAfter(stages, cli.ExcludedWindow(cfg)); got != 5 {
		t.Errorf("measured %d; want one ramp tick and 4 hold ticks", got)
	}
}
