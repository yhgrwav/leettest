# Measurements

These are the runs cited in the documentation, including what was measured, the
commands and the results. Run the commands from the repository root with Docker
and Go. The output for each run is in `test/measure/numbers/`.

Machine: AMD Ryzen 9 5900X (12 cores, 24 logical CPUs), Windows 11 Pro, Docker
Desktop 29.8.0 (Linux containers in WSL2, with 24 CPUs and 16 GB in the Docker
VM), Go 1.27.1. The runs below are from November 30, 2026.

## Requests per second on one core

Source for the first row in the throughput and consistency table in [why.md](ru/why.md).

```
go run ./test/compare-perf -rows 1 -runs 3 -duration 20s
```

Each tool ran in its own one-core container (`--cpus=1`, `GOMAXPROCS=1`). The
reference server ran in another container with four cores and answered immediately.
The server counts incoming calls independently of the tool reports. A rate
counts as sustained when at least two of three runs meet both thresholds after
excluding the first two seconds and the last second. At least 99.9% of scheduled
calls must reach the server, and no second may fall below 99% of the target
rate. After stepping through the rates, the fastest tool repeats the ladder
with four cores starting at its highest sustained rate.

| Tool | Sustained | Not sustained |
|---|---|---|
| ghz v0.121.0 (`--async`) | 9 300 | 11 650 |
| k6 v2.3.0 (100 virtual users) | 4 750 | 5 950 |
| LeetTest (one connection) | 35 550 | 44 400 |

Control run. With four cores, LeetTest sustained 86 750 requests per second and
failed to sustain 108 400. The reference server was not the limiting factor in
the first row.

Output is in [rps-1core-2026-11-30.txt](../test/measure/numbers/rps-1core-2026-11-30.txt).
Running all three rows takes up to three hours.

## Throughput by generator core count

Source for the generator core count and RPS table in [limitations.md](ru/limitations.md).

```
sh test/measure/numbers/multicore-ladder.sh
```

The rate ladder increases by ×1.25 on 8 and 12 generator cores (results for
1 and 4 cores are from the measurement above). The compare-perf setup uses
immediate replies, 4 connections, a 1 s timeout, cap = ⌈rps×(timeout+0.1)⌉+2,
20 s and 3 repetitions. The measurement window excludes the first 2 s and the
last full second. The server has 8 cores, with a 12-core control run.
A rate counts as sustained when ≥2/3 runs are `complete` and ≥99.9% of scheduled
calls reach the server in the window. Per-second consistency (no second <99%)
is written to the raw file. It is not part of the verdict because it fluctuates
when the server is saturated and can invert the table (8 > 12).

| Cores | Sustained | Not sustained |
|---|---|---|
| 8 | 86 750 | 108 400 |
| 12 | 108 400 | 135 550 |

Control run, 12 generator cores at 86 750. The 8-core server gives 2/3
`complete`, and the 12-core server gives 3/3. At 108 400 the 8-core server
receives every call (3/3 `complete`, 0 failed), eliminating the bottleneck
of the 4-core server. At 135 550 with 12 cores each on the generator and server,
the generator is CPU-bound (~97% of its quota) and throughput drops.

Output is in [multicore-ladder-stand8-2026-11-30.txt](../test/measure/numbers/multicore-ladder-stand8-2026-11-30.txt).
Raw evidence and diagnostics are in `multicore-2026-11-30.txt` (200k rate),
`multicore-2026-11-30-rate150k.txt`, `multicore-diag-D/D2/D3/F/G-2026-11-30.txt`
and `multicore-ladder-2026-11-30.txt` (4-core server). The ladder takes roughly
12 minutes.

## Docker Desktop port forwarding

Source for the observation that port forwarding adds latency in
[limitations.md](ru/limitations.md), [guide/first-run.md](ru/guide/first-run.md)
and [reference.md](ru/reference.md).

```
sh test/measure/numbers/port-forward.sh
```

One server (4 cores, immediate replies), and one generator running the Linux
LeetTest binary in a container with four cores and one connection. The rate is
1000 requests per second for 20 seconds after a 5-second warm-up, with three
repetitions alternating the order of the paths. Both paths go to the same
server, either via its IP on the Docker network or via the published port through
the Docker Desktop proxy. Four cores are needed because the generator itself
dominates p99 on one core and makes the run invalid.

| Path | p99 across three runs | Outcome |
|---|---|---|
| Docker network | 0.626 / 0.627 / 0.628 ms | `complete` |
| Port forwarding | 1.751 / 1.766 / 1.812 ms | `complete` |

The previous 38 ms versus 2 ms did not reproduce on this machine, so the
documentation omits those numbers. Output is in
[port-forward-2026-11-30.txt](../test/measure/numbers/port-forward-2026-11-30.txt).

## HDR histogram recording cost

Source for the figure in [pitfalls.md](ru/pitfalls.md).

```
sh test/measure/numbers/record-bench.sh
```

The Linux binary ran `pkg/metrics` benchmarks in a one-core container
(`--cpus 1`, `GOMAXPROCS=1)), for 2 seconds per benchmark and three repetitions.

| Benchmark | ns/op across three repetitions | Allocations |
|---|---|---|
| `BenchmarkLatenciesRecord` — one writer | 7.36 / 7.37 / 7.42 | 0 |
| `BenchmarkLatenciesRecordParallel` — eight writers on one core | 10.80 / 10.95 / 10.27 | 0 |

Output is in [record-bench-2026-11-30.txt](../test/measure/numbers/record-bench-2026-11-30.txt).

## Histogram bucket error

Source for the 0.1% bound in [reference.md](ru/reference.md) and [report.md](ru/report.md).

```
go test -count=1 -run TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent -v ./pkg/metrics
```

The guard test in `pkg/metrics/bound_test.go` takes one measurement at each
edge of the run histogram (3 significant figures, from 1 ns to an hour) and
reads p99 from both Snapshot and Buffer. The printed value is at most 1/1024
above the true value, and the lower bound for `pass` is at most 1/1024 below it.
1/1024 = 0.0977%, which is below the stated 0.1%. The worst case is a value at
the bottom of a bucket.

Across 67 edges and both read paths, the worst observed printed value was
0.0977% high and the lower bound was 0.0976% low. Changing
`significantFigures` from 3 to 2 in `pkg/metrics/latencies.go` caused 194 failures
and a worst error of 0.7812% (1/128). Restoring the original setting made the
test pass again.

Output is in [bucket-error-2026-11-30.txt](../test/measure/numbers/bucket-error-2026-11-30.txt).
