// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/internal/cli"
	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
	"github.com/yhgrwav/leettest/pkg/share"
)

const connectionFixtureConfig = "app:\n  target: {ip: localhost, port: 50051}\n  tls: false\n  connections: %v\nload:\n  calls:\n    - method: sample.Service/Call\n      rps: 100\n      duration: 10s\n"

func connectionFixturePair(t *testing.T, connections int, p99 time.Duration, tweak func(map[string]any)) []string {
	t.Helper()
	return connectionFixturePairConfig(t, connections, p99, fmt.Sprintf(connectionFixtureConfig, connections), tweak)
}

func connectionFixturePairConfig(t *testing.T, connections int, p99 time.Duration, config string, tweak func(map[string]any)) []string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "run.yaml")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte(config))
	passport := cmpPassport()
	passport.ConfigSHA256 = hex.EncodeToString(digest[:])
	hist := metrics.NewLatencies()
	hist.Record(p99)
	q := hist.Snapshot().Percentile(.99)
	doc := cli.NewJSONReport(cli.JSONRun{
		Target: "localhost:50051", Name: "sample", Version: cmpVersion,
		Outcome: cli.OutcomeComplete, StartedAt: time.Unix(int64(connections+1)*30, 0).UTC(),
		Run: cli.RunReport{
			Settings: &cli.RunSettings{Mode: "local", MaxInFlight: 5000, Connections: connections},
			Passport: passport, MethodsSource: cli.ReflectionSource(), ClockStep: time.Nanosecond,
			Report: engine.Report{Planned: 10 * time.Second, Duration: 10 * time.Second, Sent: 1000,
				Connections: &engine.Connections{Open: connections},
				Methods: []engine.MethodReport{{Method: "/sample.Service/Call", GRPCMethod: "/sample.Service/Call",
					Sent: 1000, Latencies: 1000, P99: q, P50: q, RPSLow: 100, RPSHigh: 100,
					PlannedDuration: 10 * time.Second, Timeout: 2 * time.Second}},
			},
		},
	})
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	if tweak != nil {
		tweak(report)
	}
	return []string{path, writeReportFile(t, dir, "run.json", report)}
}

func connectionFixtureObject(report map[string]any, key string) map[string]any {
	return report[key].(map[string]any)
}
func connectionFixtureMethod(report map[string]any) map[string]any {
	return report["methods"].([]any)[0].(map[string]any)
}

func connectionFixtureRead(t *testing.T, result result, wantCode int, wantOutcome string) map[string]any {
	t.Helper()
	if got := exitCode(result.err); got != wantCode {
		t.Fatalf("exit %d want %d: %v; stdout %q stderr %q", got, wantCode, result.err, result.stdout, result.stderr)
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(result.stdout), &out); err != nil {
		t.Fatalf("invalid result %q: %v", result.stdout, err)
	}
	if out["outcome"] != wantOutcome {
		t.Fatalf("outcome %v want %s: %v", out["outcome"], wantOutcome, out)
	}
	if !strings.Contains(fmt.Sprint(out["caveat"]), "load balancer") {
		t.Fatal("missing load balancer caveat")
	}
	return out
}

func connectionFixtureRun(t *testing.T, pairs ...[]string) result {
	t.Helper()
	args := []string{"compare-connections", "-output", "json", "-min-p99-improvement", "5%"}
	for _, pair := range pairs {
		args = append(args, pair...)
	}
	return runCLI(t.Context(), t, 5*time.Second, args...)
}

// Ground: contract — out-of-order saved runs show a plateau only after
// multiple higher, similarly performing observed connection counts.
func TestConnectionComparisonObservedPlateau(t *testing.T) {
	one := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	two := connectionFixturePair(t, 2, 70*time.Millisecond, nil)
	four := connectionFixturePair(t, 4, 69*time.Millisecond, nil)
	eight := connectionFixturePair(t, 8, 68*time.Millisecond, nil)
	out := connectionFixtureRead(t, connectionFixtureRun(t, eight, one, four, two), 0, "observed_plateau")
	if out["plateau_connections"] != float64(2) {
		t.Fatalf("plateau: %v", out)
	}
	points := out["points"].([]any)
	for i, want := range []int{1, 2, 4, 8} {
		if got := points[i].(map[string]any)["connections"]; got != float64(want) {
			t.Fatalf("point %d: %v", i, got)
		}
	}
}

// Ground: boundary — equality with the threshold counts as an improvement;
// two valid points compare but cannot establish a plateau; a worse point does
// not pass as a plateau.
func TestConnectionComparisonBoundary(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	b := connectionFixturePair(t, 2, 94*time.Millisecond, nil)
	c := connectionFixturePair(t, 3, 94*time.Millisecond, nil)
	d := connectionFixturePair(t, 4, 120*time.Millisecond, nil)
	out := connectionFixtureRead(t, connectionFixtureRun(t, a, b), 2, "unknown")
	if got := out["pairs"].([]any)[0].(map[string]any)["observation"]; got != "improved" {
		t.Fatalf("above threshold: %v", out)
	}
	if _, got := connectionChange(int64(100*time.Millisecond), int64(95*time.Millisecond), share.Percent{Thousandths: 5000}); got != "improved" {
		t.Fatalf("exact threshold: %s", got)
	}
	connectionFixtureRead(t, connectionFixtureRun(t, a, c, b), 0, "no_plateau_observed")
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, d), 0, "no_plateau_observed")
	connectionFixtureRead(t, connectionFixtureRun(t, a, connectionFixturePair(t, 2, 104*time.Millisecond, nil), connectionFixturePair(t, 3, 96*time.Millisecond, nil)), 0, "no_plateau_observed")
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, c, d), 0, "no_plateau_observed")
}

// Ground: contract — invalid/incomplete or mismatched evidence cannot be
// dropped from an otherwise flat series, and no secret values reach output.
func TestConnectionComparisonUnknownEvidence(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	b := connectionFixturePair(t, 2, 99*time.Millisecond, nil)
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"sha", func(r map[string]any) {
			connectionFixtureObject(r, "passport")["config_sha256"] = strings.Repeat("a", 64)
		}},
		{"connections", func(r map[string]any) { connectionFixtureObject(r, "settings")["connections"] = 9 }},
		{"max_in_flight", func(r map[string]any) { connectionFixtureObject(r, "settings")["max_in_flight"] = 123 }},
		{"target", func(r map[string]any) { r["target"] = "SECRET_TARGET" }},
		{"passport", func(r map[string]any) { delete(r, "passport") }},
		{"machine", func(r map[string]any) { connectionFixtureObject(r, "passport")["os"] = "darwin" }},
		{"fake", func(r map[string]any) { r["methods_source"] = nil }},
		{"incomplete", func(r map[string]any) { r["outcome"] = "incomplete" }},
		{"invalid", func(r map[string]any) { r["outcome"] = "invalid" }},
		{"invalid_reasons", func(r map[string]any) { r["invalid_reasons"] = []string{"generator_late"} }},
		{"stop", func(r map[string]any) { r["stop"] = map[string]any{} }},
		{"duration_before_last_tick", func(r map[string]any) { r["duration_us"] = 9989999 }},
		{"duration_overflow", func(r map[string]any) { r["duration_us"] = int64(math.MaxInt64) }},
		{"missing_clock", func(r map[string]any) { delete(r, "clock_step_ns") }},
		{"frozen_clock", func(r map[string]any) { r["clock_step_ns"] = 0 }},
		{"negative_clock", func(r map[string]any) { r["clock_step_ns"] = -1 }},
		{"overflow_clock", func(r map[string]any) { r["clock_step_ns"] = int64(math.MaxInt64) }},
		{"clock_too_coarse", func(r map[string]any) {
			r["clock_step_ns"] = 101
			connectionFixtureSetQuantile(r, "p50", 400)
		}},
		{"missing_p50", func(r map[string]any) { delete(connectionFixtureObject(connectionFixtureMethod(r), "latency"), "p50") }},
		{"p50_mismatched_units", func(r map[string]any) {
			connectionFixtureObject(connectionFixtureObject(connectionFixtureMethod(r), "latency"), "p50")["us"] = 1
		}},
		{"p50_above_p99", func(r map[string]any) { connectionFixtureSetQuantile(r, "p50", int64(time.Second)) }},
		{"p99_outside_run", func(r map[string]any) { connectionFixtureSetQuantile(r, "p99", int64(11*time.Second)) }},
		{"metadata_refresh", func(r map[string]any) { r["metadata_refresh"] = map[string]any{"interval_us": 1000000} }},
		{"recovery", func(r map[string]any) { r["recovery"] = map[string]any{"status": "recovered"} }},
		{"start_after", func(r map[string]any) { connectionFixtureMethod(r)["start_after_ns"] = 1 }},
		{"expect_failures", func(r map[string]any) { connectionFixtureMethod(r)["expect_failures"] = []map[string]any{{"count": 1}} }},
		{"case_folded_sha", func(r map[string]any) {
			connectionFixtureObject(r, "passport")["CONFIG_SHA256"] = strings.Repeat("a", 64)
		}},
		{"not_exact", func(r map[string]any) { connectionFixtureObject(r, "schedule")["exact"] = false }},
		{"open_count", func(r map[string]any) { connectionFixtureObject(r, "connections")["open"] = 1 }},
		{"failed", func(r map[string]any) { connectionFixtureMethod(r)["failed"] = 1 }},
		{"missing_counter", func(r map[string]any) { delete(connectionFixtureMethod(r), "censored") }},
		{"lower_bound", func(r map[string]any) {
			connectionFixtureObject(connectionFixtureObject(connectionFixtureMethod(r), "latency"), "p99")["lower_bound"] = true
		}},
		{"missing_ns", func(r map[string]any) {
			delete(connectionFixtureObject(connectionFixtureObject(connectionFixtureMethod(r), "latency"), "p99"), "ns")
		}},
		{"too_few_sent", func(r map[string]any) { r["sent"] = 999 }},
		{"too_few_observations", func(r map[string]any) { connectionFixtureMethod(r)["observations"] = 99 }},
		{"reconnection", func(r map[string]any) { connectionFixtureObject(r, "connections")["reconnects"] = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := connectionFixturePair(t, 3, 98*time.Millisecond, tc.mutate)
			res := connectionFixtureRun(t, a, b, c)
			out := connectionFixtureRead(t, res, 2, "unknown")
			if out["plateau_connections"] != nil || strings.Contains(res.stdout+res.stderr, "SECRET_TARGET") {
				t.Fatalf("unsafe result: %v", out)
			}
		})
	}
	changed := connectionFixturePairConfig(t, 3, 98*time.Millisecond,
		strings.Replace(fmt.Sprintf(connectionFixtureConfig, 3), "duration: 10s", "duration: 11s", 1), nil)
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, changed), 2, "unknown")
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, b), 2, "unknown")
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, []string{changed[0], filepath.Join(t.TempDir(), "absent.json")}), 2, "unknown")
}

// Ground: contract — the threshold is mandatory and must be positive;
// ordinary compare is still strict about a different config SHA.
func TestConnectionComparisonIndependentOfCompare(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	b := connectionFixturePair(t, 2, 99*time.Millisecond, nil)
	for _, threshold := range []string{"", "0%", "100%", "5", "-1%"} {
		args := []string{"compare-connections"}
		if threshold != "" {
			args = append(args, "-min-p99-improvement", threshold)
		}
		args = append(append(args, a...), b...)
		res := runCLI(t.Context(), t, 5*time.Second, args...)
		if exitCode(res.err) != 1 {
			t.Fatalf("threshold %q: %v", threshold, res.err)
		}
	}
	ordinary := runCLI(t.Context(), t, 5*time.Second, "compare", a[1], b[1])
	if exitCode(ordinary.err) != 2 || !strings.Contains(ordinary.stdout, "config_sha256") {
		t.Fatalf("ordinary compare changed: %+v", ordinary)
	}
}

// Ground: contract — exact byte hashes bind each report to its own file,
// but only the parsed plan and connection count describe the experiment.
func TestConnectionComparisonConfigProof(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	b := connectionFixturePairConfig(t, 2, 99*time.Millisecond, "# harmless comment\n"+fmt.Sprintf(connectionFixtureConfig, 2), nil)
	c := connectionFixturePair(t, 3, 98*time.Millisecond, nil)
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, c), 0, "observed_plateau")
	changed := connectionFixturePairConfig(t, 3, 98*time.Millisecond, fmt.Sprintf(connectionFixtureConfig, 3)+"      data: {secret: SECRET_VALUE}\n", nil)
	res := connectionFixtureRun(t, a, b, changed)
	out := connectionFixtureRead(t, res, 2, "unknown")
	if got := out["points"].([]any)[2].(map[string]any)["reason"]; got != "config_plan_differs" {
		t.Fatalf("plan difference not checked independently: %v", out)
	}
	if strings.Contains(res.stdout+res.stderr, "SECRET_VALUE") {
		t.Fatal("configured values leaked")
	}
	raw, err := os.ReadFile(c[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c[0], append(raw, []byte("# changed after run\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, c), 2, "unknown")
}

// Ground: contract — ambiguous report keys do not bind any evidence.
func TestConnectionComparisonDuplicateJSON(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	b := connectionFixturePair(t, 2, 99*time.Millisecond, nil)
	c := connectionFixturePair(t, 3, 98*time.Millisecond, nil)
	raw, err := os.ReadFile(c[1])
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw[:len(raw)-1], []byte(`, "sent":1000}`)...)
	if err := os.WriteFile(c[1], raw, 0o600); err != nil {
		t.Fatal(err)
	}
	connectionFixtureRead(t, connectionFixtureRun(t, a, b, c), 2, "unknown")
}

// Ground: contract — ramp and warmup stay in the planned ticks but outside
// the measured distribution; text and JSON consume the same observation.
func TestConnectionComparisonRampWarmupAndText(t *testing.T) {
	var pairs [][]string
	for i, ns := range []time.Duration{100 * time.Millisecond, 99 * time.Millisecond, 98 * time.Millisecond} {
		cfg := strings.Replace(fmt.Sprintf(connectionFixtureConfig, i+1), "load:\n", "load:\n  ramp: 2s\n  warmup: 1s\n", 1)
		pairs = append(pairs, connectionFixturePairConfig(t, i+1, ns, cfg, func(r map[string]any) {
			r["sent"], r["warmup_sent"] = 900, 200
			r["warmup_us"], r["planned_us"], r["duration_us"] = 3000000, 12000000, 12000000
			s := connectionFixtureObject(r, "settings")
			s["warmup_us"], s["ramp_us"] = 1000000, 2000000
			m := connectionFixtureMethod(r)
			m["sent"], m["observations"], m["warmup_sent"], m["planned_duration_us"] = 900, 900, 200, 12000000
		}))
	}
	connectionFixtureRead(t, connectionFixtureRun(t, pairs...), 0, "observed_plateau")
	args := []string{"compare-connections", "-min-p99-improvement", "5%"}
	for _, pair := range pairs {
		args = append(args, pair...)
	}
	res := runCLI(t.Context(), t, 5*time.Second, args...)
	if res.err != nil || !strings.Contains(res.stdout, "observed_plateau from 1 tested connections") ||
		!strings.Contains(res.stdout, "load balancer") {
		t.Fatalf("text: %v %q", res.err, res.stdout)
	}
}

// Ground: boundary — no multiplication overflow or rounding at the exact
// threshold, even for p99 near the largest representable duration.
func TestConnectionComparisonExactArithmetic(t *testing.T) {
	limit, err := share.Parse("5%", "threshold")
	if err != nil {
		t.Fatal(err)
	}
	base := (int64(math.MaxInt64) / 20) * 20
	for _, tc := range []struct {
		next int64
		want string
	}{
		{base - base/20, "improved"},
		{base - base/20 + 1, "within_threshold"},
		{math.MaxInt64, "within_threshold"},
		{1, "improved"},
	} {
		if _, got := connectionChange(base, tc.next, limit); got != tc.want {
			t.Fatalf("%d: %s want %s", tc.next, got, tc.want)
		}
	}
}

func connectionFixtureSetQuantile(r map[string]any, percentile string, value int64) {
	connectionFixtureObject(connectionFixtureMethod(r), "latency")[percentile] = map[string]any{"ns": value, "us": value / 1000, "lower_bound": false}
}

// Ground: boundary — no claim from overlapping saved runs. At a microsecond
// boundary the report's actual duration could be up to 999 ns longer.
func TestConnectionComparisonRunIntervals(t *testing.T) {
	a := connectionFixturePair(t, 1, 100*time.Millisecond, nil)
	c := connectionFixturePair(t, 3, 98*time.Millisecond, nil)
	start := time.Unix(60, 0).UTC()
	for _, tc := range []struct {
		offset  time.Duration
		code    int
		outcome string
	}{
		{9 * time.Second, 2, "unknown"},
		{10 * time.Second, 2, "unknown"},
		{10*time.Second + 998*time.Nanosecond, 2, "unknown"},
		{10*time.Second + 999*time.Nanosecond, 0, "observed_plateau"},
		{10*time.Second + time.Microsecond, 0, "observed_plateau"},
	} {
		t.Run(tc.offset.String(), func(t *testing.T) {
			b := connectionFixturePair(t, 2, 99*time.Millisecond, func(r map[string]any) { r["started_at"] = start.Add(tc.offset).Format(time.RFC3339Nano) })
			connectionFixtureRead(t, connectionFixtureRun(t, c, b, a), tc.code, tc.outcome)
		})
	}
}

// Ground: boundary — the last scheduled tick may precede the plan end,
// duration_us truncates nanoseconds, and HDR's returned top can be above
// the raw measured latency. Clock validity uses the existing p50 rule.
func TestConnectionComparisonPhysicalBounds(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"ends_at_last_tick", func(r map[string]any) { r["duration_us"] = 9990000 }},
		{"clock_equality", func(r map[string]any) { r["clock_step_ns"] = 100; connectionFixtureSetQuantile(r, "p50", 400) }},
		{"post_clock_over_microsecond", func(r map[string]any) {
			r["clock_step_ns"] = 1200
			connectionFixtureSetQuantile(r, "p50", connectionFixtureBucketTop(5000*time.Nanosecond))
		}},
		{"bucket_and_truncation", func(r map[string]any) {
			l := metrics.NewLatencies()
			l.Record(9900*time.Millisecond + 900*time.Nanosecond)
			q := l.Snapshot().Percentile(.99)
			if q.Value <= 9900*time.Millisecond {
				t.Fatal("fixture did not exercise rounding")
			}
			connectionFixtureSetQuantile(r, "p99", q.Value.Nanoseconds())
		}},
		{"legacy_absent_optional", func(r map[string]any) {
			delete(r, "metadata_refresh")
			delete(r, "recovery")
			delete(connectionFixtureMethod(r), "start_after_ns")
			delete(connectionFixtureMethod(r), "expect_failures")
		}},
		{"neutral_optional", func(r map[string]any) {
			r["metadata_refresh"], r["recovery"] = nil, nil
			connectionFixtureMethod(r)["start_after_ns"], connectionFixtureMethod(r)["expect_failures"] = 0, []any{}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pairs [][]string
			for i := 1; i <= 3; i++ {
				pairs = append(pairs, connectionFixturePair(t, i, 100*time.Millisecond, tc.mutate))
			}
			connectionFixtureRead(t, connectionFixtureRun(t, pairs...), 0, "observed_plateau")
		})
	}
}

// Ground: boundary — latency cannot cover the excluded ramp and warm-up
// time; its plausible maximum is the measured portion of the run.
func TestConnectionComparisonMeasuredTimeBound(t *testing.T) {
	var pairs [][]string
	for i := 1; i <= 3; i++ {
		cfg := strings.Replace(fmt.Sprintf(connectionFixtureConfig, i), "load:\n", "load:\n  ramp: 2s\n  warmup: 1s\n", 1)
		pairs = append(pairs, connectionFixturePairConfig(t, i, 100*time.Millisecond, cfg, func(r map[string]any) {
			r["sent"], r["warmup_sent"] = 900, 200
			r["warmup_us"], r["planned_us"], r["duration_us"] = 3000000, 12000000, 12000000
			s := connectionFixtureObject(r, "settings")
			s["warmup_us"], s["ramp_us"] = 1000000, 2000000
			m := connectionFixtureMethod(r)
			m["sent"], m["observations"], m["warmup_sent"], m["planned_duration_us"] = 900, 900, 200, 12000000
			connectionFixtureSetQuantile(r, "p99", int64(9100*time.Millisecond))
		}))
	}
	connectionFixtureRead(t, connectionFixtureRun(t, pairs...), 2, "unknown")
}

// Ground: boundary — constant-stage tick arithmetic and duration rounding
// do not overflow even for plans whose tick index times 1s exceeds int64.
func TestConnectionComparisonTimeArithmetic(t *testing.T) {
	for _, tc := range []struct {
		stage      engine.Stage
		ramp, want time.Duration
	}{
		{engine.Stage{StartRPS: 3, TargetRPS: 3, Duration: 1100 * time.Millisecond}, 123 * time.Nanosecond, time.Second + 123*time.Nanosecond},
		{engine.Stage{StartRPS: 1000000, TargetRPS: 1000000, Duration: 3 * time.Hour}, time.Second, 3*time.Hour + time.Second - time.Microsecond},
	} {
		if got, ok := connectionLastTick(tc.stage, tc.ramp); !ok || got != tc.want {
			t.Fatalf("last tick %v/%v want %v", got, ok, tc.want)
		}
	}
	if got, ok := connectionDurationUpper(math.MaxInt64 / 1000); !ok || got != time.Duration(math.MaxInt64) {
		t.Fatalf("duration limit %v/%v", got, ok)
	}
	if _, ok := connectionDurationUpper(math.MaxInt64/1000 + 1); ok {
		t.Fatal("overflow accepted")
	}
	if got, ok := connectionDurationUpper(0); !ok || got != 999*time.Nanosecond {
		t.Fatalf("zero-us interval %v/%v", got, ok)
	}
}
