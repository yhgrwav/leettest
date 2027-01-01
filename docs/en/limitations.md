# What LeetTest does not do and where its numbers stop holding

[← Back to docs](README.md)

> Translated from [docs/ru/limitations.md](../ru/limitations.md) at 8a7b48b, 2026-12-20. If they
> differ, the Russian one is right.

LeetTest sees only the client side: its own machine (the generator) and the replies. It does not
know or guess the service's resources. This page collects when the report's numbers are not about
the service and what LeetTest cannot do yet.

## Where the numbers stop being about the service

- **The generator's CPU.** The generator needs CPU to send calls on schedule. If it lacks it (few
  cores, `GOMAXPROCS`, the container's CPU quota), calls start later than planned and that time is
  in the latency. When the generator's lag decided the p99 tail, the run is invalid
  (`generator_late`, exit code 2), the report names the methods and next to it says to give the
  generator more CPU, lower the rate or split it over several machines. A method is judged from
  100 observations; with fewer, p99 is the maximum and the run stays valid, with a note. A p99
  shift under 10% is not a verdict but a note with the number. A breaking-point search does not get
  this verdict: its steps have their own `generator` cause. The run passport shows the CPU count,
  `GOMAXPROCS` and the quota. The report names the limit the generator hit
  (`GOMAXPROCS`, the CPU quota, the CPU itself or the schedule) or says it cannot name one, and the
  run is also invalid when the generator never sent 1% or more of a method's calls.
- **The schedule on Linux and on Windows.** The exact call schedule is Linux-only. In a container
  with a CPU quota under two cores, rare start lags up to the quota period (usually 100 ms) are
  possible; the report shows them. On Windows the clock steps about 0.5 ms, and a run against a
  fast service is declared invalid (`clock_step`, exit code 2): the clock is coarser than a quarter
  of the p50, or the step grew to 1 µs or more during the run. Measure from Linux next to the
  target.
- **A connection reset without an RST.** A NAT or a firewall can silently forget an idle
  connection: the client learns of it only at the next call, and that call looks like `timed_out`,
  not like a close. The cure is `app.idle_timeout` below the idle limit on
  their path; the report counts the closes the client saw (the `closed with no call on it:`
  line), and a silently forgotten connection is not among them.
- **A rare wrong close cause.** If `app.idle_timeout` closes an idle connection
  and the first call on the new one dies before its headers go out — for example, the deadline
  expires while dialing — then the target's later close of the connection (a GOAWAY with no open
  calls) can land in the `closed with no call on it:` line as closed by our timer, although the
  target closed it. The case is rare: latency and the verdict do not move, only the close cause
  lies.
- **The network between the generator and the target.** Everything between them goes into the
  latency and looks like the target's time. The tool does not know the network delay separately and
  gives no verdict on it. Docker Desktop port forwarding adds delay: on our stand at 1000 RPS p99
  through the forwarding was higher than inside the Docker network (the run —
  [measurements](../measurements.md)).
- **An L4 balancer.** By default all the load goes over one connection, and it lands on one
  backend: behind an L4 balancer (a Kubernetes ClusterIP, an NLB) and when DNS returns several
  addresses. "Does not hold X" is about that backend, not the service, and the report will not show
  it. To load several, set `app.connections`: the report shows a row per connection. An L7 balancer
  that spreads individual requests (Envoy, a gRPC ingress) spreads even one connection.
- **The target's stream quota.** The target announces how many calls may be in flight on one
  connection (`MAX_CONCURRENT_STREAMS`). A call that finds no free stream waits on the client, and
  the wait is in the latency. If streams running out is the cause of the tail, the report says so
  and prints p99 without the waits, but the target's capacity above "limit × connections" is not
  measured.
- **The in-flight cap.** `-max-in-flight` (5000 by default) limits the calls waiting for a reply.
  The sum of `rps × timeout` over the methods plus a margin is checked against it before the start,
  so a hung target does not hit the cap. If it runs out anyway, the generator held the slots (it
  ran short of CPU), and the run is invalid.
- **What an invalid run names and what it does not.** It names the cause from a closed list and
  the method. It does not name the target's bottleneck, does not tell the target's CPU from its
  database and does not judge what the client cannot see.
- **Error categories.** A status may have come from a proxy in front of the target, not from the
  target: nginx without a live backend answers `UNAVAILABLE`, and the client cannot tell one from
  the other. A request too large is recognised by grpc-go's error text; a target on another
  implementation (Envoy, Java) words it otherwise, and its refusal lands in `overload` instead of
  `request error`.
- **A small sample.** With fewer than 100 observations p99 is the maximum. The generator verdict
  knows this, while `leettest compare` and a `pass` limit on p99 judge such a p99 without a caveat.
- **A fragile generator verdict.** With 200 observations the p99 tail rests on two calls: one call
  that started 4–35 ms later can make the run invalid. The number does not lie, but the verdict on
  such a sample is fragile.
- **The "over time" windows.** Their p50 and p99 have two significant digits, so they are not
  compared with the run's p50 by the last digit. The windows take memory: about 74 KB per
  method-window pair, about 250 MB at 50 methods. The warm-up histogram is about 600 KB per
  method; with many methods that have a warm-up the memory adds up.

## How many RPS the generator's cores hold

The measured curve of "generator cores -> held rate" against a reference stand that responds
immediately. Machine and config: AMD Ryzen 9 5900X (12 cores, 24 logical), Windows 11 Pro,
Docker Desktop 29.8.0 (Linux containers in WSL2; VM 24 CPU, 16 GB), Go 1.27.1. The generator is a
Linux binary in a container, `--cpus` and `GOMAXPROCS` set to the number of cores, 4 connections,
timeout 1 s, `-max-in-flight` = ⌈rps×(timeout+0,1)⌉+2, 20 s per run, 3 repeats; the stand has
8 cores (control 12). The rate is considered held if at least 2/3 of runs are valid (`complete`)
and at least 99.9% of the window's planned calls reached the stand (first 2 s and the last whole
second skipped). The ladder is ×1,25; 1 and 4 cores are cited from
[the one-core measurement](../measurements.md#requests-per-second-on-one-core).

| Generator cores | Holds, RPS |
|---|---|
| 1 | 35 550 |
| 4 | 86 750 |
| 8 | 86 750 |
| 12 | 108 400 |

The ceiling is honest. Generator capacity grows with cores: 12 cores hold 108 400 at ~80% of their
CPU quota, while at 135 550 it is already CPU-bound (~97% quota, throttling ~11%) and collapses —
the generator saturates between 108 400 and 135 550. 8 cores at 108 400 are valid in only 1/3 of
runs (CPU edge), so they hold 86 750. Above the held rate, a run does not degrade smoothly but
collapses (`generator_late`, `in_flight_cap`, exit code 2). The early wall at 108 400 with a
4-core stand was due to the stand, not the generator: with 8 cores the stand delivers 108 400
fully (3/3 `complete`, 0 failed), while the generator is at ~80% of its quota (958–977% out of
1200%). An 8-core stand saturates around 108 400 (~82% CPU, second-to-second jitter); a VM with
24 CPU does not place a 12-core generator and a noticeably larger stand without contention —
generator capacity above 135 550 was not measured in this run.

Run, command, and raw numbers — [measurements](../measurements.md#throughput-by-generator-core-count).

## What it does not do yet

- **Server-streaming only, besides unary (not released).** Streams require a standalone call with an explicit lifetime bound. Client-streaming and bidirectional methods, streaming in scenarios or flows, unary response rules on streams, and streaming in `-fake` or `-dry-run` are not supported.
- ~~**Call chaining.** A field from one method's reply cannot go into another's request.~~ It can,
  inside a scenario, one iteration at a time: see [call chaining](chaining.md).
  A pool of values shared by calls at different rates is not there.
- **Token refresh** during a long run: `app.metadata_refresh` re-reads `${file:PATH}` header
  files at the configured interval. Fetching a token from an OAuth/IdP endpoint is not supported yet,
  see the [roadmap](roadmap.md).
- **Unary reply content checks.** Optional `expect` rules check specified fields, not arbitrary business logic. A repeated or map field supports only `not_empty`. The `-fake` sender cannot validate reply contents. (not released)
- **Name resolved once.** With `app.connections` of 2 or more, a `target` of the form `host:port`
  (not an IP address, no scheme) is resolved by the generator once at start, and the addresses
  go to the connections in turn; a reconnect uses the same address. Pods added to DNS later
  receive no load, and the report does not say so. With one connection grpc-go resolves the name
  and everything goes to one backend. A `target` with a scheme (`dns:///host:443`) is not
  resolved by the generator: every connection uses its own resolver, and all of them may land on
  one backend. `app.dns_refresh_interval` (not released) lifts this for two or more connections to
  a bare `host:port`: the name is looked up again every interval and the slots move to the new
  addresses one at a time. The system resolver's own cache still applies, so a change reaches
  the pool no sooner than the resolver sees it; a failed lookup keeps the last pool, and calls
  already in flight finish on their original connection, which may route to a removed backend
  until they return. A resolver that answers with a rotating part of a longer list makes every
  such answer a change, and the connections are replaced each interval.
- **No gRPC retry policy.** It is disabled because it would change the load.
  Transparent grpc-go retries are possible for attempts the target did not process.
- **Keepalive** (pings on the connection) is off unless `app.keepalive` is set (not released). The client cannot learn the other side's ping policy in advance: `server_min_time` is your own statement. The cure for idle remains `app.idle_timeout`:
  the client closes an idle connection itself, before the proxy does, and opens a new one at the
  next call.
- **Every call of a method goes out with the same body** unless a `dataset` is set. With a
  `dataset` the requests differ, but that does not mean the target saw as many distinct requests:
  the `data:` line of the report shows how many requests of the file were used.
  Without a `dataset` the target may cache identical requests, and the latencies will look better than with varied requests.
- **A password-protected private key** is not supported: decrypt it beforehand.
- **A proxy in the environment carries the load.** The gRPC client reads `HTTPS_PROXY` and `NO_PROXY` like any Go program.
  An address other than `127.0.0.1` goes through the proxy when `HTTPS_PROXY` is set and the address is not in `NO_PROXY`,
  and the latencies then include the proxy. LeetTest prints `via proxy host:port` on the `connecting to` line; the login and
  password of the proxy address are not printed. To measure the service itself, unset the variable or add the address to `NO_PROXY`.

## Terminology

The terms of this page and the report, as they read in the four documentation languages. English is
the source of the de and zh-CN translations; the Russian column holds the wording of the ru page.

| Русский | English | Deutsch | 中文 |
|---|---|---|---|
| генератор | generator | Generator | 生成器 |
| ёмкость | capacity | Kapazität | 容量 |
| квота CPU | CPU quota | CPU-Quota | CPU 配额 |
| расписание | schedule | Zeitplan | 调度 |
| расписание вызовов | call schedule | Aufrufplan | 调用调度 |
| паспорт прогона | run passport | Laufpass | 运行护照 |
| опоздание старта | start lag | Startverspätung | 起始延迟 |
| поиск точки отказа | breaking-point search | Suche nach dem Bruchpunkt | 断点搜索 |
| держимая частота | held rate | gehaltenes Tempo | 撑住的频率 |
| частота | rate | Tempo | 频率 |
| недействительный прогон | invalid run | ungültiger Lauf | 无效运行 |
| вердикт | verdict | Urteil | 判定 |
| стенд (эталонный стенд) | stand (reference stand) | Stand (Referenzstand) | 测试服务（参考测试服务） |
| замеры | measurements | Messungen | 测量 |
| потолок вызовов в полёте | in-flight cap | Obergrenze für Aufrufe im Flug | 在途调用的上限 |
| квота стримов | stream quota | Stream-Quota | 流配额 |
| прогрев | warm-up | Warm-up | 预热 |
| малая выборка | small sample | kleine Stichprobe | 样本太小 |

## Where to look next

- [Reading the report](report.md#reading-the-report) — client-side waits, categories, the clock.
- [When a run is invalid](report.md#when-a-run-is-invalid) — the full list of causes.
- [Where to run](reference.md#where-to-run) — what disturbs a measurement and where to run from.
- [Which load-testing problems does it fix?](pitfalls.md) — what the tool does about each.
