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

// Ground: contract — merged and aliased values obey exactly the raw scalar/list
// rules of their explicit counterparts, before the YAML decoder can coerce them.
func TestInheritedDatasetChoiceValues(t *testing.T) {
	const method = datasetMethod
	callYAML := func(fields string) string { return datasetYAML("      <<:\n        dataset: rows\n" + fields) }
	stepYAML := func(fields string) string {
		return datasetYAML("      <<:\n        scenario: chain\n        steps:\n          - method: " + method + "\n            dataset: rows\n" + strings.ReplaceAll(fields, "        ", "            "))
	}
	aliasYAML := func(fields string) string {
		return datasetYAML("      data: &step\n        method: " + method + "\n        dataset: rows\n" + fields + "      scenario: chain\n      steps:\n        - *step\n")
	}
	wrap := func(s string) string {
		return "<<:\n  " + strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(s, "\n"), "\n"), "\n", "\n  ") + "\n"
	}
	for _, shape := range []struct {
		name string
		fn   func(string) string
	}{
		{"call", callYAML}, {"step inherited by call merge", stepYAML}, {"step mapping alias", aliasYAML}, {"root merge", func(s string) string { return wrap(stepYAML(s)) }},
	} {
		t.Run(shape.name, func(t *testing.T) {
			for _, bad := range []struct {
				fields string
				want   error
			}{
				{"        dataset_order: null\n", config.ErrDatasetOrder},
				{"        dataset_order: ~\n", config.ErrDatasetOrder},
				{"        dataset_order: !!null ~\n", config.ErrDatasetOrder},
				{"        dataset_order: zipf\n        dataset_weights: null\n", config.ErrDatasetWeights},
				{"        dataset_order: zipf\n        dataset_weights: ~\n", config.ErrDatasetWeights},
				{"        dataset_order: zipf\n        dataset_seed: null\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: 1.5\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: \"1\"\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: !!str 1\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: true\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: -1\n", config.ErrDatasetSeed},
				{"        dataset_order: zipf\n        dataset_seed: 9007199254740992\n", config.ErrDatasetSeed},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,\"3\"]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,1.5]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,null]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,true]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,!!str 3]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1, &v 1.5, *v]\n", config.ErrDatasetWeights},
				{"        dataset_order: weighted\n        dataset_weights: [1,2,9007199254740991]\n", config.ErrDatasetWeights},
			} {
				_, err := config.Parse([]byte(shape.fn(bad.fields)))
				if !errors.Is(err, bad.want) {
					t.Errorf("%s: %v, want %v", bad.fields, err, bad.want)
				}
			}
			for _, fields := range []string{
				"        dataset_order: file\n",
				"        dataset_order: zipf\n        dataset_seed: 9007199254740991\n",
				"        dataset_order: weighted\n        dataset_weights: [0, &w 7, *w]\n        dataset_seed: 0\n",
			} {
				if _, err := config.Parse([]byte(shape.fn(fields))); err != nil {
					t.Errorf("valid fields %s: %v", fields, err)
				}
			}
		})
	}
}

// Ground: boundary — request payload keys must never be treated as configuration.
// An anchored list only becomes typed when a real dataset option references it.
func TestInheritedDatasetChoicePayloadBoundary(t *testing.T) {
	raw := datasetYAML("      data: {dataset_format: null, dataset_order: null, dataset_seed: \"x\", dataset_weights: &payload [1,2,\"3\"]}\n")
	if _, err := config.Parse([]byte(raw)); err != nil {
		t.Fatalf("request data rejected: %v", err)
	}
	raw += "      scenario: chain\n      steps:\n        - method: " + datasetMethod + "\n          dataset: rows\n          dataset_order: weighted\n          dataset_weights: *payload\n"
	if _, err := config.Parse([]byte(raw)); !errors.Is(err, config.ErrDatasetWeights) {
		t.Errorf("aliased invalid weights: %v", err)
	}
}
