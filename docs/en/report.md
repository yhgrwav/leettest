# Report, exit codes, JSON, comparison

[← Back to docs](README.md)

> Translated from [docs/ru/report.md](../ru/report.md) at 8f3bbf4, 2026-12-20. If they differ, the
> Russian one is right.

How to read the report, the limits, the exit codes, the JSON, the breaking-point search and the
comparison of runs. Every field and flag is in the [reference](reference.md).

## Reading the report

At the end — a report for each method: sent, failures, `sent/s`, p50/p90/p95/p99.

- A call is counted from its **planned** moment: if the target or the generator delayed it, that is
  in the latency.
- `sent/s` — the calls sent divided by the sending time: a stall of the target at the end of the run
  does not lower this number.
- A percentile whose place could be taken by calls cut off by the timeout is printed as a **lower
  bound**: `>2.0s`. It is not a value, it means "at least".
- Under the table, each method has an `over time` block: the measured part of the run, from the end
  of the warm-up, no more than 12 rows; in the JSON — up to 60 windows. A call belongs to the row of
  its planned moment, however it ended. A row shows `sent/s`, the failure share, p50 and p99 to two
  significant digits, so a row's p50 may differ from the table's p50 in the last digit. A `no calls`
  row means no call went out in that window. If the rate is below one call per window, that is the
  plan's design, not a failure: check it against the method's `plan:`. With `ramp` the first rows are
  the ramp-up itself: a low `sent/s` there is the plan, not a failure; look for the row where p99 or
  the failure share rises before the rate reaches its plateau.
- With `ramp` the report has one more block for each method, `ramp by second`: the seconds of the
  excluded window, in each — the planned rate, the calls sent, the calls planned for it, and the share
  of them that failed. Whole seconds only, no more than 20 rows. The failure share is a lower bound:
  calls still in flight at the end of the run are not counted as failed. The breaking-point search
  shows this block for its first step.
- The `traffic:` line in the run header — how many bits per second went through the message bodies,
  sent and received. It is a lower bound: HTTP/2 frames, headers and TLS are not counted; the received
  figure is counted by the size before decompression. Under a method, `response: N B per call` is the
  average size of the replies of successful calls, and during the warm-up `warm-up: N calls, p50, p99`
  gives its own figures, separate from the run.
- Under a method with a `dataset` there is a `data:` line: how many requests of the file were used and
  how many times the most frequent one went out. That does not mean the target saw that many distinct
  requests.
- By default the load goes over **one connection**, and it lands on **one backend**: behind an L4
  balancer (Kubernetes ClusterIP, NLB) and when DNS returns several addresses. A conclusion "does not
  hold X" applies to that backend, not the service, and the report will not show this. To load several,
  set `app.connections`: the `Connections:` block in the report shows a row per connection — address,
  calls, failure share and p99 — so a lagging backend is visible. An L7 balancer that spreads
  individual requests (Envoy, a gRPC ingress) spreads even one connection. The report prints how many
  times the connection was re-established and what limit of concurrent streams the target announced.

**Categories.** Replies other than successful ones are split into rows, each with its own percentiles.
The status may have been sent not by the target but by a proxy in front of it: nginx without a live
backend answers `UNAVAILABLE`, and the client cannot tell one from the other.

- `request error` — the call would fail at any rate: a wrong request, or a request that the target or
  a proxy considered too large.
- `overload` — the status says "overloaded or unavailable": `RESOURCE_EXHAUSTED`, `UNAVAILABLE`. These
  are the words of the status, not a diagnosis of the target.
- `failure` — the status says the call broke: `INTERNAL`, `UNKNOWN`, `DATA_LOSS`, `CANCELLED` from the
  other side, `ABORTED` (a conflict of simultaneous changes, not a lack of capacity).
- `bad response` — a reply came, but the client did not accept it: larger than `app.max_response_size`,
  or compressed with an encoding the client did not announce, or it breaks unary semantics: OK with no
  message, or an extra message; or, in a scenario, the reply lacks a value the next step reads
  (`extract`): the code then stays `OK`, as the target sent it.
  If a reply fails one or more `expect` rules, it counts as one bad response. The lines below it name each failing field and operator, not the values. A failed rule adds no target error code. (not released)
- `client error` — the client itself refused to send: the request did not encode, the codec or an
  interceptor failed.

Calls that never reached the target count as failures but stay out of the percentiles. A request that
went out but got no status — the other side reset the stream or cut the connection — is counted
separately as `cut off`: the target or a proxy could have processed it, and for writes that is a reason
to check for duplicates. A call interrupted by our own stop (Ctrl+C, SIGTERM) is `aborted` with any
code: it is not a failure of the target.

| Code | Status came over the network | Code set by the client, the request went out | Code set by the client, the request did not go out |
|---|---|---|---|
| `INVALID_ARGUMENT`, `NOT_FOUND`, `ALREADY_EXISTS`, `PERMISSION_DENIED`, `UNAUTHENTICATED`, `FAILED_PRECONDITION`, `OUT_OF_RANGE`, `UNIMPLEMENTED` | `request error` | `cut off` | `client error` |
| `RESOURCE_EXHAUSTED` | `overload`; "larger than max" from grpc-go — `request error` | `cut off`; a reply larger than our limit — `bad response` | `client error` |
| `UNAVAILABLE` | `overload` | `cut off`; a stream refused by the target before processing — `overload` | `unreachable`; the same |
| `CANCELLED`, `UNKNOWN`, `INTERNAL`, `DATA_LOSS`, `ABORTED` | `failure`; OK without a reply from grpc-go — `bad response` | `cut off`; a reply that did not decompress — `bad response` | `client error` |
| `DEADLINE_EXCEEDED` | timeout | timeout | timeout, not sent |

A request that is too large is recognised by the text of the grpc-go error. A target on another
implementation (Envoy, Java) words it differently, and such a refusal lands in `overload`, not in
`request error`.

`UNAVAILABLE` for a refused stream is grpc-go's translation of an RST_STREAM with REFUSED_STREAM from
the target: the code was set by the client, but the refusal came from the target, so it is on the
"sent by the target" line. The target did not process such a stream (RFC 9113 §8.7).

Under the report the failed calls are split by gRPC codes into two lines. "sent by the target" — the
status came over the network, from the target or from a proxy. "set by the client" — the client set the
code itself: nobody answered, the stream was reset, our deadline expired, or the client did not accept
the reply. `DEADLINE_EXCEEDED` from the target is usually our own deadline: it is sent to the target in
the `grpc-timeout` header. The category says whose fault it is; the code says what to look for in the
target's logs.

**Client-side waits.** The latency includes everything a call waited for on our side: the generator's
lag, waiting for a connection, waiting for a free stream. If without them the p99 of at least one method
drops by 10% or more, or some calls never went out, the report gives a verdict and names the cause that
most often sits in the p99 tail, and prints the p99 without the waits — the time the call spent at the
target. If the cause is that streams ran out, the target's capacity above "limit × connections" is not
measured. If a call waited for the resolver, the caller's interceptors are counted in the wait for a
connection, so the p99 without waits may come out a little low. Calls that were not sent are split by
cause. A shift under 10% is not a verdict but a note with the number; if the p99 is a lower bound, the
shift is unknown and there is no note.

**The clock.** The tool measures the host clock's step before and after the run. A visible step is
printed as a line `clock step 502us on this host: every latency and wait is +/- 502us`. On Linux the
step is tens of nanoseconds, and there is no line.

### The run passport

Above the report stands a passport: on which machine and with which config the run was made, so that
two reports can be compared without guessing what differs. It is there for a run and for a
breaking-point search.

```text
machine: linux/amd64, 8 CPU, GOMAXPROCS 8, quota 4, go1.27.1; config sha256:3f9a1c0d2b7e
labels: commit=abc123, env=staging
```

- `quota` — the container's CPU limit (cgroup) as it is set; if there is none, the line has no such part.
- The hash — the SHA-256 of the config file as it lies on disk; `sha256sum load.yaml` shows the same. In
  the text the first 12 digits; in the JSON all of them. Any edit of the file, even of a comment,
  changes the hash. The hash is taken before the `${ENV}` substitution: write secrets in `metadata`
  through `${ENV}`, not as values in the file.
- Labels — `labels:` in the config and `-label key=value` on the command line (may be repeated; the flag
  overrides the same key from the config):

```sh
leettest -c load.yaml -label env=staging -label commit=abc123
```

A key is Latin letters, digits and `_.-`, up to 64 characters; a value is a string up to 256 bytes. In
YAML put a number in quotes (`build: "1.10"`). A violation is code `1` before the start. In the JSON the
passport is the `passport` field; for a dataset, `sha256` stands next to `file`. All fields are in the
[reference](reference.md#json-fields).

## When a run is invalid

The report is there, but the numbers are not about the load on the target (code 2), if:

- **it hit the `-max-in-flight` cap.** The timeouts and the cap are checked before the start so that a
  hung target does not reach it; hitting it means the generator ran short of CPU.
- **all measured calls of a method are `request error`, `client error` or `bad response`.** The note
  names the method, the cause and what to do.
- **the host clock is coarser than a quarter of some method's p50**, or the step grew to 1 µs or more
  during the run (`clock_step`). Measure from Linux.
- **the generator's lag decided the p99 tail** (`generator_late`): the latencies include the lag of this
  machine and do not measure the target. Give the generator more CPU, lower the rate, or split it over
  several machines. A method is judged from 100 observations. The report names the methods.
- **a `pass` limit cannot be decided** (`thresholds_undecided`): too few observations, the generator was
  late, calls waited for a free stream, the tail holds calls with no answer. The `Thresholds:` block
  names the limit and the cause.

## Pass limits: a run as a check

Without `pass` a run that reached the end returns `0` however the target answered. To make the run
itself say "holds / does not hold", set limits under a call:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c pass.yaml
echo $?
```

At the end of the report a block appears: the worst of the verdicts and a row per limit. For a healthy
service:

```
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

The keys: `p50`, `p90`, `p95`, `p99`, `p999` and `errors`. A latency limit needs `errors` next to it, and
`errors: 100%` switches off the failure check — then the latency limits are worth nothing either. The
limit of the breaking-point search is `breakpoint.pass.held_rps`. A missed limit gives code `4`; a limit
that cannot be decided (too few observations, the generator was late, the tail holds calls with no
answer) gives code `2`. All keys, verdicts and causes are in the [reference](reference.md#pass-limits);
an example with all the keys is [`examples/pass.yaml`](../../examples/pass.yaml).

## Exit codes

Without `pass` a run that reached the end returns `0` however the target answered: **`0` does not mean
"the service is healthy"**. With `pass`, `0` means every limit was checked and held. The codes are
ranked: an invalid run (`2`) outranks an incomplete one (`3`); a stop that printed a report is always
`3`; a finished run that missed a limit is `4`, and limits never turn an invalid or stopped run into `4`.

| Code | What happened |
|---|---|
| `0` | The plan ran, the report is complete; with `pass` — every limit held |
| `1` | The report you asked for was not produced: the run did not happen (flags, config, connection) or the report was not written to `-json-file`. The cause is in stderr |
| `2` | The run is invalid (see above) or a `pass` limit cannot be decided. The report exists, but the numbers are not about the load or do not answer the limit's question |
| `3` | The run stopped before its plan. The report exists and covers only what got through |
| `4` | A finished run missed a `pass` limit. The report exists, `outcome` in the JSON is `complete` |
| `130` | Aborted without a report after Ctrl+C |
| `143` | Aborted without a report after SIGTERM |

How the stop works is in the [reference](reference.md#stopping).

## Find a slow call in the service logs

Set `app.request_id: true` in the config and run `leettest -c plan.yaml -slowest-calls` (not released). The service must log the `x-request-id` header itself. The final report lists up to ten slowest observed completed calls per method row, with the generator's UTC send time, duration from the scheduled tick, category and ID. A refusal with an observed exact duration can also appear, so the list is not a replacement for p99. Warm-up and client-deadline calls are excluded; no qualifying examples does not mean zero latency. In a breaking-point search the lists belong to separate runs. Bodies, error messages and other headers are not kept; consider the ability to correlate IDs with service logs before sharing the report. HTML, `summary` and `compare` currently ignore this optional list, and neither metrics nor the in-progress display get IDs.

## JSON for scripts and CI

With `-output json`, stdout gets exactly one JSON object and a line break; everything else goes to
stderr, so stdout can go straight into `jq`. The object is printed only for a run that happened (codes
`0`, `2`, `3`, `4`); on `1`, `130` and `143` stdout is empty. The `outcome` field — `complete`,
`invalid` or `incomplete` — matches the exit codes `0`, `2`, `3`; code `4` is `complete`, and which
limit was missed is told by the `thresholds` field. The only exception: if the report could not be
written to a file, the code is `1`, but the run's object stays in stdout.

To get the text log and the JSON for the next step from one run, use `-json-file`:

```sh
leettest -c load.yaml -json-file report.json
```

stdout gets whatever `-output` says (text by default), and `report.json` gets the same object that
`-output json` prints. The file is created before the start and is not overwritten: if it already exists
or the directory is missing, the code is `1` and not a single call goes to the target. A run that produced
no report (for example `1` on a connection, or `130`) leaves no file. If writing after the run failed,
stderr names the path and the error, and the code is `1`.

The schema is versioned by the `schema_version` field, now `1`, and that is the contract; the text on the
screen is not — parse the JSON, not the screen. The rules:

- a new field is added without a version change; renaming, removing or changing the type of a field
  raises `schema_version`;
- the set of values of an enumeration (`outcome`, `unchecked[].reason`, the codes in `failure_codes`) may
  grow without a version change;
- a consumer must skip unknown fields and handle an unknown enumeration value without failing.

The unit is in the field name: `_us` — whole microseconds, `_s` — whole seconds; the rate `rps` is the
only fractional number. A value the run did not produce is `null`, not `0`. A percentile is an object
`{"us": 1234, "ns": 1234567, "lower_bound": false}`: `ns` is the histogram value in whole nanoseconds,
`us` is the same value cut to microseconds; `pass:` judges by the lower end of the same histogram bucket
(no more than 0.1% below `ns`), `leettest compare` judges by `ns`; in a report written before this field
existed, `us` × 1000 is used. When `lower_bound: true` it is a lower bound, not a value. Latencies are
histogram values with 3 significant digits (an error up to 0.1%; the bound is held by the test
`TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent` in `pkg/metrics` —
[measurements](../measurements.md)); counters are exact. Time is counted from `started_at` (RFC 3339, UTC),
the start of the schedule, the warm-up included; `duration_us` includes the warm-up too. `in_flight` in a
second is how many calls were in flight at its end. The codes in `failure_codes` are canonical names
(`UNAVAILABLE`). The check: the run's totals are the sum of the methods' totals, and for a method's
seconds `Σ begun` plus `outside_timeline` gives all its calls, including the warm-up.

Decisions are fields, not text: `invalid_reasons` (`in_flight_cap`, `nothing_measured`, `clock_step`),
`methods[].invalid_reason` (`request_error`, `client_error`, `bad_response`, `mixed` or `null`),
`tail_wait_cause` (`generator`, `stream`, `connection` or `null`), and the numbers by cause in
`client_waits`. `notes` and `unchecked[].error` are text for a person; it changes freely, do not parse it.

Target silence: `methods[].silent_from_s` — the second from which the target answered none of the calls
sent to it; `methods[].silent_sent_rps` — how many calls went out in the second before it;
`methods[].silent_planned_rps_low` and `_high` — the planned rate of the stages in that same second.
Without silence all of them are `null`; the planned rate is `null` also when no stage was running in
that second anymore. `planned_rps_low` and `_high` are the rate of the whole plan.

The text report is printed in ASCII only. Non-ASCII characters from outside — in a method name, in an
error text from the target — are printed as `\uXXXX` (beyond U+FFFF as a surrogate pair, as in JSON).
The `notes` in the JSON carry the same escaped text.

### Breaking-point search

The `load.breakpoint` section replaces `rps` and `duration` on a call: LeetTest raises the load in steps
and names the step the target held and the step it broke at. There is exactly one call, without `rps`,
`duration` and `load.warmup`.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100         # first step, rps
    to: 2000          # never above it
    factor: 1.25      # next step = last × factor; or step: 100 — that many more rps
    settle: 5s        # the start of a step, out of its verdict; under half of hold
    hold: 30s         # the length of a step
    p99_limit: 200ms  # optional; without it a step breaks at a p99 over 3× the best held step's
    errors_limit: 1%  # optional; a step breaks if more than this share of calls failed
```

A step breaks if more than `errors_limit` of the calls failed (1% by default; exactly that much is
still held; `100%` — errors never break it) or the p99 went over the limit. A call not sent because of
the connection breaks the step at any `errors_limit`. Client-side errors (`request_error`,
`client_error`, `bad_response`) do not prove that the target broke: if the limit was crossed only with
them, the search stops as `run_limit` with the cause `client_errors`, and does not declare a breaking
point; `held_rps` stays. A broken step is repeated after a pause and, except for the first, after probes
on the first step: the target must come back to its earlier p99. A step counts as held only if the
generator sent what was planned — at least 99.9% of the calls of the measurement window. Otherwise it is a
limit of the run, not of the target. Before the first step stderr shows the line
`breakpoint: up to N steps, at most T`: how many steps and how long the search takes at worst. There is
one connection for the whole search; if the target drops it, the step is broken, and there is no
reconnect.

The first step must measure enough calls for a p99: `from × (hold − settle)`, the fractional part
dropped, at least 100. A search whose first step measures less is refused before any load:
`invalid breakpoint: the first step measures 40 calls, a p99 needs 100: raise from, hold or lower settle`
— the p99 of the best held step is what the following steps and probes are judged by. A step whose p99
still could not be obtained (too few calls with a measured latency) does not set that baseline; a probe
without a baseline counts as recovered, and the report says so in a note (`no baseline: the first step
measured too few calls for a p99, the knee was not checked`).

A search can also take a scenario: a call with `scenario` and `steps` is the head, and `from`, `to` and
`step` count iterations per second, not requests. Each step of the scenario is judged on its own; the
report names the step that broke first (`broke_step` in the JSON). `p99_limit` is not allowed with a
scenario, and a `pass` on a step is refused as on a call: the search's limit is `breakpoint.pass.held_rps`,
in iterations per second.

The result (`outcome` in the JSON) is a closed list: `broke` (held X, broke at Y), `broke_at_first` (it
broke already on the first step — start lower), `held_all` (held everything up to `to`), `run_limit` (the
generator ran out, the connection limit or `-max-in-flight`: nothing is known about the target above
this), `stopped` (Ctrl+C), `invalid` (a step turned out to be an invalid run). The cause (`why`) is also a
closed list: `errors`, `p99_limit`, `p99_vs_base`, `connection`, `no_recovery`, `generator`,
`in_flight_cap`, `stream_limit`, `stream_wait`, `client_errors`, `clock_step`, `request_errors` or `null`.
The error limit is the string `breakpoint.errors_limit`. `held_rps` and `broke_rps` are `null` where they
are absent. In the search mode the JSON is another object: `mode: "breakpoint"`; there are no fields of an
ordinary run at the top level; each run with its full report lies in `breakpoint.runs` (`kind`: `step`,
`repeat`, `probe`; `planned_rps` and `sent_rps`). An ordinary run writes `mode: "run"`.

Exit codes: `0` for `broke`, `broke_at_first`, `held_all`, `run_limit` — these are findings; `2` for
`invalid`; `3` for a stop with one Ctrl+C; `4` — the search held less than `breakpoint.pass.held_rps`.

### Compare two searches

Two search reports written with `-json-file`, before a change and after it. `leettest compare` says by how
much the capacity (`held_rps`) fell, and with `-max-capacity-drop` judges it. On the stand from the root of
the repository: a search at capacity 270 rps (in the stand's terminal), then in another terminal the search
and the report "before":

```sh
go run ./test/stand/cmd/stand -capacity 270 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file before.json
```

Stop the stand (Ctrl+C), start it with capacity 200 rps and take the report "after":

```sh
go run ./test/stand/cmd/stand -capacity 200 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file after.json
```

Compare (the stand can be stopped):

```sh
leettest compare -max-capacity-drop 10% before.json after.json
```

```
base: before.json  Health  2026-10-19T19:25:28.941479Z
new:  after.json  Health  2026-10-19T19:26:46.1806268Z
capacity: 250 rps -> 200 rps, drop 20.0%, limit 10%: FAIL
```

Capacity fell from 250 to 200 rps: that is 20% against a 10% limit, exit code `4`. Your time and stand
will differ; the numbers are about the stand's capacity.

Reports are comparable only if the target, the method, the LeetTest version, the run passport (except
labels) and the dataset match; otherwise `differs:` rows name the field, and the verdict is `unknown`. If
the search ended before a break, the capacity is a lower bound (`>= N rps`); if the target broke already
on the first step, it is an upper bound (`below N rps`). Then the fall is printed as a bound
(`drop <= 33.4%`), and the limit is decided only if the bound decides it. Without `-max-capacity-drop`
nothing is judged. Exit codes: `0` — within the limit or there is no limit, `1` — a report could not be
read, `2` — the reports are not comparable or the limit cannot be decided, `4` — the capacity fell more
than the limit.

### Compare two runs

The same commands read the reports of an ordinary run (`-json-file`): `-max-p99-rise` judges the rise of
each method's p99 in percent of the "before" p99, `-max-errors-rise` — the rise of the share of failed
calls in percentage points. Without a limit the row is printed but not judged. A search report and a run
report in the same command — code `1`. On the stand from the root of the repository: a run with a 20 ms
delay, then one with 30 ms:

```sh
go run ./test/stand/cmd/stand -delay 20ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file before.json
```

The stand finishes itself after a minute; start it with a 30 ms delay and take the report "after":

```sh
go run ./test/stand/cmd/stand -delay 30ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file after.json
```

Compare (the stand can be stopped):

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

```
base: before.json  Health  2026-10-20T12:40:09.5222467Z
new:  after.json  Health  2026-10-20T12:40:42.469917Z
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

The p99 rose from 21.2 to 31.3 ms: that is 47.3% against a 20% limit, exit code `4`. Your times and
latencies will differ. The rise is counted from the printed `ns` (the top of the histogram bucket); the
real difference of the p99s lies in [the bottom of "after" − the top of "before", the top of "after" − the
bottom of "before"].

The check is `unknown` (code `2`) if the reports are not comparable (as above), the run is invalid or
incomplete, there are too few measurements, the p99 hit the timeout (so it is larger than printed, `>=`),
or the client's own errors do not let one decide whether the service is to blame. Methods that are absent
from both reports are not compared. The exit codes are the same as for the searches.

For a script and CI the same result — as one JSON object: `-output json` prints only that to stdout; the
exit codes and stderr are the same as for the text; on code `1` stdout is empty.

```sh
leettest compare -max-p99-rise 20% -output json before.json after.json
```

In the object, `verdict` is the worst verdict of the checks with a limit (`null` if there are no limits),
and `checks` holds each check with the numbers of both reports; for `unknown` the cause is in `reason`, a
value from a closed list:

```json
{"schema_version":1,"mode":"compare","compared_mode":"run","comparable":true,"differences":[],"verdict":"fail","checks":[{"method":"/grpc.health.v1.Health/Check","key":"p99","base_p99":{"us":21381,"ns":21381472,"lower_bound":false},"new_p99":{"us":31358,"ns":31358109,"lower_bound":false},"limit_percent":"20%","verdict":"fail","reason":null,"why":null}]}
```

Not all fields are shown: the empty ones for this check (`base_capacity` and the others that are `null`)
and the description of the reports (`base`, `new`) are left out. There is no rise percentage in the
object — the script computes it from `us`. Each field is described in the
[reference, "Compare JSON"](reference.md#compare-json).

## Save and merge histograms

The percentiles of a report cannot be added up: the p99 of two machines is not the p99 of the total load.
To merge runs honestly, save the raw histograms with the `-histograms-file` flag or the `app.histograms_file`
key:

```sh
leettest -c leettest.yaml -histograms-file a.lthist
```

On a second machine — the same run into `b.lthist`. To merge both files and print the percentiles:

```sh
go run github.com/yhgrwav/leettest/examples/histmerge@latest a.lthist b.lthist
```

```
2 files
kind      name                                        count        p50        p90        p99      p99.9
method    /wallet.v1.WalletService/GetBalance         88000   30.163ms   34.603ms   35.095ms   35.586ms
method    /wallet.v1.WalletService/Transfer            5500   30.507ms   34.537ms   35.127ms   35.258ms
```

The file holds the latency of each report row and of each iteration of each scenario, without the warm-up;
the report counts its percentiles from them. A `>` before a number is a lower bound, as in the report; a
`-` means there are fewer observations than needed (100 for p99, 1000 for p99.9). The format is versioned and
protected by a checksum: a damaged file or a file of another version is an error, not wrong numbers. To read
the file from your own Go code, use `metrics.UnmarshalHistograms` and `metrics.Merge` from `pkg/metrics`.

## HTML page

The `-report-html` flag (not released) turns a saved JSON report into one offline HTML page, to read it in a browser
without LeetTest:

```sh
leettest -report-html run.json > run.html
```

Window charts plot a method’s p99 against time since warm-up ended. Search charts plot p99 against the rate actually sent. Missing samples leave gaps; triangles denote lower bounds. Open the coordinate list for exact values.

For a run, the failure breakdown lists only recorded nonzero categories and gRPC statuses, keeping target and client codes separate. An older report can lack this breakdown.

For a breaking-point search, each step shows its own p99: RPC latency for a call, or the whole iteration for a scenario. A missing sample is unavailable, not zero.

The page shows the outcome or the search bounds, the totals, the thresholds, the per-method latencies, the scenarios
and the stop evidence. It loads no scripts and nothing from the network. The input is a report written by
`-json-file`, of a run or of a breaking-point search.

The exit code describes the conversion, not the measurement. Code 0: the page was printed, even if the run in it
missed a limit or is invalid. Code 1: there is no page, or only part of it if writing failed; stderr says why. Any
other flag next to `-report-html` (not released) is refused with code 1.

Before sharing the page: it carries the run name, the method and scenario names, the rates and the timings, and these
alone can identify the service. It does not carry the target address, the passport, the settings or the notes.

## Next

[Reference](reference.md) — every config field and flag. [Prometheus metrics](reference.md#prometheus-metrics) —
the run serves `/metrics` while the load runs; no address is set by default, and `linger` of 15 s delays the
exit: read the warnings in the section. [Roadmap](roadmap.md). If a capability is missing —
[open an issue](https://github.com/yhgrwav/leettest/issues/new/choose).

## Recovery observation (not released)

When configured, the optional top-level `recovery` (not released) object records the selected method/call/spike, window and tolerance, baseline sample count and widened p99 bounds in nanoseconds, spike planned/sent/failed counts, excluded tail, status/reason and per-window evidence. Use `confirmation_us` only if status is `confirmed`; it measures the end of the second consecutive definitely-in-tolerance full post-spike window from the spike's end. It is not the first faster reply. If the first two windows are already within tolerance, instant recovery has not been established. `not_confirmed` means an adequate observation did not establish the pair; `insufficient_data` means it could not be decided (null confirmation). Each `windows[]` row has phase/index, start_ns/width_ns, counts, nullable widened p99 bounds, quality and relation (null where inapplicable). No raw replies or identifiers are kept for this observation. With recovery off the object is absent; the existing report, comparison and pass contracts remain unchanged.
