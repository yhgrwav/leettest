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
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

// Ground: contract - text and JSON preserve the unit and expose explicit zero.
func TestStreamPassOutput(t *testing.T) {
	cases := []struct {
		r      threshold.Result
		fields map[string]string
		words  []string
	}{
		{threshold.Result{Key: threshold.UnexpectedBreaks, LimitCount: new(0), Count: new(1), Verdict: threshold.VerdictFail}, map[string]string{"limit_count": "0", "value_count": "1"}, []string{"<= 0", "1"}},
		{threshold.Result{Key: threshold.MessagesPerSecond, LimitRate: new(5.5), Rate: new(5.5), Verdict: threshold.VerdictPass}, map[string]string{"limit_messages_per_second": "5.5", "value_messages_per_second": "5.5"}, []string{">= 5.5 msg/s", "5.5 msg/s"}},
		{threshold.Result{Key: threshold.GapP95, Limit: time.Millisecond, Value: metrics.Quantile{Defined: true, Exact: true, Value: time.Millisecond}, Verdict: threshold.VerdictPass}, map[string]string{"limit_us": "1000"}, []string{"<= 1ms", "1ms"}},
	}
	for _, tc := range cases {
		b, err := json.Marshal(jsonThresholdOf(&tc.r))
		if err != nil {
			t.Fatal(err)
		}
		var row map[string]json.RawMessage
		if err = json.Unmarshal(b, &row); err != nil {
			t.Fatal(err)
		}
		for key, want := range tc.fields {
			if got := string(row[key]); got != want {
				t.Errorf("%s %s=%q, want %s", tc.r.Key, key, got, want)
			}
		}
		cells := thresholdCells(English, &tc.r, nil)
		for _, want := range tc.words {
			if !strings.Contains(strings.Join(cells, "\t"), want) {
				t.Errorf("%s missing %s: %v", tc.r.Key, want, cells)
			}
		}
	}
	unary, _ := json.Marshal(jsonThresholdOf(&threshold.Result{Key: threshold.P99, Limit: time.Millisecond}))
	var row map[string]json.RawMessage
	if err := json.Unmarshal(unary, &row); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"limit_count", "value_count", "limit_messages_per_second", "value_messages_per_second"} {
		if got := string(row[key]); got != "null" {
			t.Errorf("unary report %s = %q; want explicit null", key, got)
		}
	}
}
