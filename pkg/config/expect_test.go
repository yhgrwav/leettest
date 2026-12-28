// Copyright 2026 Egor Gorbunov
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// This distribution also includes software licensed under the Commons Clause;
// see the LICENSE file included with this distribution.

package config_test

import (
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// expect checks are written beside extract: a map of reply-field paths to one
// operator each — equal (a bare value), not_empty: true, regex: "^pat". The spec
// allows them on a plain call as well as on a scenario step, and refuses a bad
// check before any load starts. Compile stubs: none read or checked yet, so
// every test of an expect that is accepted, or refused in the words of the
// spec, is red until the code. The guard test at the end is green now and stays
// so.

// Ground: contract — expect is accepted on a plain call: unlike extract it
// needs no steps, the reply of the call itself is what is checked.
// Mutation: expect refused outside a scenario.
func TestExpect_IsAcceptedOnAPlainCall(t *testing.T) {
	raw := scenarioCall("      expect:\n        wallet_id: \"w-1\"\n")

	if _, err := config.Parse([]byte(raw)); err != nil {
		t.Fatalf("Parse() = %v, want expect accepted on a plain call", err)
	}
}

// Ground: contract — expect is accepted on a step, beside its extract: the
// reply of that step is checked after the values were taken from it.
// Mutation: expect refused on a step.
func TestExpect_IsAcceptedOnAStep(t *testing.T) {
	raw := tplScenario("", stepHead+"          expect:\n            id:\n              equal: \"stand\"\n")

	if _, err := config.Parse([]byte(raw)); err != nil {
		t.Fatalf("Parse() = %v, want expect accepted on a step", err)
	}
}

// Ground: contract — a check that cannot be evaluated is refused before any
// load starts, and the refusal names the path it concerns. One operator per
// path; a regex must compile; the map itself must have entries.
// Mutations: several operators kept for one path; a broken regex compiled at
// run time instead of refused; an empty or null expect silently ignored.
func TestExpect_IsRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want []string
	}{
		{
			"two operators for one path",
			scenarioCall("      expect:\n        id:\n          not_empty: true\n          regex: \"^x\"\n"),
			[]string{"expect", "id"},
		},
		{
			"a regex that does not compile",
			scenarioCall("      expect:\n        id:\n          regex: \"[\"\n"),
			[]string{"expect", "id", "regex"},
		},
		{
			"expect with no value",
			scenarioCall("      expect:\n"),
			[]string{"expect"},
		},
		{
			"an empty expect",
			scenarioCall("      expect: {}\n"),
			[]string{"expect"},
		},
		{
			"expect that is not a mapping",
			scenarioCall("      expect: 5\n"),
			[]string{"expect"},
		},
		{
			"two operators for one path on a step",
			tplScenario("", stepHead+"          expect:\n            id:\n              not_empty: true\n              equal: \"stand\"\n"),
			[]string{"expect", "id"},
		},
		{
			"a regex that does not compile on a step",
			tplScenario("", stepHead+"          expect:\n            id:\n              regex: \"[\"\n"),
			[]string{"expect", "id", "regex"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.raw))
			if err == nil {
				t.Fatalf("Parse() = nil, want a refusal naming %q", strings.Join(tc.want, ", "))
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error = %q, want it to contain %q", err, want)
				}
			}
		})
	}
}

// Ground: contract — expect lives beside extract and templates without
// touching them: the same call extracts w and checks the reply, the same step
// reads w and checks its own reply.
// Mutation: expect replaces or shadows extract.
func TestExpect_CoexistsWithExtractAndTemplates(t *testing.T) {
	raw := tplScenario(templatedCall+extractW,
		stepHead+stepExtractW+"          expect:\n            id:\n              equal: \"stand\"\n")

	cfg, err := config.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse() = %v, want expect beside extract and templates accepted", err)
	}
	call := cfg.Load.Calls[0]
	if got := call.Extract["w"]; got != "wallet_id" {
		t.Errorf("call extract w = %q, want wallet_id: expect left extract alone", got)
	}
	if got := call.Steps[0].Extract["w"]; got != "wallet_id" {
		t.Errorf("step extract w = %q, want wallet_id: expect left extract alone", got)
	}
}

// Ground: contract — a config without expect parses exactly as before: nothing
// new is required of it. Green now, stays green.
func TestExpect_LeftOutIsUntouched(t *testing.T) {
	if _, err := config.Parse([]byte(twoStepScenario(twoSteps))); err != nil {
		t.Fatalf("Parse() = %v, want a scenario without expect still valid", err)
	}
}