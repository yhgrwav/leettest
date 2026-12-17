# Which load-testing problems does it fix?

[← Back to docs](README.md)

> Translated from [docs/ru/pitfalls.md](../ru/pitfalls.md) at 0941507, 2026-12-01. If they
> differ, the Russian one is right.

Known measurement errors in load testing and what LeetTest does about them. Which tools suffer from
which is in the [comparison](why.md#comparison-with-ghz-k6-and-jmeter).

| Problem | Status |
|---|---|
| Coordinated omission: service stalls vanish from the report | done |
| One method per run: a mixed load can't be expressed | done |
| Closed model lowers the load exactly when the service degrades | done |
| A timeout is recorded as a number and hides the tail | done |
| A sub-millisecond connection refusal "improves" latency | done |
| Percentiles get averaged and lose meaning | done |
| Metrics slow down the generator itself | done |
| `.proto` files and codegen required | done |
| A config typo gives an empty green run | done |
| Cold start skews percentiles | done |
| The generator dies before the target on hanging requests | done |
| The generator hits its own limit and the report blames the service | done |
| Target rate limits counted as service errors | done |
| Calls can't be chained on data | done ([extract reply values](reference.md#extract-a-value-from-an-earlier-reply)) |
| No idea what is happening during the run | done |

## Coordinated omission

A service stall disappears from the report. Example: 1000 RPS, a request every millisecond. The
service hangs for a second, during which 1000 requests should have gone out.

If latency is counted from the actual send, they all go out after the service recovers, take 5 ms
each, and the report shows `p99 = 5ms`. The one-second stall is invisible. A measurement on the stand
is in the [comparison with ghz](compare-ghz.md).

LeetTest counts latency from the planned moment. A request planned for `t=0` left at `t=1000ms`, the
reply came at `t=1005ms` — latency `1005ms`.

## One method per run

Production calls many methods at once. A service that alone holds 800 RPS of reads and 50 RPS of
writes may fall over on their sum: a shared connection pool, locks, cache. Separate runs will not
show it. In LeetTest it is one run with a list of methods, each at its own RPS.

## Closed model

In the "N users, each waits for a reply before the next request" scheme, the load drops by itself
when the service slows down. It answers "how many users can the service handle", not "what happens
at this RPS".

LeetTest uses an open model: requests go out on schedule without waiting for earlier ones.

## Timeouts and connection failures

A request cut off by a two-second timeout tells you one thing: it took **longer** than two seconds.
Recording exactly two understates the tail, dropping it pretends it never happened. So the report
prints a lower bound, `p99 >2.0s`. To see the tail, raise the timeout.

A refused connection comes back in a fraction of a millisecond. Counted as a measurement, it would
pull latency down: the service is down and the report shows a speed-up. Such requests count as
failures and stay out of the percentiles.

## Percentiles and metrics

The average of two p99s is not a p99. The summary across methods is computed from merged histograms.

Recording metrics costs time too: a mutex around a shared latency array becomes a bottleneck at high
RPS. LeetTest writes into HDR histograms: a write costs about 7 ns,
with eight writing goroutines on one core — 10–11 ns, without allocations (benchmarks
`BenchmarkLatenciesRecord` and `BenchmarkLatenciesRecordParallel` in `pkg/metrics`; run on
Linux in Docker — [measurements](../measurements.md)).

## Preparation and typos

No `.proto` or codegen; methods come from the service via reflection.

The config is checked strictly. `rsp: 800` instead of `rps: 800` is an error that says where, not a
quiet run with no load and a green report. A zero `rps` is an error too.

## Warm-up

The first seconds are always slower: empty caches, new connections, JIT. `warmup` keeps them out of
the percentiles.

## Generator death

The open model has a flip side: if the service stalls, hanging requests pile up, and the generator
may die before the service. A cap on concurrent requests is needed. But silently lowering the load is
not allowed, or "1000 RPS" quietly becomes "whatever we managed". So the cap is checked before the
start: it holds, with a margin, everything a hung service piles up until the timeout. A run against a
hung service lasts to the end, and the report says: `at 100 rps, 150 of 150 calls (100.0%) got no
answer within 300ms, and the target answered nothing at all`. If the cap still runs out, the
generator is to blame: the run stops and is marked invalid.

## The generator hits its own limit

If the machine cannot keep up with the requested RPS, requests go out late and latency grows, and
the service looks guilty. LeetTest measures the generator's lag separately. If it decided the p99
tail, the run is invalid (`generator_late`, code 2), and the report names the methods, what the
generator hit (GOMAXPROCS, the CPU quota, the CPU itself or the schedule) and what to change. A run
is also invalid when the generator did not send 1% or more of a method's requests. During the run a
stderr line warns about the lag. More in the [reference](reference.md#where-to-run).

## Errors by category

`RESOURCE_EXHAUSTED` from a rate limiter is not the same as a timeout or a crash, and "errors: 12%"
explains nothing. The report splits calls by category, method and second: `overload` apart from
`timed_out` and `failure`, see [categories](report.md#reading-the-report).

## Visibility

During a run you see the RPS, requests in flight, the error share and the percentiles. A bad run can
be stopped in the second minute instead of waiting for the tenth.
