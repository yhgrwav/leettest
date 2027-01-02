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

// Ground: contract - suggestions come from the closed object that refused
// the key, not another config section or arbitrary request fields.
func TestConfigKeyHint_Context(t *testing.T) {
	valid := string(passScenario("10", "1s", "", transferStep("")))
	for _, tc := range []struct {
		name, raw, hint string
		valid           bool
	}{
		{"app", strings.Replace(valid, "target:", "targte:", 1), "target", false},
		{"call", strings.Replace(valid, "duration:", "duratino:", 1), "duration", false},
		{"step", string(passScenario("10", "1s", "", transferStep("          tiemout: 1s\n"))), "timeout", false},
		{"pass", string(passScenario("10", "1s", "      pass: {erros: 1%}\n", transferStep(""))), "errors", false},

		{"breakpoint pass", strings.Replace(string(searchWithHeld("100")), "held_rps:", "held_rsp:", 1), "held_rps", false},
		{"proto", string(protoYAML("  proto:\n    file: [a.proto]\n")), "files", false},
		{"distant", strings.Replace(valid, "duration:", "something_unrelated:", 1), "", false},
		{"arbitrary data", string(passScenario("10", "1s", "      data: {duratino: 123}\n", transferStep(""))), "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := config.Parse([]byte(tc.raw))
			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("misspelled key accepted")
			}
			if tc.name == "app" || tc.name == "call" {
				if !errors.Is(err, config.ErrReadConfig) {
					t.Fatalf("lost ErrReadConfig: %v", err)
				}
			}
			if tc.hint != "" {
				if !strings.Contains(err.Error(), "did you mean \""+tc.hint+"\"?") {
					t.Errorf("hint %q missing: %v", tc.hint, err)
				}
			} else if strings.Contains(err.Error(), "did you mean") {
				t.Errorf("unexpected hint: %v", err)
			}
		})
	}
}

// Ground: boundary - diagnostic hints must not reparse very large YAML.
func TestConfigKeyHint_LargeFile(t *testing.T) {
	valid := string(passScenario("10", "1s", "", transferStep("")))
	raw := strings.Replace(valid, "target:", "targte:", 1)
	raw += "\n# " + strings.Repeat("x", 1<<20) + "\n"
	_, err := config.Parse([]byte(raw))
	if !errors.Is(err, config.ErrReadConfig) {
		t.Fatal("large config should still report the original decode error")
	}
	if strings.Contains(err.Error(), "did you mean") {
		t.Fatal("a large config got an optional key hint")
	}
}
