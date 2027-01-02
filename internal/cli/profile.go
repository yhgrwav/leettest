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
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

type jsonProfile struct {
	CallIndex int         `json:"call_index"`
	Stages    []jsonStage `json:"stages"`
}

// A saved-report comparison does not use this new scenario breakdown or the
// new stage counts. Ignore them on read, without retaining untrusted data;
// the existing method profile's historical fields still decode normally.
type jsonScenarioProfile struct {
	CallIndex int                 `json:"call_index"`
	Stages    []jsonScenarioStage `json:"stages"`
}

func (p *jsonScenarioProfile) UnmarshalJSON([]byte) error {
	*p = jsonScenarioProfile{}
	return nil
}

// An ignored saved profile must not become an empty object on re-encoding.
func (p jsonScenarioProfile) IsZero() bool {
	return p.CallIndex == 0 && p.Stages == nil
}

type jsonProfileCount int

func (p *jsonProfileCount) UnmarshalJSON([]byte) error {
	*p = -1
	return nil
}

// Negative is the ignored-input sentinel, not a count. A generated zero must
// still be explicit in the report, including a wholly warm-up stage.
func (p jsonProfileCount) IsZero() bool { return p < 0 }

func profileCount(n *int) *jsonProfileCount {
	if n == nil {
		return nil
	}
	v := jsonProfileCount(*n)
	return &v
}

type jsonStage struct {
	Index           int               `json:"index"`
	StartUS         int64             `json:"start_us"`
	DurationUS      int64             `json:"duration_us"`
	FromRPS         int               `json:"from_rps"`
	ToRPS           int               `json:"to_rps"`
	Planned         int               `json:"planned"`
	MeasuredPlanned *jsonProfileCount `json:"measured_planned,omitzero"`
	Sent            int               `json:"sent"`
	Failed          int               `json:"failed"`
	Samples         int               `json:"samples"`
	// P95US is null without samples; with P95LowerBound the p95 is above it.
	P95US         *int64 `json:"p95_us"`
	P95LowerBound bool   `json:"p95_lower_bound"`
	State         string `json:"state"`
}

// A scenario's profile has the same units of time, but the counters and
// planned rate describe iterations, and results include a first-step not sent.
// This separate shape keeps the historical method profile's schema exact.
type jsonScenarioStage struct {
	Index           int               `json:"index"`
	StartUS         int64             `json:"start_us"`
	DurationUS      int64             `json:"duration_us"`
	FromRPS         int               `json:"from_rps"`
	ToRPS           int               `json:"to_rps"`
	Planned         int               `json:"planned"`
	MeasuredPlanned *jsonProfileCount `json:"measured_planned,omitzero"`
	Iterations      int               `json:"iterations"`
	Sent            int               `json:"sent"`
	Failed          int               `json:"failed"`
	Samples         int               `json:"samples"`
	P95US           *int64            `json:"p95_us"`
	P95LowerBound   bool              `json:"p95_lower_bound"`
	State           string            `json:"state"`
}

// addProfiles puts a call's rate profile on its method, or an entire scenario's
// iteration profile on the scenario itself. Head/step RPC rows do not duplicate it.
func addProfiles(methods []jsonMethod, scenarios []jsonScenario, profiles []engine.ProfileReport) {
	for _, p := range profiles {
		if p.Scenario != "" {
			i := slices.IndexFunc(scenarios, func(s jsonScenario) bool { return s.Name == p.Scenario })
			if i >= 0 {
				profile := scenarioProfileJSON(p)
				scenarios[i].Profile = &profile
			}
			continue
		}
		i := slices.IndexFunc(methods, func(m jsonMethod) bool { return m.Method == p.Method })
		if i >= 0 {
			profile := profileJSON(p)
			methods[i].Profile = &profile
		}
	}
}

func profileJSON(p engine.ProfileReport) jsonProfile {
	stages := make([]jsonStage, len(p.Stages))
	for k, s := range p.Stages {
		stages[k] = jsonStage{
			Index: s.Index, StartUS: micros(s.Start), DurationUS: micros(s.Duration),
			FromRPS: s.FromRPS, ToRPS: s.ToRPS, Planned: s.Planned,
			MeasuredPlanned: profileCount(s.MeasuredPlanned),
			Sent:            s.Sent, Failed: s.Failed, Samples: s.Samples, State: s.State,
		}
		if s.P95.Defined {
			us := micros(s.P95.Value)
			stages[k].P95US, stages[k].P95LowerBound = &us, !s.P95.Exact
		}
	}
	return jsonProfile{CallIndex: p.CallIndex, Stages: stages}
}

func scenarioProfileJSON(p engine.ProfileReport) jsonScenarioProfile {
	stages := make([]jsonScenarioStage, len(p.Stages))
	for k, s := range p.Stages {
		stages[k] = jsonScenarioStage{
			Index: s.Index, StartUS: micros(s.Start), DurationUS: micros(s.Duration),
			FromRPS: s.FromRPS, ToRPS: s.ToRPS, Planned: s.Planned,
			MeasuredPlanned: profileCount(s.MeasuredPlanned),
			Sent:            s.Sent, Failed: s.Failed, Samples: s.Samples, State: s.State,
		}
		if s.Iterations != nil {
			stages[k].Iterations = *s.Iterations
		}
		if s.P95.Defined {
			us := micros(s.P95.Value)
			stages[k].P95US, stages[k].P95LowerBound = &us, !s.P95.Exact
		}
	}
	return jsonScenarioProfile{CallIndex: p.CallIndex, Stages: stages}
}

// printProfiles is the stages of each profile call. A moving rate is written as
// from->to, never as one rate.
func printProfiles(w io.Writer, profiles []engine.ProfileReport) {
	for _, p := range profiles {
		l := reportLang(w)
		rateUnit, sentLabel := "rps", l.text("sent")
		if p.Scenario != "" {
			reportf(w, "\nstages of scenario %s (call %d), by planned iteration tick\n", p.Scenario, p.CallIndex)
			rateUnit, sentLabel = l.text("iterations/s"), l.text("started")
		} else {
			reportf(w, "\nstages of %s (call %d), by planned time\n", displayMethod(p.Method), p.CallIndex)
		}
		fmt.Fprintf(w, "  %3s %s %s %s %s %s %s %s %9s %s\n", "#",
			padLeft(l.text("start"), 8), padLeft(l.text("for"), 8), padLeft(rateUnit, 12), padLeft(l.text("planned"), 8),
			padLeft(sentLabel, 8), padLeft(l.text("failed"), 8), padLeft(l.text("samples"), 8), "p95", l.text("state"))
		few, warmed := false, false
		for _, s := range p.Stages {
			rate := strconv.Itoa(s.FromRPS)
			if s.ToRPS != s.FromRPS {
				rate += "->" + strconv.Itoa(s.ToRPS)
			}
			p95 := formatQuantile(s.P95)
			if s.Samples > 0 && s.Samples < int(metrics.MinCount(0.95)) {
				p95, few = p95+"*", true
			}
			reportf(w, "  %3d %8s %8s %12s %8d %8d %8d %8d %9s %s\n",
				s.Index, stageTime(s.Start), stageTime(s.Duration), rate,
				s.Planned, s.Sent, s.Failed, s.Samples, p95, l.text(s.State)) // lang:key
			if s.MeasuredPlanned != nil {
				reportf(w, "    measured planned: %d\n", *s.MeasuredPlanned)
				warmed = true
			}
			if p.Scenario != "" && s.Iterations != nil {
				reportf(w, "    iteration results: %d\n", *s.Iterations)
			}
		}
		if warmed {
			reportf(w, "  planned includes warm-up; sent or started, failed and samples exclude it\n")
		}
		if p.Scenario != "" {
			reportf(w, "  started and failed count whole iterations; an unsent first step counts only in results\n")
		}
		if few {
			reportf(w, "  * fewer than %d samples: too few observations for a p95\n", metrics.MinCount(0.95))
		}
	}
}

// stageTime is a stage's start or length as the config writes it.
func stageTime(d time.Duration) string {
	if d == 0 {
		return "0s"
	}

	return d.String()
}
