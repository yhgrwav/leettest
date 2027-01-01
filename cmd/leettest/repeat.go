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
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/descriptor"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/errstop"
	"github.com/yhgrwav/leettest/pkg/grpcsender"
)

const maxRepeat = 100

// repeatBetween is called after a run that another one follows; tests use it
// to stop the series there.
var repeatBetween = func() {}

// repeatFlag adds -repeat; the value stays 1 when the flag is not given.
func repeatFlag(flags *flag.FlagSet) *int {
	n := 1
	flags.Func("repeat", "run the plan this many times, 1 to 100, one after another, and print the lowest and highest p99 and sent/s of each method (not released)", func(s string) error {
		v, err := strconv.Atoi(s)
		if err != nil || v < 1 || v > maxRepeat {
			return fmt.Errorf("-repeat takes a whole number from 1 to %d", maxRepeat)
		}
		n = v

		return nil
	})

	return &n
}

// checkRepeatFlags refuses what a series of runs cannot do, before the config
// is read.
func checkRepeatFlags(flags *flag.FlagSet, n int, configPath, output string) error {
	if n == 1 {
		return nil
	}
	if output != "text" && output != "json" {
		return errors.New("-repeat needs text or json output")
	}
	if isStdin(configPath) {
		return errors.New("-repeat does not read from standard input: give -c a file")
	}

	var err error

	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "json-file", "histograms-file", "dry-run", "metrics-listen":
			if err == nil && f.Value.String() != "false" {
				err = fmt.Errorf("-repeat does not work with -%s", f.Name)
			}
		}
	})

	return err
}

func isStdin(name string) bool {
	switch path.Clean(filepath.ToSlash(name)) {
	case "-", "/dev/stdin", "/dev/fd/0", "/proc/self/fd/0":
		return true
	}

	return false
}

// checkRepeatConfig refuses what only the config says.
func checkRepeatConfig(cfg *config.MasterConfig, exportOn bool) error {
	switch {
	case cfg.Load.Breakpoint != nil:
		return errors.New("-repeat does not work with load.breakpoint")
	case cfg.App.Mode == config.ModeReal:
		return errors.New("-repeat is for local runs: app.mode real is refused")
	case cfg.App.HistogramsFile != "":
		return errors.New("-repeat does not work with app.histograms_file")
	case exportOn:
		return errors.New("-repeat does not work with the metrics export")
	}
	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		stdin := isStdin(call.Dataset)
		for _, step := range call.Steps {
			stdin = stdin || isStdin(step.Dataset)
		}
		if stdin {
			return errors.New("-repeat does not read a dataset from standard input")
		}
	}

	return nil
}

// repeatGoesOn says whether a run that ended so is followed by the next one:
// only a complete run is, whether its limits held or not.
func repeatGoesOn(result error) bool {
	return result == nil || errors.Is(result, ErrThresholdsFailed)
}

// pinSeeds draws once the seeds the config left out, so every run orders its
// records alike.
func pinSeeds(cfg *config.MasterConfig) error {
	pin := func(order *string, seed **int64) error {
		if order == nil || *seed != nil {
			return nil
		}
		switch *order {
		case config.DatasetOrderRandom, config.DatasetOrderWeighted, config.DatasetOrderZipf:
			var raw [8]byte
			if _, err := rand.Read(raw[:]); err != nil {
				return fmt.Errorf("draw a dataset seed: %w", err)
			}
			v := int64(binary.LittleEndian.Uint64(raw[:]) & engine.MaxShuffleSeed) //nolint:gosec // masked to 53 bits
			*seed = &v
		}

		return nil
	}

	for i := range cfg.Load.Calls {
		call := &cfg.Load.Calls[i]
		if err := pin(call.DatasetOrder, &call.DatasetSeed); err != nil {
			return err
		}
		for k := range call.Steps {
			if err := pin(call.Steps[k].DatasetOrder, &call.Steps[k].DatasetSeed); err != nil {
				return err
			}
		}
	}

	return nil
}

// onceResolver asks its source for each method once, so every run gets the
// schema the first one got.
type onceResolver struct {
	source  descriptor.Resolver
	methods map[string]resolved
}

type resolved struct {
	method *descriptor.Method
	err    error
}

func (r *onceResolver) Resolve(ctx context.Context, method string) (*descriptor.Method, error) {
	got, ok := r.methods[method]
	if !ok {
		got.method, got.err = r.source.Resolve(ctx, method)
		// An interrupted lookup is not the schema's answer.
		if ctx.Err() == nil {
			r.methods[method] = got
		}
	}

	return got.method, got.err
}

func (r *onceResolver) ResolveAll(ctx context.Context, methods []string) (map[string]*descriptor.Method, error) {
	return r.source.ResolveAll(ctx, methods)
}

// repeatSeries is what the runs of one -repeat share.
type repeatSeries struct {
	flags    runFlags
	cfg      *config.MasterConfig
	passport *cli.Passport
	target   string
	// sender is the fake target; with a real one each run has its own pool of
	// connections, made from options.
	sender   engine.Sender
	options  grpcsender.Options
	real     bool
	resolver *onceResolver
	source   *cli.MethodsSource
	settings *cli.Settings

	stopper *atomic.Pointer[cli.Stopper]
	// stopped is set by any press or SIGTERM during a run.
	stopped    atomic.Bool
	terminated *atomic.Bool
	abort      context.CancelFunc

	stdout, stderr io.Writer
}

// run runs the plan n times, one after another, and prints the spread once all
// of them are complete. A run that is not complete ends the series with its own
// code.
func (s *repeatSeries) run(ctx context.Context) error {
	info, _ := debug.ReadBuildInfo()
	return s.runWith(ctx, s.once, versionString(version, info))
}

// runWith keeps the series' result and formatting independent of the sender.
// Once a run produced a report we record its exit code, but only complete
// valid runs contribute a p99 range.
func (s *repeatSeries) runWith(ctx context.Context,
	once func(context.Context, int) (cli.RunReport, error, error), buildVersion string,
) error {
	reports, codes, result := s.collect(ctx, once)
	if s.flags.output == "json" {
		if outcome, ok := outcomeOf(result); ok {
			data, err := encodeJSON(func(w io.Writer) error {
				return cli.WriteRepeatJSON(w, cli.RepeatJSON{
					Version: buildVersion, Requested: s.flags.repeat, Outcome: outcome,
					RunExitCodes: codes, Runs: reports,
				})
			})
			if err != nil {
				return err
			}
			n, err := s.stdout.Write(data)
			if err == nil && n != len(data) {
				err = io.ErrShortWrite
			}
			if err != nil {
				return fmt.Errorf("write the JSON report: %w", err)
			}
		}
	} else if repeatGoesOn(result) {
		cli.PrintRepeatRanges(s.stdout, s.settings.EffectiveReportLanguage(), reports)
	}

	return result
}

func (s *repeatSeries) collect(ctx context.Context,
	once func(context.Context, int) (cli.RunReport, error, error),
) (reports []cli.RunReport, codes []int, result error) {
	var missed error
	for i := 1; i <= s.flags.repeat; i++ {
		if i > 1 && (s.stopped.Load() || ctx.Err() != nil) {
			return reports, codes, fmt.Errorf("-repeat stopped after %d of %d runs, no spread is printed: %w",
				i-1, s.flags.repeat, ErrIncomplete)
		}

		report, ended, err := once(ctx, i)
		if err != nil {
			// A press while connecting for a later run: the series is short.
			if i > 1 && ctx.Err() != nil {
				return reports, codes, errors.Join(ErrIncomplete, err)
			}

			return reports, codes, err
		}
		if _, ok := outcomeOf(ended); ok {
			codes = append(codes, exitCode(ended))
		}
		if !repeatGoesOn(ended) {
			return reports, codes, ended
		}
		if ended != nil {
			missed = ended
		}
		reports = append(reports, report)
		if i < s.flags.repeat {
			repeatBetween()
		}
	}

	return reports, codes, missed
}

// once is one ordinary run with progress lines: err is a run without a report,
// result what its report decided.
func (s *repeatSeries) once(ctx context.Context, i int) (report cli.RunReport, result, err error) {
	cfg := s.cfg
	sender := s.sender
	var grpcSender *grpcsender.Sender
	if s.real {
		grpcSender = grpcsender.New(s.options)
		sender = grpcSender
		defer func() { _ = grpcSender.Close() }()
	}

	stepBefore := clockStep()
	opts, calls, _, err := engineOptions(cfg, sender, s.flags.maxInFlight, stepBefore)
	if err != nil {
		return report, nil, err
	}
	var (
		unchecked []cli.Unchecked
		flows     *cli.Flows
		refresh   refreshSource
		closes    closesSource
	)
	if grpcSender != nil {
		if unchecked, flows, err = s.attach(ctx, grpcSender, cfg, calls); err != nil {
			return report, nil, err
		}
		refresh, closes = grpcSender.MetadataRefresh, grpcSender.Closes
	}
	if fitErr := cli.CheckTemplatesFit(firstRuns(cfg, calls)); fitErr != nil {
		return report, nil, fitErr
	}

	eng, err := engine.New(opts)
	if err != nil {
		return report, nil, err
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var tripped tripBox
	stopper := cli.NewStopper(
		func() {
			s.stopped.Store(true)
			tripped.Other()
			fmt.Fprintln(s.stderr, "stopping: no new requests; waiting for those in flight. Ctrl+C again to cut them off")
			eng.Stop()
		},
		func() {
			s.stopped.Store(true)
			tripped.Other()
			fmt.Fprint(s.stderr, "aborting: requests in flight are cut off and counted as aborted")
			if !s.terminated.Load() {
				fmt.Fprint(s.stderr, ". Ctrl+C again to exit without a report")
			}
			fmt.Fprintln(s.stderr)
			s.abort()
		},
		exitNow,
		time.Second,
	)
	s.stopper.Store(stopper)
	// Between runs there is no stopper, and a press cancels the series.
	defer s.stopper.Store(nil)
	runStarting(eng)

	cores := cli.AvailableCPU()
	meter := cli.NewCPUMeter(cli.ProcessCPU, time.Now, time.Second)
	watch := errstop.New(eng, cfg.Load.StopOnErrors, func(t errstop.Trip) {
		if tripped.Trip(t) {
			eng.Stop()
		}
	})
	notice := &lineNotice{stderr: s.stderr}
	refreshNote := newRefreshNotice(s.stderr, false)

	var stepAfter atomic.Int64
	start := func() error {
		stopMeter := meter.Start()
		stopWatch := startWatch(runCtx, watch)
		stopLag := startLagWatch(runCtx, lagSource(eng), lagTickEvery, notice.deliver)
		stopRefresh := func() {}
		if refresh != nil {
			stopRefresh = startRefreshWatch(runCtx, refresh, time.Second, refreshNote.deliver)
		}
		runErr := eng.Run(runCtx)
		stopRefresh()
		stopLag()
		stopWatch()
		stopMeter()
		stepAfter.Store(int64(clockStep()))

		return runErr
	}

	runErr := cli.RunPlain(s.stderr, s.target, eng, start)
	if runErr != nil && !endsWithReport(runErr) {
		return report, nil, runErr
	}

	report = buildReport(reportParts{
		eng: eng, stepBefore: stepBefore, stepAfter: &stepAfter, meter: meter, cores: cores,
		cfg: cfg, configPath: s.flags.configPath, passport: s.passport, maxInFlight: s.flags.maxInFlight,
		unchecked: unchecked, source: s.source, flows: flows, tripped: &tripped, calls: calls, refresh: refresh,
		closes: closes, connect: s.flags.connectTimeout,
	})
	report.Language = s.settings.EffectiveReportLanguage()
	if report.Stop != nil {
		fmt.Fprintln(s.stderr, cli.StopLine(*report.Stop, report.StopPlanned))
	}
	result = runResult(report, runErr)

	// JSON mode writes one document for the whole series, never concatenated
	// run reports. Finish this run's signal handler as writeReport normally does.
	if s.flags.output == "json" {
		stopper.Finish()
		return report, result, nil
	}

	cli.PrintRepeatLabel(s.stdout, report.Language, i, s.flags.repeat)
	err = writeReport(s.stdout, stopper, cli.ServiceLabel(cfg, s.flags.configPath), s.target, s.flags.output, "", report, result)

	return report, result, err
}

// attach connects and gives the calls their methods, from the one resolver of
// the series.
func (s *repeatSeries) attach(ctx context.Context, sender *grpcsender.Sender, cfg *config.MasterConfig,
	calls []engine.Call,
) ([]cli.Unchecked, *cli.Flows, error) {
	if err := connect(ctx, s.stderr, sender, &cfg.App, s.flags.connectTimeout); err != nil {
		return nil, nil, err
	}
	if s.resolver.source == nil {
		s.source = cli.ReflectionSource()
		s.resolver.source = descriptor.NewReflectionResolver(sender.Conn())
	}

	dataCtx, cancel := context.WithTimeout(ctx, s.flags.connectTimeout)
	defer cancel()

	unchecked, methods, err := cli.AttachMethods(dataCtx, s.resolver, cfg, calls)
	if err != nil {
		return nil, nil, err
	}
	flows, err := cli.AttachFlows(dataCtx, s.resolver, cfg, calls, methods)
	if err != nil {
		return nil, nil, err
	}
	for _, m := range unchecked {
		fmt.Fprintf(s.stderr, "%s: %v; the method was not checked before the run and sends an "+
			"empty message\n", m.Method, m.Err)
	}

	return unchecked, flows, nil
}

// prepare makes what every run of the series shares, before any connection.
func (s *repeatSeries) prepare(exportOn bool) error {
	if err := checkRepeatConfig(s.cfg, exportOn); err != nil {
		return err
	}
	if err := pinSeeds(s.cfg); err != nil {
		return err
	}
	if s.real {
		var err error
		if s.options, _, err = senderOptions(&s.cfg.App, false); err != nil {
			return err
		}
	}

	files, source, err := cli.FileResolver(s.cfg)
	if err != nil {
		return err
	}
	s.resolver = &onceResolver{source: files, methods: map[string]resolved{}}
	s.source = source

	s.settings, err = loadSettings(false, s.stderr)
	if err != nil {
		return err
	}
	s.settings.SetReportLanguageOverride(s.flags.language)

	return nil
}
