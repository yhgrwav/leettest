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
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: contract — configuring a call is independent of reaching the target.
func TestExpectedStatusesConfig(t *testing.T) {
	for _, tc := range []struct {
		name, load, call string
		want             []string
	}{
		{"absent", "", "", nil},
		{"one", "", "expected_statuses: [NOT_FOUND]", nil},
		{"all", "", "expected_statuses: [OK, INVALID_ARGUMENT, NOT_FOUND, ALREADY_EXISTS, PERMISSION_DENIED, UNAUTHENTICATED, FAILED_PRECONDITION, ABORTED, OUT_OF_RANGE, UNIMPLEMENTED, RESOURCE_EXHAUSTED]", nil},
		{"ok with reply check", "", "expected_statuses: [NOT_FOUND, OK]\n      expect: {status: SERVING}", nil},
		{"two independent watches", "  stop_on_errors: 20%\n  stop_on_unexpected: 5%\n", "expected_statuses: [OK, NOT_FOUND]", nil},
		{"null", "", "expected_statuses: null", []string{"expected_statuses"}},
		{"empty", "", "expected_statuses: []", []string{"expected_statuses"}},
		{"not a list", "", "expected_statuses: OK", []string{"expected_statuses"}},
		{"repeated", "", "expected_statuses: [OK, OK]", []string{"expected_statuses"}},
		{"not canonical", "", "expected_statuses: [NotFound]", []string{"expected_statuses"}},
		{"number", "", "expected_statuses: [5]", []string{"expected_statuses"}},
		{"transport", "", "expected_statuses: [UNAVAILABLE]", []string{"expected_statuses"}},
		{"content without ok", "", "expected_statuses: [NOT_FOUND]\n      expect: {status: SERVING}", []string{"expected_statuses", "expect", "OK"}},
		{"p99 without ok", "", "expected_statuses: [NOT_FOUND]\n      pass: {p99: 1ms}", []string{"expected_statuses", "pass.p99", "OK"}},
		{"scenario head", "", "expected_statuses: [OK]\n      scenario: chain\n      steps: [{method: wallet.v1.WalletService/GetBalance}]", []string{"expected_statuses", "scenario"}},
		{"no monitored call", "  stop_on_unexpected: 5%\n", "", []string{"stop_on_unexpected", "expected_statuses"}},
		{"zero watch", "  stop_on_unexpected: 0%\n", "expected_statuses: [NOT_FOUND]", []string{"stop_on_unexpected"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := string(stopConfig("", tc.load))
			if tc.call != "" {
				raw += "      " + tc.call + "\n"
			}
			_, err := config.Parse([]byte(raw))
			if tc.want == nil {
				if err != nil {
					t.Fatalf("valid config: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("invalid configuration accepted")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("error %q does not name %q", err, w)
				}
			}
		})
	}
}

// Ground: contract — a type tag or a YAML merge must never quietly disable a declared expectation.
func TestExpectedStatusesYAMLShape(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		ok          bool
	}{
		{"merged null", "<<: {expected_statuses: null}", false},
		{"wrong list tag", "expected_statuses: !!null [NOT_FOUND]", false},
		{"wrong scalar tag", "expected_statuses: [!!null OK]", false},
		{"compatible list tag", "expected_statuses: !!seq [!!str OK]", true},
		{"payload is not an option", "data: {expected_statuses: null}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse(append(stopConfig("", ""), []byte("      "+tc.extra+"\n")...))
			if (err == nil) != tc.ok {
				t.Errorf("valid=%v, error %v", tc.ok, err)
			}
		})
	}
}
