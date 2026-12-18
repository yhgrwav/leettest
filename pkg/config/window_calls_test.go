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

package config

import (
	"math"
	"testing"
	"time"
)

// Ground: boundary — windowCalls feeds the "enough calls for a p99" check, and
// validate puts no upper bound on from/to/rps, so the products can reach int64
// overflow. An end-to-end run cannot drive rps to billions reliably; the
// saturation boundaries are checked here.
func TestWindowCalls(t *testing.T) {
	const saturates = int64(math.MaxInt64) / 2
	// Whole-seconds threshold for a 2s window: rps over MaxInt64/2/2 saturates.
	const wholeThreshold = int64(math.MaxInt64) / 2 / 2

	for _, tc := range []struct {
		name   string
		rps    int64
		window time.Duration
		want   int64
	}{
		{"zero window is zero calls", 100, 0, 0},
		{"whole seconds", 100, 3 * time.Second, 300},
		{"sub-second window is the fractional share", 1000, 250 * time.Millisecond, 250},
		{"sub-second rounds down", 3, 500 * time.Millisecond, 1},
		{"whole and fractional", 100, 2500 * time.Millisecond, 250},
		{"at the whole-seconds threshold is the exact product", wholeThreshold, 2 * time.Second, wholeThreshold * 2},
		{"past the whole-seconds threshold saturates", wholeThreshold + 1, 2 * time.Second, saturates},
		{"whole-seconds product overflows int64", int64(math.MaxInt64)/2 + 1, 2 * time.Second, saturates},
		{"large rps with a fractional window that fits", 1000000000, 1500 * time.Millisecond, 1500000000},
		// rps exactly at MaxInt64/frac: the product still fits, no saturation.
		{"at the fractional threshold is the exact share", 18446744073, 500 * time.Millisecond, 9223372036},
		{"fractional product overflows in a sub-second window", 10000000000, 999999999 * time.Nanosecond, saturates},
		{"fractional product overflows beside whole seconds", 10000000000, 1999999999 * time.Nanosecond, saturates},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := windowCalls(tc.rps, tc.window); got != tc.want {
				t.Errorf("windowCalls(%d, %v) = %d, want %d", tc.rps, tc.window, got, tc.want)
			}
		})
	}
}

// Ground: boundary — the overflow reached validation itself: a search whose
// first step sends billions of calls in a sub-second window was refused with a
// negative call count. With the fractional guard the count saturates and the
// search is accepted, as the true count is far above a p99's minimum.
func TestBreakpoint_HugeRateSubSecondFirstStepIsAccepted(t *testing.T) {
	yaml := `
app:
  target:
    ip: localhost
    port: 50051
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 10000000000
    to: 10000000000
    settle: 0s
    hold: 999999999ns
`
	if _, err := Parse([]byte(yaml)); err != nil {
		t.Fatalf("Parse(huge-rate sub-second search) = %v, want accepted: the first step sends ~1e10 calls, enough for a p99", err)
	}
}
