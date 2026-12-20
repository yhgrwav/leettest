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
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
)

const trainingMethod = "/training.Catalog/GetItem"

func trainingPassport(hash string) *jsonPassport {
	return &jsonPassport{ConfigSHA256: strings.Repeat(hash, 64), OS: "linux", Arch: "amd64", NumCPU: 4, GOMAXPROCS: 4, GoVersion: "go1.26.0", Labels: map[string]string{"purpose": "training"}}
}

// Invented observations for learning the report format, not benchmark data.
func trainingRun(p99ms int64, hash, date string) JSONReport {
	latency := &jsonQuantile{US: p99ms * 1000, NS: p99ms * 1000000}
	return JSONReport{
		SchemaVersion: JSONSchemaVersion, Mode: ModeRun, LeetTestVersion: "training",
		Target: "training.invalid:50051", Name: "Training data", Outcome: OutcomeComplete, StartedAt: date,
		DurationUS: 10_000_000, PlannedUS: 10_000_000, Passport: trainingPassport(hash), Sent: 1000,
		Schedule: jsonSchedule{Exact: true, NotExactReasons: []string{}},
		Methods: []jsonMethod{{Method: trainingMethod, GRPCMethod: trainingMethod,
			Sent: 1000, Observations: 1000, PlannedRPSLow: 100, PlannedRPSHigh: 100,
			PlannedDurationUS: 10_000_000, Latency: jsonLatency{P99: latency}}},
	}
}

func trainingRuns() (base, revised, different RunFile) {
	return RunFile{Path: "base.json", Report: trainingRun(80, "a", "2026-01-01T10:00:00Z")}, RunFile{Path: "new.json", Report: trainingRun(104, "a", "2026-01-02T10:00:00Z")}, RunFile{Path: "different.json", Report: trainingRun(104, "b", "2026-01-03T10:00:00Z")}
}

func trainingStep(rps, sent, failed int) jsonRunBP {
	report := trainingRun(80, "a", "2026-01-04T10:00:00Z")
	report.Passport = nil
	report.Sent, report.Failed = sent*10, failed
	method := &report.Methods[0]
	method.Sent, method.Observations, method.Failed = report.Sent, report.Sent, failed
	method.PlannedRPSLow, method.PlannedRPSHigh = rps, rps
	return jsonRunBP{Kind: "step", PlannedRPS: rps, SentRPS: sent, Report: report}
}

func trainingSearches() (late, valid SearchFile) {
	first, second, third := trainingStep(100, 100, 0), trainingStep(200, 200, 0), trainingStep(300, 300, 60)
	third.Broken, third.Why = true, ptrTo("errors")
	probe := trainingStep(100, 100, 0)
	probe.Kind, probe.Recovered = "probe", ptrTo(true)
	probe.Report.DurationUS = breakpoint.ProbeHold(100).Microseconds()
	probe.Report.PlannedUS = probe.Report.DurationUS
	probe.Report.Sent = breakpoint.ProbeCalls
	probeMethod := &probe.Report.Methods[0]
	probeMethod.Sent, probeMethod.Observations = probe.Report.Sent, probe.Report.Sent
	probeMethod.PlannedDurationUS = probe.Report.PlannedUS
	repeated := trainingStep(300, 300, 60)
	repeated.Kind, repeated.Broken, repeated.Why = "repeat", true, ptrTo("errors")
	validReport := BreakpointReport{
		SchemaVersion: JSONSchemaVersion, Mode: ModeBreakpoint, LeetTestVersion: "training",
		Target: "training.invalid:50051", Name: "Training data", Method: strings.TrimPrefix(trainingMethod, "/"),
		StartedAt: "2026-01-04T10:00:00Z", Passport: trainingPassport("c"),
		Breakpoint: jsonBreakpoint{Outcome: "broke", HeldRPS: rate(200), BrokeRPS: rate(300),
			ErrorsLimit: "1%", RateUnit: "calls", Why: ptrTo("errors"), Runs: []jsonRunBP{first, second, third, probe, repeated}},
	}
	invalidStep := trainingStep(100, 75, 0)
	invalidStep.Why = ptrTo("generator")
	invalidStep.Report.InvalidReasons = []string{}
	invalidStep.Report.TailWaitCause = ptrTo("generator")
	invalidStep.Report.NotSent, invalidStep.Report.NotSentGenerator = 250, 250
	invalidMethod := &invalidStep.Report.Methods[0]
	invalidMethod.NotSent, invalidMethod.NotSentGenerator = 250, 250
	invalidReport := validReport
	invalidReport.StartedAt = "2026-01-03T10:00:00Z"
	invalidReport.InvalidReasons = []string{}
	invalidReport.Breakpoint = jsonBreakpoint{Outcome: "run_limit", BrokeRPS: rate(100), ErrorsLimit: "1%", RateUnit: "calls", Why: ptrTo("generator"), Runs: []jsonRunBP{invalidStep}}
	return SearchFile{Path: "late.json", Report: invalidReport}, SearchFile{Path: "capacity.json", Report: validReport}
}

// SaveOnboarding writes only to a newly created directory; existing paths are
// never reused and the user may inspect or compare the reports independently.
func SaveOnboarding(dir string) error {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return err
	}
	base, revised, different := trainingRuns()
	late, valid := trainingSearches()
	for _, file := range []struct {
		name   string
		report any
	}{{base.Path, base.Report}, {revised.Path, revised.Report}, {different.Path, different.Report}, {late.Path, late.Report}, {valid.Path, valid.Report}} {
		raw, err := json.MarshalIndent(file.report, "", "  ")
		if err != nil {
			return err
		}
		if err := writeTrainingReport(filepath.Join(dir, file.name), append(raw, '\n')); err != nil {
			return err
		}
	}
	return nil
}

func writeTrainingReport(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}
