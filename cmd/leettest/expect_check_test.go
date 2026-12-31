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

// Ground: contract - offline reply preflight has the same exit status as other invalid config;
// a valid check needs no target, and a synthetic sender must not silently skip it.
func TestCheckExpectOffline(t *testing.T) {
	dir := layout(t, map[string]string{"health.proto": healthProto})
	p := filepath.Join(dir, "leettest.yaml")
	for _, tc := range []struct {
		line  string
		args  []string
		code  int
		where string
	}{
		{"      expect: {status: SERVING}\n", []string{"check", "-c", p}, 0, ""},
		{"      expect: {status: 'PRIVATE-GUARD'}\n", []string{"check", "-c", p}, 1, "load.calls[0].expect.status"},
		{"      expect: {status: SERVING}\n", []string{"-fake", "-c", p}, 1, "load.calls[0].expect"},
		{"      scenario: chain\n      steps:\n        - method: " + checkMethod + "\n          expect: {status: SERVING}\n", []string{"-fake", "-c", p}, 1, "load.calls[0].steps[0].expect"},
	} {
		if err := os.WriteFile(p, []byte(checkApp("127.0.0.1:1")+checkBody(tc.line)), 0o600); err != nil {
			t.Fatal(err)
		}
		res := checkCLI(t.Context(), t, 10*time.Second, tc.args...)
		if exitCode(res.err) != tc.code || !strings.Contains(res.stderr, tc.where) || strings.Contains(res.stderr, "PRIVATE-GUARD") {
			t.Fatalf("exit %d, stderr %q; want %d naming %s", exitCode(res.err), res.stderr, tc.code, tc.where)
		}
	}
}
