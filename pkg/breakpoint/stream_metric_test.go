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
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

// Ground: contract - two independent intervals; only first-message p99 is
// the breakpoint signal. A stream without enough first messages cannot hold.
func TestSearchServerStreamUsesFirstMessageOnly(t *testing.T) {
	s := search{plan: Plan{P99Limit: 50 * time.Millisecond}}
	for _, tc := range []struct {
		name                  string
		first, full           time.Duration
		count                 int64
		wantBroken, undecided bool
	}{
		{"late first", 100 * time.Millisecond, time.Second, 1000, true, false},
		{"long body", 20 * time.Millisecond, time.Second, 1000, false, false},
		{"too few first messages", 20 * time.Millisecond, time.Second, 1, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := engine.MethodReport{Method: "/svc/Watch", Sent: 1000, Streaming: &engine.StreamReport{
				FirstMessage: engine.StreamLatency{Count: tc.count, P99: metrics.Quantile{Defined: true, Exact: true, Value: tc.first}},
				Duration:     engine.StreamLatency{Count: 1000, P99: metrics.Quantile{Defined: true, Exact: true, Value: tc.full}},
			}}
			r := engine.Report{Sent: 1000, Scheduled: 1000, Methods: []engine.MethodReport{m}}
			broken, _, why := s.broken(r, RateStep)
			if broken != tc.wantBroken || (!broken && why.Format != "") != tc.undecided {
				t.Errorf("broken=%v why=%+v, want broken=%v undecided=%v", broken, why, tc.wantBroken, tc.undecided)
			}
		})
	}
}
