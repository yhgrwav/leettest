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
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract — a low GOMAXPROCS setting alone does not invalidate a run.
// When the generator decides the p99, the exit code and both output formats
// must agree about the run and say whether CPU use or the schedule limited it.
func TestRunReport_GeneratorLate(t *testing.T) {
	const (
		attribution    = "decided the p99 tail"
		scheduleAdvice = "set GOMAXPROCS to 2 or more"
		cpuAdvice      = "raise GOMAXPROCS"
	)

	for _, tc := range []struct {
		name    string
		late    bool
		cpuBusy bool
		limit   string
		detail  string
		advice  string
	}{
		{name: "late with CPU available", late: true, limit: "schedule", detail: "GOMAXPROCS below 2", advice: scheduleAdvice},
		{name: "late with CPU busy", late: true, cpuBusy: true, limit: "gomaxprocs", detail: "GOMAXPROCS 1 of 8 CPUs", advice: cpuAdvice},
		{name: "on time"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := generatorReport(tc.late, tc.cpuBusy)
			result := runResult(run, nil)
			wantExit, wantOutcome := 0, "complete"
			var wantReasons []any
			var wantErr error
			var wantLimit any
			if tc.late {
				wantExit, wantOutcome = 2, "invalid"
				wantReasons = []any{"generator_late"}
				wantErr, wantLimit = ErrInvalidRun, tc.limit
			}
			if !errors.Is(result, wantErr) || exitCode(result) != wantExit {
				t.Errorf("run error %v (exit code %d), want %v (exit code %d)", result, exitCode(result), wantErr, wantExit)
			}

			out := decodeOnly(t, writeGeneratorReport(t, "json", run, result))
			if got := out["outcome"]; got != wantOutcome {
				t.Errorf("outcome = %v, want %q", got, wantOutcome)
			}
			if got, ok := out["invalid_reasons"].([]any); !ok || !slices.Equal(got, wantReasons) {
				t.Errorf("invalid_reasons = %v, want %v", out["invalid_reasons"], wantReasons)
			}
			if got, ok := out["generator_limit"]; !ok || got != wantLimit {
				t.Errorf("generator_limit = %v (present %t), want %v", got, ok, wantLimit)
			}
			passport, _ := out["passport"].(map[string]any)
			if got := passport["gomaxprocs"]; got != float64(1) {
				t.Errorf("passport.gomaxprocs = %v, want 1", got)
			}

			report := writeGeneratorReport(t, "text", run, result)
			if strings.Contains(report, attribution) != tc.late {
				t.Errorf("generator p99 attribution should be present: %t\n%s", tc.late, report)
			}
			if tc.late && !strings.Contains(report, tc.detail) {
				t.Errorf("want generator limit detail %q in:\n%s", tc.detail, report)
			}
			if strings.Contains(report, scheduleAdvice) != (tc.advice == scheduleAdvice) ||
				strings.Contains(report, cpuAdvice) != (tc.advice == cpuAdvice) {
				t.Errorf("want generator advice %q in:\n%s", tc.advice, report)
			}
		})
	}
}

func generatorReport(late, cpuBusy bool) cli.RunReport {
	quantile := func(d time.Duration) metrics.Quantile {
		return metrics.Quantile{Value: d, Exact: true, Defined: true}
	}
	run := cli.RunReport{
		Report: engine.Report{
			Duration: 10 * time.Second, Planned: 10 * time.Second, Sent: 1000,
			Methods: []engine.MethodReport{{
				Method: "/shop.v1.Catalog/Get", Sent: 1000, Latencies: 1000,
				P99: quantile(5 * time.Millisecond), P99WithoutClientWaits: quantile(5 * time.Millisecond),
			}},
			ScheduleNotExact: []string{engine.ScheduleGOMAXPROCS},
		},
		Passport:     &cli.Passport{OS: "linux", Arch: "amd64", NumCPU: 8, GOMAXPROCS: 1},
		GeneratorCPU: &cli.GeneratorCPU{AvailableCores: 1, Counted: 10},
	}
	if late {
		run.Methods[0].P99 = quantile(50 * time.Millisecond)
		run.GeneratorCauseCalls, run.GeneratorTailCalls = 40, 12
		run.StartLagP99, run.StartLagMax = quantile(12*time.Millisecond), 30*time.Millisecond
	}
	if cpuBusy {
		first := 2
		run.GeneratorCPU.BusySeconds = 3
		run.GeneratorCPU.FirstBusy = &first
	}

	return run
}

func writeGeneratorReport(t *testing.T, format string, run cli.RunReport, result error) string {
	t.Helper()

	var stdout bytes.Buffer
	if err := writeReport(&stdout, &cli.Stopper{}, "test", "fake", format, "", run, result); err != nil {
		t.Fatalf("write %s report: %v", format, err)
	}

	return stdout.String()
}
