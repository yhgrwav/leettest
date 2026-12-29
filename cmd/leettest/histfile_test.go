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
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/metrics"
)

// writeTwoMethods is a -fake config of two methods with enough calls for a
// p99 (100) and a p99.9 (1000) on the first.
func writeTwoMethods(t *testing.T, appLines string) string {
	t.Helper()
	cfg := fmt.Sprintf(`app:
  target:
    ip: 127.0.0.1
    port: %s
  tls: false
%sload:
  warmup: 300ms
  calls:
    - method: %s
      rps: 1600
      duration: 1s
    - method: pkg.Svc/Other
      rps: 100
      duration: 1s
`, strings.TrimPrefix(closedPort(t), "127.0.0.1:"), appLines, checkMethod)
	path := filepath.Join(t.TempDir(), "leettest.yaml")
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readHistograms(t *testing.T, path string) []metrics.Histogram {
	t.Helper()
	hs, err := metrics.UnmarshalHistograms(readFile(t, path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return hs
}

type quantileJSON struct {
	NS         int64 `json:"ns"`
	LowerBound bool  `json:"lower_bound"`
}

// Ground: contract — the file holds what the JSON report's percentiles were
// computed from: per row, the same p50, p90, p99 and p99.9 to the nanosecond,
// the same lower-bound flag, and null where the file has too few observations.
func TestRun_HistogramsFileMatchesTheJSONReport(t *testing.T) {
	dir := t.TempDir()
	hist, report := filepath.Join(dir, "run.lthist"), filepath.Join(dir, "run.json")

	res := runCLI(t.Context(), t, 30*time.Second, "-fake", "-json-file", report, "-histograms-file", hist,
		"-c", writeTwoMethods(t, ""))
	doc, _ := os.ReadFile(report)
	skipIfStarved(t, res.err, doc)
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if !strings.Contains(res.stderr, hist) {
		t.Errorf("stderr does not name the histograms file:\n%s", res.stderr)
	}

	var parsed struct {
		Methods []struct {
			Method  string                   `json:"method"`
			Latency map[string]*quantileJSON `json:"latency"`
		} `json:"methods"`
	}
	if err := json.Unmarshal(readFile(t, report), &parsed); err != nil {
		t.Fatal(err)
	}

	hs := readHistograms(t, hist)
	if len(hs) != len(parsed.Methods) || len(hs) != 2 {
		t.Fatalf("%d histograms, %d JSON rows; want 2 of each", len(hs), len(parsed.Methods))
	}
	defined := 0
	for i, row := range parsed.Methods {
		h := hs[i]
		if h.Kind != metrics.KindMethod || h.Name != row.Method {
			t.Errorf("histogram %d is %s %q, JSON row %q", i, h.Kind, h.Name, row.Method)
			continue
		}
		for key, p := range map[string]float64{"p50": 0.50, "p90": 0.90, "p99": 0.99, "p999": 0.999} {
			want := row.Latency[key]
			if p >= 0.99 && h.Snapshot.Count() < metrics.MinCount(p) {
				if want != nil {
					t.Errorf("%s %s: the file has %d observations, the JSON a value", row.Method, key, h.Snapshot.Count())
				}
				continue
			}
			q := h.Snapshot.Percentile(p)
			if want == nil || int64(q.Value) != want.NS || q.Exact == want.LowerBound {
				t.Errorf("%s %s: file %+v, JSON %+v", row.Method, key, q, want)
			}
			defined++
		}
	}
	if defined < 6 {
		t.Errorf("only %d percentiles compared: the run is too small to check p99 and p99.9", defined)
	}
}

// Ground: contract — a run stopped by Ctrl-C (exit 3) has a report, and the
// histograms are saved with it.
func TestRun_HistogramsFileOfAStoppedRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lthist")

	res := runSignalled(t, "      timeout: 300ms\n", func(stops, _ chan<- struct{}) { stops <- struct{}{} },
		"-histograms-file", path)

	if exitCode(res.err) != 3 {
		t.Fatalf("exit code %d, want 3", exitCode(res.err))
	}
	if hs := readHistograms(t, path); len(hs) != 1 || hs[0].Snapshot.Count() == 0 {
		t.Errorf("histograms %+v, want one method with observations", hs)
	}
}

// Ground: contract — the file is never overwritten, a search refuses it, and
// a dry run refuses the flag: each is exit 1 with nothing sent.
func TestRun_HistogramsFileRefusals(t *testing.T) {
	target := startTarget(t)
	path := filepath.Join(t.TempDir(), "run.lthist")
	if err := os.WriteFile(path, []byte("earlier"), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t.Context(), t, 10*time.Second, "-histograms-file", path, "-c", writeConfig(t, target.addr, checkMethod, plaintext))
	if exitCode(res.err) != 1 || res.err == nil || !strings.Contains(res.err.Error(), "exists") {
		t.Errorf("existing file: err = %v, want exit 1 naming it as existing", res.err)
	}
	if got := string(readFile(t, path)); got != "earlier" {
		t.Errorf("the existing file was changed: %q", got)
	}
	if n := target.health.calls.Load(); n != 0 {
		t.Errorf("the target received %d calls, want none", n)
	}

	fresh := filepath.Join(t.TempDir(), "search.lthist")
	res = runCLI(t.Context(), t, 30*time.Second, "-fake", "-histograms-file", fresh, "-c", writeSearch(t, closedPort(t), checkMethod))
	if exitCode(res.err) != 1 || res.stdout != "" {
		t.Errorf("a search: err = %v, stdout %q; want exit 1 and no report", res.err, res.stdout)
	}
	if _, err := os.Stat(fresh); err == nil {
		t.Error("a search left a histograms file")
	}

	res = runCLI(t.Context(), t, 10*time.Second, "-dry-run", "-histograms-file", fresh, "-c", writeConfig(t, target.addr, checkMethod, plaintext))
	if exitCode(res.err) != 1 {
		t.Errorf("-dry-run: err = %v, want exit 1", res.err)
	}
}

// Ground: contract — app.histograms_file is relative to the config file, and
// the flag wins over it.
func TestRun_HistogramsFileFromTheConfig(t *testing.T) {
	cfg := writeTwoMethods(t, "  histograms_file: from-config.lthist\n")
	report := newJSONPath(t)
	res := runCLI(t.Context(), t, 30*time.Second, "-fake", "-json-file", report, "-c", cfg)
	doc, _ := os.ReadFile(report)
	skipIfStarved(t, res.err, doc)
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}
	if hs := readHistograms(t, filepath.Join(filepath.Dir(cfg), "from-config.lthist")); len(hs) != 2 {
		t.Errorf("%d histograms from the config key, want 2", len(hs))
	}

	flagPath := filepath.Join(t.TempDir(), "flag.lthist")
	cfg = writeTwoMethods(t, "  histograms_file: unused.lthist\n")
	res = runCLIUnlessStarved(t.Context(), t, 30*time.Second, "-fake", "-histograms-file", flagPath, "-c", cfg)
	if res.err != nil {
		t.Fatalf("run: %v", res.err)
	}
	readHistograms(t, flagPath)
	if _, err := os.Stat(filepath.Join(filepath.Dir(cfg), "unused.lthist")); err == nil {
		t.Error("the config's path was written although the flag was given")
	}
}

// Ground: contract — a scenario's iteration latency goes into the file under
// the JSON's scenarios[].name, after the method rows, with the JSON's p50 and
// p99; the warm-up is in neither.
func TestRun_HistogramsFileHoldsTheScenarioAsTheJSONReport(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "leettest.yaml")
	if err := os.WriteFile(cfg, fmt.Appendf(nil, `app:
  target:
    ip: 127.0.0.1
    port: %s
  tls: false
load:
  warmup: 300ms
  calls:
    - method: %s
      rps: 400
      duration: 1s
      scenario: check-twice
      steps:
        - method: pkg.Svc/Second
`, strings.TrimPrefix(closedPort(t), "127.0.0.1:"), checkMethod), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	hist, report := filepath.Join(dir, "run.lthist"), filepath.Join(dir, "run.json")
	res := runCLI(t.Context(), t, 30*time.Second, "-fake", "-json-file", report, "-histograms-file", hist, "-c", cfg)
	if res.err != nil {
		t.Fatalf("run: %v\nstderr:\n%s", res.err, res.stderr)
	}

	var parsed struct {
		Methods   []struct{} `json:"methods"`
		Scenarios []struct {
			Name    string                   `json:"name"`
			Latency map[string]*quantileJSON `json:"latency"`
		} `json:"scenarios"`
	}
	if err := json.Unmarshal(readFile(t, report), &parsed); err != nil {
		t.Fatal(err)
	}
	hs := readHistograms(t, hist)
	if len(parsed.Scenarios) != 1 || len(hs) != len(parsed.Methods)+1 {
		t.Fatalf("%d histograms for %d rows and %d scenarios", len(hs), len(parsed.Methods), len(parsed.Scenarios))
	}
	h, want := hs[len(hs)-1], parsed.Scenarios[0]
	if h.Kind != metrics.KindScenario || h.Name != want.Name {
		t.Fatalf("last histogram is %s %q, want scenario %q", h.Kind, h.Name, want.Name)
	}
	for key, p := range map[string]float64{"p50": 0.50, "p99": 0.99} {
		q, w := h.Snapshot.Percentile(p), want.Latency[key]
		if w == nil || int64(q.Value) != w.NS || q.Exact == w.LowerBound {
			t.Errorf("scenario %s: file %+v, JSON %+v", key, q, w)
		}
	}
	for _, m := range hs[:len(hs)-1] {
		if m.Kind != metrics.KindMethod {
			t.Errorf("%s %q before the scenario: the method rows come first", m.Kind, m.Name)
		}
	}
}

// Ground: contract — the way out with no report (the third stop) removes the
// reserved histograms file, as it does the JSON file.
func TestExitNow_RemovesTheHistogramsFileOfTheRunInProgress(t *testing.T) {
	path := filepath.Join(t.TempDir(), "run.lthist")

	var exitedWith atomic.Int64
	exitedWith.Store(-1)
	origExit := exitProcess
	exitProcess = func(code int) { exitedWith.Store(int64(code)) }
	t.Cleanup(func() { exitProcess = origExit })

	var existedBefore, missingAfter bool
	runSignalled(t, "      timeout: 300ms\n", func(stops, _ chan<- struct{}) {
		_, err := os.Stat(path)
		existedBefore = err == nil
		exitNow()
		missingAfter = fileMissing(t, path)
		stops <- struct{}{}
	}, "-histograms-file", path)

	if exitedWith.Load() < 0 {
		t.Fatal("exitNow did not exit")
	}
	if !existedBefore || !missingAfter {
		t.Errorf("file there during the run %v, gone after exitNow %v; want both", existedBefore, missingAfter)
	}
}
