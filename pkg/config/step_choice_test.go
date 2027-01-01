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

func choiceStepFields(order, more string) string {
	return "          dataset: users.jsonl\n          dataset_order: " + order + "\n" + more
}

// Ground: contract — calls and steps share the grammar, including the largest exact seed and total.
func TestStepChoiceAcceptsOrders(t *testing.T) {
	for _, fields := range []string{
		choiceStepFields("weighted", "          dataset_weights: [0, 9007199254740991, 0]\n          dataset_seed: 0\n"),
		choiceStepFields("zipf", "          dataset_seed: 9007199254740991\n"),
		choiceStepFields("zipf", ""),
		choiceStepFields("file", ""),
		choiceStepFields("random", "          dataset_seed: 42\n"),
	} {
		cfg, err := loadStepDataset(t, stepWith(fields), map[string]string{"users.jsonl": "{}\n\n{}\n{}\n"})
		if err != nil {
			t.Errorf("%s: %v", fields, err)
			continue
		}
		if len(cfg.Load.Calls[0].Steps[0].Records) != 3 {
			t.Error("wrong number of records")
		}
	}
}

// Ground: contract — invalid config must be rejected before load and use the exact step path.
func TestStepChoiceRefusesInvalidWeights(t *testing.T) {
	cases := []struct {
		fields string
		want   error
	}{
		{choiceStepFields("weighted", ""), config.ErrWeightedNeedsWeights},
		{choiceStepFields("zipf", "          dataset_weights: [1,2,3]\n"), config.ErrWeightsWithoutWeighted},
		{choiceStepFields("file", "          dataset_weights: [1,2,3]\n"), config.ErrWeightsWithoutWeighted},
		{"          dataset_weights: [1,2,3]\n", config.ErrOrderWithoutDataset},
		{choiceStepFields("weighted", "          dataset_weights: [1,2]\n"), config.ErrDatasetWeights},
		{choiceStepFields("weighted", "          dataset_weights: [1,2,3,4]\n"), config.ErrDatasetWeights},
		{choiceStepFields("zipf", "          dataset_seed: -1\n"), config.ErrDatasetSeed},
		{choiceStepFields("zipf", "          dataset_seed: 9007199254740992\n"), config.ErrDatasetSeed},
		{choiceStepFields("zipf", "          dataset_seed: 1.5\n"), config.ErrDatasetSeed},
		{choiceStepFields("zipf", "          dataset_reuse: false\n"), config.ErrScenario},
		{choiceStepFields("zipf", "          dataset_reuse: true\n"), config.ErrScenario},
	}
	for _, list := range []string{"[]", "[0,0,0]", "[-1,0,1]", "[1,2,9007199254740992]", "[9007199254740991,1,0]", "[1.2,2,3]", "[1,2,\"3\"]", "[1,2,null]", "[1,2,true]", "null", "~", " &a ~", "{x: 1}", "42"} {
		cases = append(cases, struct {
			fields string
			want   error
		}{choiceStepFields("weighted", "          dataset_weights: "+list+"\n"), config.ErrDatasetWeights})
	}
	for _, tc := range cases {
		_, err := loadStepDataset(t, stepWith(tc.fields), map[string]string{"users.jsonl": "{}\n\n{}\n{}\n"})
		if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), "load.calls[0].steps[0]") {
			t.Errorf("%s: %v, want %v with step path", tc.fields, err, tc.want)
		}
	}
}
