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
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// The states of a profile's stage.
const (
	// StageComplete: the scheduled interval passed. It says nothing of
	// delivery or of the target.
	StageComplete = "complete"
	// StagePartial: the run stopped inside the interval.
	StagePartial = "partial"
	// StagePending: the run stopped before the interval began.
	StagePending = "pending"
)

// ProfileReport is one call's profile stage by stage. CallIndex counts the
// run's calls from 1.
type ProfileReport struct {
	CallIndex int
	Method    string
	Stages    []StageReport
}

// StageReport is one stage; a call belongs to it by its planned tick, whenever
// it was sent or ended. Start counts from the start of the run. Planned is the
// ticks of the whole stage; Sent, Failed and Samples follow the rules of the
// method's totals and latencies.
type StageReport struct {
	Index    int
	Start    time.Duration
	Duration time.Duration
	FromRPS  int
	ToRPS    int
	Planned  int
	Sent     int
	Failed   int
	Samples  int
	P95      metrics.Quantile
	State    string
}

func (s *Stats) setProfile(int, string, []Stage) {}

func (s *Stats) profileReports(time.Duration, bool) []ProfileReport { return nil }
