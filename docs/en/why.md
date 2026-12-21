# LeetTest, ghz, k6 and JMeter: comparison

[← Back to docs](README.md)

> Translated from [docs/ru/why.md](../ru/why.md) at d147225, 2026-12-20. If they differ, the
> Russian one is right.

LeetTest is a tool for gRPC. The main question it answers: at what load does the service stop
coping. This page compares it with ghz, k6 and JMeter point by point; each point has a source.
The project's priorities: first the correctness of the measurements, then convenience, then
speed.

## Comparison with ghz, k6 and JMeter

🟢 yes · 🔴 no · 🟡 partly or with extra work (the word in the cell says which). Numbers in square
brackets are the [sources](#sources) at the bottom of the page. JMeter is version 5.6.3 with a gRPC
plugin: JMeter itself does not speak gRPC [20][21].

**What can be run**

| What we check | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| gRPC without a plugin | 🟢 [1] | 🟢 [13] | 🟡 plugin [20][21] | 🟢 |
| A method without `.proto`, via server reflection | 🟢 [3] | 🟢 [14] | 🔴 needs `.proto` [21] | 🟢 |
| A service without reflection: schema from `.proto` or a protoset | 🟢 [3] | 🟢 [15] | 🟢 [21] | 🟢 |
| Several methods, each at its own RPS, in one run | 🔴 one method [1] | 🟡 scenarios in a script [10] | 🟡 thread groups [22] | 🟢 |
| The load is described without writing code | 🟢 flags, JSON, TOML [2] | 🔴 JavaScript [10] | 🟢 `.jmx` plan [28] | 🟢 YAML |
| Ramp up to the target RPS, then a flat load | 🟢 [7] | 🟢 [16] | 🟡 experimental [23] | 🟢 |
| Limits and an exit code for CI | 🔴 [8] | 🟢 [17] | 🔴 [20][26] | 🟢 |
| A response field goes into the next request | 🔴 [9] | 🟡 script [18] | 🟢 post-processors [27] | 🟢 [scenarios](chaining.md) |
| Search for the load at which the target breaks | 🔴 [8] | 🟡 script [19] | 🔴 [20] | 🟢 steps |

**How it is measured**

| What we check | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| The load does not drop when the target slows down (open model) | 🟡 `--async`, not by default [4] | 🟡 own executor, not by default [11] | 🟡 experimental, not by default [23] | 🟢 open model only |
| The generator's own delay gets into the latency | 🔴 no: counted from sending [5] | 🔴 no: counted from sending; unsent ones go to `dropped_iterations` [12][13] | 🔴 no: counted from sending [24] | 🟢 |
| Failed and timed-out calls go into the percentiles | 🟡 `--count-errors`, not by default [6] | 🟢 [13] | 🟢 [25] | 🟢 failed ones — in their own percentiles by category, cut-off ones — as a lower bound |

**How much it holds and how even it is**

| What we measure | ghz | k6 | LeetTest |
|---|---|---|---|
| Requests per second one core holds; the target answers at once (more is better) | 9 300 | 4 750 | 35 550 |
| Evenness of the schedule at 1000 requests per second: the gap between neighbouring requests at the target, median / p99 / p99.9 / maximum; the ideal is 1 ms (median: closer to 1 ms is better; p99 / p99.9 / maximum: less is better) ² | 1.1 / 1.75 / 3.5 / 9.3 ms | 0.59 / 1.8 / 2.05 / 14.7 ms | 1.5 / 1.68 / 1.88 / 3.1 ms |
| How much the tool adds to the latency; the target answers in 20 ms, 500 requests per second; p50 / p99 (less is better) | 0.33 / 0.31 ms | 0.33 / 0.49 ms | 0.98 / 1.3 ms ¹ |

These three rows measure different things, there is no overall score. Throughput per core is higher
for LeetTest; the median gap is closer to 1 ms for ghz, while the p99 and the tail of the gap are
better for LeetTest; the addition to latency is smaller for ghz and k6. JMeter was not measured. ¹
LeetTest counts latency from the moment the call was scheduled for, ghz and k6 from sending (the row
"The generator's own delay gets into the latency" above); with `GOMAXPROCS=1` LeetTest in this run
started calls later than their due time (p99 about 1.1 ms, some up to 2.5 ms), and that delay gets
into its number only. The source of this estimate is the `compare-perf` run described below; the
repository has no separate write-up for it. ² In the run the tools sent 999–1001 requests in every
steady second, so the average gap is 1 ms; a median that is not 1 ms means the requests come
unevenly, not that the speed is different.

How it was measured. Each tool runs in its own Docker container with one core (`--cpus=1`,
`GOMAXPROCS=1`); the reference stand runs in another one, with four. The numbers are counted by the
stand from when calls reached it, not from the tools' reports; in the third row it is the tool's own
p50 and p99 minus the time the stand held the response, at the same percentile. ghz v0.121.0 with
`--async`; k6 v2.3.0 with a constant arrival rate and 100 pre-allocated virtual users (it opens a
connection for each); LeetTest with one connection. Three runs of 20 seconds each; in the second and
third rows the median. The speed in the first row is held if, leaving out the first two seconds and
the last one, at least 99.9% of the scheduled calls reached the stand and no second fell below 99%
of the speed; a point counts when at least two of the three runs held it. LeetTest with four cores
held 86 750 requests per second, and 108 400 it did not, so in the first row the stand was not the
limit. One machine: 24 logical cores, Linux in WSL2 under Docker Desktop. The first row was recorded
on 30 November 2026 — [the run](../../test/measure/numbers/rps-1core-2026-11-30.txt); the second and
third rows on 12–13 October 2026.

To repeat it (you need Docker and Go; run the command from the repository root):

```
go run ./test/compare-perf -runs 3 -duration 20s
```

At the end the command prints the tables and saves them to `test/compare-perf/out/summary.md`; a full
run takes up to three hours. `-plan` prints all settings and commands without running anything.

In the table 🟢 is only for LeetTest: the open model as the only one, counting the generator's
delay, the breaking-point search. Ramping up to the target RPS (`load.ramp`), thresholds for CI
(`pass`) and work without reflection (`.proto`, protoset) are also in LeetTest.

## Several methods in one run

The load is described as several methods at once: each has its own intensity and its own duration,
all in one run and one report. ghz runs one method per run [1]; k6 and JMeter describe several
methods with scenarios or thread groups [10][22].

## Counting latency from the schedule

Latency is counted from the moment the request was scheduled for, not from the moment it could be
sent, and includes the time in the queue on the generator's side. Example: the target froze for a
second, the scheduled request went out at the start of the pause and the answer came back in 1005 ms.
Counting from the schedule gives `1005ms`; counting from sending (ghz, k6, JMeter [5][13][24]) gives a
smaller number for a request that waited in a queue at the generator. The experiment on the stand is
on the [LeetTest and ghz](compare-ghz.md) page.

The load is fed on a schedule: the set RPS does not depend on whether the service manages to answer.

A request cut off by a timeout is not replaced by a number. We know one thing about it: it lasted
longer than the timeout. If such requests could take the place of a percentile, the report prints not
a number but a lower bound: `p99 >2.0s`.

## Working without preparation

To run it you only need the service's address and the method name. The tool gets the method's
description from the service itself via gRPC server reflection: no `.proto` files, no code
generation, no build steps. The request body is written in the config as plain YAML and is built
against the service's schema before the start.

## Declarative description

The load is set by a configuration file, not by a program. The file is kept together with the
service's code and goes through code review. There is no scenario program, so there are no bugs in
one; mistakes in the file itself (wrong limits, the wrong method) are still possible.

## Error messages and the course of a run

Error messages name the place and the cause. An unknown key in the configuration and a zero
intensity are treated as errors, not silently accepted: a run that sent not a single request does not
look successful. The state of a run is visible in real time: the current intensity, the number of
requests in flight, the share of errors, the percentiles.

## Sources

Versions: ghz v0.121.0 (the latest release), k6 v2.3.0, JMeter 5.6.3 with the jmeter-grpc-request
v2.0.2 plugin. Checked 2026-10-12. Sources are at the version tag; k6 documentation is at commit
[`b5fdef3`](https://github.com/grafana/k6-docs/tree/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x).

**ghz**

1. One method per run: `--call` takes one name, the run is `runner.Run(cfg.Call, …)` —
   [`cmd/ghz/main.go` L40](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L40),
   [L334](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334).
2. The load is set by flags or by a JSON/TOML file —
   [`cmd/ghz/main.go` L28](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28).
3. The method description is taken from `.proto`, a protoset, and without them from reflection —
   [`runner/requester.go` L79–L113](https://github.com/bojand/ghz/blob/v0.121.0/runner/requester.go#L79-L113).
4. A synchronous worker waits for the call; with `--async` it starts a goroutine per call —
   [`runner/worker.go` L47–L70](https://github.com/bojand/ghz/blob/v0.121.0/runner/worker.go#L47-L70);
   the flag — [`cmd/ghz/main.go` L78](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L78).
5. The call duration is `EndTime − BeginTime` from the gRPC stats events —
   [`runner/stats_handler.go` L44](https://github.com/bojand/ghz/blob/v0.121.0/runner/stats_handler.go#L44).
6. Only calls without an error go into the percentiles and the histogram, unless `--count-errors` is
   set —
   [`runner/reporter.go` L259–L264](https://github.com/bojand/ghz/blob/v0.121.0/runner/reporter.go#L259-L264),
   [`cmd/ghz/main.go` L218](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L218).
   The maintainer's answer: «the stats are only based on successful / OK responses» —
   [issue 248](https://github.com/bojand/ghz/issues/248).
7. `--rps` and the `--load-schedule` const/step/line profiles —
   [`cmd/ghz/main.go` L82–L109](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L82-L109).
8. A non-zero exit code only if the run could not start or the report could not be written; there are
   no threshold flags. The full list of flags —
   [`cmd/ghz/main.go` L28–L279](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28-L279),
   the exit — [L334–L342](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334-L342), [L385–L392](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L385-L392).
9. The call template data (`CallData`) does not contain the previous call's response —
   [`runner/calldata.go` L32–L46](https://github.com/bojand/ghz/blob/v0.121.0/runner/calldata.go#L32-L46).

**k6**

10. Several scenarios in one script, each with its own executor and its own JavaScript function
    (`exec`) —
    [Scenarios](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L13-L18),
    [options table, `exec`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L90).
11. The open model is only in the arrival-rate executors; `vus` with `duration` is the constant-vus
    executor, that is, the closed model —
    [Open and closed models](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/open-vs-closed.md#L9-L13),
    [Options, `duration`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/k6-options/reference.md#L329).
12. Without a free VU the iteration is dropped and goes into the `dropped_iterations` counter —
    [Dropped iterations](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/dropped-iterations.md#L10-L25).
13. `grpc_req_duration` is written at the End event of each call as `EndTime − BeginTime`, the status
    as a tag —
    [`internal/lib/netext/grpcext/conn.go` L282–L295](https://github.com/grafana/k6/blob/v2.3.0/internal/lib/netext/grpcext/conn.go#L282-L295).
14. `reflect: true` in the `connect` parameters —
    [Client.connect](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-connect-connect-address-params.md#L26).
15. `Client.load` reads `.proto` —
    [Client.load](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-load.md#L11-L18).
16. The `ramping-arrival-rate` executor changes the pace by stages —
    [Ramping arrival rate](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/executors/ramping-arrival-rate.md#L8-L16).
17. A failed threshold — a non-zero exit code, 99 —
    [Thresholds](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/thresholds.md#L70-L80),
    [`errext/exitcodes/codes.go` L18](https://github.com/grafana/k6/blob/v2.3.0/errext/exitcodes/codes.go#L18).
18. `Client.invoke` returns the response object into the script —
    [Client.invoke](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-invoke.md#L24-L28).
19. A breakpoint test — `ramping-arrival-rate` and a threshold with `abortOnFail` —
    [Breakpoint testing](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L66-L75),
    [L102–L106](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L102-L106).

**JMeter**

20. The JMeter 5.6.3 component reference has no gRPC sampler (the word gRPC is not in it), no
    percentile thresholds and no breaking-point search —
    [`xdocs/usermanual/component_reference.xml`](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml).
21. The jmeter-grpc-request v2.0.2 plugin continues the archived zalopay-oss project, which JMeter
    Plugins Manager installs: only unary calls, the input is a folder with `.proto` files —
    [README L19, L28](https://github.com/bakthava/jmeter-grpc-request/blob/v2.0.2/README.md#L19),
    [Plugins Manager](https://github.com/undera/jmeter-plugins/blob/cdaa5ac7d27f081787f57d69133e8c34b14b133f/site/dat/repo/various.json#L1752-L1826).
22. One plan — several thread groups; the Constant Throughput Timer and the Open Model Thread Group
    each have their own pace per group —
    [`component_reference.xml` L5153](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5153),
    [L5228](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5228),
    [L6517–L6521](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6517-L6521).
23. The Open Model Thread Group "is experimental"; the schedule `rate(…) random_arrivals(…) rate(…)`
    changes the pace linearly; the ordinary Thread Group is a thread pool with a number of iterations —
    [`component_reference.xml` L6519–L6526](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6519-L6526),
    [L6619–L6621](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6619-L6621).
24. Elapsed time is "from the moment before the request is sent until the last response is received" —
    [`xdocs/usermanual/glossary.xml` L34–L35](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/glossary.xml#L34-L35).
25. In the Aggregate Report and the HTML report the time of each call is included even on an error —
    [`SamplingStatCalculator.java` L185](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/visualizers/SamplingStatCalculator.java#L185),
    [`StatisticsSummaryConsumer.java` L79–L88](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/report/processor/StatisticsSummaryConsumer.java#L79-L88).
26. The launch code calls `System.exit(1)` only on a launch error, plus a property that is off by
    default for stopping threads; the Duration Assertion marks a single response as failed, not the
    run —
    [`JMeter.java` L519](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/JMeter.java#L519),
    [`get-started.xml` L476–L478](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L476-L478),
    [`component_reference.xml` L4695–L4698](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L4695-L4698).
27. The JSON Extractor and Regular Expression Extractor post-processors take values from the sampler's
    response and save them to a variable —
    [`component_reference.xml` L6334](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6334),
    [L5797](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5797).
28. The plan is stored in a `.jmx` file, run with `jmeter -n -t plan.jmx` —
    [`xdocs/usermanual/get-started.xml` L474](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L474).
