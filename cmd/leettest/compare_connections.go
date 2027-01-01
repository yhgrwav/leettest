// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/internal/reportinput"
	"github.com/yhgrwav/leettest/pkg/config"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
)

var errConnectionObservationUnknown = errors.New("compare-connections: observation unknown")

const connectionCaveat = "Observed client-side p99 only, at the tested counts and load. A load balancer or DNS may send different connections to different backends; this does not establish a cause, a server limit, or an optimal connection count. Repeat runs to check noise."

type connectionPoint struct {
	Pair         int    `json:"pair"`
	Connections  *int   `json:"connections"`
	P99NS        *int64 `json:"p99_ns"`
	Observations *int   `json:"observations"`
	Reason       string `json:"reason,omitempty"`
}

type connectionPair struct {
	From        int    `json:"from"`
	To          int    `json:"to"`
	Improvement string `json:"p99_improvement_percent"`
	Observation string `json:"observation"`
}

type connectionComparison struct {
	SchemaVersion      int               `json:"schema_version"`
	Mode               string            `json:"mode"`
	Outcome            string            `json:"outcome"`
	Reason             string            `json:"reason,omitempty"`
	MinImprovement     string            `json:"min_p99_improvement"`
	PlateauConnections *int              `json:"plateau_connections"`
	Points             []connectionPoint `json:"points"`
	Pairs              []connectionPair  `json:"pairs"`
	Caveat             string            `json:"caveat"`
}

type connectionEvidence struct {
	point connectionPoint
	cfg   *config.MasterConfig
	rep   cli.JSONReport
}

func runConnectionComparison(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("leettest compare-connections", flag.ContinueOnError)
	flags.SetOutput(stderr)
	threshold := flags.String("min-p99-improvement", "", "explicit positive share below 100%, such as 5%")
	output := flags.String("output", "text", "report format: text or json")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: leettest compare-connections -min-p99-improvement 5% [-output json] config1.yaml report1.json config2.yaml report2.json ...")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return err
	}
	limit, err := share.Parse(*threshold, "-min-p99-improvement")
	if err != nil || limit.Thousandths <= 0 || limit.Thousandths >= 100000 {
		return errors.New("compare-connections: -min-p99-improvement must be an explicit percent greater than 0% and below 100%")
	}
	if *output != "text" && *output != "json" {
		return errors.New("compare-connections: -output must be text or json")
	}
	paths := flags.Args()
	if len(paths)%2 != 0 {
		return errors.New("compare-connections: want config/report file pairs")
	}

	report := compareConnectionEvidence(paths, limit)
	if *output == "json" {
		err = json.NewEncoder(stdout).Encode(report)
	} else {
		err = writeConnectionComparison(stdout, report)
	}
	if err != nil {
		return err
	}
	if report.Outcome == "unknown" {
		return errConnectionObservationUnknown
	}

	return nil
}

func compareConnectionEvidence(paths []string, limit share.Percent) connectionComparison {
	out := connectionComparison{SchemaVersion: 1, Mode: "compare_connections", Outcome: "unknown",
		MinImprovement: limit.Text, Points: []connectionPoint{}, Pairs: []connectionPair{}, Caveat: connectionCaveat}
	const maxPairs = 256 // app.connections can only be 1..256.
	if len(paths)/2 > maxPairs {
		out.Reason = "too_many_pairs"
		return out
	}

	out.Points = make([]connectionPoint, 0, len(paths)/2)
	out.Pairs = make([]connectionPair, 0, max(0, len(paths)/2-1))
	var base *connectionEvidence
	seenCounts, seenStarts := map[int]bool{}, map[time.Time]bool{}
	intervals := make([]connectionInterval, 0, len(paths)/2)
	for i := 0; i < len(paths); i += 2 {
		e := readConnectionEvidence(i/2+1, paths[i], paths[i+1])
		if e.point.Reason == "" {
			start, _ := time.Parse(time.RFC3339Nano, e.rep.StartedAt)
			start = start.UTC()
			upper, _ := connectionDurationUpper(e.rep.DurationUS) // validated with the report
			interval := connectionInterval{start, start.Add(upper)}
			switch {
			case seenCounts[*e.point.Connections]:
				e.point.Reason = "duplicate_connections"
			case seenStarts[start]:
				e.point.Reason = "duplicate_run"
			case connectionIntervalsOverlap(intervals, interval):
				e.point.Reason = "overlapping_or_uncertain_runs"
			case base != nil && !sameConnectionPlan(base.cfg, e.cfg):
				e.point.Reason = "config_plan_differs"
			case base != nil && !sameConnectionReports(base.rep, e.rep):
				e.point.Reason = "run_context_differs"
			}
			seenCounts[*e.point.Connections], seenStarts[start] = true, true
			intervals = append(intervals, interval)
		}
		if e.point.Reason != "" {
			// A mismatched or invalid point must never be silently discarded to
			// obtain a plateau from the remaining runs.
			e.point.P99NS, e.point.Observations = nil, nil
			out.Reason = "unusable_evidence"
		} else if base == nil {
			base = &e
		}
		out.Points = append(out.Points, e.point)
	}
	if out.Reason != "" {
		return out
	}
	if len(out.Points) < 2 {
		out.Reason = "need_two_distinct_counts"
		return out
	}

	slices.SortFunc(out.Points, func(a, b connectionPoint) int { return *a.Connections - *b.Connections })
	for i := 1; i < len(out.Points); i++ {
		a, b := out.Points[i-1], out.Points[i]
		ratio, observation := connectionChange(*a.P99NS, *b.P99NS, limit)
		pct := new(big.Rat).Mul(ratio, big.NewRat(100, 1))
		out.Pairs = append(out.Pairs, connectionPair{From: *a.Connections, To: *b.Connections,
			Improvement: pct.FloatString(3) + "%", Observation: observation})
	}
	if len(out.Points) < 3 {
		out.Reason = "need_two_higher_counts_for_plateau"
		return out
	}
	// Require at least two higher samples. Every p99 in that suffix must
	// be strictly within the threshold of every other p99. Checking its
	// maximum relative to its minimum is the most conservative pairwise
	// test; one material improvement or deterioration rules it out.
	low, high := *out.Points[len(out.Points)-1].P99NS, *out.Points[len(out.Points)-1].P99NS
	for i := len(out.Points) - 2; i >= 0; i-- {
		p := out.Points[i]
		low, high = min(low, *p.P99NS), max(high, *p.P99NS)
		if i+2 < len(out.Points) {
			if _, obs := connectionChange(low, high, limit); obs == "within_threshold" {
				out.Outcome, out.PlateauConnections = "observed_plateau", p.Connections
			} else {
				break // adding earlier points can only widen the range
			}
		}
	}
	if out.PlateauConnections != nil {
		return out
	}
	out.Outcome = "no_plateau_observed"
	return out
}

func connectionChange(base, next int64, limit share.Percent) (change *big.Rat, observation string) {
	// Both p99s are positive, so their difference fits int64. Compare exact
	// rational numbers; rounded text cannot decide the threshold.
	change = big.NewRat(base-next, base)
	threshold := big.NewRat(limit.Thousandths, 100000)
	switch {
	case change.Cmp(threshold) >= 0:
		return change, "improved"
	case change.Cmp(new(big.Rat).Neg(threshold)) <= 0:
		return change, "worsened"
	default:
		return change, "within_threshold"
	}
}

func readConnectionEvidence(index int, cfgPath, reportPath string) connectionEvidence {
	e := connectionEvidence{point: connectionPoint{Pair: index}}
	raw, err := readConnectionFile(cfgPath, 1<<20)
	if err != nil {
		e.point.Reason = "config_unreadable"
		return e
	}
	e.cfg, err = config.Parse(raw)
	if err != nil {
		e.point.Reason = "config_invalid"
		return e
	}
	e.point.Connections = new(e.cfg.App.Connections)
	if !supportedConnectionConfig(e.cfg) {
		e.point.Reason = "unsupported_plan"
		return e
	}
	raw, err = readConnectionFile(reportPath, 64<<20)
	if err != nil {
		e.point.Reason = "report_unreadable"
		return e
	}
	raw, err = config.UTF8Text(raw, "")
	if err != nil || !connectionReportShape(raw) || json.Unmarshal(raw, &e.rep) != nil {
		e.point.Reason = "report_invalid_or_missing_fields"
		return e
	}
	e.point.Reason = checkConnectionReport(e.cfg, e.rep)
	if e.point.Reason == "" {
		e.point.P99NS = new(e.rep.Methods[0].Latency.P99.NS)
		e.point.Observations = new(e.rep.Methods[0].Observations)
	}
	return e
}

// Restrict the first version to one fixed-rate unary method, with static
// configuration inputs. The report proves the measured connection count,
// not the historical contents of referenced local files or environment.
func supportedConnectionConfig(cfg *config.MasterConfig) bool {
	a, l := cfg.App, cfg.Load
	if len(l.Calls) != 1 || l.Breakpoint != nil || l.Recovery != nil || len(l.Flows) != 0 ||
		a.Proto != nil || a.RawProtoset != nil || a.CA != "" || a.Cert != "" || a.Key != "" ||
		a.DNSRefresh != 0 || a.MetadataRefresh != 0 {
		return false
	}
	for _, v := range a.RawMetadata {
		if strings.Contains(v, "${") {
			return false
		}
	}
	c := l.Calls[0]
	return c.Stages == nil && c.RawScenario == nil && c.RawSteps == nil && c.Flow == nil &&
		c.RawDataset == nil && !c.TemplatesOn() && c.Duration > 0 && l.Ramp <= math.MaxInt64-c.Duration
}

func sameConnectionPlan(a, b *config.MasterConfig) bool {
	// Compare the parsed/resolved objects rather than a lossy serialization
	// or a hand-maintained subset. Omit only the raw hash and connection
	// count (the hash has already been checked against its own report).
	left, right := *a, *b
	left.SHA256, right.SHA256 = "", ""
	left.App.RawConnections, right.App.RawConnections = nil, nil
	left.App.Connections, right.App.Connections = 0, 0
	return reflect.DeepEqual(left, right)
}

func sameConnectionReports(a, b cli.JSONReport) bool {
	ap, bp := a.Passport, b.Passport
	return a.LeetTestVersion == b.LeetTestVersion && a.Target == b.Target &&
		ap.OS == bp.OS && ap.Arch == bp.Arch && ap.NumCPU == bp.NumCPU &&
		ap.GOMAXPROCS == bp.GOMAXPROCS && ap.GoVersion == bp.GoVersion &&
		reflect.DeepEqual(ap.CPUQuota, bp.CPUQuota) && a.Settings.MaxInFlight == b.Settings.MaxInFlight
}

func checkConnectionReport(cfg *config.MasterConfig, r cli.JSONReport) string {
	if r.SchemaVersion != cli.JSONSchemaVersion || r.Mode != cli.ModeRun || r.Passport == nil ||
		r.Passport.ConfigSHA256 != cfg.SHA256 {
		return "report_config_binding_failed"
	}
	if r.LeetTestVersion == "" || r.Passport.OS != "linux" || r.Passport.Arch == "" || r.Passport.GoVersion == "" ||
		r.Passport.NumCPU < 1 || r.Passport.GOMAXPROCS < 2 || (r.Passport.CPUQuota != nil && *r.Passport.CPUQuota <= 0) {
		return "missing_run_context"
	}
	if started, err := time.Parse(time.RFC3339Nano, r.StartedAt); err != nil || started.IsZero() {
		return "missing_run_context"
	}
	if r.Outcome != cli.OutcomeComplete || len(r.InvalidReasons) != 0 || !r.Schedule.Exact ||
		len(r.Schedule.NotExactReasons) != 0 || r.StopReason != nil || r.Stop != nil || r.CapHit != nil ||
		r.GeneratorLimit != nil || r.TailWaitCause != nil || r.SeqOverflow != nil || r.MetadataRefresh != nil {
		return "run_not_complete_and_valid"
	}
	a, l, c, s := cfg.App, cfg.Load, cfg.Load.Calls[0], r.Settings
	if r.Target != string(a.Address) || r.MethodsSource == nil || *r.MethodsSource != "reflection" ||
		s.Connections != a.Connections || s.MaxInFlight < 1 || s.Mode != a.Mode ||
		s.WarmupUS != l.Warmup.Microseconds() || s.RampUS != l.Ramp.Microseconds() ||
		!connectionOptionalMatches(s.Compression, a.Compression) || !connectionOptionalMatches(s.StopOnErrors, l.StopOnErrors.Text) ||
		!connectionOptionalMatches(s.IdleTimeoutUS, a.IdleTimeout.Microseconds()) ||
		r.Connections == nil || r.Connections.Open != a.Connections || r.Connections.Reconnects != 0 {
		return "run_settings_differ"
	}
	calls, err := cli.CallsFromConfig(cfg)
	if err != nil || len(calls) != 1 {
		return "unsupported_plan"
	}
	stages := calls[0].Stages
	excluded := cli.ExcludedWindow(cfg)
	measured, total := engine.ScheduledAfter(stages, excluded), engine.ScheduledAfter(stages, 0)
	if measured < int(metrics.MinCount(.99)) || total == math.MaxInt || total < measured {
		return "insufficient_plan_samples"
	}
	if r.PlannedUS != (l.Ramp+c.Duration).Microseconds() || r.WarmupUS != excluded.Microseconds() ||
		r.Sent != measured || r.WarmupSent != total-measured || r.Failed != 0 || r.Aborted != 0 ||
		r.NotSent != 0 || r.NotSentGenerator != 0 || r.NotSentStream != 0 || r.NotSentConnection != 0 ||
		r.WarmupFailed != 0 || r.WarmupNotSent != 0 ||
		len(r.Methods) != 1 || len(r.Scenarios) != 0 || len(r.Flows) != 0 || len(r.Unchecked) != 0 {
		return "run_counts_or_plan_incomplete"
	}
	m := r.Methods[0]
	if m.Method != calls[0].Method || m.GRPCMethod != calls[0].Method || m.Scenario != nil || m.Step != nil ||
		m.Profile != nil || m.Dataset != nil || m.Templates != nil || m.InvalidReason != nil ||
		m.TimeoutUS != c.Timeout.Microseconds() || m.PlannedDurationUS != r.PlannedUS ||
		m.PlannedRPSLow != int(c.RPS) || m.PlannedRPSHigh != int(c.RPS) ||
		m.Sent != measured || m.WarmupSent != total-measured || m.Observations != measured ||
		m.Failed != 0 || m.Aborted != 0 || m.WarmupFailed != 0 || m.WarmupNotSent != 0 ||
		m.NotSent != 0 || m.NotSentGenerator != 0 || m.NotSentConnection != 0 || m.NotSentStream != 0 ||
		m.Censored != 0 || m.InvalidLatencies != 0 || m.Unclassified != 0 ||
		m.TimedOut != 0 || m.TimedOutAfterWait != 0 || m.CutOff != 0 || m.Unreachable != 0 ||
		m.OutsideTimeline != 0 || m.ClientError != 0 || m.RequestError.Count != 0 ||
		m.Overload.Count != 0 || m.Failure.Count != 0 || m.BadResponse.Count != 0 || len(m.ExpectFailures) != 0 {
		return "method_counts_or_plan_incomplete"
	}
	q, median := m.Latency.P99, m.Latency.P50
	if q == nil || q.NS <= 0 || q.LowerBound || q.US != q.NS/1000 {
		return "p99_missing_or_inexact"
	}
	if median == nil || median.NS < 0 || median.NS > q.NS || median.LowerBound || median.US != median.NS/1000 {
		return "p50_missing_or_inconsistent"
	}
	// The CLI records max(before, after); a step >= 1us is not itself
	// invalid. Apply ClockTooCoarse's per-method inequality without the
	// potentially overflowing multiplication. Clock growth is only known
	// from invalid_reasons, since the report does not store both steps.
	if r.ClockStepNS <= 0 || r.ClockStepNS > median.NS/engine.ClockStepRatio {
		return "clock_step_inconsistent"
	}
	upper, ok := connectionDurationUpper(r.DurationUS)
	last, validLast := connectionLastTick(stages[len(stages)-1], l.Ramp)
	if !ok || !validLast || upper < last || upper < excluded {
		return "duration_inconsistent"
	}
	// Exact quantiles must be feasible for enough measured scheduled ticks.
	qFloor, qOK := metrics.ExactBucketFloor(time.Duration(q.NS))
	medianFloor, medianOK := metrics.ExactBucketFloor(time.Duration(median.NS))
	if !qOK || !connectionRankFeasible(stages, measured, excluded, upper, last, qFloor, .99) {
		return "p99_rank_outside_measured_time"
	}
	if !medianOK || !connectionRankFeasible(stages, measured, excluded, upper, last, medianFloor, .50) {
		return "p50_rank_outside_measured_time"
	}
	return ""
}

// connectionRankFeasible is a necessary (not sufficient) condition for an
// uncensored percentile. At least n-rank+1 calls must have latency at least
// the bucket floor. Their latest possible scheduled time is upper-floor,
// inclusive, because latency is DoneAt - ScheduledAt and DoneAt cannot
// follow the run's finish. Count only measured ticks at or before that
// time using the scheduler's exact rounding and warm-up cutoff.
func connectionRankFeasible(stages []engine.Stage, measured int, excluded, upper, last, floor time.Duration, percentile float64) bool {
	if measured < 1 || floor < 0 || floor > upper {
		return false
	}
	latest := upper - floor
	if latest < excluded {
		return false
	}
	required := metrics.MinAbove(percentile, int64(measured))
	if required < 1 || required > int64(measured) {
		return false
	}
	if latest >= last {
		return true // all measured ticks fit; no overflow on latest+1ns
	}
	after := engine.ScheduledAfter(stages, latest+time.Nanosecond)
	return after <= measured && int64(measured-after) >= required
}

// A duration_us on disk is a truncated time.Duration. Give it its full
// possible ns range, capped at MaxInt64, rather than inventing precision.
func connectionDurationUpper(us int64) (time.Duration, bool) {
	const nanosPerMicro = int64(time.Microsecond)
	if us < 0 || us > math.MaxInt64/nanosPerMicro {
		return 0, false
	}
	lower := us * nanosPerMicro
	return time.Duration(lower + min(nanosPerMicro-1, math.MaxInt64-lower)), true
}

// The supported plan ends with a constant-rate stage after any ramp. The
// scheduler places tick i at floor(i*1s/rate). Use the existing tick count
// and exact arithmetic, including very large plans, without iterating ticks.
func connectionLastTick(stage engine.Stage, ramp time.Duration) (time.Duration, bool) {
	n := stage.Ticks()
	if n == 0 || stage.StartRPS != stage.TargetRPS || stage.TargetRPS <= 0 || ramp < 0 {
		return 0, false
	}
	ns := new(big.Int).Mul(new(big.Int).SetUint64(n-1), big.NewInt(int64(time.Second)))
	ns.Quo(ns, big.NewInt(int64(stage.TargetRPS)))
	if !ns.IsInt64() || ns.Int64() >= int64(stage.Duration) || int64(ramp) > math.MaxInt64-ns.Int64() {
		return 0, false
	}
	return ramp + time.Duration(ns.Int64()), true
}

// A conservative half-open interval from the reported wall-clock start
// through the largest possible finish. An ambiguous rounding overlap is
// unknown, not evidence that the two runs overlapped or were independent.
type connectionInterval struct{ start, end time.Time }

func connectionIntervalsOverlap(previous []connectionInterval, next connectionInterval) bool {
	for _, p := range previous {
		if p.start.Before(next.end) && next.start.Before(p.end) {
			return true
		}
	}
	return false
}

func connectionOptionalMatches[T comparable](p *T, want T) bool {
	var zero T
	if want == zero {
		return p == nil
	}
	return p != nil && *p == want
}

// Do not rely on the older compare reader's tolerance for missing/duplicate
// fields or for quantiles from an older report without nanosecond precision.
func connectionReportShape(raw []byte) bool {
	if reportinput.CheckUnique(raw) != nil {
		return false
	}
	top, topOK := connectionFields(raw,
		"schema_version mode leettest_version target methods_source outcome invalid_reasons clock_step_ns started_at duration_us planned_us warmup_us settings passport sent failed aborted not_sent not_sent_generator not_sent_stream not_sent_connection warmup_sent warmup_failed warmup_not_sent schedule connections methods scenarios flows unchecked",
		"stop_reason stop cap_hit generator_limit tail_wait_cause seq_overflow")
	if !topOK || !connectionCanonicalFields(top, "metadata_refresh recovery") ||
		!connectionAbsentOrNull(top["metadata_refresh"]) || !connectionAbsentOrNull(top["recovery"]) {
		return false
	}
	if _, ok := connectionFields(top["passport"], "config_sha256 os arch num_cpu gomaxprocs go_version", "cpu_quota"); !ok {
		return false
	}
	if _, ok := connectionFields(top["settings"], "connections mode max_in_flight warmup_us ramp_us", "compression stop_on_errors idle_timeout_us"); !ok {
		return false
	}
	if _, ok := connectionFields(top["schedule"], "exact not_exact_reasons", ""); !ok {
		return false
	}
	if _, ok := connectionFields(top["connections"], "open reconnects", ""); !ok {
		return false
	}
	var methods []json.RawMessage
	if json.Unmarshal(top["methods"], &methods) != nil || len(methods) != 1 {
		return false
	}
	m, methodOK := connectionFields(methods[0], "method grpc_method sent failed aborted not_sent not_sent_generator not_sent_stream not_sent_connection warmup_sent warmup_failed warmup_not_sent timeout_us planned_rps_low planned_rps_high planned_duration_us observations censored invalid_latencies timed_out timed_out_after_wait cut_off unreachable unclassified outside_timeline client_error request_error overload failure bad_response latency",
		"invalid_reason scenario step profile dataset templates")
	if !methodOK || !connectionCanonicalFields(m, "start_after_ns expect_failures") {
		return false
	}
	if raw := m["start_after_ns"]; !connectionAbsentOrNull(raw) {
		var delay int64
		if json.Unmarshal(raw, &delay) != nil || delay != 0 {
			return false
		}
	}
	for _, key := range []string{"request_error", "overload", "failure", "bad_response"} {
		if _, ok := connectionFields(m[key], "count", ""); !ok {
			return false
		}
	}
	latency, latencyOK := connectionFields(m["latency"], "p50 p99", "")
	if !latencyOK {
		return false
	}
	for _, key := range []string{"p50", "p99"} {
		if _, ok := connectionFields(latency[key], "ns us lower_bound", ""); !ok {
			return false
		}
	}
	return true
}

func connectionFields(raw []byte, required, nullable string) (map[string]json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return nil, false
	}
	for _, keys := range []string{required, nullable} {
		for _, key := range strings.Fields(keys) {
			value, found := obj[key]
			if !found || (keys == required && connectionAbsentOrNull(value)) {
				return nil, false
			}
		}
		if !connectionCanonicalFields(obj, keys) {
			return nil, false
		}
	}
	return obj, true
}

func connectionAbsentOrNull(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

// encoding/json accepts case-insensitive field spellings; an alternate
// spelling of a consumed key must not be able to override its real value.
// Additive fields can be absent, but their spellings must still be canonical.
func connectionCanonicalFields(obj map[string]json.RawMessage, keys string) bool {
	for _, key := range strings.Fields(keys) {
		for actual := range obj {
			if actual != key && strings.EqualFold(actual, key) {
				return false
			}
		}
	}
	return true
}

func readConnectionFile(path string, limit int64) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("unreadable or oversized file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("unreadable or oversized file")
	}
	return raw, nil
}

func writeConnectionComparison(w io.Writer, report connectionComparison) error {
	var b strings.Builder
	fmt.Fprintf(&b, "minimum p99 improvement: %s\n", report.MinImprovement)
	for _, p := range report.Points {
		if p.Reason != "" {
			fmt.Fprintf(&b, "pair %d: unknown (%s)\n", p.Pair, p.Reason)
			continue
		}
		fmt.Fprintf(&b, "%d connections: p99 %dns (%d observations)\n", *p.Connections, *p.P99NS, *p.Observations)
	}
	for _, p := range report.Pairs {
		fmt.Fprintf(&b, "%d -> %d connections: p99 improvement %s (%s)\n", p.From, p.To, p.Improvement, p.Observation)
	}
	fmt.Fprint(&b, report.Outcome)
	if report.PlateauConnections != nil {
		fmt.Fprintf(&b, " from %d tested connections", *report.PlateauConnections)
	}
	if report.Reason != "" {
		fmt.Fprintf(&b, " (%s)", report.Reason)
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, report.Caveat)
	_, err := io.WriteString(w, b.String())
	return err
}
