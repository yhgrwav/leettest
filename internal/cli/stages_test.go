package cli_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract — the profile reaches the engine as written.
func TestCallsFromConfig_Stages(t *testing.T) {
	d, from, to := time.Second, config.Rate(50), config.Rate(0)
	cfg := &config.MasterConfig{Load: config.Load{Calls: []config.Call{
		{Method: "a.B/C", Stages: &[]config.LoadStage{{Duration: &d, From: &from, To: &to}}},
		{Method: "a.B/D", RPS: 5, Duration: time.Second},
	}}}

	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := engine.Stage{StartRPS: 50, TargetRPS: 0, Duration: time.Second}
	if !calls[0].Profile || len(calls[0].Stages) != 1 || calls[0].Stages[0] != want {
		t.Errorf("profile call = %+v", calls[0])
	}
	if calls[1].Profile {
		t.Errorf("a constant call is marked as a profile")
	}
}

func stagedRun() cli.RunReport {
	return cli.RunReport{Report: engine.Report{Methods: []engine.MethodReport{{Method: "/a.B/C"}, {Method: "/a.B/D"}}, Profiles: []engine.ProfileReport{{
		CallIndex: 1, Method: "/a.B/C",
		Stages: []engine.StageReport{
			{Index: 1, Duration: 2 * time.Second, FromRPS: 10, ToRPS: 50, Planned: 60, Sent: 60, Failed: 3, Samples: 200,
				P95: metrics.Quantile{Value: 12 * time.Millisecond, Exact: true, Defined: true}, State: engine.StageComplete},
			{Index: 2, Start: 2 * time.Second, Duration: time.Second, FromRPS: 50, ToRPS: 50, Planned: 50, State: engine.StagePending},
		},
	}}}}
}

// Ground: contract — the JSON names and nulls of a profile.
func TestJSON_Profiles(t *testing.T) {
	var out bytes.Buffer
	if err := cli.WriteJSON(&out, cli.JSONRun{Run: stagedRun()}); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	methods, _ := got["methods"].([]any)
	if len(methods) != 2 {
		t.Fatalf("methods = %v", got["methods"])
	}
	first, _ := methods[0].(map[string]any)
	second, _ := methods[1].(map[string]any)
	if v, there := second["profile"]; !there || v != nil {
		t.Errorf("a call without stages: profile = %v, present %v, want null", v, there)
	}
	raw, err := json.Marshal(first["profile"])
	if err != nil {
		t.Fatal(err)
	}
	want := `{"call_index":1,"stages":[` +
		`{"duration_us":2000000,"failed":3,"from_rps":10,"index":1,"p95_lower_bound":false,"p95_us":12000,"planned":60,"samples":200,"sent":60,"start_us":0,"state":"complete","to_rps":50},` +
		`{"duration_us":1000000,"failed":0,"from_rps":50,"index":2,"p95_lower_bound":false,"p95_us":null,"planned":50,"samples":0,"sent":0,"start_us":2000000,"state":"pending","to_rps":50}]}`
	if string(raw) != want {
		t.Errorf("profile = %s\nwant %s", raw, want)
	}
}

// Ground: contract — the text shows the same stages, a dash for no samples.
func TestPrintReport_Profiles(t *testing.T) {
	var out bytes.Buffer
	cli.PrintReport(&out, "t", stagedRun())

	rows := map[string]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(line); len(f) > 1 && (f[len(f)-1] == "complete" || f[len(f)-1] == "pending") {
			rows[f[len(f)-1]] = strings.Join(f, " ")
		}
	}
	if want := "1 0s 2s 10->50 60 60 3 200 12.0ms complete"; rows["complete"] != want {
		t.Errorf("row = %q, want %q", rows["complete"], want)
	}
	if want := "2 2s 1s 50 50 0 0 0 - pending"; rows["pending"] != want {
		t.Errorf("row = %q, want %q", rows["pending"], want)
	}
}
