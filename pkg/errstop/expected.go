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

package errstop

import (
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/share"
)

// OutcomeSource also provides a projection of unexpected outcomes onto the same report rows.
type OutcomeSource interface {
	Source
	RecentOutcomeWindows([]engine.Recent, []engine.Recent, time.Time, int) ([]engine.Recent, []engine.Recent)
}

// NewGuards evaluates both independent protections on a single ticker. When both
// would trip the earlier, transport-based stop wins. Neither runs when disabled.
func NewGuards(src OutcomeSource, old, unexpected share.Percent, trip func(Trip)) *Watch {
	if unexpected.Thousandths <= 0 || unexpected.Thousandths >= scale {
		return New(src, old, trip)
	}
	return &Watch{src: src, limit: old, onTrip: trip, extra: src, extraLimit: unexpected}
}

func (w *Watch) judgeBoth(now time.Time) bool {
	w.window, w.extraWindow = w.extra.RecentOutcomeWindows(w.window, w.extraWindow, now, Window)
	progress := w.src.Progress(now)
	old, oldWins := Judge(w.window, w.limit)
	oldWins = oldWins && w.limit.Thousandths > 0 && w.limit.Thousandths < scale
	next, newTrips := Judge(w.extraWindow, w.extraLimit)
	if !oldWins && !newTrips {
		return false
	}
	tr := Trip{At: progress.Elapsed, InFlight: progress.InFlight}
	if oldWins {
		tr.Method, tr.Total, tr.Failed, tr.Limit = old.Method, old.Total, old.Failed, w.limit
		for _, v := range w.extraWindow {
			if v.Method == old.Method {
				n := v.Failed
				tr.Unexpected = &n
				break
			}
		}
	} else {
		n := next.Failed
		tr.Method, tr.Total, tr.Limit, tr.Unexpected, tr.UnexpectedStop = next.Method, next.Total, w.extraLimit, &n, true
		for _, v := range w.window {
			if v.Method == next.Method {
				tr.Failed = v.Failed
				break
			}
		}
	}
	w.tripped = true
	w.onTrip(tr)
	return true
}
