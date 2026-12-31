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

package examples_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/yhgrwav/leettest/pkg/export/prometheus"
)

// stabilityPages are the four pages of the 1.x promise; each lists the same
// names.
var stabilityPages = []string{
	"../docs/ru/stability.md", "../docs/en/stability.md",
	"../docs/de/stability.md", "../docs/zh-CN/stability.md",
}

var backticked = regexp.MustCompile("`([^`]+)`")

// prometheusSection is the page's part about Prometheus: from its heading to
// the next heading.
func prometheusSection(t *testing.T, page string) []string {
	t.Helper()
	text, err := os.ReadFile(page)
	if err != nil {
		t.Fatal(err)
	}
	var section []string
	in := false
	for line := range strings.SplitSeq(string(text), "\n") {
		if strings.HasPrefix(line, "#") {
			in = strings.HasPrefix(line, "### ") && strings.Contains(line, "Prometheus")
			continue
		}
		if in {
			section = append(section, line)
		}
	}
	if len(section) == 0 {
		t.Fatalf("%s: no Prometheus section", page)
	}

	return section
}

// pageMetrics are the series the section names and the labels on its line
// with `le`; the histogram suffixes (`_bucket`) are not names.
func pageMetrics(t *testing.T, page string) (series, labels []string) {
	t.Helper()
	for _, line := range prometheusSection(t, page) {
		tokens := backticked.FindAllStringSubmatch(line, -1)
		hasLe := slices.ContainsFunc(tokens, func(m []string) bool { return m[1] == "le" })
		for _, m := range tokens {
			switch name := m[1]; {
			case strings.HasPrefix(name, "leettest_"):
				series = append(series, name)
			case hasLe && !strings.HasPrefix(name, "_"):
				labels = append(labels, name)
			}
		}
	}
	slices.Sort(series)
	slices.Sort(labels)

	return series, labels
}

var (
	typeLine   = regexp.MustCompile(`^# TYPE (\S+) `)
	labelNames = regexp.MustCompile(`([a-z_]+)="`)
)

// exportedMetrics renders a view with every part set and reads back the
// families it declares and the label names its samples carry. A view without
// user labels: those are the user's, not the promise's.
func exportedMetrics(t *testing.T) (series, labels []string) {
	t.Helper()
	hist := prometheus.Histogram{Cumulative: [19]int64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}, Count: 1, SumSeconds: 0.01}
	view := prometheus.View{
		Started: true, InFlight: 1, Warmup: true, StartLag: hist,
		Methods: []prometheus.Method{{
			Name: "pkg.Svc/Get", PlannedRPS: 1,
			Calls:   [11]int64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1},
			Latency: hist, NotSent: [3]int64{1, 1, 1}, WarmupSent: 1,
		}, {
			Name:       "pkg.Svc/Watch",
			PlannedRPS: 1,
			Stream: &prometheus.Stream{
				FirstMessage: hist, Duration: hist, Gaps: hist,
				Messages: 2, Bytes: 4, Stalled: 1, UnexpectedBreaks: 1,
				Censored: [6]int{1, 1, 1, 1, 1, 1}, Active: new(1),
			},
		}},
	}
	var b strings.Builder
	if err := prometheus.Render(&b, view); err != nil {
		t.Fatal(err)
	}
	seenLabel := map[string]bool{}
	for line := range strings.SplitSeq(b.String(), "\n") {
		if m := typeLine.FindStringSubmatch(line); m != nil {
			series = append(series, m[1])
			continue
		}
		if strings.HasPrefix(line, "#") {
			continue
		}
		for _, m := range labelNames.FindAllStringSubmatch(line, -1) {
			if !seenLabel[m[1]] {
				seenLabel[m[1]] = true
				labels = append(labels, m[1])
			}
		}
	}
	slices.Sort(series)
	slices.Sort(labels)
	if len(series) == 0 {
		t.Fatal("the export rendered no series: the test reads nothing")
	}

	return series, labels
}

// Ground: contract — stability.md promises these series and labels until 2.0;
// a series added, renamed or dropped in the export without the page makes the
// promise false.
func TestStabilityPage_NamesEveryPrometheusSeriesAndLabel(t *testing.T) {
	wantSeries, wantLabels := exportedMetrics(t)
	for _, page := range stabilityPages {
		series, labels := pageMetrics(t, page)
		if !slices.Equal(series, wantSeries) {
			t.Errorf("%s: series %v, the export has %v", page, series, wantSeries)
		}
		if !slices.Equal(labels, wantLabels) {
			t.Errorf("%s: labels %v, the export has %v", page, labels, wantLabels)
		}
	}
}

// abortCodes are the exits without a report: 128 plus SIGINT or SIGTERM, the
// two signals the CLI catches (cmd/leettest abortCode, checked in main_test.go).
var abortCodes = []int{130, 143}

// returnedCodes are the integer literals the named functions of a file return.
func returnedCodes(t *testing.T, file string, funcs ...string) []int {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var codes []int
	for _, decl := range parsed.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !slices.Contains(funcs, fn.Name.Name) {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			ret, ok := n.(*ast.ReturnStmt)
			if !ok || len(ret.Results) != 1 {
				return true
			}
			if lit, ok := ret.Results[0].(*ast.BasicLit); ok && lit.Kind == token.INT {
				code, _ := strconv.Atoi(lit.Value)
				codes = append(codes, code)
			}
			return true
		})
	}
	if len(codes) == 0 {
		t.Fatalf("%s: no exit code found in %v: the test reads nothing", file, funcs)
	}

	return codes
}

var exitRow = regexp.MustCompile("^\\| `(\\d+)` \\|")

// Ground: contract — every exit code the CLI returns is on the page that
// promises them until 2.0; a new code without a row would be outside the
// promise without anyone deciding so.
func TestStabilityPage_ListsEveryExitCode(t *testing.T) {
	codes := append(returnedCodes(t, "../cmd/leettest/main.go", "exitCode"),
		returnedCodes(t, "../cmd/leettest/breakpoint.go", "searchExitCode")...)
	codes = append(codes, abortCodes...)
	for _, page := range stabilityPages {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		var rows []int
		for line := range strings.SplitSeq(string(text), "\n") {
			if m := exitRow.FindStringSubmatch(line); m != nil {
				n, _ := strconv.Atoi(m[1])
				rows = append(rows, n)
			}
		}
		for _, code := range codes {
			if !slices.Contains(rows, code) {
				t.Errorf("%s: exit code %d is returned by the CLI but has no row", page, code)
			}
		}
	}
}
