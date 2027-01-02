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
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — config, step counter and output agree on the exact selected rows, even if never reached.
// The oracle independently selects among the eleven tickets of a three-record Zipf file.
func TestStepChoiceWiringAndReport(t *testing.T) {
	dir := t.TempDir()
	const configFile = "leettest.yaml"
	const seed = 42
	const input = "{}\n\n{}\n{}\n"
	for name, data := range map[string]string{
		"pays.jsonl": input, "ships.jsonl": input,
		configFile: "app:\n  target: {ip: localhost, port: 50051}\nload:\n  calls:\n    - method: " + orderMethod + "\n      rps: 100\n      duration: 150ms\n      scenario: chain\n      steps:\n        - method: " + payOrder + "\n          dataset: pays.jsonl\n          dataset_order: weighted\n          dataset_weights: [0, 7, 0]\n          dataset_seed: 42\n        - method: " + shipOrder + "\n          dataset: ships.jsonl\n          dataset_order: zipf\n          dataset_seed: 42\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.LoadFile(filepath.Join(dir, configFile))
	if err != nil {
		t.Fatal(err)
	}
	// The fixture uses an in-memory sender; no target or load test.
	sender := &stepSender{endsAtTheTick: true}
	report := sdRun(t, cfg, sender)
	const n = 15
	wantPay := make([]int, n)
	wantShip := make([]int, n)
	rng := rand.New(rand.NewPCG(seed, 0x63686f6963657374))
	for i := range n {
		wantPay[i] = 1
		ticket := rng.Uint64N(11)
		if ticket >= 9 {
			wantShip[i] = 2
		} else if ticket >= 6 {
			wantShip[i] = 1
		}
	}
	for _, tc := range []struct {
		m, choice string
		want      []int
	}{{payOrder, "weighted", wantPay}, {shipOrder, "zipf", wantShip}} {
		row := sdMethodRow(t, report, tc.m)
		if got := sender.recordsByIteration("/" + tc.m); !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v, want %v", tc.m, got, tc.want)
		}
		ds := row.Dataset
		count := map[int]int{}
		most := 0
		for _, r := range tc.want {
			count[r]++
			most = max(most, count[r])
		}
		if ds == nil || ds.Choice != tc.choice || ds.Seed != seed || ds.Draws != n || ds.Used != len(count) || ds.UsedMax != most || ds.Once {
			t.Errorf("%s: dataset %v", tc.m, ds)
		}
	}
	// The same rows are assigned even when the head fails. Neither step sends RPCs.
	again := sdRun(t, cfg, &stepSender{failMethod: "/" + orderMethod})
	for _, m := range []string{payOrder, shipOrder} {
		first := sdMethodRow(t, report, m).Dataset
		row := sdMethodRow(t, again, m)
		if row.Sent != 0 || row.Dataset == nil || first == nil || *row.Dataset != *first {
			t.Errorf("%s: failed-head draws %v want %v (0 sends)", m, row.Dataset, first)
		}
	}
	doc := writeJSON(t, JSONRun{Target: "localhost:50051", Outcome: OutcomeComplete, Run: RunReport{Report: again}})
	for _, m := range field(t, doc, "methods").([]any) {
		method := displayMethod(field(t, m, "method").(string))
		if method != payOrder && method != shipOrder {
			continue
		}
		ds := field(t, m, "dataset")
		want := sdMethodRow(t, again, method).Dataset
		if field(t, ds, "order") != want.Choice || field(t, ds, "seed") != float64(seed) || field(t, ds, "used") != float64(want.Used) || field(t, ds, "used_max") != float64(want.UsedMax) || field(t, ds, "reuse") != true {
			t.Errorf("%s: wrong JSON dataset %v", method, ds)
		}
	}
	var out strings.Builder
	PrintReport(&out, "localhost", RunReport{Report: again})
	if !strings.Contains(lineAfterRow(t, out.String(), payOrder), "15 iterations assigned records") {
		t.Errorf("report should count assigned iterations, not requests:\n%s", out.String())
	}
}
