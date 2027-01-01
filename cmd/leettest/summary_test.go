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
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// minimalRun is the smallest report `leettest summary` accepts: one method, no
// limits. Only the fields the summary reads are present.
const minimalRun = `{"schema_version":1,"mode":"run","outcome":"complete","invalid_reasons":[],"stop_reason":null,"schedule":{"exact":true,"not_exact_reasons":[]},"methods":[{"method":"/a.B/C","sent":10,"failed":0,"aborted":0,"not_sent":0,"rps":10,"latency":{"p99":{"us":5,"ns":5000,"lower_bound":false}}}],"thresholds":null}`

// summaryFixtureFile drops one JSON payload into a temp file and returns its path.
func summaryFixtureFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "report.json")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write the report: %v", err)
	}
	return path
}

// Ground: contract — a readable report becomes a Markdown summary on stdout and
// exits successfully; nothing goes to stderr.
func TestSummaryWritesMarkdownToStdout(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runSummary([]string{summaryFixtureFile(t, minimalRun)}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("summary of a good report: %v", err)
	}
	s := stdout.String()
	for _, want := range []string{"# LeetTest summary\n", "mode: run\n", "| 1 |"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in:\n%s", want, s)
		}
	}
	if stderr.Len() != 0 {
		t.Errorf("a successful summary wrote to stderr:\n%s", stderr.String())
	}
}

// Ground: contract — a failed limit is a verdict, not a failure of the summary:
// the exit stays successful and the fail row stands as written.
func TestSummaryFailedLimitStillExitsZero(t *testing.T) {
	src := strings.Replace(minimalRun, `"thresholds":null`,
		`"thresholds":[{"method":"/a.B/C","key":"p99","verdict":"fail","reason":null}]`, 1)
	var stdout, stderr bytes.Buffer
	err := runSummary([]string{summaryFixtureFile(t, src)}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("a failing limit must not fail the summary: %v", err)
	}
	if !strings.Contains(stdout.String(), "| 1 | p99 | fail | - |") {
		t.Errorf("the fail verdict is missing or softened:\n%s", stdout.String())
	}
}

// A saved streaming report includes new threshold names and separate latency
// distributions. The summary treats the first-message p99 as its primary
// observation, never the whole stream or the legacy unary histogram.
func TestSummaryStreamingReport(t *testing.T) {
	src := strings.Replace(minimalRun, `"latency":{"p99":{"us":5,"ns":5000,"lower_bound":false}}`,
		`"latency":{"p99":null},"streaming":{"first_message":{"p99":{"us":12345,"ns":12345000,"lower_bound":false}},"duration":{"p99":{"us":99999,"lower_bound":false}}}`, 1)
	src = strings.Replace(src, `"thresholds":null`, `"thresholds":[
        {"method":"/a.B/C","key":"streaming.first_message_p99_max","verdict":"fail","reason":null},
        {"method":"/a.B/C","key":"streaming.duration_p99_max","verdict":"unknown","reason":"few_observations"},
        {"method":"/a.B/C","key":"streaming.gap_p50_max","verdict":"pass","reason":null},
        {"method":"/a.B/C","key":"streaming.gap_p95_max","verdict":"pass","reason":null},
        {"method":"/a.B/C","key":"streaming.gap_p99_max","verdict":"pass","reason":null},
        {"method":"/a.B/C","key":"streaming.messages_per_second_min","verdict":"pass","reason":null},
        {"method":"/a.B/C","key":"streaming.unexpected_breaks_max","verdict":"pass","reason":null},
        {"method":"/a.B/C","key":"streaming.stalled_max","verdict":"pass","reason":null}]`, 1)
	var stdout, stderr bytes.Buffer
	if err := runSummary([]string{summaryFixtureFile(t, src)}, &stdout, &stderr); err != nil {
		t.Fatalf("summary of saved stream report: %v", err)
	}
	out := stdout.String()
	for _, want := range []string{
		"| 1 | 10 | 10 | 0 | 0 | 0 | first message | 12345 |",
		"| 1 | streaming.first_message_p99_max | fail | - |",
		"| 1 | streaming.duration_p99_max | unknown | few_observations |",
		"| 1 | streaming.gap_p50_max | pass | - |",
		"| 1 | streaming.gap_p95_max | pass | - |",
		"| 1 | streaming.gap_p99_max | pass | - |",
		"| 1 | streaming.messages_per_second_min | pass | - |",
		"| 1 | streaming.unexpected_breaks_max | pass | - |",
		"| 1 | streaming.stalled_max | pass | - |",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in summary:\n%s", want, out)
		}
	}
	if strings.Contains(out, "/a.B/C") || strings.Contains(out, "99999") || stderr.Len() != 0 {
		t.Error("summary leaked source text, displayed full duration as p99, or wrote diagnostics")
	}
}

// Ground: boundary — exactly one argument is required: neither none nor two.
func TestSummaryArgCount(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"no args", nil},
		{"two args", []string{"one.json", "two.json"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := runSummary(c.args, &stdout, &stderr); err == nil {
				t.Fatal("an wrong argument count was accepted")
			}
			if stdout.Len() != 0 {
				t.Errorf("output produced for a bad call:\n%s", stdout.String())
			}
		})
	}
}

// Ground: boundary — a file that cannot be read fails without printing a
// partial summary and without quoting the path back.
func TestSummaryMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent.json")
	var stdout, stderr bytes.Buffer
	err := runSummary([]string{path}, &stdout, &stderr)
	if err == nil {
		t.Fatal("a missing report file was accepted")
	}
	if stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("a failed summary wrote output: out=%q err=%q", stdout.String(), stderr.String())
	}
	if strings.Contains(err.Error(), path) {
		t.Errorf("the error leaked the path: %v", err)
	}
}

// Ground: boundary — a file that holds no report is refused, not summarized.
func TestSummaryMalformedInput(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := runSummary([]string{summaryFixtureFile(t, "{")}, &stdout, &stderr)
	if err == nil {
		t.Fatal("malformed JSON was accepted")
	}
	if stdout.Len() != 0 {
		t.Errorf("output produced alongside an error:\n%s", stdout.String())
	}
}

// Ground: contract — only mode run and breakpoint are summarizable; a compare
// report and a foreign schema version are both refused.
func TestSummaryRejectsOtherModesAndVersions(t *testing.T) {
	cases := []struct{ name, src string }{
		{"compare mode", `{"schema_version":1,"mode":"compare","outcome":"complete"}`},
		{"version 2", strings.Replace(minimalRun, `"schema_version":1`, `"schema_version":2`, 1)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if err := runSummary([]string{summaryFixtureFile(t, c.src)}, &stdout, &stderr); err == nil {
				t.Fatal("an unsupported report was summarized")
			} else if stdout.Len() != 0 {
				t.Errorf("output produced alongside an error:\n%s", stdout.String())
			}
		})
	}
}

// failWriter stands for a closed pipe or a full disk mid-write.
type failWriter struct{}

func (failWriter) Write(p []byte) (int, error) { return 0, errors.New("the write broke") }

// Ground: contract — a summary that cannot be written is reported as a failure
// rather than a silent success.
func TestSummaryWriteFailure(t *testing.T) {
	var stderr bytes.Buffer
	err := runSummary([]string{summaryFixtureFile(t, minimalRun)}, io.Writer(failWriter{}), &stderr)
	if err == nil {
		t.Fatal("a broken writer was reported as success")
	}
	if strings.Contains(err.Error(), "the write broke") {
		t.Errorf("the writer message escaped verbatim: %v", err)
	}
}
