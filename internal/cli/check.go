package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
)

// checkMaxInFlight is the run's default concurrency; check has no flags that
// change it, so it validates the engine options with this number.
const checkMaxInFlight = 5000

// configOnly is a -c that notices it was given twice: flag keeps the last
// value of a repeated string flag in silence.
type configOnly struct {
	value   string
	seen    int
	present bool
}

func (f *configOnly) String() string { return f.value }

func (f *configOnly) Set(v string) error {
	f.seen++
	if f.seen > 1 {
		return fmt.Errorf("must be given once")
	}
	f.value = v
	f.present = true

	return nil
}

// RunCheck validates a scenario file offline: it parses the config, compiles
// the local schema, resolves every call, step and flow part against it and
// checks every dataset record and template — without contacting the target,
// listening on a port or writing a report. It claims nothing about
// connectivity, credentials or the deployed schema: that is what -dry-run is
// for. On success stdout carries one short line; every failure names the
// offending option, config path, method or dataset line in its error, which
// cmd/leettest prints to stderr while stdout stays empty.
func RunCheck(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("leettest check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var cfgPath configOnly
	flags.Var(&cfgPath, "c", "path to the scenario file (required)")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if !cfgPath.present {
		return fmt.Errorf("check: -c is required")
	}
	if cfgPath.value == "" {
		return fmt.Errorf("check: -c must name a file")
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("check: unexpected argument %q: the only flag is -c", flags.Arg(0))
	}

	cfg, err := config.LoadFile(cfgPath.value)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	// The dry run's promise that app.proto or app.protoset is set lives in
	// config.validateProto, which fires only when there is at least one
	// request; a config with none still needs a schema to have been checked
	// against anything, and check never falls back to reflection. This guard
	// comes before every other question about the load.
	if cfg.App.Proto == nil && cfg.App.RawProtoset == nil {
		return fmt.Errorf("check: app.proto or app.protoset is required: check validates the "+
			"scenario against a local schema only and never asks the target for one (%s)",
			cfgPath.value)
	}

	calls, err := CallsFromConfig(cfg)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	resolver, _, err := FileResolver(cfg)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	_, methods, err := AttachMethods(context.Background(), resolver, cfg, calls)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	if _, err := AttachFlows(context.Background(), resolver, cfg, calls, methods); err != nil {
		return fmt.Errorf("check: %w", err)
	}

	// The same static load checks a real run makes before building the engine.
	// A search is measured against its first run the way engineOptions does,
	// and skips CheckOptions the same way: each step's engine is checked as
	// the search builds it, so check says nothing about the ladder.
	if err := CheckDatasetsFit(firstRuns(cfg, calls)); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	if err := CheckTemplatesFit(calls); err != nil {
		return fmt.Errorf("check: %w", err)
	}
	if cfg.Load.Breakpoint == nil {
		if err := engine.CheckOptions(engine.Options{
			Calls:       calls,
			MaxInFlight: checkMaxInFlight,
			Windows:     true,
		}); err != nil {
			return fmt.Errorf("check: %w", err)
		}
	}

	fmt.Fprintln(stdout, "config OK: only local inputs were checked") // lang:en: the one line a passing check writes

	return nil
}

// firstRuns is calls as the first run will hand them out — the copy of
// cmd/leettest/breakpoint.go: main cannot be imported here, and a check that
// measured another plan than the run's would answer for the wrong one.
func firstRuns(cfg *config.MasterConfig, calls []engine.Call) []engine.Call {
	if cfg.Load.Breakpoint == nil || len(calls) == 0 {
		return calls
	}

	plan := cfg.Load.Breakpoint.Plan(calls[0].Timeout, 0)
	rates, err := plan.Rates()
	if err != nil || len(rates) == 0 {
		return calls
	}

	first := slices.Clone(calls)
	first[0].Stages = stepStages(rates[0], plan.Hold, cfg.Load.Ramp)

	return first
}

// stepStages is the one constant stage of a step; the first step of a search
// has the ramp from 0 to its rate in front of it (ramp 0 is no ramp). The copy
// of cmd/leettest/breakpoint.go.
func stepStages(rps int, hold, ramp time.Duration) []engine.Stage {
	stages := []engine.Stage{{StartRPS: rps, TargetRPS: rps, Duration: hold}}
	if ramp > 0 {
		stages = append([]engine.Stage{{StartRPS: 0, TargetRPS: rps, Duration: ramp}}, stages...)
	}

	return stages
}
