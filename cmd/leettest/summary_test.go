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
	"strconv"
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

// Ground: contract — disclosing RPC names is explicit; row numbers still join
// the Methods and Thresholds tables, even for repeated calls to one RPC.
func TestSummaryMethodNames(t *testing.T) {
	const rpc = "/wallet.v1.Wallet/GetBalance"
	const src = `{"schema_version":1,"mode":"run","outcome":"complete",
	"methods":[{"method":"/wallet.v1.Wallet/GetBalance"},
	  {"method":"private scenario (step 2)","grpc_method":"/wallet.v1.Wallet/GetBalance"}],
	"thresholds":[{"method":"private scenario (step 2)","key":"p99","verdict":"fail"}],
	"target":"internal-address", "notes":["internal-address"]}`
	path := summaryFixtureFile(t, src)
	var out, diag bytes.Buffer
	if err := runSummary([]string{path}, &out, &diag); err != nil || strings.Contains(out.String(), rpc) {
		t.Fatalf("unflagged summary: err=%v, method disclosed=%v", err, strings.Contains(out.String(), rpc))
	}
	out.Reset()
	if err := runSummary([]string{"-method-names", path}, &out, &diag); err != nil {
		t.Fatal(err)
	}
	s := out.String()
	for _, want := range []string{"| # | method |", "| 1 | `" + rpc + "` |", "| 2 | `" + rpc + "` |", "| 2 | p99 | fail |"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing cell %q", want)
		}
	}
	if strings.Contains(s, "private scenario") || strings.Contains(s, "internal-address") || diag.Len() != 0 {
		t.Fatal("unapproved report text or diagnostics")
	}
}

// Ground: boundary — only bounded protobuf RPC identifiers can reach Markdown;
// a malformed explicit RPC field must not fall back to a decorated row key.
func TestSummaryMethodNameBoundary(t *testing.T) {
	exact := "/pkg.S/" + strings.Repeat("M", 505)
	if len(exact) != 512 {
		t.Fatal("wrong test boundary")
	}
	for _, tc := range []struct{ value, want string }{
		{"", "`/a.B/C`"}, {"null", "-"}, {"123", "-"}, {"false", "-"},
		{`"/wallet.Service/Bad|Name"`, "-"}, {`"/x/S\nline"`, "-"},
		{`"/x/S\u001b[0m"`, "-"}, {`"/x/S\u202e"`, "-"}, {`"http://svc/private"`, "-"},
		{`"/svc..S/M"`, "-"}, {`"/svc/0name"`, "-"}, {`"/svc/M/extra"`, "-"},
		{strconv.Quote(exact), "`" + exact + "`"}, {strconv.Quote(exact + "X"), "-"},
		{`"pkg.Svc/_Do2"`, "`pkg.Svc/_Do2`"},
	} {
		src := minimalRun
		if tc.value != "" {
			src = strings.Replace(src, `"method":"/a.B/C"`, `"method":"/a.B/C","grpc_method":`+tc.value, 1)
		}
		var out, diag bytes.Buffer
		if err := runSummary([]string{"-method-names", summaryFixtureFile(t, src)}, &out, &diag); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "| 1 | "+tc.want+" | 10 |") || diag.Len() != 0 {
			t.Errorf("bad public cell for %s", tc.value)
		}
	}
}

// Ground: contract — a breakpoint has no Methods table and cannot disclose nested
// labels; an extra argument is not a request to read or print another file.
func TestSummaryMethodNamesSearchAndArguments(t *testing.T) {
	const bp = `{"schema_version":1,"mode":"breakpoint","breakpoint":{"outcome":"held_all",
	"held_rps":10,"rate_unit":"calls","runs":[{"report":{"methods":[{"method":"/private.S/M"}]}}]}}`
	path := summaryFixtureFile(t, bp)
	var plain, named, diag bytes.Buffer
	if err := runSummary([]string{path}, &plain, &diag); err != nil {
		t.Fatal(err)
	}
	if err := runSummary([]string{"-method-names", path}, &named, &diag); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plain.Bytes(), named.Bytes()) || strings.Contains(named.String(), "private") {
		t.Fatal("flag changed breakpoint output")
	}
	for _, args := range [][]string{{"-private-arg", path}, {"-method-names", path, "private-arg"}} {
		named.Reset()
		err := runSummary(args, &named, &diag)
		if err == nil || strings.Contains(err.Error(), "private") || named.Len() != 0 || diag.Len() != 0 {
			t.Fatal("invalid arguments were echoed or accepted")
		}
	}
}

// Ground: contract — only the documented, exact JSON keys can disclose names;
// unknown additive fields cannot supply a label or attach it to another row.
func TestSummaryMethodNamesUseExactFields(t *testing.T) {
	const prefix = `{"schema_version":1,"mode":"run","outcome":"complete",`
	for _, tc := range []struct{ name, fields, want string }{
		{"RPC alias", `"methods":[{"method":"/row/M","grpc_method":"/right/M","GRPC_METHOD":"/wrong/M"}]`, "`/right/M`"},
		{"legacy alias", `"methods":[{"method":"/right/M","METHOD":"/wrong/M"}]`, "`/right/M`"},
		{"no exact name", `"methods":[{"GRPC_METHOD":"/wrong/M","METHOD":"/wrong/M"}]`, "-"},
		{"explicit null", `"methods":[{"method":"/row/M","grpc_method":null,"GRPC_METHOD":"/wrong/M"}]`, "-"},
		{"additive RPC alias", `"methods":[{"method":"/right/M","GRPC_METHOD":"/wrong/M"}]`, "`/right/M`"},
		{"no exact array", `"METHODS":[{"method":"/wrong/M"}]`, "-"},
		{"ambiguous array", `"methods":[{"method":"/first/M"}],"METHODS":[{"method":"/wrong/M"}]`, "-"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diag bytes.Buffer
			err := runSummary([]string{"-method-names", summaryFixtureFile(t, prefix+tc.fields+"}")}, &out, &diag)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out.String(), "| 1 | "+tc.want+" |") || strings.Contains(out.String(), "/wrong/M") {
				t.Fatal("wrong field supplied the displayed method")
			}
		})
	}
}
