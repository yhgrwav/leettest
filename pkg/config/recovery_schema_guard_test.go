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
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

// Ground: contract — recovery requires zero elapsed nanoseconds for each of
// the two global durations; a staged call is still required.
func TestEditorSchema_RecoveryExcludesNonzeroGlobalDurations(t *testing.T) {
	raw, err := os.ReadFile("../../config.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type rule struct {
		If struct {
			Required []string `json:"required"`
		} `json:"if"`
		Then struct {
			Properties map[string]editorNode `json:"properties"`
		} `json:"then"`
	}
	var schema struct {
		Defs map[string]struct {
			Ref   string      `json:"$ref"`
			Not   *editorNode `json:"not"`
			AllOf []rule      `json:"allOf"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	guard := schema.Defs["ZeroDuration"]
	if guard.Ref != "#/$defs/Duration" || guard.Not == nil || len(guard.Not.AnyOf) == 0 {
		t.Fatal("missing recovery zero-duration guard")
	}
	var reject []*regexp.Regexp
	for _, n := range guard.Not.AnyOf {
		if n.Pattern == "" {
			t.Fatal("missing zero-duration exclusion")
		}
		reject = append(reject, regexp.MustCompile(n.Pattern))
	}
	allows := func(v string) bool {
		return !slices.ContainsFunc(reject, func(r *regexp.Regexp) bool { return r.MatchString(v) })
	}
	for _, key := range []string{"warmup", "ramp"} {
		guarded := false
		for _, r := range schema.Defs["Load"].AllOf {
			if slices.Contains(r.If.Required, "recovery") && r.Then.Properties[key].Ref == "#/$defs/ZeroDuration" {
				guarded = true
				if _, ok := r.Then.Properties["calls"]; !ok {
					t.Error("recovery rule must retain the call constraints")
				}
			}
		}
		if !guarded {
			t.Errorf("recovery must require a zero duration for %s", key)
			continue
		}
		const base = "app:\n  target: {ip: localhost, port: 1}\n  tls: false\nload:\n  recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}\n  calls:\n    - method: sample.Service/Call\n      stages: [{from: 200, to: 200, duration: 30s}, {from: 500, to: 500, duration: 10s}, {from: 200, to: 200, duration: 40s}]\n"
		parse := func(v string) bool {
			_, err := Parse([]byte(base + "  " + key + ": " + strconv.Quote(v) + "\n"))
			return err == nil
		}
		for _, v := range []string{"0", "+0ms", "0ms0us", "0.h", "-.0s", ".9ns", ".0001µs", ".0001μs", ".9ns.9ns", "0.0000000009s", ".000000000016m", ".000000000017m", ".00000000000027h", ".00000000000028h", ".000000001s", ".000001ms", ".001us", "1s", "-1s", "0.5s", ".5ms", "0s0.01s", "0s1ns"} {
			if got, want := allows(v), parse(v); got != want {
				t.Errorf("%s=%q: editor accepts %v, parser accepts %v", key, v, got, want)
			}
		}
		// At extreme precision Go's floating-point conversion can round up where a
		// decimal is just below one nanosecond. The parser is authoritative.
		for _, v := range []string{".999999999999999999ns", ".000999999999999999999us", ".000000000999999999999999999s"} {
			if !allows(v) || parse(v) {
				t.Errorf("%s=%q: expected runtime-only refusal", key, v)
			}
		}
	}
}
