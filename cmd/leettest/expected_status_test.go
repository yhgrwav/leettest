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

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Ground: contract — check validates offline, a fake sender cannot attest a network status.
func TestExpectedStatusesOfflineEntryPoint(t *testing.T) {
	dir := layout(t, map[string]string{"health.proto": healthProto})
	p := filepath.Join(dir, "leettest.yaml")
	for _, tc := range []struct {
		name, config string
		args         []string
		code         int
		where        string
	}{
		{"check accepts valid statuses", "      expected_statuses: [OK, NOT_FOUND]\n", []string{"check", "-c", p}, 0, ""},
		{"unknown never echoed", "      expected_statuses: [SECRET-WRONG-STATUS]\n", []string{"check", "-c", p}, 1, "expected_statuses"},
		{"fake cannot confirm provenance", "      expected_statuses: [NOT_FOUND]\n", []string{"-fake", "-c", p}, 1, "expected_statuses"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(p, []byte(checkApp("127.0.0.1:1")+checkBody(tc.config)), 0600); err != nil {
				t.Fatal(err)
			}
			res := checkCLI(t.Context(), t, 10*time.Second, tc.args...)
			if exitCode(res.err) != tc.code || !strings.Contains(res.stderr, tc.where) || strings.Contains(res.stderr, "SECRET-WRONG-STATUS") {
				t.Fatalf("exit %d, stderr %q; want %d naming %s", exitCode(res.err), res.stderr, tc.code, tc.where)
			}
		})
	}
}
