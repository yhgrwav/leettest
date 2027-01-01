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
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
)

// Read real reports written by the tagged CLI, not reports reconstructed
// from today's Go structs. No server, fake sender or release binary is
// used by this test.
func TestSavedReportsFromReleaseV100(t *testing.T) {
	for _, tc := range []struct{ file, mode, outcome, content string }{
		{"run", "run", "invalid", "| 1 |"},
		{"run-complete", "run", "complete", "| 1 |"},
		{"breakpoint", "breakpoint", "invalid", "rate unit: calls"},
	} {
		t.Run(tc.file, func(t *testing.T) {
			path := filepath.Join("testdata", "reports-v1.0.0", tc.file+".json")
			summary := runCLI(t.Context(), t, 10*time.Second, "summary", path)
			wantExit(t, summary, 0)
			if !strings.Contains(summary.stdout, "mode: "+tc.mode+"\n") || !strings.Contains(summary.stdout, "outcome: "+tc.outcome+"\n") || !strings.Contains(summary.stdout, tc.content) {
				t.Errorf("summary lost the saved %s report's verdict or content", tc.file)
			}
			html := runCLI(t.Context(), t, 10*time.Second, "-report-html", path)
			wantExit(t, html, 0)
			if !strings.Contains(html.stdout, "<!DOCTYPE html>") || !strings.Contains(html.stdout, "grpc.health.v1.Health/Check") {
				t.Errorf("HTML did not render the saved method")
			}
			comparison := runCLI(t.Context(), t, 10*time.Second, "compare", "-output", "json", path, path)
			wantExit(t, comparison, 0)
			var got cli.CompareReport
			if err := json.Unmarshal([]byte(comparison.stdout), &got); err != nil {
				t.Fatal(err)
			}
			if got.Mode != "compare" || got.ComparedMode != tc.mode || !got.Comparable ||
				got.Base.LeetTestVersion != "v1.0.0" || got.New.LeetTestVersion != "v1.0.0" {
				t.Errorf("self-comparison: mode=%q compared=%q comparable=%t versions=%q/%q",
					got.Mode, got.ComparedMode, got.Comparable, got.Base.LeetTestVersion, got.New.LeetTestVersion)
			}
		})
	}
}
