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

// Ground: contract — block style is a YAML string, not a coerced scalar.
// Preserve the decoder's literal/folded value (including its chomp indicator)
// for explicit, merged and aliased dataset selectors.
func TestDatasetSelectorBlockStrings(t *testing.T) {
	stepHead := "      scenario: chain\n      steps:\n        - method: " + datasetMethod + "\n"
	fields := "dataset: rows\ndataset_format: |-\n  csv\ndataset_order: >-\n  zipf\n"
	indent := func(n int, s string) string {
		pad := strings.Repeat(" ", n)
		return pad + strings.ReplaceAll(strings.TrimSuffix(s, "\n"), "\n", "\n"+pad) + "\n"
	}
	for _, tc := range []struct {
		name, raw string
		step      bool
	}{
		{"explicit call", datasetYAML(indent(6, fields)), false},
		{"merged call", datasetYAML("      <<:\n" + indent(8, fields)), false},
		{"explicit step", datasetYAML(stepHead + indent(10, fields)), true},
		{"aliased step", datasetYAML("      data: &step\n        method: " + datasetMethod + "\n" + indent(8, fields) + "      scenario: chain\n      steps:\n        - *step\n"), true},
		{"aliased values", datasetYAML("      data:\n        choice: &choice >-\n          zipf\n        format: &format |-\n          csv\n" + stepHead + "          dataset: rows\n          dataset_format: *format\n          dataset_order: *choice\n"), true},
		{"explicit str tags", datasetYAML(indent(6, strings.ReplaceAll(strings.ReplaceAll(fields, "|-", "!!str |-"), ">-", "!!str >-"))), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse([]byte(tc.raw))
			if err != nil {
				t.Fatal(err)
			}
			call := cfg.Load.Calls[0]
			format, order := call.DatasetFormat, call.DatasetOrder
			if tc.step {
				format, order = call.Steps[0].DatasetFormat, call.Steps[0].DatasetOrder
			}
			if format == nil || *format != "csv" || order == nil || *order != "zipf" {
				t.Fatalf("incorrect selected format/order: %v / %v", format, order)
			}
		})
	}
}

// Ground: boundary — no trimming, type coercion, or tag loosening: a block
// scalar can supply string selectors but cannot supply an integer seed/list.
func TestDatasetSelectorBlockStringsRefuseInvalidValues(t *testing.T) {
	for _, tc := range []struct {
		fields string
		err    error
	}{
		{"      dataset_format: |\n        csv\n", config.ErrDatasetFormat},
		{"      dataset_format: |-\n        xml\n", config.ErrDatasetFormat},
		{"      dataset_format: !!null |-\n        csv\n", config.ErrDatasetFormat},
		{"      dataset_order: !!int |-\n        zipf\n", config.ErrDatasetOrder},
		{"      dataset_order: >\n        zipf\n", config.ErrDatasetOrder},
		{"      dataset_order: |-\n        xml\n", config.ErrDatasetOrder},
		{"      dataset_order: zipf\n      dataset_seed: |-\n        42\n", config.ErrDatasetSeed},
		{"      dataset_order: weighted\n      dataset_weights: |-\n        [1,2]\n", config.ErrDatasetWeights},
	} {
		_, err := config.Parse([]byte(datasetYAML("      dataset: rows\n" + tc.fields)))
		if !errors.Is(err, tc.err) {
			t.Errorf("%s: %v, want %v", tc.fields, err, tc.err)
		}
	}
}
