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

package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// choiceLines is a call's lines for weighted or zipf over a dataset of three
// records; extra adds keys of its own.
func choiceLines(order string, extra string) string {
	return orderLines("      dataset_order: " + order + "\n" + extra)
}

// Ground: contract — the two new orders and dataset_weights are config API: what
// is written is what the call carries.
func TestParse_DatasetChoiceKeys(t *testing.T) {
	for _, tc := range []struct {
		name        string
		lines       string
		wantOrder   string
		wantWeights []int64
	}{
		{"weighted with weights", choiceLines("weighted", "      dataset_weights: [3, 0, 1]\n"), "weighted", []int64{3, 0, 1}},
		{"weights as a block list", choiceLines("weighted", "      dataset_weights:\n        - 1\n        - 0\n        - 2\n"), "weighted", []int64{1, 0, 2}},
		{"zipf needs no weights", choiceLines("zipf", ""), "zipf", nil},
		{"zipf with a seed", choiceLines("zipf", "      dataset_seed: 42\n"), "zipf", nil},
		{"weighted with a seed", choiceLines("weighted", "      dataset_weights: [1, 1, 1]\n      dataset_seed: 9007199254740991\n"), "weighted", []int64{1, 1, 1}},
		{"weight 0 is a weight", choiceLines("weighted", "      dataset_weights: [0, 0, 5]\n"), "weighted", []int64{0, 0, 5}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := loadDataset(t, t.TempDir(), tc.lines, map[string]string{"users.jsonl": "{}\n{}\n{}\n"})
			if err != nil {
				t.Fatalf("parse: %v", err)
			}

			call := cfg.Load.Calls[0]
			if call.DatasetOrder == nil || *call.DatasetOrder != tc.wantOrder {
				t.Fatalf("DatasetOrder = %v, want %s", call.DatasetOrder, tc.wantOrder)
			}
			if tc.wantWeights == nil {
				if call.DatasetWeights != nil {
					t.Errorf("DatasetWeights = %v, want none: weights left out stay nil", *call.DatasetWeights)
				}

				return
			}
			if call.DatasetWeights == nil {
				t.Fatalf("DatasetWeights = nil, want %v", tc.wantWeights)
			}
			if got := *call.DatasetWeights; len(got) != len(tc.wantWeights) {
				t.Fatalf("DatasetWeights = %v, want %v", got, tc.wantWeights)
			}
			for i := range got {
				if got[i] != tc.wantWeights[i] {
					t.Errorf("DatasetWeights[%d] = %d, want %d", i, got[i], tc.wantWeights[i])
				}
			}
		})
	}
}

// Each wrong combination stops the run before traffic goes out, naming the call
// and the field. No record body appears in any of these messages.
// Ground: contract — config errors before the run; the sentinel is the API.
func TestParse_DatasetChoiceErrors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines string
		files map[string]string
		want  error
	}{
		{"an order that is not one", orderLines("      dataset_order: weighted-ish\n"), nil, config.ErrDatasetOrder},
		{"weighted without weights", choiceLines("weighted", ""), nil, config.ErrWeightedNeedsWeights},
		{"weights without weighted", orderLines("      dataset_weights: [1, 1, 1]\n"), nil, config.ErrWeightsWithoutWeighted},
		{"weights with zipf", choiceLines("zipf", "      dataset_weights: [1, 1, 1]\n"), nil, config.ErrWeightsWithoutWeighted},
		{"weights with random", orderLines("      dataset_order: random\n      dataset_weights: [1, 1, 1]\n"), nil, config.ErrWeightsWithoutWeighted},
		{"weights without a dataset", "      dataset_order: weighted\n      dataset_weights: [1]\n", nil, config.ErrOrderWithoutDataset},
		{"weights of another length", choiceLines("weighted", "      dataset_weights: [1, 2]\n"), nil, config.ErrDatasetWeights},
		{"empty weights", choiceLines("weighted", "      dataset_weights: []\n"), nil, config.ErrDatasetWeights},
		{"all zero weights", choiceLines("weighted", "      dataset_weights: [0, 0, 0]\n"), nil, config.ErrDatasetWeights},
		{"a negative weight", choiceLines("weighted", "      dataset_weights: [1, -2, 3]\n"), nil, config.ErrDatasetWeights},
		{"a weight above 2^53-1", choiceLines("weighted", "      dataset_weights: [1, 2, 9007199254740992]\n"), nil, config.ErrDatasetWeights},
		{"weights summing above 2^53-1", choiceLines("weighted", "      dataset_weights: [9007199254740991, 9007199254740991, 1]\n"), nil, config.ErrDatasetWeights},
		{"weighted with reuse off", choiceLines("weighted", "      dataset_weights: [1, 1, 1]\n      dataset_reuse: false\n"), nil, config.ErrChoiceWithoutReuse},
		{"zipf with reuse off", choiceLines("zipf", "      dataset_reuse: false\n"), nil, config.ErrChoiceWithoutReuse},
		{"an empty dataset file", choiceLines("zipf", ""), map[string]string{"users.jsonl": ""}, config.ErrEmptyDataset},
		{"a missing dataset file", choiceLines("zipf", ""), map[string]string{}, config.ErrReadDataset},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := tc.files
			if files == nil {
				files = map[string]string{"users.jsonl": "{}\n{}\n{}\n"}
			}
			_, err := loadDataset(t, t.TempDir(), tc.lines, files)
			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			if err != nil && !strings.Contains(err.Error(), datasetMethod) {
				t.Errorf("error %q does not name the call's method", err)
			}
		})
	}
}

// A weight that is not a whole number is refused: null, a fraction, a string.
// The message names the key and gives the line.
// Ground: contract — a weight the sampler cannot count exactly is never accepted.
func TestParse_DatasetWeightsThatAreNotWholeNumbers(t *testing.T) {
	for name, list := range map[string]string{
		"a fraction":    "[1, 1.5, 2]",
		"a string":      `["1", 2, 3]`,
		"a null entry":  "[1, ~, 3]",
		"a bool entry":  "[1, true, 3]",
		"not a list":    "{a: 1}",
		"a plain value": "3",
		"no value":      "",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := config.Parse([]byte(datasetYAML(choiceLines("weighted", "      dataset_weights: "+list+"\n"))))
			if !errors.Is(err, config.ErrDatasetWeights) {
				t.Errorf("error = %v, want %v", err, config.ErrDatasetWeights)
			}
			if err != nil && !strings.Contains(err.Error(), "line ") {
				t.Errorf("error %q does not give the line", err)
			}
		})
	}
}

// Ground: contract — a scenario step refuses both new orders by name; the file's
// and the random order keep working there.
func TestParse_StepDatasetChoiceIsRefused(t *testing.T) {
	for _, order := range []string{"weighted", "zipf"} {
		t.Run(order, func(t *testing.T) {
			_, err := config.Parse([]byte(stepsYAML(order)))
			if !errors.Is(err, config.ErrScenario) {
				t.Errorf("error = %v, want %v", err, config.ErrScenario)
			}
			if err != nil && !strings.Contains(err.Error(), "load.calls[0].steps[0]") {
				t.Errorf("error %q does not name the step", err)
			}
		})
	}
	for _, order := range []string{"file", "random"} {
		t.Run(order+" stays allowed", func(t *testing.T) {
			if _, err := config.Parse([]byte(stepsYAML(order))); err != nil {
				t.Errorf("parse: %v", err)
			}
		})
	}
}

// dataset_weights is not a step key yet, so it is refused by name rather than
// read as a typo.
func TestParse_StepDatasetWeightsKeyIsRefused(t *testing.T) {
	_, err := config.Parse([]byte(stepWith("      dataset_weights: [1, 2]\n")))
	if !errors.Is(err, config.ErrScenario) {
		t.Fatalf("error = %v, want %v", err, config.ErrScenario)
	}
	if !strings.Contains(err.Error(), "dataset_weights") {
		t.Errorf("error %q does not name dataset_weights", err)
	}
}

// stepsYAML is a config whose single call has one step with the given order.
func stepsYAML(order string) string {
	return datasetYAML("      steps:\n        - method: wallet.v1.WalletService/GetBalance\n          dataset: users.jsonl\n          dataset_order: " + order + "\n")
}

// stepWith is a config whose single call has one step with the given extra lines.
func stepWith(extra string) string {
	return datasetYAML("      steps:\n        - method: wallet.v1.WalletService/GetBalance\n" + extra)
}

// Ground: contract — nothing changes when no new order is asked for: the keys
// left out keep the file's order and Parse reads no weights.
func TestParse_DatasetChoiceDefaultsUnchanged(t *testing.T) {
	for _, lines := range []string{orderLines(""), orderLines("      dataset_order: file\n"), orderLines("      dataset_order: random\n")} {
		cfg, err := config.Parse([]byte(datasetYAML(lines)))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if cfg.Load.Calls[0].DatasetWeights != nil {
			t.Errorf("DatasetWeights = %v, want nil", *cfg.Load.Calls[0].DatasetWeights)
		}
	}
}
