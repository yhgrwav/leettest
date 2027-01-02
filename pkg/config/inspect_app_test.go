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
	"os"
	"path/filepath"
	"testing"

	"github.com/yhgrwav/leettest/pkg/config"
)

// Ground: boundary — writing a local schema selector, even without a value,
// never selects online reflection. The ordinary loader is unchanged.
func TestReflectionApp_RefusesExplicitNullSource(t *testing.T) {
	for _, selector := range []string{"proto: null", "protoset: ~", "<<: {proto: null}", "<<: {protoset: null}"} {
		t.Run(selector, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "scenario.yaml")
			raw := "app:\n  target: {ip: 127.0.0.1, port: 12345}\n  " + selector + "\nload:\n  calls: [{method: 'test.S/M', rps: 1, duration: 1s}]\n"
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := config.LoadReflectionApp(path); !errors.Is(err, config.ErrProtoSource) {
				t.Fatalf("expected file-source refusal, got %v", err)
			}
		})
	}
}

// Ground: boundary — a single UTF-8 BOM is accepted for ordinary reflection,
// but never hides an explicitly configured local source.
func TestReflectionApp_UTF8BOM(t *testing.T) {
	for _, selector := range []string{"", "  proto: null\n", "  <<: {protoset: null}\n"} {
		raw := "\ufeffapp:\n  target: {ip: 127.0.0.1, port: 12345}\n" + selector + "load:\n  calls: [{method: 'test.S/M', rps: 1, duration: 1s}]\n"
		path := filepath.Join(t.TempDir(), "scenario.yaml")
		if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := config.LoadReflectionApp(path)
		if selector == "" && err != nil || selector != "" && !errors.Is(err, config.ErrProtoSource) {
			t.Fatalf("BOM plus selector %q: %v", selector, err)
		}
	}
}
