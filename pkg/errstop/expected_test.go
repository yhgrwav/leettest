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

package errstop_test

import (
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
)

type bothSources struct {
	*fake
	unexpected []engine.Recent
}

func (f *bothSources) RecentOutcomeWindows(a, b []engine.Recent, now time.Time, seconds int) (transportWindow, unexpectedWindow []engine.Recent) {
	return f.Recent(a, now, seconds), append(b[:0], f.unexpected...)
}

// Ground: boundary — both protections use independent numerators and one deterministic stop decision.
func TestExpectedStatusesStops(t *testing.T) {
	for _, tc := range []struct {
		old, new                  string
		failed, unexpected, total int
		stop, newWon              bool
	}{
		{"5%", "5%", 2, 2, 20, true, false}, {"5%", "5%", 0, 2, 20, true, true}, {"5%", "5%", 2, 0, 20, true, false},
		{"100%", "5%", 2, 2, 40, false, false}, {"100%", "100%", 4, 4, 4, false, false}, {"100%", "3%", 1, 1, 1, false, false},
	} {
		src := &bothSources{fake: &fake{windows: [][]engine.Recent{one(tc.failed, tc.total)}, progress: []engine.Progress{{}}}, unexpected: one(tc.unexpected, tc.total)}
		var trips []errstop.Trip
		w := errstop.NewGuards(src, percent(t, tc.old), percent(t, tc.new), func(t errstop.Trip) { trips = append(trips, t) })
		got := w != nil && w.Tick(time.Unix(123, 0))
		if got != tc.stop {
			t.Errorf("%+v: stop %v", tc, got)
			continue
		}
		if got {
			w.Tick(time.Unix(124, 0))
			if len(trips) != 1 {
				t.Fatalf("trips %+v", trips)
			}
			tr := trips[0]
			if tr.UnexpectedStop != tc.newWon || tr.Unexpected == nil || *tr.Unexpected != tc.unexpected || tr.Failed != tc.failed || tr.Total != tc.total {
				t.Errorf("%+v: trip %+v", tc, tr)
			}
		}
	}
}
