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

// Command leettest runs a load test described by a YAML config against a
// gRPC target, prints a report and exits non-zero when the run fails.
package main

import (
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"golang.org/x/net/http/httpproxy"
	"google.golang.org/grpc/keepalive"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/clock"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
	"github.com/yhgrwav/leettest/pkg/threshold"
)

const defaultMaxInFlight = 5000

// ErrInvalidRun says the run's numbers say nothing about the target: the
// generator hit its in-flight cap, every call of some method came back as a
// request error, the clock was too coarse, the generator started calls late,
// or a limit in pass: could not be decided. The report prints the verdict; the
// exit code carries it to a pipeline.
var ErrInvalidRun = errors.New("the run is invalid: its numbers do not describe the target")

// ErrIncomplete says the run ended before its plan. The report is printed and
// honest, but it covers less than was asked for, so the exit code is not zero:
// a pipeline must not pass on a three-minute run of a ten-minute plan.
var ErrIncomplete = errors.New("the run stopped before its planned end; the report covers only the part that ran")

// ErrThresholdsFailed says the run finished and a limit in pass: was not met.
var ErrThresholdsFailed = errors.New("a pass limit was not met")

// ErrCompareUndecided says leettest compare could not decide: a limit is
// unknown, or the reports are not comparable (the same code, its own text).
var ErrCompareUndecided = errors.New("compare: a limit could not be decided")

// ErrCompareFailed says a limit given to leettest compare was not met.
var ErrCompareFailed = errors.New("compare: a limit was not met")

// exitNow is the way out that depends on nothing: the third stop, or an abort
// that has not finished in time.
var exitNow = func() {
	fmt.Fprintln(os.Stderr, "leettest: aborted without a report")
	sig, _ := lastSignal.Load().(os.Signal)
	discardJSONFile()
	discardHistogramsFile()
	exitProcess(abortCode(sig))
}

// exitProcess is os.Exit; tests replace it to see the exit without leaving.
var exitProcess = os.Exit

// lastSignal is what asked the run to stop, so an abort without a report
// exits the way that signal would have: a script reads 143 from an
// orchestrator's SIGTERM and 130 from a person's Ctrl+C.
var lastSignal atomic.Value

// stderrIsTerminal says whether w is the process terminal; tests replace it
// to stand in for one.
var stderrIsTerminal = func(w io.Writer) bool {
	return w == io.Writer(os.Stderr) && cli.Interactive()
}

// runSetup is the first-run dialog; tests replace it to see whether it was asked.
var runSetup = cli.RunSetup

// liveView says whether the run draws the live screen: on a terminal, unless
// -plain asks for the progress lines.
func liveView(plain, terminal bool) bool {
	return !plain && terminal
}

// runStarting is called once presses go to the stopper; tests use it to press
// during the run rather than during the connection.
var runStarting = func(*engine.Engine) {}

// parsedConfig is called right after the config was read, before any network
// work; tests use it to press while no stopper exists yet.
var parsedConfig = func() {}

// viewInputOpts stands where the live views take their input from: nil leaves
// bubbletea on the process terminal. Tests replace it to hand the views an
// input of their own, so a run under go test needs no controlling terminal.
var viewInputOpts = func() []tea.ProgramOption { return nil }

func main() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	stops, aborts := make(chan struct{}), make(chan struct{})
	go func() {
		for sig := range signals {
			lastSignal.Store(sig)

			if sig == syscall.SIGTERM {
				aborts <- struct{}{}
			} else {
				stops <- struct{}{}
			}
		}
	}()

	err := run(context.Background(), stops, aborts, os.Args[1:], os.Stdout, os.Stderr)
	signal.Stop(signals)

	if err != nil && !errors.Is(err, flag.ErrHelp) {
		printError(os.Stderr, err)
	}

	os.Exit(exitCode(err))
}

// printError writes a failed run's error as it came: the final screen's short
// verdict sends the reader here for the details.
func printError(w io.Writer, err error) {
	fmt.Fprintf(w, "leettest: %v\n", err)
}

// exitCode maps the outcome onto codes a pipeline can tell apart. Whether the
// target is fast enough is among them only for a run with a pass: section; a
// finished run without one exits 0 however the target answered.
//
//	0   the plan ran to its end and the report is complete, and every limit
//	    in pass: held
//	1   no report as asked: the run never started (bad flags, bad config,
//	    no connection), or the -json-file write failed; for -dry-run also a
//	    call that did not succeed, and a stop in the middle (nothing is
//	    measured, so no other code applies)
//	2   the run is invalid: its numbers do not describe the target, or a
//	    limit in pass: cannot be decided from them
//	3   the run stopped before its planned end; the report covers less
//	4   the run finished and a limit in pass: was not met
//	130 aborted without a report after Ctrl+C
//	143 aborted without a report after SIGTERM
//
// The codes are ranked, not summed: a run that is both invalid and short
// reports 2, because numbers that do not describe the target are worse news
// than covering less of the plan. A missed limit on a finished run is 4 even
// beside a limit that could not be decided: a miss is a finding, an unknown
// is not. 130 and 143 are not outcomes of a run at all — they are the exit
// that prints nothing, so a stop that did print a report is 3 whichever key
// ended it.
//
// leettest compare uses 0, 1, 2 and 4 with the same meaning: 2 is reports
// that cannot be compared or a limit that cannot be decided, 4 a limit missed.
func exitCode(err error) int {
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, ErrInvalidRun), errors.Is(err, ErrCompareUndecided), errors.Is(err, errConnectionObservationUnknown):
		return 2
	case errors.Is(err, ErrIncomplete):
		return 3
	case errors.Is(err, ErrThresholdsFailed), errors.Is(err, ErrCompareFailed):
		return 4
	default:
		return 1
	}
}

// abortCode is the shell's convention for a process killed by a signal:
// 128 plus the signal's number.
func abortCode(sig os.Signal) int {
	if s, ok := sig.(syscall.Signal); ok {
		return 128 + int(s)
	}

	return 130
}

// run is the whole command. The live view is used only when stderr is the
// process terminal, so tests passing their own writers always get plain output.
//
// Each value on stops is one press of Ctrl+C, each value on aborts one SIGTERM.
// Before the run starts either cancels the connection; during the run they go
// to the three-stage stopper.
func run(ctx context.Context, stops, aborts <-chan struct{}, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "compare-connections" {
		return runConnectionComparison(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "compare-payloads" {
		return cli.ComparePayloads(ctx, args[1:], stdout)
	}
	if len(args) > 0 && args[0] == "compare" {
		return runCompare(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "init" {
		return runInit(ctx, stops, aborts, args[1:], os.Stdin, stdout, stderr)
	}
	if len(args) > 0 && args[0] == "mcp" {
		return runMCP(ctx, stops, aborts, args[1:], os.Stdin, stdout, stderr)
	}
	if len(args) > 0 && args[0] == "summary" {
		return runSummary(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "inspect" {
		return runInspect(ctx, stops, aborts, args[1:], stdout, stderr)
	}
	// The offline check answers before the signal handlers and the run's flags:
	// it is not a run, and no flag of one reaches it.
	if len(args) > 0 && args[0] == "check" {
		return cli.RunCheck(args[1:], stdout, stderr)
	}

	ctx, abort := context.WithCancel(ctx)
	defer abort()

	var stopper atomic.Pointer[cli.Stopper]
	// After the report a press ends the metrics linger, not the run.
	var lingerPress atomic.Pointer[metricsExport]
	// SIGTERM comes from an orchestrator, not a keyboard: no Ctrl+C hint then.
	var terminated atomic.Bool

	finished := make(chan struct{})
	defer close(finished)

	go func() {
		for {
			select {
			case <-finished:
				return
			case <-stops:
				if e := lingerPress.Load(); e != nil {
					e.press()
				} else if s := stopper.Load(); s != nil {
					s.Press()
				} else {
					abort()
				}
			case <-aborts:
				terminated.Store(true)
				if e := lingerPress.Load(); e != nil {
					e.press()
				} else if s := stopper.Load(); s != nil {
					s.Abort()
				} else {
					abort()
				}
			}
		}
	}()

	terminal := stderrIsTerminal(stderr)
	// The stopper writes from the signal goroutine while run writes too.
	stderr = &lockedWriter{w: stderr}

	flags, done, err := parseFlags(args, terminal, stdout, stderr)
	if err != nil {
		return err
	}
	if done {
		return nil
	}

	cfg, passport, err := loadConfig(flags.configPath, flags.flagLabels)
	if err != nil {
		return err
	}
	if recoveryErr := checkRecoveryFlags(cfg.Load.Recovery, flags); recoveryErr != nil {
		return recoveryErr
	}
	if flags.slowestCalls && !cfg.App.RequestID {
		return errors.New("-slowest-calls requires app.request_id: true")
	}
	if checkErr := mcpChildCheck(cfg, flags.configPath); checkErr != nil {
		return checkErr
	}
	parsedConfig()

	sender, grpcSender, target, held, err := buildSender(cfg, flags)
	if err != nil {
		return err
	}

	expSettings, err := resolveExportSettings(cfg, flags)
	if err != nil {
		return err
	}

	if flags.repeat > 1 {
		series := &repeatSeries{
			flags: flags, cfg: cfg, passport: passport, target: target, sender: sender, real: grpcSender != nil,
			stopper: &stopper, terminated: &terminated, abort: abort,
			stdout: stdout, stderr: stderr,
		}
		if prepareErr := series.prepare(expSettings.on); prepareErr != nil {
			return prepareErr
		}

		return series.run(ctx)
	}

	if flags.dryRun {
		return runDryRun(ctx, stdout, stderr, cfg, sender, grpcSender, held, flags)
	}

	// Measure, run, measure: the floor of "waited" is set by the step before
	// the run, the report prints the larger of the two.
	stepBefore := clockStep()

	opts, calls, search, err := engineOptions(cfg, sender, flags.maxInFlight, stepBefore)
	if err != nil {
		return err
	}
	opts.SlowestCalls = flags.slowestCalls

	// Created before the network: a path that cannot be used ends the command
	// before any call. Removed on every way out that has no report.
	if flags.jsonFile != "" {
		if reserveErr := reserveJSONFile(flags.jsonFile); reserveErr != nil {
			return reserveErr
		}
		defer discardJSONFile()
	}
	histogramsFile := cmp.Or(flags.histogramsFile, cfg.App.HistogramsFile)
	if histogramsFile != "" {
		if search {
			return errors.New("-histograms-file and app.histograms_file save one run: a breakpoint search runs many; leave them out")
		}
		if reserveErr := reserveHistogramsFile(histogramsFile); reserveErr != nil {
			return reserveErr
		}
		defer discardHistogramsFile()
	}

	// The question comes after the cheap refusals above and before the first
	// call to the target, the connection included. terminal is stderr's, taken
	// before the writer was wrapped.
	if confirmErr := confirmReal(ctx, stderr, cfg, calls, target, flags.yes, terminal && stdinIsTerminal()); confirmErr != nil {
		return confirmErr
	}

	var exp *metricsExport
	if expSettings.on {
		exp, err = openMetricsExport(expSettings, stderr)
		if err != nil {
			return err
		}
		defer exp.close()
	}

	// Methods nothing could be checked against: named again with the report,
	// where a full-screen run does not scroll them away.
	var (
		unchecked []cli.Unchecked
		// Where the methods came from; nil when none was resolved (-fake).
		source *cli.MethodsSource
		// The pools of the config's flows; nil without flows and under -fake.
		flows *cli.Flows
	)

	if grpcSender != nil {
		defer func() { _ = grpcSender.Close() }()

		unchecked, source, _, flows, err = connectAndCheckMethods(ctx, stderr, grpcSender, cfg, calls, flags.connectTimeout)
		if err != nil {
			return err
		}
	}

	// Past the schema: the field a {{seq}} goes into says how many requests fit.
	// -fake has no schema and no limit.
	if fitErr := cli.CheckTemplatesFit(firstRuns(cfg, calls)); fitErr != nil {
		return fitErr
	}

	// Chosen once, here: without the flag the engine gets no function at all.
	var errorMessage func(error) string
	if flags.errorSamples {
		errorMessage = grpcsender.StatusMessage
		opts.ErrorSamples = errorMessage
	}

	var refresh refreshSource
	if grpcSender != nil {
		refresh = grpcSender.MetadataRefresh
	}

	var dns dnsSource
	if grpcSender != nil {
		dns = grpcSender.DNSRefresh
	}

	var closes closesSource
	if grpcSender != nil {
		closes = grpcSender.Closes
	}

	if search {
		return runBreakpointSearch(ctx, abort, &stopper, flags.flagSet, flags.fake, flags.connectTimeout, searchSetup{
			cfg: cfg, configPath: flags.configPath, target: target, sender: sender, calls: calls,
			errorSamples: errorMessage, slowestCalls: flags.slowestCalls, unchecked: unchecked, maxInFlight: flags.maxInFlight, json: flags.output == "json",
			jsonFile: flags.jsonFile, interactive: flags.interactive, stepBefore: stepBefore,
			source: source, passport: passport, refresh: refresh, dns: dns, closes: closes, language: flags.language,
		}, stdout, stderr)
	}

	eng, err := engine.New(opts)
	if err != nil {
		return err
	}

	if exp != nil {
		exp.setEngine(eng)
	}

	settings, err := loadSettings(flags.interactive, stderr)
	if err != nil {
		return err
	}

	settings.SetReportLanguageOverride(flags.language)

	// The live view holds the terminal in raw mode; leaving without restoring it
	// would leave the user a broken console.
	var view atomic.Pointer[tea.Program]
	exit := func() {
		if p := view.Load(); p != nil {
			p.Kill()
		}
		exitNow()
	}

	// The first cause of a stop is the one the report names: the person's
	// stop is noted before it acts, so a watch that decides while the calls are
	// drained is not told as the run's stop.
	var tripped tripBox

	s := cli.NewStopper(
		// Each message goes out before its action: once the action lets run
		// return, nothing may write to stderr any more.
		func() {
			tripped.Other()
			if !flags.interactive {
				fmt.Fprintln(stderr, "stopping: no new requests; waiting for those in flight. Ctrl+C again to cut them off")
			}
			eng.Stop()
		},
		func() {
			tripped.Other()
			if !flags.interactive {
				fmt.Fprint(stderr, "aborting: requests in flight are cut off and counted as aborted")
				if !terminated.Load() {
					fmt.Fprint(stderr, ". Ctrl+C again to exit without a report")
				}
				fmt.Fprintln(stderr)
			}
			abort()
		},
		exit,
		time.Second,
	)
	stopper.Store(s)
	runStarting(eng)

	// The process's CPU time is read beside the run, from before the engine
	// starts to after it returns, and laid on the run's seconds afterwards.
	cores := cli.AvailableCPU()
	meter := cli.NewCPUMeter(cli.ProcessCPU, time.Now, time.Second)

	// A watch is made only for a limit that can trip; without one nothing runs
	// beside the engine.
	watch := errstop.New(eng, cfg.Load.StopOnErrors, func(t errstop.Trip) {
		if tripped.Trip(t) {
			eng.Stop()
		}
	})

	// The early warning that the generator fell behind its schedule: one line per
	// run, in the live view while it is up and on stderr after it, or on stderr
	// at once without a view.
	notice := &lineNotice{stderr: stderr}
	if flags.interactive {
		notice.send = func(line string) {
			if p := view.Load(); p != nil {
				p.Send(cli.LagWarningMsg(line))
			}
		}
	}

	// A failed read of the metadata files: one line, at the first failure; held
	// while a live view is up and printed after it.
	refreshNote := newRefreshNotice(stderr, flags.interactive)

	var stepAfter atomic.Int64
	start := func() error {
		stopMeter := meter.Start()
		stopWatch := startWatch(ctx, watch)
		stopLag := startLagWatch(ctx, lagSource(eng), lagTickEvery, notice.deliver)
		stopRefresh := func() {}
		if refresh != nil {
			stopRefresh = startRefreshWatch(ctx, refresh, time.Second, refreshNote.deliver)
		}
		err := eng.Run(ctx)
		if exp != nil {
			exp.finish()
		}
		// Stopped before start returns: nothing may write to stderr after it.
		stopRefresh()
		stopLag()
		stopWatch()
		stopMeter()
		stepAfter.Store(int64(clockStep()))

		return err
	}

	reportOf := func() cli.RunReport {
		report := buildReport(reportParts{
			eng: eng, stepBefore: stepBefore, stepAfter: &stepAfter, meter: meter, cores: cores,
			cfg: cfg, configPath: flags.configPath, passport: passport, maxInFlight: flags.maxInFlight,
			unchecked: unchecked, source: source, flows: flows, tripped: &tripped, calls: calls, refresh: refresh, dns: dns,
			closes: closes, connect: flags.connectTimeout,
		})
		report.Language = settings.EffectiveReportLanguage()
		return report
	}

	var runErr error
	label := cli.ServiceLabel(cfg, flags.configPath)

	if flags.interactive {
		program := cli.NewProgram(target, label, eng, cli.ExcludedWindow(cfg), settings, s, reportOf, viewInputOpts()...)
		view.Store(program)
		runErr = cli.RunLive(program, s, start, abort)
		notice.afterView()
		refreshNote.afterView()
	} else if runErr = cli.RunPlain(stderr, target, eng, start); runErr != nil && !endsWithReport(runErr) {
		return runErr
	}

	// The line is told from the report, once the run is over, in both modes: a
	// trip the report does not count (the plan was already sent whole) has no
	// line, so stderr and the report never disagree.
	report := reportOf()

	if report.Stop != nil {
		fmt.Fprintln(stderr, cli.StopLine(*report.Stop, report.StopPlanned))
	}

	result := runResult(report, runErr)

	if exp != nil && expSettings.linger > 0 {
		lingerPress.Store(exp)
		defer lingerPress.Store(nil)
	}

	if err := writeReport(stdout, s, label, target, flags.output, flags.jsonFile, report, result); err != nil {
		return err
	}
	if _, ok := outcomeOf(result); ok {
		if err := saveHistogramsFile(stderr, histogramsFile, eng.Histograms()); err != nil {
			return err
		}
	}

	if exp != nil && expSettings.linger > 0 {
		exp.serveFinal(ctx, stderr, expSettings.linger)
	}

	return result
}

// runFlags are the flags a run was started with, checked.
type runFlags struct {
	configPath     string
	maxInFlight    int
	connectTimeout time.Duration
	fake           bool
	fakeDelay      time.Duration
	fakeJitter     time.Duration
	fakeFail       float64
	dryRun         bool
	// errorSamples is -error-samples.
	errorSamples   bool
	slowestCalls   bool
	yes            bool
	output         string
	jsonFile       string
	histogramsFile string
	interactive    bool
	language       cli.ReportLanguage
	flagLabels     map[string]string
	flagSet        *flag.FlagSet
	// metricsListen is -metrics-listen, empty when it was not given.
	metricsListen string
	// repeat is -repeat, 1 when it was not given.
	repeat int
}

// parseFlags reads the command line and checks it before anything else. done
// says the command already ran and run has nothing left to do.
func parseFlags(args []string, terminal bool, stdout, stderr io.Writer) (runFlags, bool, error) {
	flags := flag.NewFlagSet("leettest", flag.ContinueOnError)
	flags.SetOutput(stderr)

	var (
		configPath     = flags.String("c", "", "path to the config file")
		maxInFlight    = flags.Int("max-in-flight", defaultMaxInFlight, "cap on requests waiting for a reply")
		connectTimeout = flags.Duration("connect-timeout", 10*time.Second, "how long to wait for a target that accepts the connection but does not answer")
		fake           = flags.Bool("fake", false, "load the built-in fake target instead of the one in the config")
		fakeDelay      = flags.Duration("fake-delay", 25*time.Millisecond, "latency of the fake target, with -fake")
		fakeJitter     = flags.Duration("fake-jitter", 10*time.Millisecond, "random spread added to the fake latency, with -fake")
		fakeFail       = flags.Float64("fake-fail-ratio", 0, "share of fake replies that fail, 0 to 1, with -fake")
		dryRun         = flags.Bool("dry-run", false, "send one request per call, print the request and the reply, measure nothing")
		errorSamples   = flags.Bool("error-samples", false, "add a few masked failure examples per method and category to the report")
		slowestCalls   = flags.Bool("slowest-calls", false, "add up to ten slowest observed completed calls per method to the report (not released; requires app.request_id: true)")
		yes            = flags.Bool("yes", false, "start a real-mode run without asking (app.mode: real asks on a terminal and needs this off one); changes nothing in local mode")
		showVersion    = flags.Bool("version", false, "print the version and exit")
		output         = flags.String("output", "text", "report format on stdout: text, or json for scripts")
		jsonFile       = flags.String("json-file", "", "also write the JSON report to this new file")
		histogramsFile = flags.String("histograms-file", "", "also write the run's histograms to this new file, to merge with other runs; overrides app.histograms_file")
		plain          = flags.Bool("plain", false, "no live screen: progress lines on stderr, as when stderr is not a terminal")
		metricsListen  = flags.String("metrics-listen", "", "serve Prometheus metrics on this host:port during the run; overrides export.prometheus.listen and turns the export on")
		reportHTML     = flags.String(htmlReportFlag, "", "print the offline HTML page of this JSON report file; "+
			"sends nothing and reads no config, so no other flag applies")
		labelArgs labelFlags
		repeat    = repeatFlag(flags)
	)
	var language cli.ReportLanguage
	flags.Func("lang", "language of the text report: en, ru, de, zh-CN", func(code string) error {
		parsed, err := cli.ParseReportLanguage(code)
		language = parsed
		return err
	})
	flags.Var(&labelArgs, "label", "a key=value label for the report, repeatable; wins over the config's labels")

	if err := flags.Parse(args); err != nil {
		return runFlags{}, false, err
	}
	if flags.NArg() > 0 {
		return runFlags{}, false, fmt.Errorf("unexpected argument %q: flags come first and every flag after a bare word is ignored, so nothing was run", flags.Arg(0))
	}

	// A conversion is settled before anything reads a config or names a target.
	if htmlReportAsked(flags) {
		return runFlags{}, true, convertReport(flags, *reportHTML, stdout, stderr)
	}

	interactive := liveView(*plain, terminal)
	if *showVersion {
		info, _ := debug.ReadBuildInfo()
		fmt.Fprintf(stdout, "leettest %s\n", versionString(version, info))

		return runFlags{}, true, nil
	}
	if *configPath == "" {
		flags.Usage()

		return runFlags{}, false, errors.New("no config given, use -c")
	}
	if *output != "text" && *output != "json" {
		return runFlags{}, false, fmt.Errorf("-output %q: want text or json", *output)
	}
	if *slowestCalls {
		switch {
		case *fake:
			return runFlags{}, false, errors.New("-slowest-calls does not work with -fake: no real request IDs")
		case *dryRun:
			return runFlags{}, false, errors.New("-slowest-calls does not work with -dry-run: no measured calls")
		case *repeat > 1:
			return runFlags{}, false, errors.New("-slowest-calls does not work with -repeat greater than 1: the repeat is a range report")
		}
	}
	if err := checkDryRunFlags(flags, *dryRun); err != nil {
		return runFlags{}, false, err
	}
	if err := checkFakeFlags(flags, *fake); err != nil {
		return runFlags{}, false, err
	}
	if err := checkRepeatFlags(flags, *repeat, *configPath, *output); err != nil {
		return runFlags{}, false, err
	}
	flagLabels, err := parseLabels(labelArgs)
	if err != nil {
		return runFlags{}, false, err
	}

	return runFlags{
		configPath:     *configPath,
		maxInFlight:    *maxInFlight,
		connectTimeout: *connectTimeout,
		fake:           *fake,
		fakeDelay:      *fakeDelay,
		fakeJitter:     *fakeJitter,
		fakeFail:       *fakeFail,
		dryRun:         *dryRun,
		yes:            *yes,
		errorSamples:   *errorSamples,
		slowestCalls:   *slowestCalls,
		output:         *output,
		jsonFile:       *jsonFile,
		histogramsFile: *histogramsFile,
		interactive:    interactive,
		language:       language,
		flagLabels:     flagLabels,
		flagSet:        flags,
		metricsListen:  *metricsListen,
		repeat:         *repeat,
	}, false, nil
}

// loadConfig reads the config and builds the passport.
func loadConfig(path string, flagLabels map[string]string) (*config.MasterConfig, *cli.Passport, error) {
	cfg, err := config.LoadFile(path)
	if err != nil {
		return nil, nil, err
	}
	// The machine as the run starts; the config is read once, and its hash is
	// of the bytes that were read.
	passport := cli.NewPassport(cfg.SHA256, mergeLabels(cfg.Labels, flagLabels), cpuQuota())

	return cfg, passport, nil
}

// startMetadata is what app.metadata held when the sender was made: the values
// read from its files and the headers as they go out, for the dry run's redactor.
type startMetadata struct {
	files []config.FileValue
	sent  map[string]string
}

// buildSender makes the sender a run sends with, fake or real, and the target
// the report names.
func buildSender(cfg *config.MasterConfig, flags runFlags,
) (sender engine.Sender, grpcSender *grpcsender.Sender, target string, start startMetadata, err error) {
	target = string(cfg.App.Address)

	if flags.fake {
		// The fake target produces timings, not protobuf response messages.
		for i := range cfg.Load.Calls {
			c := &cfg.Load.Calls[i]
			if len(c.Expect) > 0 {
				return nil, nil, "", start, fmt.Errorf("load.calls[%d].expect: -fake has no response to check", i)
			}
			for k := range c.Steps {
				if len(c.Steps[k].Expect) > 0 {
					return nil, nil, "", start, fmt.Errorf("load.calls[%d].steps[%d].expect: -fake has no response to check", i, k)
				}
			}
		}
		target = cli.FakeTarget
		sender = engine.FakeSender{Delay: flags.fakeDelay, Jitter: flags.fakeJitter, FailRatio: flags.fakeFail}
	} else {
		// A config error, as the key's own minimum is: no connection is made.
		if idle := cfg.App.IdleTimeout; idle > 0 && idle < flags.connectTimeout {
			return nil, nil, "", start, fmt.Errorf("app.idle_timeout %s is shorter than -connect-timeout %s: "+
				"the idle timer would cut the first connection; raise app.idle_timeout or lower -connect-timeout",
				idle, flags.connectTimeout)
		}

		var senderOpts grpcsender.Options
		if senderOpts, start.files, err = senderOptions(&cfg.App, flags.dryRun); err != nil {
			return nil, nil, "", start, err
		}
		start.sent = senderOpts.Metadata
		senderOpts.SlowestCalls = flags.slowestCalls
		grpcSender = grpcsender.New(senderOpts)
		sender = grpcSender
	}

	return sender, grpcSender, target, start, nil
}

// engineOptions builds the engine's options and checks them before the network.
func engineOptions(cfg *config.MasterConfig, sender engine.Sender, maxInFlight int,
	stepBefore time.Duration,
) (engine.Options, []engine.Call, bool, error) {
	calls, err := cli.CallsFromConfig(cfg)
	if err != nil {
		return engine.Options{}, nil, false, err
	}

	// A file that cannot cover the run is a config error: the target never sees
	// a half run. A search is checked against its first run, whose warm-up is
	// inside the hold; later runs end the search if the file runs out.
	if fitErr := cli.CheckDatasetsFit(firstRuns(cfg, calls)); fitErr != nil {
		return engine.Options{}, nil, false, fitErr
	}

	opts := engine.Options{
		Calls:       calls,
		Sender:      sender,
		MaxInFlight: maxInFlight,
		Warmup:      cli.ExcludedWindow(cfg),
		WaitFloor:   engine.WaitFloorFor(stepBefore),
		ClockStep:   stepBefore,
		Windows:     cfg.Load.Breakpoint == nil,
		Recovery:    cfg.Load.Recovery.Options(),
	}

	// A config error does not wait for the network: checked before connecting.
	// A search has no rate of its own: each step's engine is checked as it
	// is built, and a cap too low for a step ends the search there.
	search := cfg.Load.Breakpoint != nil
	if err = engine.CheckOptions(opts); err != nil && !search {
		return opts, calls, search, withBudgetAdvice(err, opts)
	}

	return opts, calls, search, nil
}

// connectAndCheckMethods connects to the target and checks every method before
// the run, so an unreachable target or a body that does not fit is an error
// rather than a report full of failures. methods are the ones it resolved, one
// per call, nil for an unchecked one.
func connectAndCheckMethods(ctx context.Context, stderr io.Writer, sender *grpcsender.Sender,
	cfg *config.MasterConfig, calls []engine.Call, timeout time.Duration,
) ([]cli.Unchecked, *cli.MethodsSource, []*descriptor.Method, *cli.Flows, error) {
	var (
		unchecked []cli.Unchecked
		source    *cli.MethodsSource
		methods   []*descriptor.Method
		flows     *cli.Flows
	)

	// Files are read before the connection: a mistake in them does not
	// wait for the network, and no reflection call is made for them.
	files, fileSource, err := cli.FileResolver(cfg)
	if err != nil {
		return nil, nil, nil, nil, err
	}

	source = fileSource
	if files != nil {
		if unchecked, methods, err = cli.AttachMethods(ctx, files, cfg, calls); err != nil {
			return nil, nil, nil, nil, err
		}

		if flows, err = cli.AttachFlows(ctx, files, cfg, calls, methods); err != nil {
			return nil, nil, nil, nil, err
		}
	}

	if err := connect(ctx, stderr, sender, &cfg.App, timeout); err != nil {
		return nil, nil, nil, nil, err
	}

	if files == nil {
		// Bodies need the schema, and the schema needs the connection.
		source = cli.ReflectionSource()
		dataCtx, cancelData := context.WithTimeout(ctx, timeout)
		var dataErr error
		resolver := descriptor.NewReflectionResolver(sender.Conn())
		unchecked, methods, dataErr = cli.AttachMethods(dataCtx, resolver, cfg, calls)

		if dataErr == nil {
			flows, dataErr = cli.AttachFlows(dataCtx, resolver, cfg, calls, methods)
		}

		cancelData()

		if dataErr != nil {
			return nil, nil, nil, nil, dataErr
		}
	}
	// The engine now owns the encoded dataset bodies and their report metadata.
	// The config is still needed for the report, so release the source records.
	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		call.Records = nil
		call.CSVHeader = nil
		for k := range call.Steps {
			call.Steps[k].Records = nil
			call.Steps[k].CSVHeader = nil
		}
	}

	for _, m := range unchecked {
		fmt.Fprintf(stderr, "%s: %v; the method was not checked before the run and sends an "+
			"empty message\n", m.Method, m.Err)
	}

	return unchecked, source, methods, flows, nil
}

// runBreakpointSearch runs a search with what run prepared, each step's engine
// checked against its own rate as it is built.
func runBreakpointSearch(ctx context.Context, abort context.CancelFunc, stopper *atomic.Pointer[cli.Stopper],
	flags *flag.FlagSet, fake bool, connectTimeout time.Duration, setup searchSetup,
	stdout, stderr io.Writer,
) error {
	capSet := false
	flags.Visit(func(f *flag.Flag) { capSet = capSet || f.Name == "max-in-flight" })
	connectWithin := connectTimeout
	if fake {
		connectWithin = 0
	}

	setup.capSet = capSet
	setup.connect = connectWithin

	return runSearch(ctx, abort, stopper, setup, stdout, stderr)
}

// loadSettings reads the stored settings, prints their warnings and, on a
// terminal with none stored, asks the first-run dialog.
func loadSettings(interactive bool, stderr io.Writer) (*cli.Settings, error) {
	settings, err := cli.LoadSettings()
	if err != nil {
		return nil, err
	}

	for _, warning := range settings.Deprecations() {
		fmt.Fprintln(stderr, warning)
	}

	if !settings.Configured() {
		if interactive {
			if err := runSetup(settings); err != nil {
				return nil, err
			}
		} else {
			settings.Mode = string(cli.ModeDark)
			settings.Palette = cli.Palettes()[0].Name
		}
	}

	return settings, nil
}

// reportParts is what a finished run's report is made of beside the engine's
// own numbers: the clock steps, the CPU meter and the config.
type reportParts struct {
	eng         *engine.Engine
	stepBefore  time.Duration
	stepAfter   *atomic.Int64
	meter       *cli.CPUMeter
	cores       float64
	cfg         *config.MasterConfig
	configPath  string
	passport    *cli.Passport
	maxInFlight int
	unchecked   []cli.Unchecked
	source      *cli.MethodsSource
	// flows are the pools of the config's flows; nil without flows.
	flows *cli.Flows
	// tripped is where the stop watch left its trip; nil pointer inside until
	// it trips.
	tripped *tripBox
	// calls are the run's methods with their stages: a stop names the rate
	// the plan of its method offered at the moment of the stop.
	calls []engine.Call
	// refresh is the sender's counters of the metadata refresh; nil without a
	// sender (-fake).
	refresh refreshSource
	// dns is the sender's counters of the DNS refresh; nil under -fake.
	dns dnsSource
	// closes is the sender's count of how its connections were closed; nil
	// without a sender (-fake).
	closes closesSource
	// connect is -connect-timeout: the closes' advice must stay above it.
	connect time.Duration
}

// metadataRefreshOf is the report's part about the refresh of app.metadata:
// nil when the sender does not refresh.
func metadataRefreshOf(src refreshSource, every time.Duration) *cli.MetadataRefresh {
	if src == nil {
		return nil
	}

	st, ok := src()
	if !ok {
		return nil
	}

	return &cli.MetadataRefresh{
		Every: every, Reads: st.Reads, Changed: st.Changed, Failures: st.Failures,
		FailingAtEnd: st.FailingAtEnd, LastError: st.LastError,
	}
}

// dnsSource is the sender's counters of the DNS refresh.
type dnsSource func() (grpcsender.DNSRefreshStats, bool)

// dnsRefreshOf is the report's part about the refresh of the addresses: nil
// when the sender does not refresh.
func dnsRefreshOf(src dnsSource, every time.Duration) *cli.DNSRefresh {
	if src == nil {
		return nil
	}

	st, ok := src()
	if !ok {
		return nil
	}

	return &cli.DNSRefresh{
		Every: every, Lookups: st.Lookups, Changed: st.Changed, Failures: st.Failures, Replaced: st.Replaced,
		FailingAtEnd: st.FailingAtEnd, LastError: st.LastError,
	}
}

// closesSource is the sender's count of how its connections were closed.
type closesSource func() grpcsender.CloseStats

// closesOf is the report's part about how the connections were closed: nil
// when the sender does not count. idle is app.idle_timeout as configured, 0
// when left out: the closes then carry the default the sender ran with.
// connect is -connect-timeout, the floor the advice must stay above.
func closesOf(src closesSource, idle, connect time.Duration) *cli.CloseStats {
	if src == nil {
		return nil
	}

	st := src()

	left := idle == 0
	if left {
		idle = grpcsender.DefaultIdleTimeout
	}

	return &cli.CloseStats{
		IdleOurs: st.IdleOurs, IdlePeer: st.IdlePeer, Busy: st.Busy,
		PeerIdleMin: st.PeerIdleMin, IdleTimeout: idle, IdleDefault: left,
		ConnectTimeout: connect, PingRejected: st.PingRejected,
	}
}

// startWatch runs the watch beside the engine, none when there is none, and
// returns what ends it and waits for it.
func startWatch(ctx context.Context, watch *errstop.Watch) (stop func()) {
	if watch == nil {
		return func() {}
	}

	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	go func() {
		defer close(done)
		watch.Run(ctx)
	}()

	return func() {
		cancel()
		<-done
	}
}

// buildReport is one report for the final screen and for stdout.
func buildReport(p reportParts) cli.RunReport {
	report := p.eng.Report()

	var maxResponse string
	if raw := p.cfg.App.RawMaxResponseSize; raw != nil {
		maxResponse = strings.TrimSpace(*raw)
	}

	after := time.Duration(p.stepAfter.Load())
	run := cli.RunReport{
		Report: report, Unchecked: p.unchecked, MaxResponse: maxResponse, MethodsSource: p.source,
		ClockStep: max(p.stepBefore, after), ClockStepBefore: p.stepBefore, ClockStepAfter: after,
		GeneratorCPU: p.meter.Result(report, p.cores),
		Name:         cli.ServiceLabel(p.cfg, p.configPath),
		Passport:     p.passport,
		Flows:        p.flows.Report(),
		Settings: &cli.RunSettings{
			MaxInFlight: p.maxInFlight, Connections: p.cfg.App.Connections, Warmup: p.cfg.Load.Warmup,
			Ramp: p.cfg.Load.Ramp, Compression: p.cfg.App.Compression, Mode: p.cfg.App.Mode,
			StopOnErrors: p.cfg.Load.StopOnErrors.Text, IdleTimeout: p.cfg.App.IdleTimeout,
		},
		MetadataRefresh: metadataRefreshOf(p.refresh, p.cfg.App.MetadataRefresh),
		DNSRefresh:      dnsRefreshOf(p.dns, p.cfg.App.DNSRefresh),
		Closes:          closesOf(p.closes, p.cfg.App.IdleTimeout, p.connect),
	}
	if p.tripped != nil {
		run.Stop = p.tripped.Of(report)
		run.StopPlanned = stopPlannedRate(p.calls, run.Stop)
	}
	// The limits are checked against the run as it ended, the clock step
	// included: it can make the run invalid.
	run.Thresholds = configuredThresholds(p.cfg, p.calls, report, runState(run))

	return run
}

// writeReport encodes the report, writes it to stdout in the format asked for
// and saves it to -json-file.
func writeReport(stdout io.Writer, s *cli.Stopper, label, target, output, jsonFile string,
	report cli.RunReport, result error,
) error {
	// Only a run that happened has a report: on exit 1 stdout stays empty,
	// and a script reads the exit code first. One encoding feeds stdout and
	// the file, so they hold the same bytes.
	var data []byte
	if outcome, ok := outcomeOf(result); ok && (output == "json" || jsonFile != "") {
		info, _ := debug.ReadBuildInfo()

		var err error
		if data, err = encodeJSON(func(w io.Writer) error {
			return cli.WriteJSON(w, cli.JSONRun{
				Target: target, Name: label, Version: versionString(version, info), Outcome: outcome,
				StartedAt: report.StartedAt, Run: report,
			})
		}); err != nil {
			return err
		}
	}
	if output == "json" {
		if _, err := stdout.Write(data); err != nil {
			return fmt.Errorf("write the JSON report: %w", err)
		}
	} else {
		cli.PrintReport(stdout, target, report)
	}
	s.Finish()

	// A report that was asked for and not saved is not a pass: exit 1.
	if err := saveJSONFile(jsonFile, data); err != nil {
		return err
	}

	return nil
}

// outcomeOf names a run's result in the JSON report, the same as its exit code
// says: 0 and 4 complete (a missed limit is a finding of a finished run), 2
// invalid, 3 incomplete. Any other error has no report.
func outcomeOf(result error) (string, bool) {
	switch exitCode(result) {
	case 0, 4:
		return cli.OutcomeComplete, true
	case 2:
		return cli.OutcomeInvalid, true
	case 3:
		return cli.OutcomeIncomplete, true
	default:
		return "", false
	}
}

// checkFakeFlags rejects tuning of the fake target when it is not in use: the
// flags would change nothing, and nothing would say so.
func checkFakeFlags(flags *flag.FlagSet, fake bool) error {
	if fake {
		return nil
	}

	var err error

	flags.Visit(func(f *flag.Flag) {
		if err == nil && strings.HasPrefix(f.Name, "fake-") {
			err = fmt.Errorf("-%s tunes the fake target and does nothing without -fake", f.Name)
		}
	})

	return err
}

// withBudgetAdvice turns the engine's numbers into the two settings that fix
// them. The engine knows neither the config fields nor the flags. opts are
// the ones err came from.
func withBudgetAdvice(err error, opts engine.Options) error {
	var budget *engine.InFlightBudgetError
	if !errors.As(err, &budget) || len(budget.Unbounded) > 0 || budget.PeakRPS == 0 {
		return err
	}

	// A scenario holds its slot for all its steps, so one timeout for every call
	// would be a number that fixes nothing: the cap is the advice.
	if budget.Scenarios > 0 {
		return fmt.Errorf("%w\nthe wait of a scenario is Σ step timeouts, which no single timeout stands for: run with -max-in-flight %d",
			err, budget.Need)
	}

	// The formula only bounds the answer from above: each call rounds its own
	// rps × timeout up. The check itself says which timeout fits, so the
	// advice is the largest one it accepts, to the millisecond unless that
	// would round it to zero.
	passes := func(timeout time.Duration) bool {
		trial := opts
		trial.Calls = slices.Clone(opts.Calls)
		for i := range trial.Calls {
			trial.Calls[i].Timeout = timeout
		}

		return !errors.Is(engine.CheckOptions(trial), engine.ErrInFlightBudget)
	}

	upper := time.Duration(budget.Cap-budget.Reserved) * time.Second / time.Duration(budget.PeakRPS)
	step := time.Millisecond
	if upper < 2*time.Millisecond {
		step = time.Microsecond
	}
	fits := upper.Truncate(step) + step
	for fits > 0 && !passes(fits) {
		fits -= step
	}
	if fits <= 0 {
		return fmt.Errorf("%w\nno timeout fits this cap: run with -max-in-flight %d", err, budget.Need)
	}

	return fmt.Errorf("%w\nset timeout to at most %s for every call, or run with -max-in-flight %d",
		err, fits, budget.Need)
}

// senderOptions reads the certificate files the config names, before any
// connection: a wrong path is a config error, not a failed handshake. files
// are the values the ${file:PATH} of app.metadata held; dryRun turns the
// refresh of the metadata off.
func senderOptions(app *config.App, dryRun bool) (grpcsender.Options, []config.FileValue, error) {
	// The error of this first read keeps config.ErrInvalidMetadata: exit 1,
	// before any connection.
	metadata, files, err := app.ReadMetadata()
	if err != nil {
		return grpcsender.Options{}, nil, err
	}

	opts := grpcsender.Options{
		Target:           string(app.Address),
		TLS:              app.UseTLS,
		Metadata:         metadata,
		RequestID:        app.RequestID,
		ServerName:       app.ServerName,
		Authority:        app.Authority,
		MaxResponseBytes: app.MaxResponseBytes,
		Connections:      app.Connections,
		Compression:      app.Compression,
		IdleTimeout:      app.IdleTimeout,
	}

	if app.DNSRefresh > 0 && !dryRun {
		opts.DNSRefresh = &grpcsender.DNSRefresh{Interval: app.DNSRefresh}
	}
	if k := app.Keepalive; k != nil {
		opts.Keepalive = &keepalive.ClientParameters{
			Time: k.Time, Timeout: k.Timeout, PermitWithoutStream: k.PermitWithoutStream,
		}
	}

	if app.MetadataRefresh > 0 && !dryRun {
		opts.MetadataRefresh = &grpcsender.MetadataRefresh{
			Every: app.MetadataRefresh,
			Read: func() (map[string]string, error) {
				got, _, err := app.ReadMetadata()
				if err != nil {
					// The error text is the key, the file and the reason; the
					// sender and the report show it as it is.
					return nil, errors.New(strings.TrimPrefix(err.Error(), config.ErrInvalidMetadata.Error()+": "))
				}

				return got, nil
			},
		}
	}

	if app.CA != "" {
		raw, err := os.ReadFile(app.CA)
		if err != nil {
			return opts, nil, fmt.Errorf("app.ca: %w", err)
		}

		opts.RootCAs = x509.NewCertPool()
		if !opts.RootCAs.AppendCertsFromPEM(raw) {
			return opts, nil, fmt.Errorf("app.ca: %s holds no PEM certificate", app.CA)
		}
	}

	if app.Cert != "" {
		if err := refuseEncryptedKey(app.Key); err != nil {
			return opts, nil, err
		}

		cert, err := tls.LoadX509KeyPair(app.Cert, app.Key)
		if err != nil {
			return opts, nil, fmt.Errorf("app.cert %s, app.key %s: %w", app.Cert, app.Key, err)
		}
		opts.Certificates = []tls.Certificate{cert}
	}

	return opts, files, nil
}

// refuseEncryptedKey names a password-protected key for what it is; the
// parser would only say it cannot parse it. A file it cannot read is left to
// the loader, which names it.
func refuseEncryptedKey(path string) error {
	raw, _ := os.ReadFile(path)

	for block, rest := pem.Decode(raw); block != nil; block, rest = pem.Decode(rest) {
		if strings.Contains(block.Type, "ENCRYPTED") || strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
			return fmt.Errorf("app.key %s: encrypted keys are not supported; decrypt it first", path)
		}
	}

	return nil
}

// connect reaches the target before the run, so an unreachable one is an error
// with its address rather than a report full of failures.
func connect(ctx context.Context, stderr io.Writer, sender *grpcsender.Sender, app *config.App,
	timeout time.Duration,
) error {
	mode := "without TLS"
	if app.UseTLS {
		mode = "over TLS"
	}

	fmt.Fprintf(stderr, "connecting to %s %s%s ...\n", app.Address, mode, proxyNote(string(app.Address)))

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	err := sender.Connect(ctx)

	text := ""
	if err != nil {
		text = err.Error()
	}

	// The hints read the errors' text: crypto/tls and grpc-go give these
	// cases no type of their own that survives the connection error.
	switch {
	case err == nil:
		return nil
	case errors.Is(err, grpcsender.ErrClosedAfterHandshake):
		return fmt.Errorf("%w (%s)", err, mode)
	case app.UseTLS && (strings.Contains(text, "certificate is valid for") || strings.Contains(text, "doesn't contain any IP SANs")):
		return fmt.Errorf("%w\nThe target's certificate does not name %s; if it names another host, set app.server_name to it",
			err, app.Address)
	case app.UseTLS && strings.Contains(text, "does not look like a TLS handshake"):
		return fmt.Errorf("%w\nThe target does not speak TLS; set app.tls: false", err)
	case !app.UseTLS && strings.Contains(text, "server preface"):
		return fmt.Errorf("%w\nTLS is off (app.tls: false), and the target closed the connection; if it uses TLS, set app.tls: true", err)
	case app.UseTLS && app.TLS == nil:
		// The commonest first-run failure: a plaintext local service and TLS on
		// by default, which the handshake error alone does not explain.
		return fmt.Errorf("%w\nTLS is on because app.tls is not set; for a plaintext server set app.tls: false", err)
	default:
		return fmt.Errorf("%w (%s)", err, mode)
	}
}

// proxyNote names the proxy the load goes through when the environment (HTTPS_PROXY, NO_PROXY)
// sends the address to one, as grpc-go does: the latencies then include the proxy. The login and
// password of the proxy address are not printed.
func proxyNote(address string) string {
	u, err := httpproxy.FromEnvironment().ProxyFunc()(&url.URL{Scheme: "https", Host: address})
	if err != nil || u == nil {
		return ""
	}

	return " via proxy " + u.Host + " (set by the environment; the numbers include it, NO_PROXY skips it)"
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.w.Write(p)
}

// runResult is what run returns once the report is printed. A cap hit is not
// an error: the report printed its verdict, and the run is incomplete. A run
// that is invalid or short stays so whatever its limits say; a finished one is
// decided by them: a missed limit is ErrThresholdsFailed, one that could not
// be decided ErrInvalidRun.
func runResult(run cli.RunReport, runErr error) error {
	if runErr != nil && !endsWithReport(runErr) {
		return runErr
	}

	switch runState(run) {
	case threshold.Invalid:
		return ErrInvalidRun
	case threshold.Incomplete:
		return ErrIncomplete
	case threshold.Complete:
	}

	return limitsResult(run.Thresholds)
}

// endsWithReport says the run's error is a way it ends, not a failure: a stop,
// a cap hit, or a seq the guard would not hand out. The report is printed.
func endsWithReport(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, engine.ErrInFlightCapExceeded) ||
		errors.Is(err, engine.ErrSeqOverflow)
}

// runState is how the run ended, which decides whether its limits are
// checked: an invalid run before a short one, as in the exit code.
func runState(run cli.RunReport) threshold.State {
	switch {
	case run.CapHit != nil || run.RequestRejected || cli.FlowsStarved(run) || cli.ClockTooCoarse(run) || cli.GeneratorLate(run):
		return threshold.Invalid
	case run.Incomplete:
		return threshold.Incomplete
	}

	return threshold.Complete
}

// limitsResult is what the limits of a finished run or search decide: a miss
// first, then an undecided one; nil when none was set or all held.
func limitsResult(results []threshold.Result) error {
	switch threshold.Overall(results) {
	case threshold.VerdictFail:
		return ErrThresholdsFailed
	case threshold.VerdictUnknown:
		return ErrInvalidRun
	case threshold.VerdictPass:
	}

	return nil
}

// configuredThresholds preserves the RPC row order and appends the opt-in
// whole-iteration limits in scenario order.
func configuredThresholds(cfg *config.MasterConfig, calls []engine.Call, report engine.Report, state threshold.State) []threshold.Result {
	var results []threshold.Result
	if limits := methodLimits(cfg, calls); len(limits) > 0 {
		results = threshold.Evaluate(report, state, limits)
	}
	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		if call.RawIterationPass != nil {
			results = append(results, threshold.EvaluateIteration(report, state, call.Scenario, call.IterationPass)...)
		}
	}
	return results
}

// methodLimits are the limits the config set, by the key of the row the report
// names (engine.RowKeys of calls, which are the config's calls built): per
// call its own, the head's of a scenario, then each step's, in the config's
// order.
func methodLimits(cfg *config.MasterConfig, calls []engine.Call) []threshold.MethodLimits {
	var limits []threshold.MethodLimits

	keys := engine.RowKeys(calls)

	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		if call.RawPass != nil {
			limits = append(limits, threshold.MethodLimits{Name: keys[i][0], Limits: call.Pass})
		}

		for k := range call.Steps {
			if call.Steps[k].RawPass != nil {
				limits = append(limits, threshold.MethodLimits{Name: keys[i][k+1], Limits: call.Steps[k].Pass})
			}
		}
	}

	return limits
}

// clockStep measures the host clock; the end-to-end tests fix it so that a
// coarse developer clock does not turn the runs they check into invalid ones.
var clockStep = func() time.Duration { return clock.StepOf(time.Now) }

// cpuQuota is the CPU limit of this machine's cgroup in cores, nil without
// one; the tests fix it, as a runner may have a limit and a laptop has none.
var cpuQuota = cli.HostCPUQuota
