# LeetTest, ghz, k6 and JMeter: comparison

[← Back to docs](README.md)

> Translated from [docs/ru/why.md](../ru/why.md) at a5d9a47, 2026-12-01. If they differ, the
> Russian one is right.

LeetTest is a tool for gRPC. The main question it answers: at what load does the service stop
coping. This page compares it with ghz, k6 and JMeter point by point; each point has a source. The
project's priorities: measurement correctness first, then usability, then speed.

## Comparison with ghz, k6 and JMeter

🟢 has it · 🔴 does not · 🟡 partly or with extra work (the word in the cell says which). Numbers in
square brackets are [sources](#sources) at the bottom of the page. JMeter is version 5.6.3 with a
gRPC plugin: JMeter itself does not do gRPC [20][21].

**What you can run**

| What we check | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| gRPC without a plugin | 🟢 [1] | 🟢 [13] | 🟡 plugin [20][21] | 🟢 |
| A method without `.proto`, via server reflection | 🟢 [3] | 🟢 [14] | 🔴 needs `.proto` [21] | 🟢 |
| A service without reflection: schema from `.proto` or protoset | 🟢 [3] | 🟢 [15] | 🟢 [21] | 🟢 |
| Several methods, each at its own RPS, in one run | 🔴 one method [1] | 🟡 scenarios in a script [10] | 🟡 thread groups [22] | 🟢 |
| Load described without code of your own | 🟢 flags, JSON, TOML [2] | 🔴 JavaScript [10] | 🟢 `.jmx` plan [28] | 🟢 YAML |
| Ramp-up to a target RPS, then steady load | 🟢 [7] | 🟢 [16] | 🟡 experimental [23] | 🟢 |
| Thresholds and an exit code for CI | 🔴 [8] | 🟢 [17] | 🔴 [20][26] | 🟢 |
| A response field goes into the next request | 🔴 [9] | 🟡 script [18] | 🟢 post-processors [27] | 🔴 [roadmap](roadmap.md#later) |
| Finding the load at which the target breaks | 🔴 [8] | 🟡 script [19] | 🔴 [20] | 🟢 steps |

**How it measures**

| What we check | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| Load does not drop when the target slows down (open model) | 🟡 `--async`, not the default [4] | 🟡 its own executor, not the default [11] | 🟡 experimental, not the default [23] | 🟢 the open model only |
| The generator's own lag is counted in latency | 🔴 no: from the send [5] | 🔴 no: from the send, unsent ones in `dropped_iterations` [12][13] | 🔴 no: from the send [24] | 🟢 |
| Failed and timed-out calls are in the percentiles | 🟡 `--count-errors`, not the default [6] | 🟢 [13] | 🟢 [25] | 🟢 failed ones in their own per-category percentiles, timed-out ones as a lower bound |

**How much it holds and how evenly**

| What we measure | ghz | k6 | LeetTest |
|---|---|---|---|
| Requests a second one core holds; the target answers at once (more is better) | 9,300 | 4,750 | 35,550 |
| Evenness of the schedule at 1000 requests a second: the gap between neighbouring requests at the target, median / p99 / p99.9 / maximum; the ideal is 1 ms (median: closer to 1 ms is better; p99 / p99.9 / maximum: less is better) ² | 1.1 / 1.75 / 3.5 / 9.3 ms | 0.59 / 1.8 / 2.05 / 14.7 ms | 1.5 / 1.68 / 1.88 / 3.1 ms |
| What the tool adds to latency; the target answers in 20 ms, 500 requests a second; p50 / p99 (less is better) | 0.33 / 0.31 ms | 0.33 / 0.49 ms | 0.98 / 1.3 ms ¹ |

These three rows measure different things and there is no overall score. Throughput per core is
higher for LeetTest; the median gap is closer to 1 ms for ghz, while p99 and the tail of the gap
are better for LeetTest; the latency the tool adds is lower for ghz and k6. JMeter was not
measured. ¹ LeetTest counts latency from the moment the call was due, ghz and k6 from the send
(the row "The generator's own lag is counted in latency" above); with `GOMAXPROCS=1` LeetTest
started calls late in this run (p99 about 1.1 ms, single calls up to 2.5 ms), and that lateness
lands in its number only. The source of this estimate is the `compare-perf` run described below;
there is no separate output for it in the repository. ² In the run the tools sent 999–1001 requests in every steady second, so the average gap is 1 ms;
a median away from 1 ms means the requests come unevenly, not at another rate.

How it was measured. Each tool runs in its own Docker container with one core (`--cpus=1`,
`GOMAXPROCS=1`), the reference stand in another with four. The numbers are counted by the stand
from when the calls arrived, not taken from the tools' reports; in the third row it is the tool's
own p50 and p99 minus the time the stand held the answer at the same percentile. ghz v0.121.0 with
`--async`; k6 v2.3.0 with a constant arrival rate and 100 pre-allocated virtual users (it opens a
connection for each); LeetTest with one connection. Three runs of 20 seconds, the second and third
rows show the median. A rate in the first row holds when, leaving out the first two seconds and the
last one, at least 99.9% of the planned calls reach the stand and no second falls under 99% of the
rate; a point counts when at least two of the three runs held it. LeetTest with four cores held
86,750 requests a second, but not 108,400, so the stand was not the limit in the first row. One machine: 24 logical
cores, Linux in WSL2 under Docker Desktop. First row measured
30 November 2026 — [run](../../test/measure/numbers/rps-1core-2026-11-30.txt), second and third —
12–13 October 2026.

To reproduce (needs Docker and Go; run it from the repository root):

```
go run ./test/compare-perf -runs 3 -duration 20s
```

At the end it prints the tables and saves them to `test/compare-perf/out/summary.md`; a full run
takes up to three hours. `-plan` prints every setting and command without running anything.

In the table only LeetTest has 🟢 on: the open model as the only model, counting the generator's
lag, and breakpoint search. Where LeetTest has 🔴 is call chaining (a response field goes into the
next request): k6 and JMeter have it, LeetTest does not yet; the order is in the
[roadmap](roadmap.md). Ramp-up to a target RPS (`load.ramp`), CI thresholds (`pass`) and running
without reflection (`.proto`, protoset) are in LeetTest.

## Several methods in one run

Load is described as several methods at once, each with its own rate and duration, all in one run
and one report. ghz runs one method per run [1]; k6 and JMeter describe several methods with
scenarios or thread groups [10][22].

## Latency counted from the schedule

Latency is counted from the moment the request was scheduled for, not from the moment it could be
sent, and includes time queued on the generator side. Example: the target hangs for one second, a
request is due at the start of the pause and is answered after 1005 ms. Counting from the schedule
gives `1005ms`; counting from the send (ghz, k6, JMeter [5][13][24]) gives a smaller number for a
request that waited in the generator's queue. The experiment on a stand is on the
[LeetTest and ghz](compare-ghz.md) page.

Load is applied on a schedule: the requested RPS does not depend on whether the service keeps up.

A request cut off by the timeout is not replaced with a number. All we know is that it took
longer than the timeout, and if such requests could occupy a percentile's place, the report
prints a lower bound instead of a number: `p99 >2.0s`.

## No preparation

A service address and a method name are enough to start. The tool gets the method description
from the service itself through gRPC server reflection: no `.proto` files, no codegen, no build
steps. The request body is written in the config as plain YAML and built from the service's schema
before the start.

## Declarative description

Load is defined by a config file, not a program. The file lives next to the service code, goes
through code review. There is no script program, so no bugs of one; mistakes in the file itself
(wrong limits, wrong method) remain possible.

## Error messages and run progress

Error messages name the place and the reason. An unknown config key or a zero rate is an error,
not silently accepted: a run that sent no requests does not look successful. The run's state is
visible live: current rate, requests in flight, error share, percentiles.

## Sources

Versions: ghz v0.121.0 (latest release), k6 v2.3.0, JMeter 5.6.3 with the jmeter-grpc-request
plugin v2.0.2. Checked 2026-10-12. Source code is cited at the version's tag, k6 documentation at
commit [`b5fdef3`](https://github.com/grafana/k6-docs/tree/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x).

**ghz**

1. One method per run: `--call` takes a single name, the run is `runner.Run(cfg.Call, …)` —
   [`cmd/ghz/main.go` L40](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L40),
   [L334](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334).
2. Load is set by flags or a JSON/TOML file —
   [`cmd/ghz/main.go` L28](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28).
3. The method description comes from `.proto`, protoset, or, without them, reflection —
   [`runner/requester.go` L79–L113](https://github.com/bojand/ghz/blob/v0.121.0/runner/requester.go#L79-L113).
4. The synchronous worker waits for the call; with `--async` it starts a goroutine per call —
   [`runner/worker.go` L47–L70](https://github.com/bojand/ghz/blob/v0.121.0/runner/worker.go#L47-L70);
   the flag — [`cmd/ghz/main.go` L78](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L78).
5. A call's duration is `EndTime − BeginTime` from gRPC stats events —
   [`runner/stats_handler.go` L44](https://github.com/bojand/ghz/blob/v0.121.0/runner/stats_handler.go#L44).
6. Only calls without an error go into the percentiles and the histogram unless `--count-errors`
   is set —
   [`runner/reporter.go` L259–L264](https://github.com/bojand/ghz/blob/v0.121.0/runner/reporter.go#L259-L264),
   [`cmd/ghz/main.go` L218](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L218).
   The maintainer's answer: "the stats are only based on successful / OK responses" —
   [issue 248](https://github.com/bojand/ghz/issues/248).
7. `--rps` and the `--load-schedule` profiles const/step/line —
   [`cmd/ghz/main.go` L82–L109](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L82-L109).
8. A non-zero exit code only when the run could not start or the report could not be written;
   there are no threshold flags. The full flag list —
   [`cmd/ghz/main.go` L28–L279](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28-L279),
   the exit — [L334–L342](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334-L342), [L385–L392](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L385-L392).
9. The call template data (`CallData`) has no field for a previous call's response —
   [`runner/calldata.go` L32–L46](https://github.com/bojand/ghz/blob/v0.121.0/runner/calldata.go#L32-L46).

**k6**

10. Several scenarios in one script, each with its own executor and its own JavaScript function
    (`exec`) —
    [Scenarios](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L13-L18),
    [options table, `exec`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L90).
11. The open model exists only in the arrival-rate executors; `vus` with `duration` is the
    constant-vus executor, the closed model —
    [Open and closed models](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/open-vs-closed.md#L9-L13),
    [Options, `duration`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/k6-options/reference.md#L329).
12. With no free VU an iteration is dropped and counted in `dropped_iterations` —
    [Dropped iterations](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/dropped-iterations.md#L10-L25).
13. `grpc_req_duration` is written on every call's End event as `EndTime − BeginTime`, the status
    as a tag —
    [`internal/lib/netext/grpcext/conn.go` L282–L295](https://github.com/grafana/k6/blob/v2.3.0/internal/lib/netext/grpcext/conn.go#L282-L295).
14. `reflect: true` in the `connect` params —
    [Client.connect](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-connect-connect-address-params.md#L26).
15. `Client.load` reads `.proto` files —
    [Client.load](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-load.md#L11-L18).
16. The `ramping-arrival-rate` executor changes the rate by stages —
    [Ramping arrival rate](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/executors/ramping-arrival-rate.md#L8-L16).
17. A failed threshold gives a non-zero exit code, 99 —
    [Thresholds](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/thresholds.md#L70-L80),
    [`errext/exitcodes/codes.go` L18](https://github.com/grafana/k6/blob/v2.3.0/errext/exitcodes/codes.go#L18).
18. `Client.invoke` returns the response object to the script —
    [Client.invoke](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-invoke.md#L24-L28).
19. A breakpoint test is `ramping-arrival-rate` plus a threshold with `abortOnFail` —
    [Breakpoint testing](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L66-L75),
    [L102–L106](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L102-L106).

**JMeter**

20. The JMeter 5.6.3 component reference has no gRPC sampler (the word gRPC does not occur in it),
    no percentile thresholds and no breakpoint search —
    [`xdocs/usermanual/component_reference.xml`](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml).
21. The jmeter-grpc-request plugin v2.0.2, a continuation of the archived zalopay-oss one; JMeter
    Plugins Manager installs it: unary calls only, the input is a folder of `.proto` files —
    [README L19, L28](https://github.com/bakthava/jmeter-grpc-request/blob/v2.0.2/README.md#L19),
    [Plugins Manager](https://github.com/undera/jmeter-plugins/blob/cdaa5ac7d27f081787f57d69133e8c34b14b133f/site/dat/repo/various.json#L1752-L1826).
22. One plan can hold several thread groups; the Constant Throughput Timer and the Open Model
    Thread Group each set a rate per group —
    [`component_reference.xml` L5153](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5153),
    [L5228](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5228),
    [L6517–L6521](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6517-L6521).
23. The Open Model Thread Group "is experimental"; the schedule `rate(…) random_arrivals(…)
    rate(…)` changes the rate linearly; the ordinary Thread Group is a pool of threads with an
    iteration count —
    [`component_reference.xml` L6519–L6526](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6519-L6526),
    [L6619–L6621](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6619-L6621).
24. Elapsed time is measured "from just before sending the request to just after the last
    response has been received" —
    [`xdocs/usermanual/glossary.xml` L34–L35](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/glossary.xml#L34-L35).
25. In the Aggregate Report and in the HTML report every call's time is counted, failed calls
    too —
    [`SamplingStatCalculator.java` L185](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/visualizers/SamplingStatCalculator.java#L185),
    [`StatisticsSummaryConsumer.java` L79–L88](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/report/processor/StatisticsSummaryConsumer.java#L79-L88).
26. In the launcher `System.exit(1)` happens only on a startup error, plus a property that is off
    by default for failing to stop threads; the Duration Assertion marks a single response as
    failed, not the run —
    [`JMeter.java` L519](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/JMeter.java#L519),
    [`get-started.xml` L476–L478](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L476-L478),
    [`component_reference.xml` L4695–L4698](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L4695-L4698).
27. The JSON Extractor and Regular Expression Extractor post-processors take values from a
    sampler's response and store them in a variable —
    [`component_reference.xml` L6334](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6334),
    [L5797](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5797).
28. The plan lives in a `.jmx` file and runs with `jmeter -n -t plan.jmx` —
    [`xdocs/usermanual/get-started.xml` L474](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L474).

