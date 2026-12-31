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
	"encoding/xml"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Ground: contract — the real CLI entry point converts a saved report and
// exits zero even on a missed/undecided limit; no run/connection is needed.
func TestSummaryJUnitExitAndFormat(t *testing.T) {
	raw := strings.Replace(minimalRun, `"thresholds":null`, `"thresholds":[{"key":"p99","verdict":"fail"},{"key":"errors","verdict":"unknown"}]`, 1)
	file := summaryFixtureFile(t, raw)
	for _, opt := range []string{"-format", "--format"} {
		var out, diag bytes.Buffer
		err := run(t.Context(), nil, nil, []string{"summary", opt, "junit", file}, &out, &diag)
		if code := exitCode(err); code != 0 || diag.Len() != 0 {
			t.Fatalf("conversion for %s gave exit %d: %v", opt, code, err)
		}
		var suite struct {
			XMLName  xml.Name `xml:"testsuite"`
			Tests    int      `xml:"tests,attr"`
			Failures int      `xml:"failures,attr"`
			Errors   int      `xml:"errors,attr"`
		}
		if err := xml.Unmarshal(out.Bytes(), &suite); err != nil || suite.Tests != 2 || suite.Failures != 1 || suite.Errors != 1 {
			t.Fatalf("wrong JUnit output: %v %#v", err, suite)
		}
	}
	var out, diag bytes.Buffer
	if err := run(t.Context(), nil, nil, []string{"summary", file}, &out, &diag); err != nil || !strings.HasPrefix(out.String(), "# LeetTest summary\n") {
		t.Fatal("existing Markdown conversion changed")
	}
}

// Ground: boundary — malformed files, oversized files, wrong argument forms
// and writer failures are conversion errors with no file path or payload echoed.
func TestSummaryJUnitRejectsBadInput(t *testing.T) {
	secretPath := filepath.Join(t.TempDir(), "PRIVATE-CANARY.json")
	if err := os.WriteFile(secretPath, []byte(`{"PRIVATE-CANARY"`), 0o600); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(t.TempDir(), "BIG-CANARY.json")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	if err = f.Truncate((64 << 20) + 1); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"summary", "--format", "junit", secretPath},
		{"summary", "--format", "junit", big},
		{"summary", "--format", "junit", secretPath + "missing"},
		{"summary", "--format", "junit", filepath.Dir(secretPath)},
		{"summary", "--format", "unknown", secretPath},
		{"summary", "--format", "junit"},
		{"summary", "--format", "junit", secretPath, "extra"},
	} {
		var out, diag bytes.Buffer
		runErr := run(t.Context(), nil, nil, args, &out, &diag)
		if exitCode(runErr) != 1 || out.Len() != 0 {
			t.Errorf("bad conversion did not fail cleanly")
		}
		if strings.Contains(diag.String(), "CANARY") || runErr != nil && strings.Contains(runErr.Error(), "CANARY") {
			t.Error("diagnostic exposed a path or input")
		}
	}
	var diag bytes.Buffer
	err = run(t.Context(), nil, nil, []string{"summary", "--format", "junit", summaryFixtureFile(t, minimalRun)}, failWriter{}, &diag)
	if exitCode(err) != 1 || err != nil && strings.Contains(err.Error(), "the write broke") {
		t.Error("writer failure was not sanitized")
	}
}

// Ground: boundary — a short output write is a conversion error even if the
// writer returns no error of its own.
func TestSummaryJUnitShortWrite(t *testing.T) {
	var diag bytes.Buffer
	err := run(t.Context(), nil, nil, []string{"summary", "--format", "junit", summaryFixtureFile(t, minimalRun)}, shortJUnitWriter{}, &diag)
	if exitCode(err) != 1 {
		t.Fatal("short write was reported as a successful conversion")
	}
}

type shortJUnitWriter struct{}

func (shortJUnitWriter) Write(p []byte) (int, error) {
	return len(p) - 1, nil
}
