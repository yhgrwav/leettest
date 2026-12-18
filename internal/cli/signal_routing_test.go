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

//go:build unix

package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime/pprof"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/yhgrwav/leettest/pkg/breakpoint"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// waitCalls waits until f has fired n times.
func waitCalls(t *testing.T, f *atomic.Int32, n int) bool {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if f.Load() >= int32(n) {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}

	return false
}

// settingsFor loads settings from a directory of their own, so a view built
// here never reads what the machine keeps.
func settingsFor(t *testing.T) *Settings {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)

	settings, err := LoadSettings()
	if err != nil {
		t.Fatalf("settings: %v", err)
	}

	return settings
}

// heldRunEngine is an engine whose calls each stay in flight for eight seconds
// and whose schedule ends by itself about two seconds in: three records of a
// once-dataset at 1 rps. The run's length is the held requests, not an hour of
// ticks — which matters because Bubble Tea delivers a sent message only when
// its update chain is free, and a model that blocks holds up everything after
// it.
func heldRunEngine(t *testing.T) *engine.Engine {
	t.Helper()

	eng, err := engine.New(engine.Options{
		Calls: []engine.Call{{
			Method:   "pkg.Svc/One",
			Timeout:  10 * time.Second,
			Stages:   []engine.Stage{{TargetRPS: 1, Duration: time.Hour}},
			Payloads: [][]byte{[]byte("a"), []byte("b"), []byte("c")},
			Dataset:  &engine.DatasetRef{File: "held", Once: true},
		}},
		Sender:      engine.FakeSender{Delay: 8 * time.Second},
		MaxInFlight: 16,
	})
	if err != nil {
		t.Fatalf("engine: %v", err)
	}
	t.Cleanup(eng.Stop)

	return eng
}

// waitSent says whether a request got in flight.
func waitSent(t *testing.T, eng *engine.Engine) bool {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if eng.Snapshot().InFlight > 0 {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}

	return false
}

// awaitViewErr waits for program.Run to end, asking it to quit if it does not.
// Quit, not Kill: RunLive's own teardown already ran once the loop died, and a
// second one panics the binary ("close of closed channel"). Quit is idempotent
// against a dead loop.
func awaitViewErr(t *testing.T, program *tea.Program, viewErr <-chan error) error {
	t.Helper()

	select {
	case err := <-viewErr:
		return err
	case <-time.After(10 * time.Second):
		program.Quit()
		<-viewErr
		t.Fatal("the view stayed open past its deadline")
		return nil
	}
}

// newLiveProgram runs a real NewProgram together with RunLive over a held-run
// engine, as the CLI drives the plain run's screen: the stopper's three stages
// act on the run exactly as main()'s do — the gentle press stops scheduling,
// the aborting one cancels the context the engine runs under (which is what
// cuts held calls off and counts them aborted), the exiting one leaves without
// a report. Without that wiring no press past the first could ever cut a call,
// and the ladder below would guard nothing but counters.
func newLiveProgram(t *testing.T) (*engine.Engine, *stopCalls, *Stopper, *tea.Program, <-chan error) {
	t.Helper()

	settings := settingsFor(t)
	c := newStopCalls()
	eng := heldRunEngine(t)

	// A pipe stands for the input: on this machine's go test stdin is a real
	// terminal shared with whatever else reads it, and a key injected through
	// that race never lands. Nothing closes either end while the loop runs —
	// bubbletea's teardown races an EOF arriving mid-shutdown and panics the
	// binary ("close of closed channel"). The view ends exactly once, through
	// RunLive's own quit; the pipes close after the loop has returned, in
	// cleanup.
	inR, inW, perr := os.Pipe()
	if perr != nil {
		t.Fatalf("input pipe: %v", perr)
	}

	// t.Context() dies with the test while held calls are still answering, and
	// their results would reach a collector whose engine is gone — a panic in
	// the test binary, not a failure of the check. This context belongs to the
	// ladder: only an abort or an exit ends the run. Cleanup cancels it so a
	// test that ends early takes the engine with it.
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	runErr := make(chan error, 1)
	viewDone := make(chan struct{})
	var liveProgram *tea.Program

	// The stopper's exit stands where main()'s os.Exit(130) stands: Kill ends
	// the loop at once — a queued quit waits behind messages the engine may
	// still be pushing. Only while the loop is alive: after RunLive returned,
	// its teardown has run and a second one panics the binary ("close of closed
	// channel"). Its grace is short like the CLI's: an abort that cannot finish
	// within it exits without a report, which keeps a hung run from hanging the
	// check too.
	s := NewStopper(
		func() {
			c.stop.Add(1)
			eng.Stop()
		},
		func() {
			c.abort.Add(1)
			cancel()
		},
		func() {
			c.exit.Add(1)
			c.exited <- struct{}{}
			select {
			case <-viewDone:
			default:
				liveProgram.Kill()
			}
		},
		time.Second,
	)

	program := NewProgram("localhost:50051", "svc", eng, 0, settings, s, func() RunReport {
		return RunReport{Report: eng.Report()}
	}, tea.WithInput(inR))
	liveProgram = program

	// The loop's reader must be sitting in its read before anything is sent to
	// it. bubbletea v1 reads a stdin pipe with os.File.Read — no poller, no
	// select — so one unread byte parks the reader until the loop's teardown
	// closes it; without this nudge an early quit would hang that close and the
	// process with it.
	if _, werr := inW.WriteString("?"); werr != nil {
		t.Fatalf("input pipe write: %v", werr)
	}
	time.Sleep(200 * time.Millisecond)

	go func() {
		err := RunLive(program, s, func() error { return eng.Run(ctx) }, cancel)
		// The report is out by now: disarm the abort's grace exit as main()
		// does after writeReport, or a slow teardown would fire it over a run
		// that already finished and fail the check on its own exit hook.
		s.Finish()
		close(viewDone)
		runErr <- err
	}()
	t.Cleanup(func() {
		// Drain on the test's own clock: a t.Fatal inside this goroutine would
		// panic during cleanup instead of failing the check. If RunLive never
		// returned, its stack is in the binary's SIGQUIT dump by now.
		select {
		case <-runErr:
		case <-time.After(3 * time.Second):
		}
		_ = inW.Close()
		_ = inR.Close()
	})

	return eng, c, s, program, runErr
}

// awaitRunErr waits for RunLive to return. It must not touch the program on a
// timeout: with held calls still in flight, any teardown from here can only be
// a second one over the loop's own. The goroutine dump names where it stuck —
// the run half or the view half — without needing a debugger on the runner.
func awaitRunErr(t *testing.T, runErr <-chan error) error {
	t.Helper()

	select {
	case err := <-runErr:
		return err
	case <-time.After(15 * time.Second):
		var buf bytes.Buffer
		if err := pprof.Lookup("goroutine").WriteTo(&buf, 2); err != nil {
			t.Logf("no goroutine dump: %v", err)
		} else {
			t.Logf("goroutines at the deadline:\n%s", buf.String())
		}
		t.Fatal("RunLive did not return")
		return nil
	}
}

// osSignalChild runs the test binary again with LEETTEST_SIGNAL_CHILD set, in a
// process group of its own — go test ignores SIGINT in its parent process, so
// only a fresh child shows what a handler does to it. The child answers on
// stdout: "ready" once its view is up, then "stop", "abort" or "exit" as the
// stopper's hooks fire, one line per event, and "done:…" when RunLive returns.
type osSignalChild struct {
	t        *testing.T
	pid      int
	out      *os.File
	in       *os.File
	cmd      *os.File
	lines    chan string
	lastDone string
	killed   bool
}

func startOSSignalChild(t *testing.T, env ...string) *osSignalChild {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("test binary: %v", err)
	}

	r, w, perr := os.Pipe()
	if perr != nil {
		t.Fatalf("pipe: %v", perr)
	}

	inR, inW, ierr := os.Pipe()
	if ierr != nil {
		t.Fatalf("pipe: %v", ierr)
	}

	// fd 0 doubles as bubbletea's input, so a protocol line written there can be
	// eaten by its reader (seen under load); commands go over fd 3 instead.
	cmdR, cmdW, cerr := os.Pipe()
	if cerr != nil {
		t.Fatalf("pipe: %v", cerr)
	}

	attr := &syscall.ProcAttr{
		Dir: ".",
		// The child runs with a terminal of its own (see startTTYChildMain):
		// bubbletea's input is that tty, so the pipes carry only the test's
		// protocol — stdout back to the parent, commands from it. fd 2 goes to
		// the terminal too, where a dying child's panic can be seen.
		Env:   append(append(os.Environ(), "LEETTEST_SIGNAL_CHILD=1"), env...),
		Files: []uintptr{inR.Fd(), w.Fd(), 2, cmdR.Fd()},
		Sys:   &syscall.SysProcAttr{Setpgid: true},
	}

	pid, ferr := syscall.ForkExec(exe, []string{exe, "-test.run=TestOSSignalChildMain"}, attr)
	if ferr != nil {
		t.Fatalf("starting the child: %v", ferr)
	}

	_ = w.Close()
	_ = inR.Close()
	_ = cmdR.Close()

	c := &osSignalChild{t: t, pid: pid, out: r, in: inW, cmd: cmdW, lines: make(chan string, 32)}

	go func() {
		defer close(c.lines)

		sc := bufio.NewScanner(r)
		for sc.Scan() {
			c.lines <- sc.Text()
		}
	}()

	t.Cleanup(func() {
		if !c.killed {
			syscall.Kill(-pid, syscall.SIGKILL)
			c.killed = true
		}
		_, _ = syscall.Wait4(pid, nil, 0, nil)
		_ = r.Close()
		_ = inW.Close()
		_ = cmdW.Close()
	})

	return c
}

// tell writes a command line to the child's stdin. The pipe stays open for the
// child's whole life: bubbletea's input reader must never see EOF.
func (c *osSignalChild) tell(line string) {
	c.t.Helper()

	if _, err := fmt.Fprintln(c.in, line); err != nil {
		c.t.Fatalf("telling the child %q: %v", line, err)
	}
}

// await reads child lines until want appears, remembering the last line seen.
func (c *osSignalChild) await(want string, limit time.Duration) bool {
	c.t.Helper()

	deadline := time.After(limit)

	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return false
			}

			c.lastDone = line

			if strings.HasPrefix(line, want) {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// quitAndDrain ends the child's view and waits for its last line. Without it,
// a restored Bubble Tea handler dies on the signal itself while the process
// stays alive behind the parent's open stdin pipe, and the "done:" line —
// which is what reddens the check — would arrive only after the assert.
func (c *osSignalChild) quitAndDrain(timeout time.Duration) string {
	c.t.Helper()

	c.tell("q")

	deadline := time.After(timeout)
	for {
		select {
		case line, ok := <-c.lines:
			if !ok {
				return c.lastDone
			}

			c.lastDone = line

			if strings.HasPrefix(line, "done:") {
				return line
			}
		case <-deadline:
			return c.lastDone
		}
	}
}

func (c *osSignalChild) interrupt() {
	c.t.Helper()

	if err := syscall.Kill(c.pid, syscall.SIGINT); err != nil {
		c.t.Fatalf("sending SIGINT to the child: %v", err)
	}
}

// quit ends the child once the parent has read everything it wanted from it.
// The run's own deadline may sit far behind — held requests answer on theirs —
// so without this the child would wait out the test binary and the package
// would die on the global timeout with its last lines still buffered.
func (c *osSignalChild) quit() {
	c.t.Helper()

	syscall.Kill(-c.pid, syscall.SIGKILL)
	c.killed = true
}

// startTTYChildMain gives the child a terminal of its own and hands it to
// bubbletea through WithInput, so the view's input never shares this process's
// real tty with the test binary's own reader — that race ate the parent's
// injected keys. The child runs under "script", which makes one pty the
// controlling terminal for the whole fork tree; /proc/self/fd/0 is the slave
// end of exactly that pty, held by nobody else here: fd 1 and 2 are pipes and
// files. Without a pty anywhere (a bare go test) the child prints SKIP: the OS
// route cannot be proven without one, and pretending would be worse.
func startTTYChildMain(t *testing.T) (tea.ProgramOption, bool) {
	t.Helper()

	tty, err := os.OpenFile("/proc/self/fd/0", os.O_RDWR, 0)
	if err != nil {
		fmt.Fprintln(os.Stdout, "SKIP:no-own-tty")

		return nil, false
	}
	t.Cleanup(func() { _ = tty.Close() })

	return tea.WithInput(tty), true
}

// TestOSSignalChildMain is the child's body: it installs main()'s forwarding
// first — which is what makes SIGINT reach the process at all, a default-
// ignored SIGINT would prove nothing about the view — then starts a real
// NewProgram loop over a held-run engine and presses the stopper per signal,
// reporting every hook on stdout. Skipped unless the environment asks for it,
// so the parent's test run never executes it.
func TestOSSignalChildMain(t *testing.T) {
	if os.Getenv("LEETTEST_SIGNAL_CHILD") != "1" {
		t.Skip("the OS-route child of the signal-routing tests")
	}

	ttyOpt, hasTTY := startTTYChildMain(t)
	if !hasTTY {
		return
	}

	if os.Getenv("LEETTEST_SIGNAL_SEARCH") == "1" {
		searchSignalChild(t, ttyOpt)

		return
	}

	settings := settingsFor(t)
	eng := heldRunEngine(t)
	// The gentle press ends the run here: the hook stops the engine, whose
	// held calls drain on their own, so RunLive returns while the view lives
	// and the final screen gets its turn. The grace is long because the drain
	// of eight-second calls must not be cut by the abort timer; the parent
	// kills the child once it has read what it asserts.
	s := NewStopper(
		func() { fmt.Fprintln(os.Stdout, "stop"); eng.Stop() },
		func() { fmt.Fprintln(os.Stdout, "abort") },
		func() { fmt.Fprintln(os.Stdout, "exit"); os.Exit(130) },
		time.Hour,
	)

	sig := make(chan os.Signal, 1)

	signal.Notify(sig, os.Interrupt)

	go func() {
		for range sig {
			s.Press()
		}
	}()

	// The view is built with the engine it paints: a nil one would panic on the
	// first tick and the child would die before its first frame. reportOf runs
	// only inside Update's doneMsg case — a live event loop — so its line is
	// the proof the report reached the screen, not just the run's goroutine.
	program := NewProgram("localhost:50051", "svc", eng, 0, settings, s, func() RunReport {
		fmt.Fprintln(os.Stdout, "report-shown")

		return RunReport{Report: eng.Report()}
	}, ttyOpt)

	go func() {
		err := RunLive(program, s, func() error { return eng.Run(context.Background()) }, func() {})
		if err == nil {
			err = io.EOF
		}

		fmt.Fprintf(os.Stdout, "done:%s\n", strings.TrimPrefix(err.Error(), "tea: "))
		os.Exit(0)
	}()

	fmt.Fprintln(os.Stdout, "ready")

	// The run goroutine owns every honest exit: done:… on a returned RunLive,
	// or the stopper's os.Exit(130). This backstop only ends a child nobody
	// asked anything of, long after any parent assert has timed out.
	time.Sleep(120 * time.Second)
}

// searchSignalChild is the same harness around the search screen: a live view
// over a plan whose first step finishes while later ones would still run. The
// parent presses through SIGINT; the child reports the stopper's stages and,
// once the screen has its stopped result, prints "result".
func searchSignalChild(t *testing.T, ttyOpt tea.ProgramOption) {
	settings := settingsFor(t)
	// The child copies main()'s exit, os.Exit(130): the process dies on the
	// third press and program.Run() never returns. What the parent asserts —
	// the result shown before that — lands first.
	s := NewStopper(
		func() { fmt.Fprintln(os.Stdout, "stop") },
		func() { fmt.Fprintln(os.Stdout, "abort") },
		func() { fmt.Fprintln(os.Stdout, "exit"); os.Exit(130) },
		time.Second,
	)

	plan := breakpoint.Plan{From: 100, To: 400, Settle: time.Second, Hold: 5 * time.Second, Timeout: 500 * time.Millisecond}
	program, feed := NewSearchProgram("localhost:50051", "pkg.Svc/Do", plan, time.Second, 0, settings, s, ttyOpt)

	sig := make(chan os.Signal, 1)

	signal.Notify(sig, os.Interrupt)

	go func() {
		for range sig {
			s.Press()
		}
	}()

	// The search itself is not what this guards — the parent tells "give-result"
	// once the gentle press landed, and the child hands the screen a stopped
	// result then. RunLive drives the view exactly as runSearchPlan does; a bare
	// program.Run() beside it would be a second teardown over one loop, and
	// bubbletea panics the binary on it. No key closes the screen here: stdin
	// stays open so bubbletea's reader cannot see EOF, and the parent ends the
	// child once it has printed its final frame.
	runErr := make(chan error, 1)

	go func() {
		err := RunLive(program, s, func() error {
			for line := range watchStdinLines() {
				if line == "give-result" {
					feed.Done(breakpoint.Result{
						Outcome: breakpoint.Stopped,
						Steps: []breakpoint.Step{{
							RPS:    100,
							Report: engine.Report{Sent: 90, Failed: 2, Scheduled: 100, Incomplete: true},
						}},
					})
					fmt.Fprintln(os.Stdout, "result-shown")
				}
			}

			return nil
		}, func() {})
		if err == nil {
			err = io.EOF
		}

		fmt.Fprintf(os.Stdout, "done:%s\n", strings.TrimPrefix(err.Error(), "tea: "))
		os.Exit(0)
	}()

	fmt.Fprintln(os.Stdout, "ready")

	select {
	case <-runErr:
	case <-time.After(60 * time.Second):
		os.Exit(0)
	}
}

// watchStdinLines reads the parent's commands from fd 3 (a pipe the parent
// holds open) and yields their lines.
func watchStdinLines() chan string {
	out := make(chan string, 8)

	go func() {
		defer close(out)

		sc := bufio.NewScanner(os.NewFile(3, "commands"))
		for sc.Scan() {
			out <- sc.Text()
		}
	}()

	return out
}

// Ground: hot path — SIGINT as the OS sends it, forwarded by a copy of main()'s
// handler, goes through the stopper and keeps the report. The view runs in a
// fresh child process, because go test ignores SIGINT in its own. The gentle
// press ends the run while the view lives, so the report must reach the final
// screen: "report-shown" comes from reportOf inside Update, which only a live
// event loop calls. With Bubble Tea's handler restored in the constructor the
// first signal kills the loop, that line never arrives, and this reddens.
func TestNewProgram_SIGINTPressesTheStopperAndKeepsTheReport(t *testing.T) {
	child := startOSSignalChild(t)

	if !child.await("ready", 20*time.Second) {
		child.quit()
		if strings.HasPrefix(child.lastDone, "SKIP:") {
			t.Skipf("no pty for the child of the OS route: %s", child.lastDone)
		}
		t.Fatal("the child view did not come up")
	}

	child.interrupt()

	if !child.await("stop", 5*time.Second) {
		child.quit()
		t.Fatalf("SIGINT reached the child but pressed no stopper (last: %q): the view took the signal itself",
			child.lastDone)
	}

	// The stopped run returns, RunLive hands the report to the screen and
	// closes it: the child's own exit follows. A dead loop swallows doneMsg —
	// no report-shown, no clean done: — and quitAndDrain names the death.
	if !child.await("report-shown", 15*time.Second) {
		last := child.quitAndDrain(5 * time.Second)
		child.quit()
		if strings.Contains(last, "interrupted") {
			t.Fatalf("a SIGINT killed the view: the child ended with %q and the report never reached the screen", last)
		}
		t.Fatalf("the stopped run's report never reached the screen (last: %q)", last)
	}

	if !child.await("done:", 10*time.Second) {
		last := child.quitAndDrain(5 * time.Second)
		child.quit()
		if strings.Contains(last, "interrupted") {
			t.Fatalf("a SIGINT killed the view: the child ended with %q instead of the run's outcome", last)
		}
		t.Fatalf("the child did not leave cleanly after the report (last: %q)", last)
	}
	if strings.Contains(child.lastDone, "interrupted") {
		child.quit()
		t.Fatalf("the view died on the signal: %q", child.lastDone)
	}

	child.quit()
}

// Ground: hot path — Ctrl+C as a key reaches the stopper through the live
// loop, the route a terminal takes now that no OS handler stands between the
// key and the model.
func TestNewProgram_CtrlCKeyStopsThroughTheStopperAndKeepsTheReport(t *testing.T) {
	eng, c, s, program, runErr := newLiveProgram(t)

	if !waitSent(t, eng) {
		<-runErr
		t.Fatal("no request got in flight: nothing for the press to drain")
	}
	program.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !waitCalls(t, &c.stop, 1) {
		<-runErr
		t.Fatal("the Ctrl+C key pressed neither the stopper nor anything else")
	}

	// The gentle stop lets the held requests answer; then a second one aborts
	// them, and the view must leave with the run's error, not its own death.
	// The presses go through Stopper.Press directly — the same call the model
	// makes for a key (see TestNewProgram_CtrlCKey... for the key's route to
	// it): no tick is ever awaited here, so none may be relied on. A sent key
	// only reaches Update when the loop returns to its select, and an engine
	// message can sit in the queue ahead of it: with three seconds of nothing
	// to deliver, the second press would wait that long past its deadline.
	s.Press()
	if !waitCalls(t, &c.abort, 1) {
		<-runErr
		t.Fatal("the second press did not reach the stopper")
	}

	got := awaitRunErr(t, runErr)
	assertStoppedView(t, got, c, eng)
}

// Ground: hot path — the search screen takes the same route: SIGINT presses
// its stopper gently and the stopped result reaches the live screen. With
// Bubble Tea's handler in NewSearchProgram the first signal ends the loop with
// "program was interrupted" before any press lands, and this reddens. The
// close-the-view-on-the-final-screen key is guarded without the OS in
// TestNewSearchProgram_StoppedResultShowsOnTheScreenAndTheKeyClosesIt.
func TestNewSearchProgram_SIGINTKeepsTheStoppedResult(t *testing.T) {
	child := startOSSignalChild(t, "LEETTEST_SIGNAL_SEARCH=1")

	if !child.await("ready", 20*time.Second) {
		child.quit()
		if strings.HasPrefix(child.lastDone, "SKIP:") {
			t.Skipf("no pty for the child of the OS route: %s", child.lastDone)
		}
		t.Fatal("the child search screen did not come up")
	}

	child.interrupt()

	if !child.await("stop", 5*time.Second) {
		last := child.quitAndDrain(5 * time.Second)
		child.quit()
		if strings.Contains(last, "interrupted") {
			t.Fatalf("the first SIGINT killed the screen: the child ended with %q instead of pressing the stopper", last)
		}
		t.Fatalf("SIGINT reached the child but pressed no stopper (last: %q): the screen took the signal itself", last)
	}

	// The search ends stopped while the screen is still up; the child confirms
	// the result frame landed before it goes quiet. With Bubble Tea's handler
	// back this line never arrives — quitAndDrain above shows why — and the
	// check reddens there too.
	if _, err := fmt.Fprintln(child.cmd, "give-result"); err != nil {
		t.Fatalf("telling the child to give the result: %v", err)
	}

	if !child.await("result-shown", 10*time.Second) {
		last := child.quitAndDrain(5 * time.Second)
		child.quit()
		if strings.Contains(last, "interrupted") {
			t.Fatalf("a SIGINT killed the screen before its result: the child ended with %q", last)
		}
		t.Fatalf("the stopped search's result never reached the screen (last: %q)", last)
	}

	child.quit()
}

// assertStoppedView checks what every route out of a running view must leave
// behind: the run's own outcome, not the view's death. A stopped run returns
// nil from Run with an incomplete report — that is the engine's contract — so
// the outcome here is the report, not an error.
func assertStoppedView(t *testing.T, got error, c *stopCalls, eng *engine.Engine) {
	t.Helper()

	if errors.Is(got, tea.ErrInterrupted) || (got != nil && strings.Contains(got.Error(), "interrupted")) {
		t.Errorf("RunLive returned %v: the view's death replaced the run's outcome", got)
	}
	if c.exit.Load() != 0 {
		t.Errorf("exit without a report fired %d times, want 0", c.exit.Load())
	}
	report := eng.Report()
	if report.Aborted <= 0 {
		t.Errorf("report counts %d aborted calls, want the held ones cut off", report.Aborted)
	}
	if report.Sent <= 0 {
		t.Errorf("report counts %d sent calls, want the held requests finished before the cut", report.Sent)
	}
	if !report.Incomplete {
		t.Error("report says the plan ran whole: a stopped run is incomplete")
	}
}

// Ground: boundary — the third press exits without a report while the view is
// still up: exitNow must not block behind a busy event loop, or the way out
// of a hung screen hangs too.
func TestThirdPressExitsWhileTheViewIsStillUp(t *testing.T) {
	_, c, s, _, runErr := newLiveProgram(t)

	s.Press()
	s.Press()
	s.Press()

	select {
	case <-c.exited:
	case <-time.After(3 * time.Second):
		<-runErr
		t.Fatal("the exit waited on the view instead of leaving at once")
	}
}

// pipedInputProgram builds a search program whose input is a pipe of the test's
// own: under "script" stdin is a real terminal shared with the test binary's
// reader, and a key injected through that race never lands. The writer is
// handed back closed-by-the-loop: the caller closes it once its Run has ended,
// because bubbletea's teardown races a second close while the loop still runs.
func pipedInputProgram(t *testing.T, target, method string, plan breakpoint.Plan, settings *Settings,
	s *Stopper,
) (*tea.Program, *SearchFeed, func()) {
	t.Helper()

	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatalf("input pipe: %v", err)
	}
	t.Cleanup(func() { _ = inR.Close() })

	program, feed := NewSearchProgram(target, method, plan, time.Second, 0, settings, s, tea.WithInput(inR))

	return program, feed, func() { _ = inW.Close() }
}

// Ground: contract — the search view loses the same report to the same
// handler: its result is printed only after the screen closes. Restoring the
// handler in NewSearchProgram reddens this check alone.
func TestNewSearchProgram_TakesNoSignalOfItsOwn(t *testing.T) {
	settings := settingsFor(t)
	c := newStopCalls()
	s := c.stopper(time.Hour)

	plan := breakpoint.Plan{From: 100, To: 400, Settle: time.Second, Hold: 5 * time.Second, Timeout: 500 * time.Millisecond}
	program, _, closeInput := pipedInputProgram(t, "localhost:50051", "pkg.Svc/Do", plan, settings, s)

	viewErr := make(chan error, 1)
	go func() {
		_, err := program.Run()
		closeInput()
		viewErr <- err
	}()
	// Let the loop take its init before the signal arrives.
	time.Sleep(300 * time.Millisecond)

	// go test ignores SIGINT in its own process; a Notify here takes that away
	// for the rest of the binary's life — and a signal nobody reads then kills
	// the process outright. Watch it here, and put the ignore back on the way
	// out whatever happens to this test.
	watched := make(chan os.Signal, 1)
	signal.Notify(watched, os.Interrupt)
	t.Cleanup(func() {
		signal.Stop(watched)
		signal.Ignore(os.Interrupt)
	})

	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		closeInput()
		<-viewErr
		t.Fatalf("sending SIGINT: %v", err)
	}
	select {
	case <-watched:
	case <-time.After(time.Second):
	}
	time.Sleep(300 * time.Millisecond)

	program.Quit()
	if err := awaitViewErr(t, program, viewErr); errors.Is(err, tea.ErrInterrupted) {
		t.Errorf("the search program exited with %v: the constructor still answers SIGINT its own way", err)
	}
}

// Ground: contract — a stopped search hands its result to the live screen and
// the screen shows it: the headline names the stop, the table carries the
// step's numbers. Then the stop key on the final screen closes the view clean,
// with the report shown and no exit without one.
func TestNewSearchProgram_StoppedResultShowsOnTheScreenAndTheKeyClosesIt(t *testing.T) {
	settings := settingsFor(t)
	c := newStopCalls()
	s := c.stopper(time.Hour)

	plan := breakpoint.Plan{From: 100, To: 400, Settle: time.Second, Hold: 5 * time.Second, Timeout: 500 * time.Millisecond}
	program, feed, closeInput := pipedInputProgram(t, "localhost:50051", "pkg.Svc/Do", plan, settings, s)

	viewErr := make(chan error, 1)
	go func() {
		_, err := program.Run()
		closeInput()
		viewErr <- err
	}()
	// Let the loop take its init before the press arrives.
	time.Sleep(200 * time.Millisecond)

	// A press on a running search stops gently; the screen stays up.
	s.Press()
	if c.stop.Load() != 1 || c.exit.Load() != 0 {
		closeInput()
		<-viewErr
		t.Fatalf("a press stopped the search as stop/abort/exit = %d/%d/%d, want 1/0/0",
			c.stop.Load(), c.abort.Load(), c.exit.Load())
	}

	// The search ends stopped and hands the screen its result: one step with a
	// report of its own.
	feed.Done(breakpoint.Result{
		Outcome: breakpoint.Stopped,
		Steps: []breakpoint.Step{{
			RPS:    100,
			Report: engine.Report{Sent: 90, Failed: 2, Scheduled: 100, Incomplete: true},
		}},
	})

	// The result frame reaches the loop; give it its turn.
	time.Sleep(500 * time.Millisecond)

	// On the final screen the stop key closes the view: clean, the report
	// already shown.
	program.Send(tea.KeyMsg{Type: tea.KeyCtrlC})
	if err := awaitViewErr(t, program, viewErr); err != nil {
		t.Errorf("the search program exited with %v: the stopped search's result dies with the view", err)
	}
	if c.exit.Load() != 0 {
		t.Errorf("exit without a report fired %d times, want 0", c.exit.Load())
	}
}
