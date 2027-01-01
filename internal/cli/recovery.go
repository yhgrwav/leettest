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
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// jsonRecovery is output-only. Saved reports are allowed to contain any
// syntactically valid additive shape; other commands ignore this evidence.
type jsonRecovery struct {
	CallIndex         int                  `json:"call_index"`
	Method            string               `json:"method"`
	SpikeStage        int                  `json:"spike_stage"`
	WindowUS          int64                `json:"window_us"`
	TolerancePercent  string               `json:"tolerance_percent"`
	BaselineSamples   int                  `json:"baseline_samples"`
	BaselineP99LowNS  *int64               `json:"baseline_p99_low_ns"`
	BaselineP99HighNS *int64               `json:"baseline_p99_high_ns"`
	SpikePlanned      int                  `json:"spike_planned"`
	SpikeSent         int                  `json:"spike_sent"`
	SpikeFailed       int                  `json:"spike_failed"`
	PostTailNS        int64                `json:"post_tail_ns"`
	Status            string               `json:"status"`
	ConfirmationUS    *int64               `json:"confirmation_us"`
	Reason            string               `json:"reason"`
	Windows           []jsonRecoveryWindow `json:"windows"`
}

func (r jsonRecovery) IsZero() bool { return r.Status == "" }
func (r *jsonRecovery) UnmarshalJSON(_ []byte) error {
	*r = jsonRecovery{}
	return nil
}

type jsonRecoveryWindow struct {
	Phase     string  `json:"phase"`
	Index     int     `json:"index"`
	StartNS   int64   `json:"start_ns"`
	WidthNS   int64   `json:"width_ns"`
	Planned   int     `json:"planned"`
	Sent      int     `json:"sent"`
	Failed    int     `json:"failed"`
	Samples   int     `json:"samples"`
	P99LowNS  *int64  `json:"p99_low_ns"`
	P99HighNS *int64  `json:"p99_high_ns"`
	Quality   string  `json:"quality"`
	Relation  *string `json:"relation"`
}

func recoveryAnalysis(run RunReport) *engine.RecoveryAnalysis {
	if run.Recovery == nil {
		return nil
	}
	// The established invalidity reasons apply even if the bounded ledger
	// happened to see good windows. Missing limits of an incomplete run do
	// not erase an already confirmed observation before graceful stop.
	invalid := run.CapHit != nil || run.RequestRejected || FlowsStarved(run) || GeneratorLate(run) ||
		(!run.Incomplete && threshold.Overall(run.Thresholds) == threshold.VerdictUnknown)
	return engine.EvaluateRecovery(run.Report, run.ClockStepBefore, run.ClockStepAfter, ClockTooCoarse(run), invalid)
}

func recoveryNanos(d *time.Duration) *int64 {
	if d == nil {
		return nil
	}
	return new(d.Nanoseconds())
}

func recoveryJSON(run RunReport) jsonRecovery {
	a := recoveryAnalysis(run)
	if a == nil {
		return jsonRecovery{}
	}
	out := jsonRecovery{
		CallIndex: a.CallIndex, Method: a.Method, SpikeStage: a.SpikeStage, WindowUS: micros(a.Window),
		TolerancePercent: a.TolerancePercent, BaselineSamples: a.BaselineSamples,
		BaselineP99LowNS: recoveryNanos(a.BaselineLow), BaselineP99HighNS: recoveryNanos(a.BaselineHigh),
		SpikePlanned: a.SpikePlanned, SpikeSent: a.SpikeSent, SpikeFailed: a.SpikeFailed,
		PostTailNS: a.PostTail.Nanoseconds(), Status: a.Status, Reason: a.Reason,
		Windows: make([]jsonRecoveryWindow, 0, len(a.Windows)),
	}
	if a.Confirmation != nil {
		out.ConfirmationUS = new(micros(*a.Confirmation))
	}
	for _, w := range a.Windows {
		row := jsonRecoveryWindow{Phase: w.Phase, Index: w.Index, StartNS: w.Start.Nanoseconds(), WidthNS: w.Width.Nanoseconds(),
			Planned: w.Planned, Sent: w.Sent, Failed: w.Failed, Samples: w.Samples, P99LowNS: recoveryNanos(w.P99Low), P99HighNS: recoveryNanos(w.P99High), Quality: w.Quality}
		if w.Relation != "" {
			row.Relation = new(w.Relation)
		}
		out.Windows = append(out.Windows, row)
	}
	return out
}

func recoveryRange(low, high *time.Duration) string {
	if low == nil || high == nil {
		return "-"
	}
	return fmt.Sprintf("[%d, %d] ns", low.Nanoseconds(), high.Nanoseconds())
}

func recoveryLabel(l ReportLanguage, code string) string {
	if code == "" {
		return "-"
	}
	text, ok := recoveryWords[code]
	if !ok {
		return l.text("unknown recovery evidence")
	}
	return l.text(text)
}

func printRecovery(w io.Writer, run RunReport) {
	a := recoveryAnalysis(run)
	if a == nil {
		return
	}
	l := reportLang(w)
	reportf(w, "\nrecovery after load spike (client observation):\n")
	reportf(w, "  %s (call %d, spike stage %d), window %s, tolerance %s\n", displayMethod(a.Method), a.CallIndex, a.SpikeStage, formatDuration(a.Window), a.TolerancePercent)
	reportf(w, "  baseline: %d samples, p99 %s; spike: planned %d, sent %d, failed %d\n", a.BaselineSamples, recoveryRange(a.BaselineLow, a.BaselineHigh), a.SpikePlanned, a.SpikeSent, a.SpikeFailed)
	reportf(w, "  excluded final partial window: %s\n", formatDuration(a.PostTail))
	confirmation := "-"
	if a.Confirmation != nil {
		confirmation = formatDuration(*a.Confirmation)
	}
	reportf(w, "  %s; confirmation after spike: %s; %s\n", recoveryLabel(l, a.Status), confirmation, recoveryLabel(l, a.Reason))
	for _, window := range a.Windows {
		reportf(w, "  %s window %d: start %s, width %s, planned %d, sent %d, failed %d, samples %d, p99 %s, %s, %s\n",
			recoveryLabel(l, window.Phase), window.Index, formatDuration(window.Start), formatDuration(window.Width), window.Planned, window.Sent, window.Failed, window.Samples, recoveryRange(window.P99Low, window.P99High), recoveryLabel(l, window.Quality), recoveryLabel(l, window.Relation))
	}
}
