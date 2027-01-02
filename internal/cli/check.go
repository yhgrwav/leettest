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

// RunCheck validates local inputs without contacting the target. When a local
// schema exists, it also resolves all methods and checks their payloads. A
// successful check prints one line stating its scope and, when requested,
// local machine observations. A failure leaves stdout empty.
func RunCheck(args []string, stdout, stderr io.Writer) error {
	return runCheck(args, stdout, stderr, readMachineInfo)
}

func runCheck(args []string, stdout, stderr io.Writer, probe func() machineInfo) error {
	flags := flag.NewFlagSet("leettest check", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var cfgPath configOnly
	flags.Var(&cfgPath, "c", "path to the scenario file (required)")
	machine := flags.Bool("machine", false, "also report local CPU and soft file limits; no load or network test")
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
		return fmt.Errorf("check: unexpected argument %q: use -c and optionally -machine", flags.Arg(0))
	}

	cfg, err := config.LoadFile(cfgPath.value)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	calls, err := CallsFromConfig(cfg)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	resolver, _, err := FileResolver(cfg)
	if err != nil {
		return fmt.Errorf("check: %w", err)
	}

	if resolver != nil {
		_, methods, err := AttachMethods(context.Background(), resolver, cfg, calls)
		if err != nil {
			return fmt.Errorf("check: %w", err)
		}
		if _, err := AttachFlows(context.Background(), resolver, cfg, calls, methods); err != nil {
			return fmt.Errorf("check: %w", err)
		}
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
			Recovery:    cfg.Load.Recovery.Options(),
		}); err != nil {
			return fmt.Errorf("check: %w", err)
		}
	}

	if resolver == nil {
		fmt.Fprintln(stdout, "config OK: no local schema; methods and request fields were not checked") // lang:en: partial offline check
	} else {
		fmt.Fprintln(stdout, "config OK: only local inputs were checked") // lang:en: full offline check
	}
	if *machine {
		printMachineCheck(stdout, cfg.App.Connections, probe())
	}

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
