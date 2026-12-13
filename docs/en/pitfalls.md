# Which load-testing problems does it fix?

[← Back to docs](README.md)

> Translated from [docs/ru/pitfalls.md](../ru/pitfalls.md) at 0941507, 2026-12-01. If they
> differ, the Russian one is right.

A list of known measurement errors and inconveniences of load testing, and what LeetTest does
about each. Which tool has which behavior is given with sources in the
[comparison](why.md#comparison-with-ghz-k6-and-jmeter); tools are not named here.

Statuses: `done` — works now; `planned` — the decision is made, the code is ahead.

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

An error in which a service stall disappears from the report. The target is 1000 RPS, a request every millisecond. The
service hangs for a second. During that second 1000 requests should have gone out.

If latency is counted from the moment of actual sending, they all go out after the service
recovers, take 5 ms each, and the report shows `p99 = 5ms`. The one-second stall is not visible
in the report (a worked example, not a measurement; the measurement on a stand is in the
[comparison with ghz](compare-ghz.md)).

We give each request its scheduled time when it is scheduled and count latency from it. A request
scheduled for `t=0` left at `t=1000ms`, the reply came at `t=1005ms` — latency `1005ms`. This is
part of the LeetTest core.

## One method per run

Production isn't one method. A service that separately holds 800 RPS of reads and 50 RPS of
writes can fall over on their sum — shared connection pool, locks, cache contention. Separate runs
will never show it. We take a list of methods with their own RPS — one run, one report.

## Closed model

"N virtual users, each waits for a reply before the next request" feels natural but has a built-in
property: when the service slows down, users wait longer and the actual load drops by itself. The
model suits the question "how many users can the service serve" but not "what happens at a given
request rate".

We use an open model: the target RPS is a schedule, requests go out on the clock whether or not
the previous ones came back.

## Timeouts and connection failures

A request cut off by a two-second timeout told us one thing: it took **more** than two seconds.
Recording exactly two understates the tail; dropping it pretends it never happened. We don't
substitute a number: if cut-off requests could occupy a percentile's place, the report prints a
lower bound, `p99 >2.0s`. To see the tail, raise the timeout.

A refused connection comes back in a fraction of a millisecond. Recorded as a measurement, it
would drag latency down — the service is down while the report shows a speed-up. Such requests
count as failures but stay out of the percentiles.

## Percentiles and metrics

The average of two p99s is not a p99 — they must not be averaged. Only distributions can be added,
so the summary across methods is computed from merged histograms, not from ready-made
percentiles.

Separately — the cost of recording metrics. A mutex around a shared latency slice makes the
generator its own bottleneck at high RPS. We write into HDR histograms: a write costs about 7 ns,
with eight writing goroutines on one core — 10–11 ns, without allocations (benchmarks
`BenchmarkLatenciesRecord` and `BenchmarkLatenciesRecordParallel` in `pkg/metrics`; run on
Linux in Docker — [measurements](../measurements.md)).

## Preparation and typos

No `.proto` or codegen: method descriptions come from the service through reflection.

The config is read in strict mode. `rsp: 800` instead of `rps: 800` is an error that says where,
not a quiet run with zero load and a green report. A zero `rps` is also an error: an empty
successful run looks like success although it checked nothing.

## Warm-up

The first seconds of a run are always slow: empty caches, connections being set up, JIT warming.
They skew the percentiles of the whole run, so `warmup` keeps them out of the percentiles.

## Generator death

The flip side of the open model: if the target stalls, hanging requests pile up and the generator
dies before the service under test. The cure is an explicit cap on concurrent requests. Silently
lowering the load at the cap is not allowed: a "1000 RPS" run that quietly became "whatever we
managed" hides that the load was not the requested one. So the cap is checked before the start: it holds everything
a stalled service can keep until the timeout, with a margin. A stalled service lasts to the end of
the run, and the report states what was measured: `at 100 rps, 150 of 150 calls (100.0%) got no
answer within 300ms, and the target answered nothing at all`. If the cap still runs out, the
generator held the slots, not the service: the run stops with a report and is marked invalid.

## The generator hits its own limit

If the machine can't keep up with the requested RPS, requests go out late, latency grows — and the
report blames the service when the generator is at fault. We already measure the generator's lag
separately from the service's response time and turn it into a verdict: a run in
which the generator's lag decided the p99 tail is declared invalid (`generator_late`, exit code 2),
and the report names the methods and what to change. The report names the limit
the generator hit (GOMAXPROCS, the CPU quota, the CPU itself or the schedule), or says it cannot
name one; the run is invalid also when the generator never sent 1% or more of a method's calls, even
if the tail's cause names the connection. While the run is going, one line on stderr
warns that the generator is behind its schedule. Details are in the
[reference](reference.md#where-to-run).

## Errors by category

A `RESOURCE_EXHAUSTED` from the target's rate limiter is not the same as a timeout or a service
crash. Lumping them into "errors: 12%" loses the meaning. The report splits calls by category, per method
and per second: an "overloaded" refusal (`overload`) apart from a timeout (`timed_out`) and from a
target failure (`failure`) — [categories](report.md#reading-the-report).

## Visibility

A run should not be a ten-minute black box. While it runs you see the current RPS, requests in
flight, the error share and the percentiles — enough to abort an obviously pointless run in the
second minute rather than the tenth.
