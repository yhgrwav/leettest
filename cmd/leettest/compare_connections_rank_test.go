// Copyright 2026 yhgrwav
//
// Licensed under the Apache License, Version 2.0, subject to the
// Commons Clause License Condition v1.0. See LICENSE in this repository for details.

package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/yhgrwav/leettest/pkg/engine"
	"github.com/yhgrwav/leettest/pkg/metrics"
)

func connectionFixtureBucketTop(value time.Duration) int64 {
	l := metrics.NewLatencies()
	l.Record(value)
	return l.Snapshot().Percentile(.99).Value.Nanoseconds()
}

// Ground: boundary — the percentile requires n-rank+1 scheduled ticks
// with room for at least its exact histogram bucket floor. Merely fitting
// one call in the elapsed interval is not enough.
func TestConnectionComparisonRankFeasibility(t *testing.T) {
	for _, tc := range []struct {
		name     string
		p50, p99 time.Duration
		code     int
		outcome  string
	}{
		{"p99_rank_impossible", 100 * time.Millisecond, 9950 * time.Millisecond, 2, "unknown"},
		{"p50_rank_impossible", 5200 * time.Millisecond, 6000 * time.Millisecond, 2, "unknown"},
		{"p99_rank_fits_with_rounding", 100 * time.Millisecond, 9890*time.Millisecond + 900*time.Nanosecond, 0, "observed_plateau"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pairs [][]string
			for i := 1; i <= 3; i++ {
				cfg := fmt.Sprintf(connectionFixtureConfig, i) + "      timeout: 20s\n"
				pairs = append(pairs, connectionFixturePairConfig(t, i, 100*time.Millisecond, cfg, func(r map[string]any) {
					r["duration_us"] = 9990000
					connectionFixtureMethod(r)["timeout_us"] = 20000000
					connectionFixtureSetQuantile(r, "p50", connectionFixtureBucketTop(tc.p50))
					connectionFixtureSetQuantile(r, "p99", connectionFixtureBucketTop(tc.p99))
				}))
			}
			connectionFixtureRead(t, connectionFixtureRun(t, pairs...), tc.code, tc.outcome)
		})
	}
}

// Ground: boundary — fractional fixed-rate tick offsets and a sub-us
// ramp/warm-up must use the exact scheduled times, not rounded report us.
func TestConnectionComparisonRankFractionalRampWarmup(t *testing.T) {
	for _, tc := range []struct {
		name    string
		latency time.Duration
		code    int
		outcome string
	}{
		{"fits", 19571428591 * time.Nanosecond, 0, "observed_plateau"},
		{"too_few_eligible_ticks", 19650000000 * time.Nanosecond, 2, "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pairs [][]string
			for i := 1; i <= 3; i++ {
				cfg := strings.Replace(fmt.Sprintf(connectionFixtureConfig, i), "load:\n", "load:\n  ramp: 123ns\n  warmup: 10ns\n", 1)
				cfg = strings.Replace(cfg, "rps: 100\n      duration: 10s", "rps: 7\n      duration: 20s\n      timeout: 30s", 1)
				pairs = append(pairs, connectionFixturePairConfig(t, i, 100*time.Millisecond, cfg, func(r map[string]any) {
					r["sent"], r["warmup_sent"] = 139, 2
					r["planned_us"], r["duration_us"] = 20000000, 19857142
					m := connectionFixtureMethod(r)
					m["sent"], m["observations"], m["warmup_sent"] = 139, 139, 2
					m["planned_rps_low"], m["planned_rps_high"] = 7, 7
					m["planned_duration_us"], m["timeout_us"] = 20000000, 30000000
					connectionFixtureSetQuantile(r, "p99", connectionFixtureBucketTop(tc.latency))
				}))
			}
			connectionFixtureRead(t, connectionFixtureRun(t, pairs...), tc.code, tc.outcome)
		})
	}
}

// Ground: boundary — at a fractional scheduled tick, equality is feasible;
// one ns earlier is not. The very long limit also cannot overflow cutoff+1.
func TestConnectionComparisonRankTickBoundary(t *testing.T) {
	stages := []engine.Stage{
		{StartRPS: 0, TargetRPS: 7, Duration: 123 * time.Nanosecond},
		{StartRPS: 7, TargetRPS: 7, Duration: 20 * time.Second},
	}
	const excluded = 133 * time.Nanosecond
	const upper = 19857142999 * time.Nanosecond
	const last = 19857142980 * time.Nanosecond
	const floor = 19571428591 * time.Nanosecond // latest = 123ns + floor(2s/7)
	if !connectionRankFeasible(stages, 139, excluded, upper, last, floor, .99) {
		t.Fatal("inclusive second measured tick rejected")
	}
	if connectionRankFeasible(stages, 139, excluded, upper, last, floor+time.Nanosecond, .99) {
		t.Fatal("one ns before second tick was accepted")
	}
	if !connectionRankFeasible(stages, 139, excluded, time.Duration(1<<63-1), last, 0, .99) {
		t.Fatal("max duration overflowed")
	}
}

// Ground: contract — exact scheduling is not available on non-Linux hosts or
// with one Go scheduler thread, even if a saved report claims otherwise.
func TestConnectionComparisonUnsupportedPlatform(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		value     any
	}{
		{"darwin", "os", "darwin"}, {"windows", "os", "windows"}, {"one_thread", "gomaxprocs", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var pairs [][]string
			for i := 1; i <= 3; i++ {
				pairs = append(pairs, connectionFixturePair(t, i, 100*time.Millisecond, func(r map[string]any) { connectionFixtureObject(r, "passport")[tc.key] = tc.value }))
			}
			connectionFixtureRead(t, connectionFixtureRun(t, pairs...), 2, "unknown")
		})
	}
}
