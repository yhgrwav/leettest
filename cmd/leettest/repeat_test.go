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
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// Ground: contract — a refused -repeat sends nothing and exits 1.
func TestRepeat_RefusedBeforeTraffic(t *testing.T) {
	srv := startServer(t, 0, true)
	cfg := writeConfig(t, srv.addr, checkMethod, plaintext)
	dir := t.TempDir()

	for name, args := range map[string][]string{
		"zero":            {"-repeat", "0"},
		"negative":        {"-repeat", "-1"},
		"fraction":        {"-repeat", "1.5"},
		"overflow":        {"-repeat", "99999999999999999999"},
		"over the limit":  {"-repeat", "101"},
		"hexadecimal":     {"-repeat", "0x2"},
		"json":            {"-repeat", "2", "-output", "json"},
		"json file":       {"-repeat", "2", "-json-file", filepath.Join(dir, "a.json")},
		"histograms":      {"-repeat", "2", "-histograms-file", filepath.Join(dir, "h")},
		"dry run":         {"-repeat", "2", "-dry-run"},
		"metrics":         {"-repeat", "2", "-metrics-listen", "127.0.0.1:0"},
		"config on stdin": {"-repeat", "2", "-c", "/dev/stdin"},
	} {
		t.Run(name, func(t *testing.T) {
			res := runCLI(t.Context(), t, 20*time.Second, append([]string{"-c", cfg}, args...)...)
			if exitCode(res.err) != 1 || !strings.Contains(res.err.Error()+res.stderr, "repeat") {
				t.Errorf("exit %d, %v; want 1 with an error about -repeat", exitCode(res.err), res.err)
			}
		})
	}

	// Without -c: a conversion names the first run flag it meets.
	conv := runCLI(t.Context(), t, 20*time.Second, "-report-html", filepath.Join(dir, "r.json"), "-repeat", "2")
	if exitCode(conv.err) != 1 || !strings.Contains(conv.stderr, "-repeat with -report-html") {
		t.Errorf("-report-html: exit %d\n%s", exitCode(conv.err), conv.stderr)
	}

	realCfg := writeConfig(t, srv.addr, checkMethod, plaintext+"\n  mode: real")
	raw, err := os.ReadFile(realCfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(realCfg, append(raw, []byte("  ramp: 1s\n  stop_on_errors: 50%\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	res := runCLI(t.Context(), t, 20*time.Second, "-c", realCfg, "-repeat", "2", "-yes")
	if exitCode(res.err) != 1 || !strings.Contains(res.err.Error(), "repeat") {
		t.Errorf("app.mode real: %v, want an error about -repeat", res.err)
	}

	if n := srv.health.calls.Load(); n != 0 {
		t.Errorf("the target got %d calls, want none", n)
	}
}

// Ground: signal — N full runs of the same plan, labelled, then the ranges.
func TestRepeat_RunsThePlanThreeTimes(t *testing.T) {
	srv := startServer(t, 0, true)
	cfg := writeConfigWith(t, srv.addr, checkMethod, plaintext,
		"      templates: true\n      data:\n        service: \"{{seq}}\"\n")

	one := runCLI(t.Context(), t, 20*time.Second, "-c", cfg, "-repeat", "1")
	if one.err != nil || strings.Contains(one.stdout, "run 1/1") || strings.Contains(one.stdout, "spread") {
		t.Fatalf("-repeat 1 is not the ordinary path: %v\n%s", one.err, one.stdout)
	}
	single := srv.health.calls.Load()

	res := runCLI(t.Context(), t, 30*time.Second, "-c", cfg, "-repeat", "3")
	if res.err != nil {
		t.Fatalf("%v\n%s", res.err, res.stderr)
	}
	if got := srv.health.calls.Load() - single; got != 3*single {
		t.Errorf("three runs sent %d calls, want 3 x %d", got, single)
	}
	// The counters start again in every run: each one's last seq is the same.
	last := regexp.MustCompile(`last seq \d+`).FindAllString(res.stdout, -1)
	if len(last) != 3 || last[0] != last[1] || last[1] != last[2] {
		t.Errorf("template lines %q, want three equal ones", last)
	}
	for _, w := range []string{"run 1/3", "run 2/3", "run 3/3", "spread of 3 runs", "p99: ", "sent/s: "} {
		if !strings.Contains(res.stdout, w) {
			t.Errorf("no %q in:\n%s", w, res.stdout)
		}
	}
}

// Ground: contract — the runs share the seed of a random order.
func TestRepeat_SameSeed(t *testing.T) {
	srv := startServer(t, 0, true)
	data := filepath.Join(t.TempDir(), "d.jsonl")
	if err := os.WriteFile(data, []byte("{\"service\":\"\"}\n{\"service\":\"\"}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := writeConfigWith(t, srv.addr, checkMethod, plaintext,
		"      dataset: "+filepath.ToSlash(data)+"\n      dataset_order: random\n")

	res := runCLI(t.Context(), t, 30*time.Second, "-c", cfg, "-repeat", "2")
	seeds := regexp.MustCompile(`seed (\d+)`).FindAllStringSubmatch(res.stdout, -1)
	if res.err != nil || len(seeds) != 2 || seeds[0][1] != seeds[1][1] {
		t.Errorf("seeds %v, %v\n%s%s", seeds, res.err, res.stdout, res.stderr)
	}
}

// Ground: contract — a missed limit does not end the series and exits 4.
func TestRepeat_MissedLimitGoesOn(t *testing.T) {
	// The fake target answers in 25 ms, over the limit; p99 is judged from a
	// hundred calls.
	cfg := writeConfigWith(t, "127.0.0.1:1", checkMethod, plaintext,
		"      pass:\n        p99: 1ms\n        errors: 100%\n")
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, []byte(strings.Replace(string(raw), "rps: 50", "rps: 500", 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	res := runCLI(t.Context(), t, 30*time.Second, "-fake", "-c", cfg, "-repeat", "2")
	if exitCode(res.err) != 4 || !strings.Contains(res.stdout, "run 2/2") || !strings.Contains(res.stdout, "spread of 2 runs") {
		t.Errorf("exit %d, %v\n%s%s", exitCode(res.err), res.err, res.stdout, res.stderr)
	}
}

// Ground: concurrency — a stop during a run or between runs starts no other
// run, keeps the reports and omits the ranges.
func TestRepeat_Stop(t *testing.T) {
	for _, tc := range []struct {
		name          string
		between, fake bool
	}{
		{name: "during a run"},
		{name: "between runs", between: true},
		// Nothing to connect to: only the check before a start holds it back.
		{name: "between runs of the fake target", between: true, fake: true},
	} {
		between := tc.between
		t.Run(tc.name, func(t *testing.T) {
			stops := make(chan struct{})
			// The second send returns only once the first press was handled.
			press := func() { stops <- struct{}{}; stops <- struct{}{} }

			starts := 0
			oldStart, oldBetween := runStarting, repeatBetween
			t.Cleanup(func() { runStarting, repeatBetween = oldStart, oldBetween })
			runStarting = func(*engine.Engine) {
				starts++
				if !between {
					stops <- struct{}{}
				}
			}
			repeatBetween = func() {
				if between {
					press()
				}
			}

			dir := t.TempDir()
			t.Setenv("APPDATA", dir)
			t.Setenv("XDG_CONFIG_HOME", dir)

			srv := startServer(t, 0, true)
			var stdout, stderr syncBuffer
			args := []string{"-c", writeConfig(t, srv.addr, checkMethod, plaintext), "-repeat", "3"}
			if tc.fake {
				args = append(args, "-fake")
			}
			err := run(t.Context(), stops, nil, args, &stdout, &stderr)

			out := stdout.String()
			if exitCode(err) != 3 || starts != 1 || !strings.Contains(out, "run 1/3") ||
				strings.Contains(out, "run 2/3") || strings.Contains(out, "spread") {
				t.Errorf("exit %d, %d starts, %v\n%s", exitCode(err), starts, err, out)
			}
		})
	}
}

// Ground: contract — a run whose numbers are not valid ends the series with
// its own code.
func TestRepeat_InvalidRunEndsTheSeries(t *testing.T) {
	srv := startServer(t, 0, false)
	cfg := writeConfig(t, srv.addr, missingMethod, plaintext)

	res := runCLI(t.Context(), t, 20*time.Second, "-c", cfg, "-repeat", "3")
	if exitCode(res.err) != 2 || !strings.Contains(res.stdout, "run 1/3") ||
		strings.Contains(res.stdout, "run 2/3") || strings.Contains(res.stdout, "spread") {
		t.Errorf("exit %d, %v\n%s", exitCode(res.err), res.err, res.stdout)
	}
}

// Ground: contract — only a complete run, its limits met or missed, is
// followed by the next one.
func TestRepeatGoesOn(t *testing.T) {
	for err, want := range map[error]bool{
		nil: true, ErrThresholdsFailed: true,
		ErrInvalidRun: false, ErrIncomplete: false, os.ErrDeadlineExceeded: false,
	} {
		if got := repeatGoesOn(err); got != want {
			t.Errorf("repeatGoesOn(%v) = %v, want %v", err, got, want)
		}
	}
}
