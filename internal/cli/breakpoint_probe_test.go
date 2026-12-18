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

package cli

import (
	"bytes"
	"encoding/json"
	"regexp"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
)

// Ground: boundary — a probe's measured window is its whole ProbeHold after
// the settle, so a settle as long as the probe (from 500: a 1s probe, settle
// 2s) still leaves a window to divide by. A probe that sent its 500 calls in
// that 1s sent 500 rps, in the text row and in sent_rps; today the window is
// 1s − 2s and the probe prints as 0.
func TestBreakpoint_AProbeAsShortAsTheSettleShowsWhatItSent(t *testing.T) {
	plan := breakpoint.Plan{From: 500, To: 1000, Settle: 2 * time.Second, Hold: 10 * time.Second, Timeout: 500 * time.Millisecond}
	probe := recovered(bpRun(breakpoint.Probe, 500, 500, 8*time.Millisecond, false, breakpoint.NoCause, ""))
	res := breakpoint.Result{
		Outcome: breakpoint.BrokeBetween, Held: 500, Broke: 625, Cause: breakpoint.CauseP99Limit,
		Steps: []breakpoint.Step{
			bpRun(breakpoint.RateStep, 500, 4000, 8*time.Millisecond, false, breakpoint.NoCause, ""),
			bpRun(breakpoint.RateStep, 625, 5000, 172*time.Millisecond, true, breakpoint.CauseP99Limit, "p99 172ms over p99_limit 100ms"),
			probe,
			bpRun(breakpoint.Repeat, 625, 5000, 170*time.Millisecond, true, breakpoint.CauseP99Limit, "p99 170ms over p99_limit 100ms"),
		},
	}
	run := BreakpointRun{Target: "t:1", Method: "pkg.Svc/Do", Plan: plan, Result: res}

	var text bytes.Buffer
	PrintBreakpoint(&text, run)
	if !regexp.MustCompile(`(?m)^\s+probe\s+500\s+500\s`).MatchString(text.String()) {
		t.Errorf("the probe row must show planned 500, sent 500 (500 calls over its 1s):\n%s", text.String())
	}

	var out bytes.Buffer
	if err := WriteBreakpointJSON(&out, run); err != nil {
		t.Fatalf("write: %v", err)
	}
	var doc struct {
		Breakpoint struct {
			Runs []struct {
				Kind    string `json:"kind"`
				SentRPS int    `json:"sent_rps"`
			} `json:"runs"`
		} `json:"breakpoint"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if runs := doc.Breakpoint.Runs; len(runs) != 4 || runs[2].Kind != "probe" || runs[2].SentRPS != 500 {
		t.Errorf("runs %+v; want the third a probe with sent_rps 500", runs)
	}
}
