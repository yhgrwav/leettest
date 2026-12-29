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

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Rows are keyed with their scenario and step, categories stand in the
// report's order, and a missing status is a dash in text and null in JSON.
func TestErrorSamples_GroupsAndMissingStatus(t *testing.T) {
	samples := map[engine.Category][]engine.ErrorSample{
		engine.CategoryServerFault: {{Message: "[masked]"}},
		engine.CategoryOverload:    {{Status: "Unavailable", Message: "quota exceeded"}},
	}
	report := engine.Report{Methods: []engine.MethodReport{
		{Method: "a.B/One", Scenario: "buy", Step: 1, ErrorSamples: samples},
		{Method: "a.B/One", Scenario: "buy", Step: 2, ErrorSamples: samples},
		{Method: "a.B/Two"},
	}}

	group := "    overload\n      UNAVAILABLE  quota exceeded\n    failure\n      -  [masked]\n"
	want := "  scenario buy, step 1: a.B/One\n" + group + "  scenario buy, step 2: a.B/One\n" + group
	if got := English.errorSamplesBlock(report); got != want {
		t.Errorf("block:\n%s\nwant:\n%s", got, want)
	}

	encoded, err := json.Marshal(errorSamplesJSON(samples))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"failure":[{"status":null,"message":"[masked]"}]`,
		`"overload":[{"status":"UNAVAILABLE","message":"quota exceeded"}]`,
	} {
		if !strings.Contains(string(encoded), want) {
			t.Errorf("no %s in %s", want, encoded)
		}
	}
}
