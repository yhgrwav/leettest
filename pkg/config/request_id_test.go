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

func TestRequestIDConfigOptIn(t *testing.T) {
	for _, raw := range []string{"", "  request_id: false\n", "  request_id: true\n"} {
		cfg, err := config.Parse(withApp(raw))
		if err != nil {
			t.Fatalf("valid request_id config %q: %v", raw, err)
		}
		if cfg.App.RequestID != strings.Contains(raw, "true") {
			t.Errorf("unexpected request_id value for %q", raw)
		}
	}
	for _, value := range []string{"", "null", "1", `"true"`, "nope"} {
		_, err := config.Parse(withApp("  request_id: " + value + "\n"))
		if !errors.Is(err, config.ErrInvalidRequestID) {
			t.Errorf("non-boolean request_id %q: %v", value, err)
		}
	}
	for _, value := range []string{"fixture-secret", "${REQUEST_ID_TEST_UNSET_VAR}", "${file:fixture-path.txt}"} {
		_, err := config.Parse(withApp("  request_id: true\n  metadata:\n    X-ReQuEsT-Id: " + value + "\n    authorization: ${REQUEST_ID_TEST_OTHER_UNSET_VAR}\n"))
		if !errors.Is(err, config.ErrInvalidMetadata) || !strings.Contains(err.Error(), "x-request-id") {
			t.Fatalf("metadata collision not rejected: %v", err)
		}
		if strings.Contains(err.Error(), value) || strings.Contains(err.Error(), "REQUEST_ID_TEST_UNSET_VAR") || strings.Contains(err.Error(), "fixture-path.txt") || strings.Contains(err.Error(), "REQUEST_ID_TEST_OTHER_UNSET_VAR") {
			t.Fatal("metadata collision disclosed a value or resolved a placeholder")
		}
	}

	cfg, err := config.Parse(withApp("  request_id: false\n  metadata:\n    X-Request-Id: operator-defined\n"))
	if err != nil || cfg.App.Metadata["x-request-id"] != "operator-defined" {
		t.Errorf("off must preserve ordinary metadata: %v", err)
	}
}
