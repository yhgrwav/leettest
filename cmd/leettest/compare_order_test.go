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
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/share"
)

// Ground: contract — when a call breaks several checks, the first failed check
// in the order of runCompare speaks.
func TestCompare_TheFirstFailedCheckSpeaks(t *testing.T) {
	dir := t.TempDir()
	runPath := okRun().write(t, dir, "run.json")
	searchPath := brokeAt(1000).write(t, dir, "search.json")
	missing := filepath.Join(dir, "missing.json")

	_, badPercent := share.Parse("10", "-max-p99-rise")
	if badPercent == nil {
		t.Fatal("share.Parse accepted 10 for -max-p99-rise")
	}

	for _, tc := range []struct {
		name   string
		args   []string
		exact  string
		prefix string
		has    []string
		hasNot []string
	}{
		{
			"a bad -output before the one file",
			[]string{"-output", "xml", runPath},
			`compare: -output "xml": want text or json`, "", nil, nil,
		},
		{
			"one file before a bad percent",
			[]string{"-max-p99-rise", "10", runPath},
			"compare: want two report files, base then new", "", nil, nil,
		},
		{
			"a bad percent before the files are read",
			[]string{"-max-p99-rise", "10", missing, runPath},
			"", "", []string{badPercent.Error()}, []string{missing},
		},
		{
			"a missing file before a limit of the other kind",
			[]string{"-max-p99-rise", "20%", missing, searchPath},
			"", "compare: ", []string{missing}, []string{"applies to plain runs"},
		},
		{
			"two kinds before a limit of the other kind",
			[]string{"-max-p99-rise", "20%", searchPath, runPath},
			"", "", []string{"compare reads two of one kind"}, []string{"applies to plain runs"},
		},
	} {
		res := runCLI(t.Context(), t, 10*time.Second, append([]string{"compare"}, tc.args...)...)

		wantExit(t, res, 1)

		if res.stdout != "" {
			t.Errorf("%s: stdout %q, want nothing", tc.name, res.stdout)
		}

		if res.err == nil {
			t.Errorf("%s: no error", tc.name)

			continue
		}

		msg := res.err.Error()
		if tc.exact != "" && msg != tc.exact {
			t.Errorf("%s: error %q, want %q", tc.name, msg, tc.exact)
		}
		if !strings.HasPrefix(msg, tc.prefix) {
			t.Errorf("%s: error %q, want it to start with %q", tc.name, msg, tc.prefix)
		}
		for _, has := range tc.has {
			if !strings.Contains(msg, has) {
				t.Errorf("%s: error %q, want it to say %q", tc.name, msg, has)
			}
		}
		for _, hasNot := range tc.hasNot {
			if strings.Contains(msg, hasNot) {
				t.Errorf("%s: error %q, want it not to say %q", tc.name, msg, hasNot)
			}
		}
	}
}

// Ground: contract — putting a limit after or between the report paths must
// enforce the same verdict, with base and new still compared in that order.
func TestCompareFlagsAmongReportPaths(t *testing.T) {
	dir := t.TempDir()
	base := okRun().write(t, dir, "base.json")
	worse := okRun()
	worse.failed += 50
	next := worse.write(t, dir, "next.json")

	for _, args := range [][]string{
		{base, next, "-max-errors-rise", "1%"},
		{base, "--max-errors-rise=1%", next},
		{"-max-errors-rise", "99%", base, next, "-max-errors-rise=1%"},
	} {
		res := runCLI(t.Context(), t, 10*time.Second, append([]string{"compare"}, args...)...)
		wantExit(t, res, 4)
	}
}

// Ground: contract — -- ends option parsing so a file can start with a dash.
func TestCompareEndOfOptionsAfterFirstPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	base := okRun().write(t, dir, "base.json")
	okRun().write(t, dir, "-new.json")
	res := runCLI(t.Context(), t, 10*time.Second, "compare", base, "--", "-new.json")
	wantExit(t, res, 0)
}

// Ground: contract — before interspersed flags, the final token following
// the first report path was always the second path, even if it looked like
// an option. Successful existing two-path commands must still work.
func TestComparePreservesDashPrefixedSecondPath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	base := okRun().write(t, dir, "base.json")
	for _, name := range []string{"-new.json", "-output=json", "-h", "--"} {
		t.Run(name, func(t *testing.T) {
			okRun().write(t, dir, name)
			plain := runCLI(t.Context(), t, 10*time.Second, "compare", base, name)
			wantExit(t, plain, 0)
			if !strings.Contains(plain.stdout, "no limit given") {
				t.Errorf("the comparison did not run: %s", plain.stdout)
			}

			res := runCLI(t.Context(), t, 10*time.Second, "compare", "-max-errors-rise", "1%", base, name)
			wantExit(t, res, 0)
			if !strings.Contains(res.stdout, "limit 1%: pass") {
				t.Errorf("the comparison did not enforce the limit: %s", res.stdout)
			}
		})
	}
}
