// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

//go:build unix

package main

// The brief's criteria at the level of the whole command, with the terminal
// seam forced open: this is the path a user in an active TTY takes, and the one
// that broke — Bubble Tea's own signal handler ended the live view on the first
// SIGINT with "program was interrupted" and no report was written at all.
// run() is driven exactly like main() drives it: stops carries SIGINT presses,
// aborts carries SIGTERM. These tests guard the ladder and the report behind
// those channels; the OS route itself — a real SIGINT against the view's own
// handler — is guarded by the child-process tests in internal/cli.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
)

// ttyRun hosts one run() with the terminal seam forced open and a real
// controlling terminal behind it: bubbletea opens /dev/tty for its input, which
// a test binary without one does not have. stdout and stderr are real pipes
// read continuously: a live view writes frames without end until the run
// returns, and a buffer nobody drains would block it. The channels of main()
// stand where its signal handler stands, so a press is exactly what SIGINT
// does on a terminal.
type ttyRun struct {
	stops    chan struct{}
	aborts   chan struct{}
	done     chan error
	finished chan struct{}
	tty      *os.File
	stdin    *os.File
	outPath  string
	errPath  string
	hardEOF  chan struct{}
}

// configuredSettings fills the isolated config dir with a saved settings file,
// so a forced-terminal run goes straight to its own view instead of stopping
// at the first-run setup dialog, which waits for keys nobody presses.
func configuredSettings(t *testing.T, dir string) {
	t.Helper()

	path := filepath.Join(dir, "leettest", "settings.yaml")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("settings dir: %v", err)
	}

	body := "mode: dark\npalette: default\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write settings: %v", err)
	}
}

// String returns everything printed on one seam. It waits for the run's
// goroutine to signal that it returned and closed the writers; waiting on
// r.done itself would miss a first receiver, so the goroutine closes this
// channel once, for every later reader too. On the timeout path hardEOF
// releases the wait and the file stands as written so far.
func (r *ttyRun) String(which *string) string {
	select {
	case <-r.finished:
	case <-r.hardEOF:
	}

	body, err := os.ReadFile(*which)
	if err != nil {
		return "(unreadable output: " + err.Error() + ")"
	}

	return string(body)
}

// startTTYRun begins run() with args; the caller waits for the load itself.
// inStdin is what the view's input sees: "tty" for the running-load tests,
// where bubbletea must own a terminal's keys alone — a pipe there steals
// keypresses with the test binary's own reader. "before-load" opens no view at
// all, so its stdin stays a dead pipe.
func startTTYRun(t *testing.T, inStdin string, args ...string) *ttyRun {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	configuredSettings(t, dir)

	outPath := filepath.Join(dir, "run.out")
	errPath := filepath.Join(dir, "run.err")
	outF, oferr := os.OpenFile(outPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if oferr != nil {
		t.Fatalf("out file: %v", oferr)
	}
	errF, efer := os.OpenFile(errPath, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if efer != nil {
		t.Fatalf("err file: %v", efer)
	}

	r := &ttyRun{
		stops:    make(chan struct{}, 8),
		aborts:   make(chan struct{}, 8),
		done:     make(chan error, 1),
		finished: make(chan struct{}),
		outPath:  outPath,
		errPath:  errPath,
		hardEOF:  make(chan struct{}),
	}
	t.Cleanup(func() { _ = outF.Close(); _ = errF.Close() })

	if inStdin == "tty" {
		// The view's input: run() under a test takes stdin as it is, and when it
		// is not a terminal bubbletea opens /dev/tty — which a bare go test
		// without a pty does not have. Under "script" the controlling tty is
		// shared with the test binary's own readers; these tests press through
		// the stops channel, never keys, so no injected key races anything here.
		tty, terr := os.OpenFile("/proc/self/fd/0", os.O_RDWR, 0)
		if terr != nil {
			t.Skipf("no terminal for the live view: %v", terr)
		}
		r.tty = tty
		t.Cleanup(func() { _ = tty.Close() })

		realStdin := os.Stdin
		os.Stdin = tty
		t.Cleanup(func() { os.Stdin = realStdin })
	} else {
		inR, inW, ierr := os.Pipe()
		if ierr != nil {
			t.Fatalf("pipe: %v", ierr)
		}
		_ = inW.Close() // bubbletea reads EOF and keeps its loop off this seam.
		r.stdin = inR
		t.Cleanup(func() { _ = inR.Close() })

		realStdin := os.Stdin
		os.Stdin = inR
		t.Cleanup(func() { os.Stdin = realStdin })
	}

	realTerm := stderrIsTerminal
	stderrIsTerminal = func(io.Writer) bool { return true }
	// The live view paints on the process stderr, which bubbletea takes when
	// the program starts — so the swap must happen before run() builds it and
	// back after it returns, not merely around the call. Frames land in errF,
	// where the polls below read them.
	realStderr := os.Stderr
	os.Stderr = errF

	go func() {
		err := run(t.Context(), r.stops, r.aborts, args, outF, errF)
		// The view is down by now: hand the process stderr back before the
		// writers close, so nothing of a later test paints into this file.
		os.Stderr = realStderr
		_ = outF.Close()
		_ = errF.Close()
		r.done <- err
		close(r.finished)
	}()

	t.Cleanup(func() {
		stderrIsTerminal = realTerm
		// A test that timed out leaves run() alive; the next swap must not
		// stack behind it forever.
		os.Stderr = realStderr
	})

	return r
}

// waitStarted runs the config until calls are in flight, so a press lands in
// the middle of the load rather than during the connection.
func waitStarted(t *testing.T, args ...string) *ttyRun {
	t.Helper()

	started := make(chan struct{})

	runStarting = func(eng *engine.Engine) {
		go func() {
			tick := time.NewTicker(5 * time.Millisecond)
			defer tick.Stop()
			for range tick.C {
				if eng.Snapshot().InFlight > 0 {
					close(started)

					return
				}
			}
		}()
	}

	t.Cleanup(func() { runStarting = func(*engine.Engine) {} })

	r := startTTYRun(t, "tty", args...)

	select {
	case <-started:
	case err := <-r.done:
		t.Fatalf("the run ended before it started: %v\nstderr:\n%s", err, r.out())

		return nil
	case <-time.After(8 * time.Second):
		logGoroutines(t)
		t.Fatalf("the run did not get calls in flight\nstderr:\n%s", r.out())

		return nil
	}

	return r
}

func (r *ttyRun) out() string { return r.String(&r.outPath) }

// waitStartedStep runs the search until its live screen shows a step of its
// own ("step 1 of at most"), so the press lands mid-search with the view up.
// The engine seam of waitStarted cannot serve here: the search builds a fresh
// engine per run and never hands it to runStarting.
func waitStartedStep(t *testing.T, r *ttyRun) {
	t.Helper()

	deadline := time.Now().Add(40 * time.Second)
	for time.Now().Before(deadline) {
		// The place line names the live step from the first tick, independent
		// of the clock bound's arithmetic (PlanLineRamp adds the connect
		// timeout before rounding, so the painted bound is not Worst alone).
		// The plan header words ("breaking-point search") belong to the final
		// screen and never appear while a step is live.
		if r.shown("step 1 of at most") {
			return
		}

		select {
		case err := <-r.done:
			logGoroutines(t)
			t.Fatalf("the search ended before its screen showed: %v\nstderr:\n%s", err, r.err())

			return
		default:
		}

		time.Sleep(25 * time.Millisecond)
	}

	logGoroutines(t)
	err := r.err()
	t.Fatalf("the search screen never came up\nstderr:\n%s", err)
}

// waitShown says whether the live screen painted want within a few seconds of
// now — for a frame that follows the plan line but not by construction.
func waitShown(t *testing.T, r *ttyRun, want string) bool {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if r.shown(want) {
			return true
		}

		select {
		case <-r.done:
			return r.shown(want)
		default:
		}

		time.Sleep(25 * time.Millisecond)
	}

	return r.shown(want)
}

// err reads stderr as it stands right now, without waiting for run() to end.
func (r *ttyRun) err() string {
	data, readErr := os.ReadFile(r.errPath)
	if readErr != nil {
		return fmt.Sprintf("reading stderr: %v", readErr)
	}

	return string(data)
}

// shown says whether the live screen has painted want so far. String waits
// for the run to end, which a poll must never do; this reads the growing file.
func (r *ttyRun) shown(want string) bool {
	return strings.Contains(r.err(), want)
}

// finish waits for run() to return.
func (r *ttyRun) finish(t *testing.T, limit time.Duration) error {
	t.Helper()

	var err error

	select {
	case err = <-r.done:
	case <-time.After(limit):
		logGoroutines(t)
		close(r.hardEOF)
		t.Fatalf("run did not return within %s\nstdout:\n%s\nstderr:\n%s",
			limit, r.outHard(), r.errHard())

		return err
	}

	return err
}

func (r *ttyRun) outHard() string {
	return r.String(&r.outPath)
}

func (r *ttyRun) errHard() string {
	return r.String(&r.errPath)
}

// oneJSONDoc parses text that must hold exactly one JSON document.
func oneJSONDoc(t *testing.T, out string) map[string]interface{} {
	t.Helper()

	trimmed := strings.TrimSpace(out)
	if trimmed == "" {
		t.Fatalf("output is empty, want one JSON document")
	}

	dec := json.NewDecoder(strings.NewReader(trimmed))

	var doc map[string]interface{}
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("output is not a JSON document: %v\n%s", err, out)
	}

	if err := dec.Decode(new(interface{})); !errors.Is(err, io.EOF) {
		t.Fatalf("output carries more than one JSON document:\n%s", out)
	}

	return doc
}

// heldCallsConfig is a minute of calls the fake holds for 20 s: a press finds
// requests in flight and a gentle drain ends on their own deadlines.
func heldCallsConfig(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "leettest.yaml")

	body := fmt.Sprintf(`app:
  target:
    ip: localhost
    port: 1
load:
  calls:
    - method: %s
      rps: 50
      duration: 1m
      timeout: 30s
`, checkMethod)

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return path
}

func TestTTY_SinglePressKeepsOneIncompleteJSONReport(t *testing.T) {
	cfg := heldCallsConfig(t)

	r := waitStarted(t, "-c", cfg, "-fake", "-fake-delay", "20s", "-output", "json")

	// One press means the gentle stop: the held calls finish, nothing is cut.
	r.stops <- struct{}{}

	err := r.finish(t, 40*time.Second)

	if exitCode(err) != 3 {
		t.Fatalf("a stopped run with a terminal exits %d, want 3\nstderr:\n%s", exitCode(err), r.errHard())
	}

	doc := oneJSONDoc(t, r.outHard())

	if doc["outcome"] != "incomplete" {
		t.Errorf("outcome is %v, want incomplete", doc["outcome"])
	}

	if aborted, _ := doc["aborted"].(float64); aborted != 0 {
		t.Errorf("one gentle press aborted %v calls, want the held calls to finish", aborted)
	}

	if sent, _ := doc["sent"].(float64); sent <= 0 {
		t.Errorf("the kept report has no sent calls: %v", doc["sent"])
	}
}

func TestTTY_SecondPressCutsHeldCallsAndStillReports(t *testing.T) {
	cfg := heldCallsConfig(t)

	r := waitStarted(t, "-c", cfg, "-fake", "-fake-delay", "20s", "-output", "json")

	r.stops <- struct{}{}
	r.stops <- struct{}{}

	err := r.finish(t, 40*time.Second)

	if exitCode(err) != 3 {
		t.Fatalf("exit code is %d, want 3\nstderr:\n%s", exitCode(err), r.errHard())
	}

	doc := oneJSONDoc(t, r.outHard())

	if doc["outcome"] != "incomplete" {
		t.Errorf("outcome is %v, want incomplete", doc["outcome"])
	}

	if aborted, _ := doc["aborted"].(float64); aborted <= 0 {
		t.Errorf("the second press cut no calls: aborted is %v", doc["aborted"])
	}
}

// startedSearchSection is a search whose steps outlive their hold: the fake
// answers in 6 s, later than a step's 5 s window, so every step ends on its
// own deadline and the plan keeps climbing — until the press stops it. A
// target that refuses dials would end the search as a plain error before any
// frame; a once-dataset would end it "stopped" by itself, before any press.
const startedSearchSection = `  breakpoint:
    from: 400
    to: 640
    settle: 50ms
    hold: 5s
`

func TestTTY_SearchScreenKeepsStoppedResultInJSONFile(t *testing.T) {
	jsonPath := filepath.Join(t.TempDir(), "search.json")

	cfg := writeSearchWith(t, closedPort(t), startedSearchSection, "30s", "", checkMethod)

	r := startTTYRun(t, "tty", "-c", cfg, "-output", "text", "-json-file", jsonPath, "-fake", "-fake-delay", "6s")

	// The screen is up from the first tick; a press that lands earlier hits no
	// stopper at all (the signal goroutine drops it while the search's stopper
	// is not stored yet). The steps run for seconds now, so past the plan line
	// wait for the head step to actually be on the screen — its panel names the
	// rate being measured.
	waitStartedStep(t, r)
	// waitStartedStep already found a live step line; the press must land while
	// a step is still running, so no second gate here.

	r.stops <- struct{}{}

	err := r.finish(t, 60*time.Second)

	if exitCode(err) != 3 {
		t.Fatalf("a stopped search exits %d, want 3\nstderr:\n%s", exitCode(err), r.errHard())
	}

	raw, ferr := os.ReadFile(jsonPath)
	if ferr != nil {
		t.Fatalf("the stopped search left no JSON file: %v", ferr)
	}

	doc := oneJSONDoc(t, string(raw))

	bp, ok := doc["breakpoint"].(map[string]interface{})
	if !ok {
		t.Fatalf("the stopped search saved no breakpoint section:\n%s", raw)
	}

	if bp["outcome"] != "stopped" {
		t.Fatalf("the stopped search saved outcome %v, want stopped:\n%s", bp["outcome"], raw)
	}

	runs, ok := bp["runs"].([]interface{})
	if !ok || len(runs) == 0 {
		t.Fatalf("the stopped search saved no runs:\n%s", raw)
	}

	first, ok := runs[0].(map[string]interface{})
	if !ok {
		t.Fatalf("the first saved run is not an object:\n%s", raw)
	}

	rep, ok := first["report"].(map[string]interface{})
	if !ok {
		t.Fatalf("the first saved run has no report:\n%s", raw)
	}

	// The press lands while the head step is still in its warm-up: the search's
	// gentle stop ends that step before its measured window opens, so what it
	// carries is the calls it began — warm-up included. sent plus scheduled is
	// what says the report covers a run that happened; each alone reads zero
	// for a step stopped this early.
	sent, _ := rep["sent"].(float64)
	scheduled, _ := rep["scheduled"].(float64)
	warmupSent, _ := rep["warmup_sent"].(float64)
	if sent+scheduled+warmupSent <= 0 {
		t.Errorf("the stopped step reports sent %v, scheduled %v, warmup_sent %v, want the calls it began:\n%s",
			sent, scheduled, warmupSent, raw)
	}
}

func TestTTY_PressBeforeLoadStartRefusesWithoutAReport(t *testing.T) {
	cfg := heldCallsConfig(t)

	// The presses land while the config is parsed: no stopper exists yet, so
	// each one cancels the context. run() must then refuse before any call —
	// which, without -fake, is the connection itself. A real handler runs in
	// parallel with parsing; this waits for the same moment it would press in.
	parseDone := make(chan struct{})
	parsedConfig = func() { close(parseDone) }
	t.Cleanup(func() { parsedConfig = func() {} })

	r := startTTYRun(t, "before-load", "-c", cfg, "-output", "json")

	<-parseDone

	for i := 0; i < 3; i++ {
		select {
		case r.stops <- struct{}{}:
		case err := <-r.done:
			t.Fatalf("the run returned between the presses: %v\nstderr:\n%s", err, r.errHard())

			return
		case <-time.After(2 * time.Second):
			t.Fatal("the run never reached parsing the config")
		}
	}

	err := r.finish(t, 10*time.Second)

	if exitCode(err) != 1 {
		t.Errorf("pre-load presses exit %d, want 1\nstderr:\n%s", exitCode(err), r.errHard())
	}

	if strings.TrimSpace(r.String(&r.outPath)) != "" {
		t.Errorf("pre-load presses printed a report:\n%s", r.String(&r.outPath))
	}
}

func TestTTY_SIGTERMAbortsAtOnceEvenWithATerminal(t *testing.T) {
	cfg := heldCallsConfig(t)

	r := waitStarted(t, "-c", cfg, "-fake", "-fake-delay", "20s", "-output", "json")

	r.aborts <- struct{}{}

	// The fake holds calls for 20 s: returning inside this window means SIGTERM
	// skipped the gentle drain.
	err := r.finish(t, 15*time.Second)

	if exitCode(err) != 3 {
		t.Fatalf("SIGTERM exits %d, want 3\nstderr:\n%s", exitCode(err), r.errHard())
	}

	doc := oneJSONDoc(t, r.outHard())

	if doc["outcome"] != "incomplete" {
		t.Errorf("outcome is %v, want incomplete", doc["outcome"])
	}

	if aborted, _ := doc["aborted"].(float64); aborted <= 0 {
		t.Errorf("SIGTERM cut no calls: aborted is %v", doc["aborted"])
	}

	if strings.Contains(r.errHard(), "Ctrl+C") {
		t.Errorf("SIGTERM is not a keyboard, yet stderr hints at Ctrl+C:\n%s", r.errHard())
	}
}
