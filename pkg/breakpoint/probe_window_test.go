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

package breakpoint

import (
	"context"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — RunStep's hold includes its settle, and the settle is
// out of the measurement. A probe's measured part must be the whole
// ProbeHold(from) after the plan's settle, whatever the settle: a probe whose
// settle eats its hold measures nothing and can never confirm recovery. The
// cases: no settle; a settle shorter than the probe (from 100: 5s probe, 2s
// settle); a settle equal to it (from 500: 1s probe, 1s settle); and one
// longer (from 500, 2s settle).
func TestSearch_AProbeMeasuresItsWholeHoldAfterTheSettle(t *testing.T) {
	for _, tc := range []struct {
		from   int
		settle time.Duration
	}{
		{100, 0},
		{100, 2 * time.Second},
		{500, time.Second},
		{500, 2 * time.Second},
	} {
		p := Plan{From: tc.from, To: tc.from * 2, Settle: tc.settle, Hold: 10 * time.Second}
		type ask struct{ settle, hold time.Duration }
		var probes []ask
		run := func(_ context.Context, rps int, settle, hold time.Duration, _ int) (engine.Report, error) {
			if rps == tc.from && hold != p.Hold {
				probes = append(probes, ask{settle, hold})
			}

			return capacity(tc.from*5/4 - 1)(rps), nil
		}
		if _, err := Search(t.Context(), p, run); err != nil {
			t.Fatalf("from %d, settle %v: %v", tc.from, tc.settle, err)
		}
		if len(probes) == 0 {
			t.Fatalf("from %d, settle %v: no probe ran", tc.from, tc.settle)
		}
		for _, got := range probes {
			if got.settle != tc.settle || got.hold-got.settle != ProbeHold(tc.from) {
				t.Errorf("from %d, settle %v: probe asked for settle %v, hold %v (measured %v); want settle %v, measured %v",
					tc.from, tc.settle, got.settle, got.hold, got.hold-got.settle, tc.settle, ProbeHold(tc.from))
			}
		}
	}
}
