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

// Ground: contract — explicit null must never become the default when supplied
// through a merge or alias; a valid merge must not change the selected parser.
func TestCSVMergedFormat(t *testing.T) {
	rawCall := datasetYAML("      <<: {dataset: rows, dataset_format: FORMAT}\n")
	rawStep := datasetYAML("      <<:\n        scenario: pay\n        steps:\n          - method: " + datasetMethod + "\n            dataset: rows\n            dataset_format: FORMAT\n")
	wrapped := func(s string) string {
		return "<<:\n  " + strings.ReplaceAll(strings.TrimSuffix(strings.TrimPrefix(s, "\n"), "\n"), "\n", "\n  ") + "\n"
	}
	callAlias := datasetYAML("      <<: &pair\n        dataset: rows\n        dataset_format: FORMAT\n")
	stepAlias := datasetYAML("      data: &step {method: " + datasetMethod + ", dataset: rows, dataset_format: FORMAT}\n      scenario: chain\n      steps:\n        - *step\n")
	formatAlias := datasetYAML("      data: {note: &fmt FORMAT}\n      scenario: chain\n      steps:\n        - method: " + datasetMethod + "\n          dataset: rows\n          dataset_format: *fmt\n")
	for _, row := range []struct {
		name, raw string
		step      bool
	}{
		{"call", rawCall, false}, {"step inherited by call merge", rawStep, true}, {"root", wrapped(rawCall), false}, {"root step", wrapped(rawStep), true},
		{"anchor", callAlias, false}, {"step alias", stepAlias, true}, {"value alias", formatAlias, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, bad := range []string{"null", "~", "!!null ~", "!!null csv", "!!int 4", "4", "true", "xml"} {
				_, err := config.Parse([]byte(strings.ReplaceAll(row.raw, "FORMAT", bad)))
				if !errors.Is(err, config.ErrDatasetFormat) || !strings.Contains(err.Error(), "dataset_format") {
					t.Errorf("format %q: %v", bad, err)
				}
			}
			for _, valid := range []string{"csv", "jsonl", "!!str csv"} {
				cfg, err := config.Parse([]byte(strings.ReplaceAll(row.raw, "FORMAT", valid)))
				if err != nil {
					t.Errorf("valid format %q: %v", valid, err)
					continue
				}
				call := cfg.Load.Calls[0]
				format := call.DatasetFormat
				if row.step {
					format = call.Steps[len(call.Steps)-1].DatasetFormat
				}
				if want := strings.Fields(valid)[len(strings.Fields(valid))-1]; format == nil || *format != want {
					t.Errorf("format %q did not select %q, got %v", valid, want, format)
				}
			}
		})
	}
}

// Ground: contract — do not make formerly rejected step merge keys valid;
// the leaf-field guard only validates values, not the surrounding YAML grammar.
func TestCSVStepMergeRemainsUnsupported(t *testing.T) {
	_, err := config.Parse([]byte(stepWith("          <<: {dataset: rows, dataset_format: csv}\n")))
	if !errors.Is(err, config.ErrScenario) {
		t.Fatalf("direct step merge unexpectedly allowed: %v", err)
	}
}

// Ground: boundary — the traversal must never interpret arbitrary data fields as configuration options.
func TestCSVDataFormatKeyIsNotAnOption(t *testing.T) {
	_, err := config.Parse([]byte(datasetYAML("      data: {dataset_format: null}\n")))
	if err != nil {
		t.Fatalf("request data inspected as config: %v", err)
	}
}
