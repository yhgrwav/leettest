# <img src="../../assets/icon.png" width="24" alt="" align="top"> Reference

[English](reference.md) · [Русский](../ru/reference.md) · [Deutsch](../de/reference.md) · [简体中文](../zh-CN/reference.md)
[← Back to home](../../README.md)

> Translated from [docs/ru/reference.md](../ru/reference.md) at c449b78, 2026-12-23. If they differ, the
> Russian one is right.

Every config field, every flag, and what the tool checks before the start. How to read the report —
in [reading the report](report.md#reading-the-report).

## Config

```yaml
name: wallet                     # optional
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
      timeout: 2s
```

The config, the dataset, the report for `compare` and the settings file are in UTF-8; a byte-order mark
at the start of the file, which Windows Notepad writes, is allowed. A UTF-16 file is refused:
`file is UTF-16; save it as UTF-8`.

| Field | What it does |
|---|---|
| `name` | Optional. How to name the run in the header. If not set — the service's name when all methods belong to one, otherwise the config file's name |
| `labels` | Optional. Pairs `key: "value"` that the report's passport prints to tell runs apart (`env: staging`, `commit: abc123`). A key is 1 to 64 characters `A-Za-z0-9_.-`; a value is a YAML string up to 256 bytes, put a number in quotes (`"1.10"`). `-label` adds a pair or replaces a pair from the config |
| `app.target` | The service's address; both keys are required: `app.target.ip` and `app.target.port` |
| `app.target.ip` | The service's address: an IP or a name (`127.0.0.1`, `localhost`). Empty or not set — `got empty IP`, exit 1. A name is resolved on connection |
| `app.target.port` | The service's port, a whole number from 1 to 65535. Not set or out of range — `got invalid port: 0` (or the value shown), exit 1 |
| `app.tls` | TLS. Not set — on. `false` — a connection without encryption |
| `app.ca` | A PEM file with the certificates to verify the service against instead of the system ones. Needs TLS |
| `app.cert`, `app.key` | The client certificate and its key in PEM, for a service with mTLS. Only together; needs TLS |
| `app.server_name` | The name to verify the service's certificate against, if it does not name the address from `target`. Needs TLS |
| `app.authority` | The HTTP/2 `:authority` of every call, for an ingress that routes on a host name the address does not carry: `orders.example.test` or `orders.example.test:8443`. A DNS name, an IPv4 or a bracketed IPv6 address, optionally with a port; no scheme or path. Not set — the address from `target`. With TLS it needs `app.server_name` (not released) |
| `app.metadata` | The headers of every call: `authorization`, `x-api-key` and the like. `${NAME}` is taken from an environment variable, `${file:PATH}` — from a file |
| `app.request_id` | (not released) `true` sends a random 32-character hexadecimal `x-request-id` on each logical unary workload RPC; transparent retries reuse the ID. The service must log the header itself. Omitted or false adds nothing and keeps ordinary metadata. Do not define this header in `app.metadata` when enabled. Reports do not include generated IDs without the explicit `-slowest-calls` flag. A dry run masks their exact echoes in replies, errors and later request previews. The fake sender has no wire. |
| `app.metadata_refresh` | How often during the run to re-read the files from `${file:PATH}`: `5m`, `30s`, at least `1s`. Not set — each file is read once, at the start. Needs a header that reads a file. The report prints a `metadata refresh:` line under `settings:` |
| `app.max_response_size` | The largest reply a call accepts: `16MiB`, `512KB`. The unit is required (`MB` = 10⁶ bytes, `MiB` = 2²⁰), less than 2 GiB. Not set — 4 MiB, as in gRPC. A larger reply — `bad response`. A call in flight holds up to two limits in memory: by default up to 8 MiB each |
| `app.connections` | How many connections to open to the target, a whole number from 1 to 256. Not set — 1. Calls go over the connections in turn; the report prints a `Connections:` block — a line per connection |
| `app.compression` | Compress request bodies: `gzip`. Not set — no compression. The report prints `bytes: <raw> -> <wire> per call` under a method |
| `app.idle_timeout` | After how long without a single call on a connection the client closes it: `50s`, `1m30s`, at least `1s` and at least `-connect-timeout`. Not set — 30 minutes, the grpc-go default. The next call opens the connection again. Set it below the idle limit of the proxy or balancer in front of the target. The value is printed in the `settings:` line. More — "Connection idle" below |
| `app.dns_refresh_interval` | How often during the run to look the target's name up again and move the connections to the addresses it stands for now: `5m`, `30s`, above zero. Not set or `0s` — the addresses stay fixed, as before. Only for `app.connections` of 2 or more and a bare `host:port` target: an IP literal, a target with a scheme or one connection is an error before any dial. One slot is replaced at a time: a ready replacement takes the new calls, the calls already in flight finish on the old connection under their own deadlines, and only then is it closed. A failed lookup keeps the last pool. The report rows stay one per connection slot, with the address it holds now; a row's numbers sum every address the slot held. `notes` says what the refresh did and warns after a failure; there is no JSON field of its own (not released) |
| `app.keepalive` | HTTP/2 keepalive pings on the load connections, see "Keepalive" below. Not set — no pings (not released) |
| `app.keepalive.time` | After how long without anything read on a connection a ping is sent; required in the block, at least `10s` and at least `server_min_time` (not released) |
| `app.keepalive.timeout` | How long to wait for the ping's acknowledgement before the connection is closed; default `20s` (not released) |
| `app.keepalive.permit_without_stream` | `true` pings a connection with no call on it too; default `false` (not released) |
| `app.keepalive.server_min_time` | The shortest ping interval the other side allows, as far as you know it; default `5m`. Used only to check `time` at start (not released) |
| `app.histograms_file` | The same as `-histograms-file`, a path relative to the config file; the flag wins. A key without a value — exit 1 |
| `app.mode` | `local` or `real`, written exactly so (`Real` is an error, as is a key without a value). Not set — `local`. `real` marks a run against a system people use, and before the first call it requires `load.ramp` (a ramp from 0 to `rps`), otherwise exit 1; with `load.breakpoint` a ramp is needed too: it goes from 0 to `breakpoint.from` before the first search step, and without it the search does not start (exit 1). The report prints the mode under `name`, for `local` too. There is no flag for it, but a `real` run asks before the first call (see `-yes`). It also requires `load.stop_on_errors`, except for a search |
| `app.proto.files` | The `.proto` files to take services from, for a service without reflection. The paths are relative to the config file's directory. Each file must lie inside one of the `import_paths` |
| `app.proto.import_paths` | Where to look for the files and their imports, like `protoc -I`. Paths are relative to the config file's directory. Not set — that directory. Standard types (`google/protobuf/…`) need no path |
| `app.protoset` | A descriptor set file instead of `.proto` files, built with `protoc --include_imports --descriptor_set_out=FILE`. The path is relative to the config file's directory. Not together with `app.proto`; if neither is set, the methods are taken through reflection |
| `load.warmup` | The first N seconds stay out of the percentiles and out of `sent`: cold caches spoil them. Warm-up calls go to the target; the report prints them on a line `warm-up N sent (M failed), excluded from stats` — `sent` plus that equals all calls the generator tried to send. The target got all of them except those counted as unreachable and client error; `cut off` and timed-out calls may not have reached it completely: a target that does not open the HTTP/2 window (flow control) receives only the headers, and its counters may not see the call. It is part of `duration` and shorter than any call |
| `load.ramp` | Raise each call linearly from 0 to its `rps` over this time, before its `duration` begins: the run lasts `ramp` + `duration`, and `duration` means the same as before (the time at `rps`). Not set or `0s` — no ramp. Ramp calls stay out of the percentiles and out of `sent`, like the warm-up, which begins when the ramp ends; the report prints both on one line `ramp and warm-up N sent, excluded from stats`. The `pass` limits and the failure share are counted only over the hold: a target that failed during the ramp and then recovered will pass, and this is visible only on that line. The ramp starts with one call at moment 0. With `load.breakpoint` the ramp goes from 0 to `breakpoint.from` once, before the first step, and is part of its excluded window together with `settle`; later steps and the repeat of the first step start right away at their rate, without a ramp |
| `load.recovery` | Optional observation after a local unary load spike (not released). All four fields below are required together; omit the block to disable it. Not a run verdict; see Recovery after a load spike below |
| `load.recovery.call_index` | One-based index of an original call with explicit stages, an unquoted whole number (not released) |
| `load.recovery.spike_stage` | One-based index of the selected constant higher-rate stage, with adjacent equal positive baseline/post holds (not released) |
| `load.recovery.window` | Positive duration in whole microseconds, e.g. `10s`; at most 60 full post-spike windows (not released) |
| `load.recovery.tolerance_percent` | Allowed p99 growth as a percentage string, e.g. `25%`; from `0%` to `999999.999%`, at most three decimal places (not released) |
| `load.stop_on_errors` | A percentage like `5%` or `0.5%`, up to three decimal places, at most `100%`, but more than zero (`0%` is an error). The run stops when the share of failed calls of one method over the last 5 whole seconds is strictly greater than the limit and there are at least two failed calls; methods are counted each on its own, and the method is named in the stop line. A failed call is any category except `success` and `aborted`; calls that were not sent are not counted. The window is counted by the second in which a call ended and is checked once a second; the current second is not in it; the ramp and the warm-up are included. A hung target becomes visible no earlier than the first call that ended by timeout, and about `timeout` + a 5 s window later. The stop is soft, like Ctrl-C: exit 3, `incomplete`; it outranks `pass`, which then becomes `unknown/incomplete`, and `pass` and `stop_on_errors` do not depend on each other. `100%` — off: the report prints `stop_on_errors: off (100%)`, the key passes the check and stops nothing. Not set — no watching at all. Required for `app.mode: real` (except for a search); with `load.breakpoint` it is an error, since the search has its own `breakpoint.errors_limit` |
| `load.calls[].method` | The full method name: `package.Service/Method` |
| `load.calls[].rps` | Requests per second for this method |
| `load.calls[].duration` | How long to load it: `30s`, `5m`, `1h` |
| `load.calls[].stages` | A load profile instead of `rps` and `duration`: a list of `{duration, from, to}`, all three required. See "Load profile: stages"; not released |
| `load.calls[].stages[].duration` | How long the stage lasts; required, above 0; not released |
| `load.calls[].stages[].from` | The planned rate at the start of the stage, a whole number from 0; required; not released |
| `load.calls[].stages[].to` | The planned rate at its end, a whole number from 0; `from` and `to` cannot both be 0; required; not released |
| `load.calls[].timeout` | How long to wait for a reply. Not set — `2s`. Zero does not disable it, it is an error. Shorter than an hour: `59m59s` is accepted, `1h` is an error, because the histogram does not hold latency of an hour or more |
| `load.calls[].data` | The request body, see [below](#request-body). Not set — an empty message |
| `load.calls[].dataset` | A file with request bodies instead of `data`, see [below](#a-different-request-each-call-a-dataset). Not allowed together with `data` |
| `load.calls[].dataset_format` | Input format: `jsonl` (default) or `csv`. Requires a dataset; the file extension does not select the format. (not released) |
| `load.calls[].dataset_order` | `file` (not set) or `random`: the order of requests from the file; the orders that draw a record for each request are described below. Needs `dataset` |
| `load.calls[].dataset_weights` | A list of whole numbers from 0 to 9007199254740991, one per record of the file in the file's order — as `[3, 0, 1]`. Record `i` goes out `weight[i]` times as often as a record of weight 1; `0` keeps a record unused. The sum must be at least 1 and at most 9007199254740991. Needs `dataset_order: weighted`; not released |
| `load.calls[].dataset_seed` | A whole number from 0 to 9007199254740991, fixes the random order. Needs `dataset_order` set to `random`, `weighted` or `zipf`. Not set — chosen by itself and printed in the report |
| `load.calls[].dataset_reuse` | `true` (not set) or `false`: with `false` no record goes out twice over the whole process. Needs `dataset` |
| `load.calls[].templates` | `true` or `false` (not set — `false`; a key without a value is an error): turns on the substitutions `{{uuid}}` and `{{seq}}` in `data`, see [below](#a-request-that-changes-templates). Needs at least one placeholder — in its `data` or in the `data` of a step with `templates: true`; not together with `dataset` |
| `load.calls[].scenario` | The scenario's name: the call itself becomes step 1, followed by `steps`. Needs `steps`, and the other way round. The name is not empty, printed in the report as is; it must not match the method. See [below](#scenario-steps-after-a-call) |
| `load.calls[].iteration_pass` | Optional limits for one whole scenario iteration, from its scheduled start to the end of its last reached step. Only with `scenario`; not supported in a breakpoint search. (not released) |
| `load.calls[].iteration_pass.p50`, `load.calls[].iteration_pass.p99` | Maximum latency of the corresponding whole-iteration percentile: a positive duration in whole microseconds, less than 1h. (not released) |
| `load.calls[].iteration_pass.errors` | Required when setting iteration limits; maximum share of failed measured iterations, as a percentage. Warm-up is excluded. (not released) |
| `load.calls[].steps` | A non-empty list of steps after the call. Any step key except those listed below is not supported yet — an error |
| `load.calls[].expect` | Checks on fields of this call's unary reply; all must pass. (not released) |
| `load.calls[].extract` | A dictionary `name: path`: values from this call's reply, which the steps after it read as `{{extract.<name>}}`, see [below](#extract-a-value-from-an-earlier-reply). Only for a call with `steps`; the name is `[A-Za-z_][A-Za-z0-9_]*`, unique in the scenario and read by some next step. Not null and not empty |
| `load.calls[].steps[].method` | The step's method, the full name; required. Checked before the load, like the call's method |
| `load.calls[].steps[].timeout` | How long to wait for the step's reply, like `load.calls[].timeout`; not set — `2s`, not the call's timeout |
| `load.calls[].steps[].data` | The step's request body, written like `load.calls[].data` (see [below](#request-body)) and checked before the load against the step's own method; a wrong field is a config error, as for a call. Not set — an empty message. `{{…}}` in it is text only when `templates: false` or the call has no `templates: true`; see the next line. Needs reflection, or `app.proto` / `app.protoset`, as for the call's `data` |
| `load.calls[].steps[].templates` | `true` or `false` (a key without a value, and anything other than `true`/`false` — an error): `true` turns on `{{uuid}}` and `{{seq}}` in the step's `data`, see [below](#templates-in-a-step). Needs `templates: true` on the call and its own placeholder in the step's `data`. Not set: the body is plain, and braces in the `data` of a call with `templates: true` are an error — write `templates: true` on the step or `templates: false`, so that the braces go out as text |
| `load.calls[].steps[].dataset` | A file with request bodies for the step instead of its `data`, see [below](#dataset-in-a-step). Read and checked as for a call, against the step's own method. Not allowed together with the step's `data` and with `templates: true` |
| `load.calls[].steps[].dataset_format` | Input format: `jsonl` (default) or `csv`. Requires a dataset; the file extension does not select the format. (not released) |
| `load.calls[].steps[].dataset_order` | Order of the step's records or distribution for choosing them, see Dataset in a step. Needs the step's dataset. |
| `load.calls[].steps[].dataset_weights` | A list of weights, as for the call. Only for a step with `dataset_order: weighted`; not released |
| `load.calls[].steps[].dataset_seed` | Seed (0 to 9007199254740991) for random selection, as for the call. |
| `load.calls[].steps[].expect` | The same checks, on this step's own reply. (not released) |
| `load.calls[].steps[].extract` | Like `load.calls[].extract`, for the reply of the step itself: the next step reads the names as `{{extract.<name>}}`, see [below](#extract-a-value-from-an-earlier-reply). A name is taken in the scenario once: by the call or by one step |
| `load.calls[].steps[].pass` | The limits of the step's own row, with the keys of `load.calls[].pass` (see [below](#pass-limits)); the call's own `pass` judges the first step and is not inherited by the steps. A latency limit must be below the step's timeout; `p999` takes `rps` and `duration` of the call |
| `load.flows` | A list of flows: parts with their own `rps` that pass values to each other through pools, see [below](#flows-parts-with-their-own-rates). Not set — no flows. Not with `load.breakpoint` (not released) |
| `load.flows[].name` | The flow's name, printed in the report; required, not empty, unique among flows (not released) |
| `load.flows[].pools` | A dictionary `pool name: {max_records, consume}`. `max_records` — how many records the pool keeps (not set — `10000`, at most `1000000`; when full a new record replaces the oldest). `consume: true` gives each record out once, not set — `false`, records are reused. A pool nobody puts into or takes from is an error (not released) |
| `load.flows[].parts` | A non-empty list of parts. A part is an ordinary call with its own rate, and it shows as its own row in the report (not released) |
| `load.flows[].parts[].method` | The part's method, the full name; required. Checked before the load, like the call's method (not released) |
| `load.flows[].parts[].rps` | The part's rate, calls per second, as `load.calls[].rps` (not released) |
| `load.flows[].parts[].duration` | How long the part runs, as `load.calls[].duration` (not released) |
| `load.flows[].parts[].start_after` | Delay from the start of the run (for example `250ms`; default `0s`). It shifts this part, including its ramp, without shortening its duration. No ticks are attempted before it starts. Warm-up is still measured from run start. If delaying the longest plan would add more than 64 MiB of preallocated timeline counters across methods, the config is rejected. (not released) |
| `load.flows[].parts[].timeout` | How long to wait for a reply, as `load.calls[].timeout` (not released) |
| `load.flows[].parts[].templates` | `true` turns on the placeholders in `data`; required for a part with `take` (not released) |
| `load.flows[].parts[].data` | The part's request body, written like `load.calls[].data`; a part with `take` reads `{{take.<alias>.<field>}}` in it (not released) |
| `load.flows[].parts[].put` | A dictionary `pool: {field: path}`: after a successful reply the part puts these fields of the reply (a path as in `extract`) into the pool as one record. A value over 256 bytes is an error of the call, the record is not kept. All parts that put into a pool name the same fields (not released) |
| `load.flows[].parts[].take` | A dictionary `alias: pool`: before each call the part takes one record from the pool per alias (two aliases of one pool get different records) and reads its fields as `{{take.<alias>.<field>}}`. A tick that finds the pool short sends nothing and is counted in the report (not released) |
| `load.calls[].pass` | The limits the run passes or fails: `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, see [below](#pass-limits). Not set — no limits |
| `load.breakpoint.from` | The rate of the breaking-point search's first step, calls per second. A whole number from 1; a fraction is a config error (`rps must be a whole number of requests: 100.5`). Required: without it or below 1 — `invalid breakpoint: breakpoint.from: breaking-point plan: from 0, want at least 1 rps`, exit 1. The first step must measure at least 100 calls, `from` × (`hold` − `settle`); otherwise a refusal before the load: `invalid breakpoint: the first step measures 8 calls, a p99 needs 100: raise from, hold or lower settle`. With `app.mode: real` the ramp goes from 0 to `from` |
| `load.breakpoint.to` | No steps above this rate. A whole number, not less than `from` (equal to `from` — one step). Required: without it or below `from` — `invalid breakpoint: breakpoint.to: breaking-point plan: to 50 is below from 100`, exit 1. If the search reached the last step and it held, the result is `held_all` |
| `load.breakpoint.factor` | Each next step is the previous one × `factor`, rounded to a whole number and at least the previous plus 1. A number greater than 1 (`1.25`). Not set and no `step` — `1.25`. Not together with `step`. Errors: `factor 1, want over 1` and `factor and step both set; set one`, exit 1 |
| `load.breakpoint.step` | Each next step is the previous one + `step` calls per second, instead of `factor`. A whole number greater than 0 (`0` — as if not set). Not set — steps grow by `factor`. Not together with `factor`. Less than 0 — `step -5, want over 0`, exit 1 |
| `load.breakpoint.settle` | The start of each step of this length does not enter its verdict, like a warm-up. A duration with a unit (`2s`): a number without a unit is a config error. Strictly less than half of `hold`: otherwise `settle 5s, want under half the hold 10s`, exit 1. Not set — `0s`, the step is measured from the first second |
| `load.breakpoint.hold` | The length of one step. A duration with a unit (`10s`), greater than zero. Required: without it `no hold`, exit 1. How many steps and how long the search takes at worst, stderr prints before the first step: `breakpoint: up to N steps, at most T` |
| `load.breakpoint.p99_limit` | A step breaks if its p99 is clearly above this limit. A duration with a unit (`200ms`), greater than zero; less than zero — `invalid breakpoint: breakpoint.p99_limit -1s, want positive or left out`, exit 1. Not set (or `0s`) — the step breaks at the knee: its p99 is more than three times the best p99 of the held steps |
| `load.breakpoint.errors_limit` | A percentage like `1%` or `0.5%`, up to three decimal places, at most `100%`. A search step breaks if more than this share of calls failed; exactly that much is held. Not set — `1%` |
| `load.breakpoint.pass` | The limit of the breaking-point search: `held_rps`, see [below](#pass-limits). Not set — no limit |
| `export.prometheus.listen` | `host:port` on which the run serves `/metrics` while the load runs, see [below](#prometheus-metrics); port `0` takes a free one, and the chosen address is printed to stderr. Not set by default: the address comes from this key or `-metrics-listen`, and `export.prometheus` with neither is an error. An example — `127.0.0.1:9464`. **`:9464` opens the port on all interfaces without a password**, and the body holds method names and your `labels`. A key without a value — an error. Not together with `load.breakpoint` and `-dry-run` |
| `export.prometheus.linger` | How long after the run ends the endpoint serves the final values, so that the last scrape sees them. Not set — `15s`; `0` — do not hold. **`15s` delays the exit of every run; set `0` in CI.** A key without a value — an error. Only together with `export.prometheus.listen` or `-metrics-listen` |

The config is read strictly: a typo in a field name is an error with the line number; a wrong value is
an error with the call's number and its method, not a run with an empty load. `rps` is a whole number:
`10.5` is refused, not silently rounded to ten. `warmup` must be shorter than every call, otherwise not
a single measured request would be left of the call.

**Timeout and the cap on requests in flight.** If the service hangs, each method holds in flight
`rps × timeout` requests until the timeout fires, plus a margin: one request at the window's edge and
`rps × 100 ms` for the generator freeing a slot a little after the deadline. The sum over the methods
must not exceed `-max-in-flight` (5000 by default). This is checked before the start; the error names both
ways out: which timeout would fit and which cap is needed. So a hung service does not hit the cap: the run
reaches the end, and the report says how many calls got no answer within the timeout and after which sent
call the target stopped answering. If the cap still runs out, slots were held longer than the deadline by
more than 100 ms — that is the generator (short of CPU) or the sender, and the report declares the run
invalid. Next to it is printed how many slots were held past their deadline at the moment of the cap.

## Pass limits

`pass` under a call says at which values the run counts as passed:

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

All keys are in [`examples/pass.yaml`](../../examples/pass.yaml); the search's limit is in
[`examples/breakpoint.yaml`](../../examples/breakpoint.yaml).

| Key | Limit |
|---|---|
| `p50`, `p90`, `p95`, `p99`, `p999` | Latency not above the limit: a duration with a unit (`200ms`), a whole number of microseconds, greater than zero, shorter than the call's `timeout` and shorter than an hour. `errors` must be next to it: a target that instantly answers with a failure would otherwise pass the latency limit. `p999` needs 1000 measured calls: `rps` × (`duration` − `warmup`) |
| `errors` | The share of failed calls not above the limit: a percentage with a `%` sign (`1%`, `0.5%`), up to three decimal places, at most `100%`. A number without `%` is not guessed. `errors: 100%` switches off the failure check, and then the latency limits are worth nothing |
| `breakpoint.pass.held_rps` | The search must hold at least this many calls per second. A whole number, one of the steps of the search plan. `pass` under a call together with `load.breakpoint` is not allowed |

A config with a wrong `pass` is an error before the start (exit code 1), not a run without checks.
An empty `pass: {}` is also an error.

In a scenario `pass` also stands under a step, and the call's `pass` judges the head: the rules are in the
[Scenario](#scenario-steps-after-a-call) section.

**A verdict for each limit**: `pass`, `fail` or `unknown`. The report prints a `Thresholds:` block with the
worst of them and a row per limit; the JSON has the `thresholds` field.

| Outcome | Exit code |
|---|---|
| All limits `pass` | `0` |
| A finished run missed at least one limit (`fail`) | `4`, `outcome` stays `complete` |
| No `fail`, but a limit cannot be decided (`unknown`) | `2`, `thresholds_undecided` in `invalid_reasons` |
| The run is invalid or stopped | `2` or `3`, as without limits: limits do not change them |

A miss outranks an undecided limit: with `fail` and `unknown` together the code is `4`.

A limit is not decided (`unknown`) when the number cannot be trusted or is missing; the cause is from a
closed list: `incomplete` (the run was stopped), `invalid` (the run is invalid), `few_observations` (the
percentile was not measured), `run_limit` (the search hit its own limit of the run), `generator` (the
generator was late), `stream` (calls waited for a free stream), `client_errors` (client failures decide it,
not the target), `nothing_sent` (not a single call was sent), `censored` (the tail holds calls with no answer
within the timeout; the value is only a lower bound, not above the limit).

- Latency is compared in nanoseconds by the lowest value of the histogram bucket the percentile fell into:
  the report and the JSON (`value.ns`) carry the top of the bucket, no more than 0.1% higher. The limit is
  broken only when that lowest value is above it, so calls exactly at the limit pass, although the printed
  value may be a bit above (100.008 ms against `p99: 100ms` — `pass`). A script that compares `value.ns` with
  the limit itself may disagree with the verdict at this edge. `value.us` (cut to the microsecond) next to a
  `fail` may equal `limit_us`. A lower bound above the limit is `fail`: the real value is even larger. The
  test `TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent` in `pkg/metrics` holds both 0.1% bounds: bucket
  edges up to an hour, the worst error 0.0977% — [measurements](../measurements.md).
- The share counts all failed calls and the calls not sent because of the lack of a connection, out of all
  counted calls. For `fail` only failures that the target decided are taken: requests rejected by the client,
  client errors and bad responses say nothing about the target.
- The limit line does not contradict the verdict: if the value rounded to three significant digits would land
  on the other side of the printed limit, the exact one is printed. Next to FAIL it is the first of three that
  is above the limit: three significant digits, the value in whole microseconds (to the nearest; a lower bound
  rounds down), the value to the nanosecond (`100.4us` at a `100us` limit). A share next to FAIL is rounded to
  the nearest, not up: the first of 1, 2, 3 digits after the point is taken at which the number is above the
  limit (`1.004%` at a `1%` limit); if three digits are not enough, `> ` is printed with the limit as written
  (`> 1%`).

## Access to the service

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # paths are relative to the config file
  cert: certs/client.pem
  key: certs/client.key
  server_name: payments.internal
  metadata:
    authorization: Bearer ${PAYMENTS_TOKEN}
    x-api-key: ${PAYMENTS_KEY}
```

**Secrets.** `${NAME}` is substituted from an environment variable, including inside a value:
`Bearer ${TOKEN}`. A variable that is not set or set empty is an error before the start, naming it. Otherwise
a `Bearer ` with no token would go out, and the run would show 100% failures as the target's fault. To write
`${` literally, double the dollar: `$${`. A single `$` stays as it is. Substitution works only in
`app.metadata`: in `data`, `target` and the other fields `${NAME}` goes out as written. There is no flag for
headers, so the token gets into neither `ps` nor the shell history. The tool prints header values nowhere: not
in the report, not during the run, not in errors.

**A token from a file.** `${file:PATH}` is replaced with the file's content, including inside a value:
`Bearer ${file:token.txt}`. PATH is everything up to the first `}`, as written, without `${NAME}` and without
`~`; a relative path is taken from the config's directory. Exactly one line break at the end of the file is
cut, spaces stay. An empty file, a line break inside, a byte outside printable ASCII, a file larger than
64 KiB, a directory, and a file that cannot be read are errors; the message names the header and the file,
never the value. `user-agent` cannot come from a file. The file's permissions are not checked. `-fake` does
not read files, and the dry run prints `${file:PATH}` where the value would be.

With `app.metadata_refresh` the files are re-read at this interval during the run, and the new value goes
with the calls made after the read; a call in flight and a stream opened before it keep the old value. A
failed read is not applied: the last good value stays in use, the run goes on, and the exit code does not
change. One line on stderr at the first failure; the report counts them all:
`metadata refresh: every 5m0s, 12 reads, 3 changed, 0 failed`, and on failures
`…; the last good value stayed in use; last error: …`. The counters run from the connection; reflection is
on. An expired token shows as `Unauthenticated` from the target: for a long run set
`load.stop_on_errors`. Write the token atomically (rename), as k8s and gcloud do: a file rewritten in place
can be read half-done; half a token is printable ASCII, the target answers `Unauthenticated`, and that is
visible in the report.

**Headers.** Names are lowercased, as HTTP/2 carries them. A config error before the start: a key starting
with `grpc-` (gRPC reserves it), pseudo-headers such as `:path`, `content-type` and `te` (the transport writes them itself), `connection`, `keep-alive`,
`proxy-connection`, `transfer-encoding`, `upgrade` (HTTP/2 has none of them), a value outside printable ASCII.
`user-agent` is allowed: the target sees one header, your value followed by ` grpc-go/<version>`. The same
headers and certificate go into the method check before the start. If the target answered `Unauthenticated`
there and headers are set, the run will not start: "target rejected credentials". `PermissionDenied` does not
stop the run: the token was accepted and may work for calls while not admitting to reflection; the methods are
marked unchecked. `Unauthenticated` without headers does not stop it either, and a note says: "target requires
credentials; app.metadata is not set".

**Binary headers** (not released). A key ending in `-bin` (in any letter case) takes its value as Base64: the
standard alphabet with padding, no spaces or line breaks; the target receives the decoded bytes. An empty
string is a header with zero bytes.

```yaml
app:
  metadata:
    X-Trace-Bin: "AP+A"
    x-context-bin: "${TRACE_CONTEXT}"
```

The whole value is assembled first (text, `${NAME}`, `${file:PATH}`) and decoded once. Anything else, such as
`AQ` without padding, `_w==` or a space, is a config error naming the key before the connection; with
`metadata_refresh` it is a failed read, and the last good headers stay in use. The rules of a file stay: an
empty file is an error. In `-dry-run` the metadata line shows `x-trace-bin: <binary>`, and a reply or message
that echoes the value, decoded or in Base64, shows `<binary>` or the `${NAME}` in its place.

**Certificates.** `ca` replaces the system roots rather than being added to them. Checking the target's
certificate cannot be switched off by anything. `server_name` changes only the name the certificate is checked
against, which also goes into SNI; `:authority` stays the address from `target`. A password-protected key is not
supported: decrypt it beforehand.

**Virtual host.** `authority` sets the `:authority` of every call, reflection included, on every connection.
It is never resolved or dialed: the connection still goes to `target`. With TLS `server_name` is required, and
the certificate is checked against it alone. An ingress listening on `127.0.0.1:50051` and routing
`orders.example.test` (not released):

```yaml
app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  authority: orders.example.test
```

**Connections.** By default the generator holds one connection to one address. If DNS returns several addresses,
or the target sits behind an L4 balancer, only one backend is loaded, and the report will not show it.
`app.connections: N` opens N connections. A name that DNS expands into M addresses is resolved once before the
start, and connection i goes to address i mod M: three connections over two addresses give two and one. An
address that the target does not serve (`localhost` resolving to `::1` while the server listens only on
`127.0.0.1`) stops the start and is named in the error: give its IP. The report's block shows per connection the
address, calls, failure share and p99, so a dead or slow backend behind a name is not averaged away. There are
no call retries. The service config from the service is ignored: the retries and the balancing policy from it
are not applied. A production client that applies them will see other categories and p99.

**Connection idle.** `app.idle_timeout` — after how long without a single call on a connection the client closes
it; the next call opens the connection again and waits for it. Not set — 30 minutes, the grpc-go default. The key is
a duration (`50s`, `1m30s`), at least `1s`: `0s` and negative values are errors (you cannot turn it off; remove the
key), and a bare number is also an error. It cannot be shorter than `-connect-timeout` (10s by default): otherwise the
timer would cut the first connection; that is an error before the start, in `-dry-run` too. With `-fake` the key is
accepted and changes nothing. Set it below the idle limit of the proxy or balancer in front of the target: ALB, nginx
and envoy each have their own limit, check your setting. Otherwise the proxy closes the connection silently, and the
client learns of it only at the next call. With `connections: N` each connection has its own timer, and calls go in
turn: a connection gets 1/N of the calls, and its pauses are N times longer. With `connections: 1` and a name from DNS,
leaving idle re-resolves the name and may land on another address. The value is printed in the `settings:` line
(`idle_timeout 50s`) and is in the JSON as `settings.idle_timeout_us`.

The report says how connections were closed, with two lines in `notes`: `closed with no call on it:` — closed with no
call on them at all, split into those closed by our `app.idle_timeout` and those closed by the other side or the network,
and `closed while calls were on it:` — closed with calls on them. A part that is zero is not printed, and if there were no
closes there is no line. If the key is not set, our closes are labelled `by the default idle timeout 30m0s`. A connection
that the other side closed before the first byte it sent (a refused connection, a failed handshake) is not counted in any
counter; a connection that was told to wind down (GOAWAY) while a call was on it is counted as closed with calls on it, in
whatever order the close and the end of the call arrived. For a close by the other side the line names the shortest idle
period after which it happened, and advises setting `app.idle_timeout` below that value: `set app.idle_timeout below 59s`.
The advice is given only if a value below it is accepted: the rounded idle period is more than `1s` and more than
`-connect-timeout`, and your own `app.idle_timeout` is not below it; otherwise there is no advice. The number is rounded
down so that the advice does not overstate the limit. The same counters are in the JSON: `connections.closed_*` for a run,
the top-level `closes` for a search (one count for the whole search; its runs in `breakpoint.runs` do not have them).

**Keepalive** (not released). A call may get no data for minutes; pings let the client notice a dead connection during that silence. Pings add traffic, and the other side may close a connection that pings too often.

```yaml
app:
  keepalive:
    time: 6m
    timeout: 20s
    permit_without_stream: false
    server_min_time: 5m
```

Without the block nothing changes. `time` is required in the block; durations carry a unit and are positive; `time` below `10s` or below `server_min_time` is an error before the start, in `-dry-run` too, and the message shows the minimum that applied. `server_min_time` is your word about the policy of the service or proxy: it is never sent and nothing can verify it. Its default `5m` is the default of a grpc-go server.

By default a connection with no call on it is not pinged. Before setting `permit_without_stream: true`, confirm that the other side allows pings without calls: a grpc-go server does not by default. `app.idle_timeout` still applies and may close a connection before its first ping. `app.keepalive` applies to every connection that carries the load, and the reflection requests made over such a connection share it.

If the other side answers with GOAWAY `ENHANCE_YOUR_CALM` and `too_many_pings`, the text report says once that it rejected the ping policy (also in `notes` of the search JSON), even if the client reconnected. After such a refusal grpc-go doubles the ping interval for the following connections, so the run does not keep the `time` you wrote. Increase `time`, turn `permit_without_stream` off, or remove the block. No other closing reason and no ping timeout produces this line.

**Errors before the start.** Everything that can be known before a run — exit code 1 and not a single call to the target:
a file not found or not PEM, a certificate that does not match the key, a target's certificate that has expired or does not
name the address (the hint is `server_name`), the target closed the connection right after the handshake (it did not accept
the client certificate), TLS on while the target has none, or the other way round.

## Request body

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
        currency: USD                         # enum — by name
        filter:
          since: "2026-01-01T00:00:00Z"       # google.protobuf.Timestamp
```

`data` is plain YAML in the shape of the message. The tool takes the schema from the service through server
reflection; no `.proto` is needed. The body is built once before the start, and any error in it — an unknown
field, a wrong type, a method that does not exist — is seen at once, with the method's and the field's name,
before the first request. No `data` — an empty message goes out, and reflection is not needed for such a method.

**One body per method.** All calls of a method go out with the same `data`. For a write with an idempotency key this
means the first call creates the record, and all the following ones take the retry path: the target returns the
already stored reply. That path is what gets measured, not the creation of the record. You need a new key in every
request — `templates: true` and `{{uuid}}` (see [below](#a-request-that-changes-templates)); you need a set of fields
that differs each time — a [dataset](#a-different-request-each-call-a-dataset).

The value rules are the standard protobuf JSON rules (`protojson`):

- a field name — as in the `.proto` (`wallet_id`) or in the JSON form (`walletId`);
- an enum — by name; `Timestamp`, `Duration` — as a string in their format;
- `int64` and `uint64` arrive exactly, including values above 2^53 (snowflake IDs, sums in minimal units): a number
  never passes through a float;
- a number with a leading zero (`0123`, `007`) is a config error: YAML would read it as octal. If you mean zero,
  write it as a string, `"0123"`;
- **`bytes` — a base64 string.** `signature: abcd` is not the four bytes `abcd` but three other bytes: `abcd` is by
  itself valid base64, and there is no error. Four bytes `abcd` are written as `signature: YWJjZA==`.

**Checking the methods.** Each method in the config is checked against the service before the start: a typo in the
name, or a method the service does not have, is an error before the first request, not a run where every call fails
with `Unimplemented`. If reflection is off on the service, a method with `data` will not start — the error says so
directly. A method without `data` works without reflection too: there is nothing to check it against, and a warning
is printed about it — in stderr before the run and once more as a line in the report. The warning says why the check
failed: reflection is off, it answered with a refusal, or it did not answer at all.

## A request that changes: templates

```yaml
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # an int64 field: the request's number
        idempotency_key: "key-{{uuid}}"    # a string: a new uuid in every request
        comment: "load-{{seq}}"
```

`templates: true` turns on two placeholders in `data`: `{{uuid}}` — a random version-4 uuid, lowercase letters,
36 characters; `{{seq}}` — the request number of this call, from 1. Any other `{{...}}` (`{{nope}}`, `{{ uuid }}` with
spaces) is a config error with the path of the field. Without `templates: true` the braces go out as text.
`templates: true` without a single placeholder is also an error. The body is built for each request, after its moment
in the schedule; the build time goes into the start latency.

More placeholders, written exactly (no spaces; a malformed one, such as `{{int:5:1}}`, is a config error):

| Placeholder | What the request gets | Where |
|---|---|---|
| `{{seq+1000000}}` | `seq` plus the offset (1 to 2^62): generators with different offsets never repeat a number | as `{{seq}}` |
| `{{int:1:100}}` | a random whole number from 1 to 100, both ends included; a number from -2^63 to 2^63-1 | a string, or a number field the whole range fits |
| `{{str:16}}` | 16 random characters `a-z`, `A-Z`, `0-9`; the length is 1 to 1024 | a string |
| `{{now}}` | the time of the request in UTC, `2026-01-31T12:00:00Z` | a string |
| `{{now:unix}}`, `{{now:unixms}}` | the time as whole seconds or milliseconds since 1970 | a string, or a 64-bit number field |

Random values are not secret: do not use them as keys or passwords. In a 32-bit field the offset takes from its room:
`{{seq+1000}}` in an `int32` holds up to 2147483647 − 1000 requests, and an offset as large as the field is an error.

- **Write the placeholder in quotes.** `'{{seq}}'` is a string; without quotes YAML reads `{{` as the start of a
  mapping, and that is a YAML parse error.
- **A string** accepts placeholders anywhere in the text and at any depth (a nested message, `repeated`, a `map`
  value). Two `{{uuid}}` in one body are two different values; `{{seq}}` is the same number throughout the request.
  A string consisting only of `"{{seq}}"` in a string field is text.
- **A number** accepts only a whole `"{{seq}}"`, `"{{seq+N}}"` or `"{{int:MIN:MAX}}"` in quotes (and `"{{now:unix}}"` in a 64-bit field); `int64` arrives exactly. `{{uuid}}`, `{{str:N}}` and text around a placeholder in a number are an error.
- **Anything else is an error**, with the method and the path `data.<field>`: `bool`, enum, `bytes`, `float`/`double`,
  a message field, well-known types (`google.protobuf.*`), a `map` key.
- **`seq` starts from 1 in every run**, and in `-dry-run` (it sends request number 1). It counts the requests handed to
  the sender, the ramp and the warm-up included; in a search the count runs through all the steps. A key unique across
  runs gets `{{uuid}}`, not `{{seq}}`.
- **A 32-bit field** (`int32`, `sint32`, `sfixed32` — up to 2147483647; `uint32`, `fixed32` — up to 4294967295) does not
  wrap silently: a plan that hands out more requests than the field holds is refused before the first request (exit 1,
  with the method, the limit and the number of requests in the message). If the number still reaches the limit (a search
  step), the request is not built, and the run ends softly, like Ctrl-C (exit 3, `stop_reason: seq_overflow`), and the
  report is printed. Put `{{seq}}` into a 64-bit number or a string.
- **`-fake`** counts the numbers and does not build the body (an empty message, no error); the placeholder syntax is
  checked there too.

Under the method's row the report writes `data: templated, seq uuid (last seq 7, ramp and warm-up counted)`. In the JSON
this is `methods[].templates` — an **object** `{"placeholders": ["seq", "uuid"], "last_seq": 7}`, not a list; `null` —
the call has no templates.

### Templates in a step

A scenario step turns on placeholders with its own `templates: true`; the call also needs `templates: true`, because the
counter lives on the call.

```yaml
    - method: orders.v1.OrderService/Create
      rps: 100
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"
      scenario: create-and-pay
      steps:
        - method: orders.v1.OrderService/Pay
          templates: true
          data:
            order_id: "{{seq}}"
            payment_key: "{{uuid}}"
```

- **One `{{seq}}` for the whole iteration.** The call and each step of one iteration carry one number: "order 5 created,
  order 5 paid". The counter moves once per sent iteration, not per step. `{{uuid}}` is new each time a body is built, so
  two steps do not share one.
- **The rules are the same as for the call:** an unknown `{{…}}` or braces in a key is an error with the path
  `load.calls[i].steps[k].data…`; a field where a placeholder does not fit is an error before the run, with the step's
  method and its place; `templates: true` on a step without its own placeholder is an error.
- **A call may be a template for the sake of its steps:** `templates: true` on the call counts the placeholders of its
  steps, so a call without its own is then allowed.
- **Braces in a step without the `templates` key** of a call with `templates: true` is an error: most likely they were meant
  as a template. `templates: false` sends them as text. For a call without `templates: true` the braces in a step are text.
- **A 32-bit field in a step** is held within its limit in the same way. The call's limit is the narrowest across its `data`
  and steps; the refusal before the run and the line about a run stopped by the limit name the step with the narrowest field
  (`steps[k]`). In the JSON `seq_overflow.method` is still the call's method.
- **A step's body is built in the worker** after the end of the previous step; the build time goes into the step's start
  latency. `-dry-run` sends one iteration of the scenario: the call and its steps in order (see "Check before the load" below).

### Check unary replies (not released)

A gRPC `OK` need not mean the reply is useful. Add `expect` to a call or scenario step to check protobuf field paths. A scalar tests typed equality (no conversion from strings to numbers); an enum accepts an exact name or a declared numeric value. Use `not_empty: true` for strings, bytes, repeated fields and maps. Use `regex` for a Go regular expression on a string: it searches without Unicode normalization; add `^` and `$` for a whole-string match.

A missing optional field or intermediate message fails the check. A proto3 scalar without presence uses its default value. Transport failures and replies over `app.max_response_size` are not checked. If a step uses `extract`, extraction must succeed first. A failed check ends the iteration without sending the next step; the RPC latency excludes the check.

Try the [reference stand example](../../examples/expect.yaml) with `make stand` running in another terminal. It accepts a balance of 1000; change the expected amount to 999 to see a `bad response` with `expect amount equal`. A reply failing several rules counts as one bad response.

```sh
leettest -c examples/expect.yaml
```

To check the field paths offline against the bundled descriptor before starting the stand:

```sh
leettest check -c examples/expect.yaml
```

### Extract: a value from an earlier reply

A step can send what an earlier reply of its own iteration held: "create a wallet, then transfer from it".
A call or step names the fields of its reply with the `extract` key, and the next step writes them into its
`data` as `{{extract.<name>}}`.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      templates: true
      data:
        wallet_id: "wallet-{{seq}}"
      extract:
        wallet: wallet_id
        funds: amount
      scenario: pay
      steps:
        - method: wallet.v1.WalletService/Transfer
          templates: true
          data:
            from: "{{extract.wallet}}"
            amount: "{{extract.funds}}"
```

A working example on the reference stand — [`examples/ru/scenario-extract.yaml`](../../examples/ru/scenario-extract.yaml).

- **The path** — field names separated by dots, into the method's reply (`balance.amount` is a message field);
  each name is matched by its JSON name, then by its proto name, the same way `data` keys are matched. It is
  checked before the load against the method's schema, so a typo is a config error with the path, not a bad reply
  in the middle of the load. Needs reflection or `app.proto` / `app.protoset`.
- **Where the path may lead:** a string, a bool, any integer, `float`, `double` or an enum. Not allowed: a repeated
  field, a map, a message (name one of its fields instead) and `bytes`, and also a path through a repeated field or
  a map. A path may go through a message.
- **The value is text:** a string as it is, an integer in decimal, a bool as `true`/`false`, an enum by the name of
  its value (a number that is not in the schema — in decimal), `float` and `double` with the fewest digits that read
  back to the same number.
- **Where it is substituted.** A string field takes `{{extract.<name>}}` among other text and placeholders. A numeric
  field takes only a whole `"{{extract.<name>}}"`, and only from an integer that always fits: the same sign and no
  wider (`uint32` into `int64` fits; `int64` into `int32`, `uint64` into `int64`, a signed into an unsigned, and any
  float — do not). So a value is never cut or wrapped, and a combination where that is possible is refused before the
  load. A bool, enum, float or bytes field does not take a placeholder, as before.
- **A step needs `templates: true`** (and the call too), as for `{{seq}}`; `{{extract.<name>}}` in a step without it is
  text, and a name nobody reads is an error, which is what catches this mistake. A step reads only names that an earlier
  step (or the call) extracted: its own name, a later one and an unknown one are errors.
- **Values live within one iteration.** They are not shared between iterations, and only the iteration that got the
  reply uses it. A call without `steps` has nobody to read its extract.
- **A reply without the value.** If the field of the path is missing from the reply, or the reply does not decode, the
  step is `bad response`: the reply came, but the client cannot use it. The iteration ends there: the step "failed here"
  in the scenario block, the later steps are not reached. The code stays the `OK` the target sent (in the codes line —
  "sent by the target", in the JSON — `from_target: true`); the error text is `extract <name>: <path> not in the response`.
  The proto3 rule holds: a field that holds zero is not sent over the wire and counts as missing, except a `proto3 optional`
  field that is set (then `0` is the value). If one field arrived twice, the last one is taken. If every call of a method
  answered this way, the run is invalid, and the report says that extract found nothing.
- **The cost.** A step with extract keeps its reply and parses it in the worker; a call without `extract` pays nothing.
  The parsing and the building of the next body go into that step's start latency, as with any template.
- `methods[].templates.placeholders` stays `seq` and `uuid`: the extract names are not listed, and a call that is a
  template only for their sake shows an empty list.

### Dataset in a step

A step takes its body from a file, as a call does.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      scenario: pay-and-check
      steps:
        - method: wallet.v1.WalletService/Transfer
          dataset: transfers.jsonl
          dataset_order: random
          dataset_seed: 42
```

- **The same file rules as for a call:** one JSON per line by default, a relative path is taken from the config's directory, and
  each line is checked before the load against the step's own method; an error names `load.calls[i].steps[k].dataset:
  transfers.jsonl:3` and does not print the line.
- **A step has its own position in the file**, separate from the call's position. It moves once per sent iteration, not
  per reached step: iteration 5 takes the fifth record, even if iteration 4 failed before the step.
- **Together with the step's `data` or `templates: true` on it, it is not allowed.** File records are not substituted: for
  a call with `templates: true` a record with `{{` is an error with its line number; write `templates: false` on the step
  so that the braces go out as text.
- **`dataset_reuse: false` in a step is not supported yet**, as are `rps` and `duration`.
- **In the report** the step's method row carries a dataset line and `methods[].dataset`. JSON `used` counts distinct assigned records; `used_max` is the most assignments to one record. Neither counts steps reached.

For a step, weighted and Zipf selection (not released) use exactly the call’s rules below: each handed-out iteration draws one record with replacement, even if the step is never reached. Each step has its own seed and draws. In a step report for either order, the text counts iterations assigned records; JSON counts distinct assigned records in `used` and the largest number of assignments to one record in `used_max`. Neither count means the step sent a request.

## A different request each call: a dataset

For a CSV dataset, set the format on the call or step that owns the file:

```yaml
      dataset: wallets.csv
      dataset_format: csv
```

```csv
wallet_id,currency
w-1,USD
w-2,EUR
```

The first CSV record gives the top-level protobuf field names (proto or JSON spelling). A column name must identify exactly one field. Each later record is one request. Quote a field containing a comma, quote or newline; double quotes inside a quoted field. Types come from the schema: `001` stays text in a string field, integers are read in base ten without rounding, booleans are `true` or `false`, enums use names and bytes use base64. Use JSONL for nested, repeated or map fields, or request types with special protobuf JSON mappings (such as wrappers, timestamps or Any). An error names the physical line where the invalid record starts; header errors name its starting line. The file extension does not change the default JSONL format.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
```

`dataset` is a file with request bodies, one JSON per line by default, in the same form as `data`. A relative path is counted from
the config file's directory. The first request goes out with the first line, the second with the second, and after the
last line it starts again from the first. Empty lines are skipped. The file is read, and each line is checked against the
method's message before the start — by the `data` rules and through reflection; an error names the line, `wallets.jsonl:3`,
and never prints what is written in it. A file with no requests is an error.

Under the method's row the report says how much of the file was used:
`data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`. This is how many times a request was handed to the
sender, not what the target saw: a request that stands twice in the file goes out twice, and a call that did not reach the
target is counted too. In the breaking-point search each step continues from where the previous one ended, and the line
counts the whole search.

`dataset_order: random` hands out requests in random order: each pass over the file is a new permutation in which every
request goes out once, so the figures above stay the same. The line then ends with the words `, random order, seed 42`.
To repeat a run, write that number into `dataset_seed` (a whole number from 0 to 9007199254740991): the same seed, file and
number of requests give the same order. If it is not set, the seed is chosen at the start, and each call has its own.

`dataset_reuse: false` sends each record at most once, per call and for the whole process: the warm-up, each step of the search
and each connection take records from one count (two calls with one file are two counts). The line then reads
`data: 3 of 3 requests from wallets.jsonl, each at most once`. A run that the file does not cover is refused before sending,
with both numbers. A search that needs a record when the file has no more of them stops as on Ctrl+C (exit code 3): the running
step is not judged, and the report names the file and the rate. Only one process: records are not shared between machines, and
a stop leaves records unsent.

### A record chosen by weight (not released)

`dataset_order: weighted` and `dataset_order: zipf` draw a record for each request instead of walking the file, so one
record can go out many times and another never. Both need `dataset_reuse` left out or `true`: with `false` every record is
handed out at most once, which contradicts a draw. For a scenario step, the draw is assigned per iteration instead of per request sent.

`dataset_weights` is the list of weights for `weighted`, one whole number per record, in the file's order. A record goes out
as often as its weight divided by the sum of them all: `[3, 0, 1]` over three records sends the first in 3 of 4 requests,
never the second, the third in 1 of 4. Weights that are all equal give the uniform order with replacement — unlike
`random`, which hands every record out exactly once per pass.

`zipf` needs no weights: rank 1 is the file's first line, and the share of a record falls with its rank (the exponent is
fixed at 1). Over three records the shares are 6/11, 3/11 and 2/11. The file is never sorted by anything but the lines as
they stand.

Both orders use the same seed rules as `random`: `dataset_seed` fixes the draws (a whole number from 0 to
9007199254740991), and if it is not set the seed is chosen at the start and printed. The same version, file, order, weights
and seed give the same record at the same place in the sequence whatever the number of connections; one call keeps one
sequence across the warm-up and the steps of the search, two calls keep their own. The line gives the requests that
drew a record (warm-up included), the size of the file, the mode and the seed:
`data: 1200 requests drawn with replacement from wallets.jsonl (records in the file: 4), weighted order, seed 42`.
It does not say how much of the file went out, nor what the target received; in JSON `methods[].dataset.used` and `used_max`
are counted record by record. In JSON `methods[].dataset.order` is then `weighted` or `zipf` and `seed` is the seed of the draws.

A weight that is not a whole number, a list whose length differs from the file's, a list of nothing but zeros, weights
without `dataset_order: weighted` or an order without weights stop the run before it starts, naming the call and the index
of the weight — never a record's body.

## Load profile: stages (not released)

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      stages:
        - {duration: 2s, from: 10, to: 10}
        - {duration: 1s, from: 50, to: 50}
        - {duration: 2s, from: 50, to: 10}
        - {duration: 2s, from: 10, to: 10}
```

Equal `from` and `to` hold a rate; unequal ones change it linearly. A stage beginning at another rate jumps to it at once. The example plans 150 requests in 7 s. Each call has its own stages; all calls start together. A stage plans `duration × (from + to) / 2` requests (duration in seconds), rounded up, and begins with a tick: short stages can therefore plan more than the written rates suggest. Read `planned`.

Refused with exit 1 before anything is sent: an empty list, missing or unknown keys, `from` and `to` both 0, negative or fractional rate, nonpositive duration, more than 100 stages in the run, `rps` or `duration` beside `stages`, nonzero `load.ramp`, `load.breakpoint`, `app.mode: real`. `load.warmup` must be shorter than the total duration of every call; it is part of the stages, not extra time. `pass` judges only measured calls (including all measured stages).

A scenario can have stages on its head. Rates are **iterations per second**; all the steps of an iteration use its head's planned tick for stage attribution and warm-up. To check a complete example locally, without sending anything:

```sh
leettest check -c examples/scenario-stages.yaml
```

The report has a row per stage. `planned` is the full schedule; with warm-up, `measured_planned` counts only ticks at or after its end (including exactly at the boundary). `sent`, `failed`, `samples` and p95 exclude warm-up. Use `measured_planned - sent` when warm-up is set, otherwise `planned - sent`, to see planned measured ticks not sent. Each call belongs to its original planned tick, even if sent or answered later. `complete` means the interval passed, `partial` that the run stopped inside it, and `pending` that it stopped before it; this says nothing of delivery or target capacity. `sent/s` for a method is an average over the measured run, not a held rate. `*` marks a p95 with fewer than 20 samples, `-` no samples, `>` a lower bound. Refused calls and first steps that never went out have no latency sample; censored observations retain their bounds.

For a scenario, `started` (`sent` in JSON) counts iterations whose first step was not marked not sent, `failed` counts started ones ending neither in success nor abort, and `iteration results` counts all measured results including an unsent first step. p95 uses the entire iteration, never an average of step percentiles. Per-RPC method rows remain separate.

JSON (not released): `methods[].profile` for a plain call, `scenarios[].profile` for whole iterations, see "JSON fields".

## Scenario: steps after a call

```yaml
load:
  calls:
    - method: pay.v1.Wallet/Check
      rps: 40
      duration: 1m
      scenario: pay
      steps:
        - method: pay.v1.Wallet/Transfer
          timeout: 500ms
          data: {from: wallet-1, to: wallet-2, amount: 100}
        - method: pay.v1.Wallet/History
```

The unit of the schedule is the iteration, not the call: `rps` is iterations per second. An iteration sends the call (step 1),
then the steps in order; a step goes after the end of the previous one. If a step failed, was not sent, or was interrupted, there
are no further steps in that iteration. A step's message is its `data`, the same in every iteration; without `data` it is the
empty message of its method: a target that needs fields will answer `request_error`, and under the `request_error` rule the run
becomes invalid. The methods of the steps are checked before the load, as the methods of the calls are, and a step's `data` is
checked against its own method: a typo in a step's method or field is a config error.

The waiting in flight is counted as the sum of the step timeouts (`rps` × Σ step timeouts); if it is above `-max-in-flight`, the run
does not start, and the one suggestion is `-max-in-flight <N>`.

**`pass` in a scenario** is a limit per row, not per iteration. The call's `pass` judges the head, step 1; the steps do not inherit it;
`steps[].pass` judges the row of its own step. The keys and checks are as for a call (see [Pass limits](#pass-limits)), with two
changes for a step: a latency limit must be below the step's own `timeout`, and `p999` takes `rps` and `duration` of the call. The
limits are checked in the config's order: the head, its steps, the next call; the `method` of a limit in the report and in the JSON is
the key of the row it judged (see below). The `errors` share of a step is counted over the calls that reached that step: iterations that
failed earlier lie in the scenario block, not in the step's share. For a step that no call reached there is nothing to judge: `unknown`,
`nothing_sent`, exit code `2`. Whole-iteration limits are set with `iteration_pass` beside `scenario`, not under `steps`. The supported keys are `p50`, `p99` and mandatory `errors`. Latency uses the measured iteration distribution (tick to the end of the last step), not the sum of step percentiles. Limits are positive whole microseconds below 1h. Each measured iteration counts once, including a failure of any step or loss to the connection; warm-up does not count. Client-side failures cannot establish a target-side miss; aborted iterations or ambiguous generator/stream losses leave limits unknown. These limits follow the RPC row limits; they are not supported in a breakpoint search.

The breaking-point search can take a scenario (`load.breakpoint` with a scenario call, see [search](report.md#breaking-point-search));
then `breakpoint.p99_limit` and a `pass` on the call or its steps are refused, and the search's limit is `breakpoint.pass.held_rps`. The
live screen and the Prometheus metrics do not show a scenario; it is visible only in the report.

A method that occurs in the run more than once (in several steps, in a step and in an ordinary call) gets rows with the key
`<method> (<scenario>, step <n>)`, `n` from 1; the head is step 1. An ordinary call can also repeat: the first stays just the method,
the following ones get the key `<method> (call <k>)`, `k` — the number among the ordinary calls of the method, from 1. Swapping two
ordinary calls changes which of them is the bare one: a comparison with the earlier run pairs the rows differently. The key appears in
the method table, in the scenario block, in `methods[].method`, `scenarios[].steps[].method`, `stop.method` and in the `method` label of
the Prometheus metrics; the gRPC method path is in `methods[].grpc_method`. A known limit: a long key shifts the table's columns, but it
does not change the width of a column.

In the text report, after the method table comes the scenario block: the iterations and their outcomes, the latency of an iteration (from the
schedule tick to the end of the last step; the p99 is not printed while the observations are fewer than the minimum), and a line for each
step: how many iterations reached the step, how many failed on it, were interrupted, were not sent and did not arrive. The latency of a step
is counted from the end of the previous step. The steps' methods stay ordinary rows of the method table, but without their own plan. In the
totals `sent` counts the calls of the steps, and `scheduled` counts the iterations; "at N rps scheduled" in the warning about lag is also the
rate of iterations, while the window counts the calls of the steps.

## Flows: parts with their own rates

```yaml
load:
  flows:
    - name: wallets
      pools:
        wallets: {max_records: 1000}
      parts:
        - method: wallet.v1.WalletService/GetBalance
          rps: 40
          duration: 1m
          templates: true
          data: {wallet_id: "wallet-{{seq}}"}
          put:
            wallets: {id: wallet_id, funds: amount}
        - method: wallet.v1.WalletService/Transfer
          rps: 20
          duration: 1m
          templates: true
          take: {from: wallets, to: wallets}
          data:
            from: "{{take.from.id}}"
            to: "{{take.to.id}}"
            amount: "{{take.from.funds}}"
```

A working example on the reference stand — [`examples/flows.yaml`](../../examples/flows.yaml). Old configs without `flows` are
not changed.

A part is a call with its own `rps`. Unlike a scenario (one rate for the whole chain, values live within one iteration), parts
run independently and exchange values through a **pool**: a part with `put` adds a record to it after each successful reply, a
part with `take` reads records from it. Each part is its own row in the report.

- **Memory.** A pool keeps at most `max_records` records (default 10000, at most 1000000); a full pool replaces its oldest
  record. A value is at most 256 bytes. All pools together may hold at most 256 MiB by the worst case, otherwise the config is
  refused before the load.
- **Records.** By default a record can be taken again and again; with `consume: true` once. Two aliases of one part get different
  records.
- **A failed `put`-part call** puts nothing (a failure, a reply without the field or a value over 256 bytes: the last two are
  counted as `bad_response`).
- **An empty pool.** A tick of a `take`-part that finds too few records is skipped, not waited for, and is counted in the pool line
  of the report (`ticks skipped (no record)`) and in the JSON field `empty`. If a pool never got a record, or a
  part found too few at every tick and sent nothing, the run is invalid (exit code 2, `flow_starved` in `invalid_reasons`).
- **Not supported:** breaking-point search with flows (`load.breakpoint` with `flows` is an error).
- `-dry-run` checks the methods and bodies of the parts against the schema and sends none of them. `-fake` runs flows without pools.
- **Secrets.** Values from replies are not printed to the report, the logs or the JSON; the report has only counts.

The report prints a block per flow: `pool wallets: 40 put, 76 taken, 0 replaced, 2 ticks skipped (no record), most held 40 of 100`.

## Flags

`leettest -h` lists the commands and run flags. `leettest help compare` prints help for one command without running it. `leettest version` is the same offline version query as `leettest -version`. A close but unrecognized command gets a suggestion, never an automatic execution.

Misspelled configuration keys receive a suggestion only for a known closed configuration object. A local-schema method typo or a typo in a service already resolved through reflection can receive a suggestion for a known method. No new discovery requests are made for suggestions.

Enable shell completion for the current terminal session (the script reads no configuration and sends no RPCs):

Bash:

```bash
source <(leettest completion bash)
```

Zsh:

```zsh
autoload -Uz compinit
compinit
source <(leettest completion zsh)
```

Fish:

```fish
leettest completion fish | source
```

| Flag | What it does |
|---|---|
| `-c` | The path to the config |
| `-output` | The report's format on stdout: `text` (the default) or `json` for scripts and CI |
| `-repeat` | How many times to run the same plan, one run after another: a whole number from 1 (the default) to 100, see [below](#repeat-a-run-not-released) (not released) |
| `-json-file` | The path to a new file: the JSON report (the same object as `-output json`) is written to it, and stdout stays as `-output` sets it. An existing file or a missing directory — code 1 before the start. A run without a report leaves no file. A failed write — code 1 |
| `-histograms-file` | The path to a new file: after the run the latency histograms of each row and of each scenario's iterations are written to it, without the warm-up — what the report's percentiles are computed from. Overrides `app.histograms_file`. An existing file or a missing directory — code 1 before the start; it is written also on a Ctrl-C stop (code 3); a run without a report leaves no file. With the breaking-point search and with `-dry-run` — code 1. The format and merging are in the [report](report.md#save-and-merge-histograms) |
| `-label` | A `key=value` label for the report's passport; repeat it for several. Overrides the same key from the config's `labels`. A key given twice, or one that breaks the rules for a key or value — code 1 before the start |
| `-metrics-listen` | `host:port`: serve `/metrics` on this address while the load runs; overrides `export.prometheus.listen` and switches the export on by itself, details — [below](#prometheus-metrics). Port `0` takes a free one. **`:9464` opens the port on all interfaces without a password**; a safe example — `127.0.0.1:9464`. Not together with `-dry-run` and `load.breakpoint` |
| `-connect-timeout` | How long to wait for a service that accepted the connection but stays silent. `10s` by default. A refused connection and a wrong address do not wait |
| `-max-in-flight` | The cap on requests waiting for a reply. `5000` by default |
| `-plain` | No live screen: a progress line once a second in stderr, as without a terminal, and no first-run dialog. The report and the exit codes are the same |
| `-lang` | The language of the text report for this run: `en`, `ru`, `de`, `zh-CN`. Without the flag — the language from the live screen's settings, otherwise `en`. `en` is printed in ASCII, the others in UTF-8. The JSON, the exit codes and the stderr lines are not translated; the report's lines in this reference are named in English. Another value — code 1 |
| `-error-samples` | Adds masked failure examples to the report: for each row and failure category, the first 3 distinct pairs of status and message. Only the messages `quota exceeded` and `invalid argument`, matched exactly and whole, are kept as they are; every other one, an empty one too, becomes `[masked]`. The masking cannot be turned off. Examples are not frequencies: count by the counters. Printed in the final text report and the JSON, not on the live screen or in the logs. Off by default; not with `-dry-run` (not released) |
| `-slowest-calls` | Requires `app.request_id: true`. Adds up to 10 slowest observed completed unary RPCs per method row to the final text and JSON: generator-side UTC send time, exact latency from the scheduled tick, category and generated ID. Excludes warm-up, unsent, abandoned and client-deadline calls and calls lacking real send and completion events. A separate list per search run. Not with `-fake`, `-dry-run` or `-repeat` greater than 1. Off by default (not released) |
| `-dry-run` | Check the config without load: connect, check the methods, send one request per call and print the request, the status and the reply. No statistics and no report. Details — in the section "Check before the load" below. Not together with `-fake`, `-output`, `-json-file`, `-label`, `-plain` (code 1) |
| `-yes` | Starts a run with `app.mode: real` without asking. Such a run prints its plan to stderr (the target, the planned peak, the planned duration with the ramp inside; for a search, the ramp and the range) and on the terminal (stdin and stderr are both used) before the first call, the connection included, it asks `Start? [y/N]`: only `y` or `yes` starts it; anything else and end of input — exit 1, nothing sent, and the same for Ctrl-C at the question. Without a terminal a `real` run needs `-yes` (without it exit 1). `-dry-run` does not ask; `-fake` asks, as a real target does. With `-yes` the plan line is still printed. With `app.mode: local` it changes nothing: that mode never asks |
| `-fake` | Load a built-in stub instead of the service from the config — to look at the tool without a service. The report is marked `fake target` |
| `-fake-delay`, `-fake-jitter`, `-fake-fail-ratio` | The stub's behaviour. Only together with `-fake` |
| `-version` | Print the version and exit. A build from source prints the commit |
| `-report-html` | Print the offline HTML page of a saved JSON report to stdout and exit. Reads no config and sends no request; no other flag applies with it (code 1). Details — [the report](report.md#html-page) (not released) |

## Repeat a run (not released)

How far do p99 and sent/s move between runs of one plan on this machine:

```sh
leettest -c leettest.yaml -repeat 5
```

Every run prints its ordinary report under `run 1/5`, `run 2/5` and so on; then for each method the lowest and the highest p99 and sent/s of the runs. A value some run does not have (too few calls for a p99, a p99 known only as a lower bound, no such method) makes that line unavailable and names the run.

The range is what these runs showed, not a bound on the next one: more runs can only widen it. The runs share the config read at the start, the schema and the dataset order; the target is not reset between them.

The series stops at the first run that is not complete, with that run's exit code and no ranges; a stop between runs is exit 3. A missed `pass:` limit does not stop it, and the exit code is then 4.

With `-repeat` above 1 there is no live screen, only progress lines. Not with `-json-file`, `-histograms-file` or `app.histograms_file`, `-dry-run`, the metrics export, `load.breakpoint`, `app.mode: real` or input from stdin: exit code 1 before any call.

For scripts, use `leettest -c leettest.yaml -repeat 5 -output json`. Stdout is one JSON object with `schema_version: 1`, `mode: "repeat"`, `leettest_version`, `requested_runs`, `completed_runs`, `outcome` and `run_exit_codes` (one entry per run that produced a report). On exit 0 or 4, `spread` lists the recorded methods in first-appearance order, with the same method keys as an ordinary JSON run. Each row has `p99_ns` (integer nanoseconds) and `sent_per_second` (number), each an object with `min` and `max`. Unavailable ranges are `null`; `p99_unavailable` or `sent_per_second_unavailable` then names the first missing measurement using `run` (1-based) and `reason` (`too_few_observations`, `lower_bound`, `no_method`, `no_measured_window`, `nonfinite`). Available ranges have a null reason object. On exit 2 or 3, the object records completed runs and exit codes but `spread` is null; on exit 1 no report is produced. These are observed ranges, not bounds on the next run. No per-run reports or history are stored; progress is on stderr. With `-repeat 1` the JSON is the ordinary run report.

## Prometheus metrics

A run with `export.prometheus.listen` or `-metrics-listen` serves `/metrics` (text format 0.0.4) on the given address while the
load runs; there are no other paths. The address is taken before the first request to the service, so a busy port is an error
before the start. The values are recomputed no more than once a second; after the run ends it is computed once more, the final
values, and the endpoint holds them for `linger`. An example — [`examples/ru/export.yaml`](../../examples/ru/export.yaml).

| Series | Type | Labels | What it is |
|---|---|---|---|
| `leettest_planned_rps` | gauge | `method` | The method's planned rate at this moment, calls per second; `0` after the end of the plan |
| `leettest_calls_total` | counter | `method`, `category` | Measured calls over all 11 report categories. The warm-up is not included. A call is counted when it ends |
| `leettest_latency_seconds` | histogram | `method`, `le` | Latency of successful calls only, from the planned moment. The warm-up is not included |
| `leettest_censored_total` | counter | `method`, `category` | `timed_out` and `aborted`: there is no reply, the latency is only a lower bound, they are not in the histogram. The same calls are also in `leettest_calls_total` |
| `leettest_excluded_total` | counter | `method`, `category` | `unreachable`, `cut_off`, `client_error`, `unclassified`: there is no usable latency, they are not in the histogram. The same calls are also in `leettest_calls_total` |
| `leettest_not_sent_total` | counter | `method`, `cause` | Calls that did not leave the generator, by a cause on the client side: `generator`, `connection`, `stream` |
| `leettest_in_flight` | gauge | — | Calls in flight right now, over all methods |
| `leettest_start_lag_seconds` | histogram | `le` | How much later than the plan the calls started, over all methods together. The warm-up is not included; calls that were not sent are included. A call is counted when it ends |
| `leettest_warmup_sent_total` | counter | `method` | Sent during the warm-up. These calls are in no other counter |
| `leettest_warmup` | gauge | — | `1` while the warm-up is running, otherwise `0` |

The labels from the config's `labels` and from `-label` are added to every series. A label name must be a Prometheus label
name: `[a-zA-Z_][a-zA-Z0-9_]*`, not starting with `__`, and not `method`, `category`, `cause` or `le`; otherwise an error before
the start. Keys with `.` and `-` are allowed for the report, but they do not fit the export.

**Keep in mind.**

- No address is set by default. `127.0.0.1:9464` is heard only by this machine; `:9464` is heard by all interfaces, and without a
  password: the body holds method names and your labels.
- `linger` defaults to `15s` and delays the exit of every run. In CI set `linger: 0`.
- If the Prometheus `scrape_interval` is longer than `linger`, the last scrape may miss the window. Set `linger` at least to the
  scrape interval.
- Ctrl-C or SIGTERM during `linger` ends it. The exit code stays the code of the run itself.
- The histogram buckets are fixed: 1, 2.5 and 5 per decade, from 100 µs to 60 s, plus `+Inf`. `histogram_quantile` interpolates inside
  a bucket and distinguishes nothing below 100 µs: on a stand with zero latency (Windows, loopback) 5.3% of successful calls fell into
  the lowest bucket; on Linux the figure will differ, but on a fast target a noticeable share may land there. Take the numbers for
  conclusions from the report's p99, which is computed from HDR and does not depend on buckets; Grafana shows the shape of the
  distribution. An example query:
  `histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))`.
- `leettest_start_lag_seconds` shows, on the same axis as `leettest_planned_rps`, when the generator was late: a drop in the load together
  with a rise of this series is the generator's fault, not the target's. The series is one per run, without a `method` label, and holds
  all methods. The same calls as the report's start-lag p99 (`start_lag.p99`): no warm-up, unsent calls are included. A call enters the
  series when it ends (an unsent one at its deadline), so a spike is shifted by the length of the call. Take the number for conclusions
  from the report's p99: `histogram_quantile` is an estimate inside a bucket.

## Check before the load

`leettest -c x.yaml -dry-run` connects and checks the methods the same way a run does, then sends one request for each entry of
`load.calls`, one after another, in the config's order, and prints for each the request in the form in which it went out, the status and
the reply as JSON. There are no load, no statistics and no report: in a second you see whether the config reaches the service with these
data and this authorization, before a load that would fill the report with the same error a hundred thousand times.

```
dry run: 2 calls, one request each, nothing measured
1/2 grpc.health.v1.Health/Check: success, OK, 1.20ms
  request: {"service":"wallet"}
  response: {"status":"SERVING"}
2/2 wallet.Wallet/Transfer: failure, InvalidArgument sent by the target, 800us
  request (record 1 of 500): {"from":"a-1","amount":"-5"}
  message: amount must be positive
metadata: authorization: Bearer ${TOKEN}, x-tenant: acme
```

- **The first line of a call:** the category's name, as in the report, the code, who set it (`sent by the target` or `set by the
  client`; for success nothing) and the time from sending to the reply. For a call that got no status (`unreachable`, `cut_off`) there is
  no time.
- **`request:` and `response:`** — the bytes decoded by the method's schema, in the `.proto` field names, on one line. The request is what
  went over the network, so a field holding its default value is absent from it. For a failed call, instead of `response:` there is a
  `message:` line (the status text, only if it is not empty). A reply that does not decode is printed as `response: N bytes, not decoded:
  <error>`, and the call's category stays. A method that reflection does not know goes out as an empty message, with a warning in stderr as
  in a run, and prints `request: {}`.
- **A body or message longer than 4096 bytes** is cut at that point and ends with `… (N bytes in all)`, where N is the length after the
  secrets are hidden. Control characters of the message are written as `\xNN`.
- **Data.** A call with `dataset` sends the first record of the file, whatever `dataset_order`, `dataset_seed` and `dataset_reuse` say; the
  block writes `record 1 of N`.
- **A scenario** is one iteration: the call, then its steps in order, with the values the steps take from earlier replies (`extract`). Each
  step has its own block: `1/2 scenario pay, step 2 of 3, wallet.Wallet/Check: success, OK, 1.20ms`; the number `k/N` is the number of the
  `load.calls` entry, one for all the steps. The first step that is not `success` (or whose reply lacks the needed value) stops the iteration,
  and the steps after it are printed as `… step 3 of 3, <method>: not reached`. The data are taken as for an ordinary call: record 1 and `seq`
  1. Ctrl+C during a scenario does not print its blocks, and it counts as an unfinished call.
- **The metadata** — one line after the blocks: the keys in lowercase, as they go out, in alphabetical order, the values as written in the
  config, so `${ENV}` stays unexpanded. No metadata — no line.
- **Secrets.** The value of each `${NAME}` substituted into the metadata is replaced with `${NAME}` in `message:` and in `response:`: a service
  that echoes a header will not put the secret on the screen or in the CI log, and a reply with it reads `{"tenant":"${TENANT}"}`, not `acme`.
  A secret inside a `bytes` field in base64 is not caught. A secret written in the YAML itself is printed as written, and in the metadata line
  too: to keep it off the screen, take it from the environment through `${ENV}`.
- **Checks as in a run.** What a run refuses before the network, the dry run refuses with the same text and code 1: a file shorter than the plan
  needs, a call over the cap on requests in flight. `-max-in-flight` applies, as do `-c` and `-connect-timeout`. `-fake`, `-fake-delay`,
  `-fake-jitter`, `-fake-fail-ratio`, `-output`, `-json-file`, `-label` and `-plain` change nothing in a dry run and are refused:
  `-<name> with -dry-run: …`.
- **What the config says about the load** — `rps`, `duration`, `load.ramp`, `load.warmup`, `pass`, `load.breakpoint` — is accepted and not
  used: a config with `load.breakpoint` gets one request per call and no search at all. Each call's request is subject to its `timeout`.
- **Exit code.** `0` when every call is `success`. Otherwise `1`, and in stderr `dry run: 1 of 2 calls did not succeed`; the same `1` for
  everything that stops the run before the start (the config, the files, an unavailable service). Ctrl+C or SIGTERM cancels the call in flight:
  the printed blocks stay, nothing more is sent, and stderr says `dry run: stopped after K of N calls`, code `1`. A CI step reads `1` as "do not
  start the load".

## The offline check: `leettest check` (not released)

`leettest check -c scenario.yaml` (not released) validates the config and local datasets without contacting the
target, opening a metrics port or writing a report. A config that normally uses server reflection can be checked
without a local schema: the load settings, dataset syntax and record counts are checked, but methods and request
fields are not. Supply `app.proto` or `app.protoset` to check call, step and flow methods and validate payloads
against the schema. An invalid local schema is an error. Neither mode checks connectivity or credentials.

```console
$ leettest check -c examples/proto.yaml
config OK: only local inputs were checked

$ leettest check -c examples/leettest.yaml
config OK: no local schema; methods and request fields were not checked
```

- **Flags.** Exactly one `-c`. Optional `-machine` adds local machine observations (see below).
  Other flags — `-dry-run`, `-output`, `-json-file` and friends alike — and a second positional argument are
  refused with exit 1; `check -h` prints the usage and exits 0. A missing file, an unreadable config, an unknown key and a bad rate fail the
  same way as at the start of a run.
- **Exit code.** `0` with one line on stdout describing the check, plus machine observations if requested. `1` when anything is wrong:
  stdout stays empty and stderr names the offending
  option, config path, method or dataset file and line — for example `check: load.calls[1].method wallet.Wallet/Ping: method not found`, or a
  bad last row of a dataset as `users.jsonl:3`. Payloads, metadata values and secrets are never echoed.
- **With a local schema.** In addition to the basic config checks, the schema files exist and parse, each method exists
  and is unary (a streaming method is refused), inline bodies, templates and field bindings decode against the schema, every dataset record
  fits — all rows, so a broken last line fails the file — and the export and histogram settings are validated as settings only: an occupied
  `export.prometheus.listen` or a taken `-histograms-file` path is not noticed here because nothing listens and no file is opened.
- **A search** (`load.breakpoint`) is measured through its first run, the way the run itself checks the engine options; the rest of the ladder
  is the run's business, and check says nothing about it.

### Local machine check (not released)

```sh
leettest check -c examples/leettest.yaml -machine
```

After the offline config check, the output adds the Go runtime's visible logical CPU count at startup,
`GOMAXPROCS`, the detected quota of its own Linux cgroup, the configured connection count and the current
process's soft open-file-descriptor limit (Linux/macOS; `unknown` when unavailable, including Windows).
`not detected` for the CPU quota is not a claim that there is no limit.

A detected CPU bound below 2 prompts a warning to lower load or use a less constrained generator. A finite
file limit at or below the configured connections prompts a warning: if every connection needs a descriptor,
there is no room for extra ones. A connection setting is not a count of the actual open sockets; `unlimited`
is the observed soft-limit value, not infinite capacity. Warnings never change the exit code or host settings.
The check does not measure free CPU, currently unused descriptors, sustainable load, network or the target.
The absence of warnings does not mean the requested rate is feasible. `-machine=false` leaves the original output unchanged.

## Stopping

`q` in the full-screen view, Ctrl+C without it:

- the first press — no new requests go out; requests in flight finish up to their timeout and enter the report as usual;
- the second — requests in flight are cut off and counted separately as cut off (`aborted`): not a failure of the service, but a lower bound
  on the time; the report is printed;
- the third — exit at once, without a report.

In the full-screen view the top line follows these steps.

SIGTERM (`docker stop`, Kubernetes, a CI job cancel) cuts the requests in flight at once and prints the report, skipping the soft stop: the
orchestrator kills the process after a few seconds, and the report has to get out in time. If a cut-off is already under way, SIGTERM does not
interrupt it.

A stopped run is marked in the report as incomplete (code 3): its numbers are honest, but they cover less than was planned.

## Where to run

On Linux next to the target: in the same network, in the same cluster, on a CI runner. Everything between the generator and the target goes into
the latency and looks like the target's time: Docker Desktop port forwarding adds delay against the Docker network (the run on our stand —
[measurements](../measurements.md)).

- The exact call schedule is Linux-only. In a container with a CPU quota under two cores, rare start delays up to the quota period (usually
  100 ms) are possible; the report shows them.
- Behind an L4 balancer one backend is loaded: one connection — one backend. See [reading the report](report.md#reading-the-report).
- On Windows the clock steps about 0.5 ms, and a run against a fast service is declared invalid (`clock_step`, exit code 2).
- If the lag of the generator itself decided the p99 tail, the run is invalid (`generator_late`, exit code 2): the report names the methods,
  the tail counts (`tail: N generator / N stream / N connection calls`), the limit the generator hit (`generator_limit`: `gomaxprocs`,
  `cpu_quota`, `cpu`, `schedule` or `unknown`), and the one thing to change, and then advises lowering the rate or splitting it over machines.
  The limit is named only from the generator's CPU measured over a whole second; otherwise `unknown`. It is judged for methods with ≥ 100
  observations; with fewer, the p99 is the maximum, and the run stays with a note and `tail_wait_cause: generator`. The run is also invalid when
  the generator did not send 1% or more of the calls of any method, whatever the tail's cause says: such calls are latency the generator owes,
  and that is not the target's fault. Otherwise a tail decided by streams or connections does not make the run invalid. The breaking-point search
  is not affected: its steps have their own `generator` cause.
- The lag of the generator is warned about while the run goes. Once a second the last five whole seconds of the run are examined, the warm-up
  included, by the second in which a call ended. If more than 1% of the calls started later than the waiting threshold (from 1 ms; more on coarse
  clocks: max(1 ms, 4 × the clock step)) — the p99 rule: not fewer than 100 starts and 2 of 100, 3 of 200, 11 of 1000 — or the generator left even
  one call unsent, one line goes to stderr, once per run, the same in text mode and in JSON:
  `warning: the generator is behind its schedule: 2140 of 60000 calls in the last 5 s (warm-up) started more than 1.00ms late, at 12000 rps scheduled.
  If this holds, the latency measures this machine, not the target, and the run may end invalid (generator_late).` The live screen shows the line
  and repeats it in stderr after closing. This is a hint, not a verdict: whether the run is valid is decided by the report. The breaking-point
  search does not print it.

## Reply size, traffic and the warm-up in the report

- Under a method's row, `response: N B per call`: the average size of the reply body of the measured successful calls, after decompression, in whole
  bytes. An empty reply — `0 B`, that is a size; a method with no successes has no line.
- In the run header, `traffic: sent X, received Y (message bodies only, without HTTP/2, headers and TLS)`, in bit/s, kbit/s, Mbit/s or Gbit/s (step 10^3,
  three significant digits). Sent — the request bodies of all measured calls that went to the target, by the size on the wire; received — the reply
  bodies of successful calls, by the size before decompression. Both numbers are per second of the sending window, and both are lower bounds of what
  went over the network. Sent takes the last attempt of a call: a transparent retry after `REFUSED_STREAM` may have put the first body on the wire, so
  this is a lower bound too.
- Under a method's row, in a run with a warm-up: `warm-up: N calls, p50 …, p99 …, response …`: the warm-up, measured separately, in its own histogram,
  by the same rule as the measured latency (from the planned moment; calls cut off by the timeout and interrupted ones are lower bounds, `>`). `N calls`
  is the number of observations behind the percentiles (successes plus those lower bounds), not the `warm-up N sent` of the run line, which counts every
  sent call. With fewer than 100 observations the p99 is printed as `too few observations (N of 100)`.

## The schedule line

If the generator did not hit each call's moment exactly, one more line appears in the report's header, under `machine:` (under `labels:`, if there are labels):

```
schedule: not exact (no microsecond sleep on windows, clock step 1us or coarser, GOMAXPROCS below 2): calls may start late, and latencies include that delay (p99 without client-side waits does not). Start lag in this run: p99 1.30ms, max 2.10ms.
```

- The causes come in this order, each only if present: the host cannot sleep with microsecond precision (`no microsecond sleep on <os>`), the clock step is 1 µs or more, `GOMAXPROCS` is below 2. Without a passport the host is named `this host`.
- A microsecond sleep exists only on Linux. On macOS and Windows the first cause is always present; on macOS it follows from the code (the sleep is built only for Linux), not from a measurement.
- `clock_step` here is not the same as `clock_step` in `invalid_reasons`. Here it is a step of 1 µs and more, and it does not make the run invalid: a run on Windows with a 0.5 ms step and a p50 of 25 ms gives `invalid_reasons: []` and `not_exact_reasons: ["no_precise_sleep", "clock_step"]`. In `invalid_reasons` it is a step larger than a quarter of a method's p50, or a step that grew during the run by a quarter or more; with a p50 of 1 ms the name is in both lists.
- The call's latency is counted from the planned moment, so a late start is already in it. The p99 without client-side waits subtracts the start lag entirely and does not contain it.
- The last sentence is the run's own start lag, the same numbers as in the note about start lag; without start lag this sentence is absent.
- An exact schedule prints nothing.
- The breaking-point search prints one line for the whole search: the causes of all its steps, each step with its own clock. A cause that was not present in every step says so, for example `clock step 1us or coarser in 2 of 5 steps`. There is no start-lag sentence in this line.
- The same is in the JSON as `schedule` (below). `leettest compare` names the difference in schedules like this: `differs: schedule: exact -> not exact (clock_step)`, and for a report written before the field existed — `none`.

## JSON fields

The contract rules — the schema version, units, `null` instead of `0`, unknown fields — are in the [section on JSON for scripts](report.md#json-for-scripts-and-ci). Here is every field of `schema_version` 1. A type with `?` may be `null`. The warm-up counters are not part of any other counter; `sent` and all its shares count only measured calls. The first column is the full path of the field.

**A percentile** is an object; `null` means there is not a single observation. `<percentile>` is any field with the type "percentile?" below.

| Field | Type | Meaning |
|---|---|---|
| `<percentile>.us` | int | The value, whole microseconds |
| `<percentile>.ns` | int | The histogram value in whole nanoseconds, which the text report prints with three significant digits; `us` is the same value cut to microseconds; `pass:` judges by the lowest value of the same histogram bucket, not more than 0.1% below `ns` (see [pass limits](#pass-limits)), and `leettest compare` judges by `ns`; next to `fail`, `us` may equal `limit_us` |
| `<percentile>.lower_bound` | bool | `true` — this is a lower bound, not a value ([reading the report](report.md#reading-the-report)) |

### Run

| Field | Type | Meaning |
|---|---|---|
| `schema_version` | int | The schema version, now `1` |
| `mode` | string | `run` for an ordinary run, `breakpoint` for the breaking-point search |
| `leettest_version` | string | The tool's version; a build from source — the commit |
| `target` | string | The target's address from the config; `fake target` with `-fake` |
| `name` | string | The run's name: `name` from the config, otherwise the service's name, otherwise the config file's name; always a string |
| `methods_source` | string? | Where the methods came from: `reflection`, `proto` (the `app.proto` files) or `protoset`; `null` with `-fake` |
| `outcome` | string | `complete`, `invalid`, `incomplete` — matches the exit codes `0`, `2`, `3`; a finished run that missed a `pass` limit is `complete` with code `4`; with `-json-file` and a failed write the code is `1`, and `outcome` stays the run's |
| `invalid_reasons` | []string | Why the run is invalid: `in_flight_cap`, `nothing_measured`, `clock_step`, `generator_late` (the generator fell behind the schedule, since v0.7; see "Where to run"), `flow_starved` (a part of a flow never found a record to send, since v1.1), `thresholds_undecided` (a `pass` limit cannot be decided, not because of a stop or an invalid run). Empty — valid |
| `tail_wait_cause` | string? | The client-side wait that set the tail: `generator`, `stream`, `connection`; `null` — there is no verdict |
| `generator_limit` | string? | Which of its own limits the generator hit, in a `generator_late` run: `gomaxprocs`, `cpu_quota`, `cpu`, `schedule`, `unknown`; `null` — the run is not `generator_late` |
| `clock_step_ns` | int | The host clock's step, in ns: every latency and wait is ± this |
| `stop_reason` | string? | `error_spike` if `load.stop_on_errors` stopped the run; otherwise `null`. |
| `stop` | object? | Where and on which numbers `load.stop_on_errors` stopped the run; `null` if it did not stop it. |
| `stop.method` | string | The method whose share of failed calls exceeded the limit, written exactly as in `methods[].method`, with the leading `/`. |
| `stop.failed` | int | Its failed calls in the last 5 seconds. |
| `stop.total` | int | Its calls in the same seconds (failed and successful). |
| `stop.limit` | string | The limit as written in the config: `"5%"`. |
| `stop.at_us` | int | How much time passed from the start of the run to the stop, in whole microseconds. |
| `stop.in_flight` | int | Calls in flight at that moment (started and not finished): for a hung target this is what the window does not show. |
| `stop.planned_rps` | float? | The rate the plan of this method offered at the moment of the stop, calls per second, rounded to 3 digits; the stop line prints it to whole calls: `the plan offered 1700 rps at that moment`. `null` when the stop fell on the end of the method's plan or later; the line then says `the plan had ended`. The moment of the stop is the moment of judgement, not of sending: the failed calls could have gone out earlier, by the length of the call's timeout; the rate at which they went out is shown by the `ramp by second` block. |
| `seq_overflow` | object? | Where `{{seq}}` did not fit a field and the run stopped; `null` if it did not happen. `stop_reason` is then `seq_overflow`, and the run ends softly (exit 3). |
| `seq_overflow.method` | string | The method whose field overflowed, as in `methods[].method`, with the leading `/`. It is the call's method even when the narrow field is in one of its steps: the text report names the step, the JSON does not. |
| `seq_overflow.limit` | int | The largest `seq` that fits the narrowest field of the method. |
| `started_at` | string | The start of the schedule, RFC 3339 UTC, the warm-up included. All `_us` and `_s` are counted from it |
| `duration_us` | int | How long the run went, the warm-up included |
| `planned_us` | int | How long it should have gone, the ramp included |
| `warmup_us` | int | The window the statistics do not count: the ramp and the warm-up. Without the ramp — the length of the warm-up; for the warm-up alone take `warmup_us` − `settings.ramp_us` |
| `settings` | object | What the run was started with, as set, not as measured |
| `settings.mode` | string | The config's `app.mode`: `"local"` or `"real"`. Not the top-level `mode`, which is the kind of report. |
| `settings.max_in_flight` | int; search: `int?` | The cap on requests in flight: the value of `-max-in-flight`, otherwise the default. Search: `null` without the flag (each run takes the smallest cap it runs with); in its runs — that run's cap |
| `settings.connections` | int | `app.connections` as set, 1 by default; `connections.open` — how many were opened |
| `settings.warmup_us` | int | The warm-up as set. Search: the time of `settle` |
| `settings.ramp_us` | int | `load.ramp` as set, in whole microseconds; 0 without it. Search: the ramp before the first step; in `breakpoint.runs[0].report.settings.ramp_us` it is the same, and the other runs have 0 |
| `settings.stop_on_errors` | string? | `load.stop_on_errors` as written: `"5%"`, `"100%"` stays `"100%"`; `null` — not set. |
| `settings.compression` | string? | `app.compression` as set: `"gzip"`, `null` — not set |
| `settings.idle_timeout_us` | int? | `app.idle_timeout` in whole microseconds; `null` — not set, that is 30 minutes of grpc-go |
| `metadata_refresh` | object? | What the re-reading of the `${file:PATH}` files did, counted from the connection; `null` without `app.metadata_refresh`. A search has one, at the top level; in its `breakpoint.runs` it is `null` |
| `metadata_refresh.interval_us` | int | `app.metadata_refresh` in whole microseconds |
| `metadata_refresh.reads` | int | Reads after the start; the first one, at load, is not counted |
| `metadata_refresh.changed` | int | Successful reads that gave a different value |
| `metadata_refresh.failures` | int | Failed reads; the last good value stayed in use |
| `metadata_refresh.failing_at_end` | bool | `true` if the last read failed |
| `metadata_refresh.last_error` | string? | The text of the last failed read: the header, the file and the cause; never the value. `null` while there were no failures; it stays after recovery |
| `closes` | object? | How the search's connections were closed: one count for the whole search. `null` without a sender (`-fake`). A run has the same numbers in `connections`; its `breakpoint.runs` do not have them |
| `closes.closed_idle_ours` | int? | Connections without a call on them, closed by our `app.idle_timeout`; `null` — the sender does not count it |
| `closes.closed_idle_peer` | int? | Connections without a call on them, closed by the other side or the network; `null` — the sender does not count it |
| `closes.closed_busy` | int? | Connections closed with calls on them; `null` — the sender does not count it |
| `closes.peer_idle_min_us` | int? | The shortest idle period without calls after which the other side closed a connection, in whole microseconds; `null` until such a close happened |
| `passport` | object? | The machine and the config the run was made with, to tell runs apart. A search has one, at the top level; its `breakpoint.runs` do not have it |
| `passport.config_sha256` | string | The SHA-256 of the config file's bytes, as read, 64 hexadecimal digits |
| `passport.os`, `passport.arch` | string | The generator's `GOOS` and `GOARCH`, for example `linux` and `amd64` |
| `passport.num_cpu` | int | The logical processors the generator process sees |
| `passport.gomaxprocs` | int | `GOMAXPROCS` at the start |
| `passport.cpu_quota` | float? | The CPU quota from the cgroup in processors, as set (`4`, `0.5`), not trimmed by `gomaxprocs`; `null` — there is no quota or it is not Linux |
| `passport.go_version` | string | The Go version the binary was built with |
| `passport.labels` | object | The labels, key is a string; `{}` if there are none |
| `sent` | int | Measured calls, except `not_sent`. `unreachable` and `aborted` are included |
| `failed` | int | Of `sent`, all unsuccessful ones, except `aborted` |
| `aborted` | int | Cut off by our stop |
| `not_sent` | int | The timeout expired before sending: not included in `sent` and `failed` |
| `not_sent_generator`, `not_sent_stream`, `not_sent_connection` | int | `not_sent` by cause: the generator was late, there was no free stream, there was no ready connection. Together — `not_sent` |
| `warmup_sent`, `warmup_failed`, `warmup_not_sent` | int | The same for calls planned in the excluded window (the ramp and the warm-up) |
| `cap_hit` | object? | Hitting `-max-in-flight`; `null` — there was no hit |
| `cap_hit.at_us` | int | When |
| `cap_hit.unsent` | int | How many calls the cap did not let through. Always `1`: the first refusal of the cap stops the run and makes it invalid |
| `cap_hit.over_deadline` | int | How many calls in flight at that moment held a slot past their deadline |
| `start_lag` | object | The lateness of the calls' start against the schedule |
| `start_lag.p99` | percentile? | The p99 of the lateness |
| `start_lag.max` | percentile? | The maximum, always exact; `null` without calls |
| `schedule` | object | Whether the generator waited for each call's moment exactly |
| `schedule.exact` | bool | `true` — it waited; the list below is empty |
| `schedule.not_exact_reasons` | []string | Why not, in this order: `no_precise_sleep` (a microsecond sleep exists only on Linux), `clock_step` (a step of 1 µs or more; this is not the `clock_step` of `invalid_reasons`, it does not make the run invalid), `gomaxprocs`; `[]` when exact, never `null` |
| `connections` | object? | The connections; `null` if the sender does not report them |
| `connections.open` | int | How many connections carried calls at the same time |
| `connections.reconnects` | int | Successful handshakes after the first |
| `connections.first_limit`, `connections.last_limit` | int? | `MAX_CONCURRENT_STREAMS` at the first and the last handshake; `null` — the target did not announce it (`0` — it announced zero). With several connections always `null`: the limits are each their own |
| `connections.limit_changes` | int | How many handshakes announced a limit different from the previous one |
| `connections.resolved` | []string? | The addresses the target maps to, in the resolver's order: all of them, even if there are fewer connections. An IP address is itself; `null` with one connection |
| `connections.in_flight_limit` | int? | How many calls the target allows in flight: the limit of the single connection or the sum of the limits of all; `null` until at least one connection announced a limit |
| `connections.per_connection` | []object? | One object per connection, in the order of the report's block; `null` with one connection |
| `connections.per_connection[].address` | string | The connection's address |
| `connections.per_connection[].calls` | int | Calls assigned to the connection, sent and not, without the warm-up |
| `connections.per_connection[].failed` | int | The connection's failures: by the run's `failed` rule plus the calls not sent because the connection was not ready |
| `connections.per_connection[].stream_waited`, `connections.per_connection[].not_sent_stream` | int | The connection's calls that waited for a free stream: sent after the wait, and those that did not get one |
| `connections.per_connection[].p99` | percentile? | The p99 of the connection's calls; `null` without calls with a latency |
| `connections.per_connection[].first_limit`, `connections.per_connection[].last_limit` | int? | The connection's stream limit at the first and the last handshake; `null` — not announced |
| `connections.per_connection[].limit_changes` | int | How many of the connection's handshakes announced a limit different from the previous one |
| `connections.closed_idle_ours` | int? | Connections without a call on them, closed by our `app.idle_timeout`; `null` — the sender does not count it |
| `connections.closed_idle_peer` | int? | Connections without a call on them, closed by the other side or the network; `null` — the sender does not count it |
| `connections.closed_busy` | int? | Connections closed with calls on them; `null` — the sender does not count it |
| `connections.peer_idle_min_us` | int? | The shortest idle period without calls after which the other side closed a connection, in whole microseconds; `null` until such a close happened |
| `client_waits` | object | Calls that waited on the client side longer than the threshold, by cause ([reading the report](report.md#reading-the-report)) |
| `client_waits.generator_calls`, `client_waits.stream_calls`, `client_waits.connection_calls` | int | All such calls, sent and not. A sent call may count for several causes |
| `client_waits.generator_tail_calls`, `client_waits.stream_tail_calls`, `client_waits.connection_tail_calls` | int | Only among the calls of the p99 tail and the unsent ones: this is what `tail_wait_cause` is chosen by |
| `generator_cpu` | object? | How much of the CPU available to LeetTest itself the run took, by seconds; `null` if the process CPU time could not be read. The report prints a line when there is a busy second |
| `generator_cpu.available_cores` | float | How much CPU the process may use: `GOMAXPROCS` or the cgroup quota, if it is less |
| `generator_cpu.share` | float | CPU time divided by the wall-clock time and by `available_cores`, rounded to 2 digits, over the planned seconds after the warm-up. It can be more than 1: time in system calls runs outside P |
| `generator_cpu.busy_seconds` | int | How many of these seconds have `share` of 0.90 or more (the rounded value is compared). `0` if there are fewer than a second in total |
| `generator_cpu.first_busy_s` | int? | The first such second from the start of the run, the warm-up counted; `null` if there are none |
| `generator_cpu.seconds` | []float | The share of each second from the start of the run, the warm-up and the timeout tail included: as many entries as the longest `methods[].seconds`. `null` — no measurement covers the second; also the last second if it is shorter than half a second, which is counted together with the previous one |
| `traffic` | object? | The message bodies per second of the sending window; `null` without a window |
| `traffic.sent_bits_per_second`, `traffic.received_bits_per_second` | float | Bits per second without scaling: the request bodies of the measured calls that went to the target, by size on the wire; the reply bodies of successful calls, by size before decompression. Without HTTP/2 frames, headers and TLS |
| `methods` | []object | The methods, see below |
| `scenarios` | []object | The run's scenarios, see below; a run without scenarios has an empty array `[]`, not `null` |
| `flows` | []object | The run's flows, one per flow of `load.flows`, with the counts of its pools; a run without flows has an empty array `[]`, not `null`. Values from replies are not in it (not released) |
| `flows[].name` | string | The flow's name (not released) |
| `flows[].pools` | []object | Its pools (not released) |
| `flows[].pools[].name` | string | The pool's name (not released) |
| `flows[].pools[].max_records` | int | The pool's size as set (not released) |
| `flows[].pools[].consume` | bool | Whether each record is given out once (not released) |
| `flows[].pools[].put` | int | Records put in (not released) |
| `flows[].pools[].taken` | int | Records given out (not released) |
| `flows[].pools[].replaced` | int | Records pushed out by newer ones in a full pool (not released) |
| `flows[].pools[].empty` | int | Ticks of a part that found too few records and sent nothing (not released) |
| `flows[].pools[].peak` | int | The most the pool held at once (not released) |
| `unchecked` | []object | Methods that could not be checked through reflection |
| `unchecked[].method` | string | The method |
| `unchecked[].reason` | string | `reflection_off` or `reflection_failed` |
| `unchecked[].error` | string | Text for a person, changes together with grpc-go |
| `thresholds` | []object? | Verdicts for the `pass` limits, one object per limit; all objects have the same keys, and a key that does not apply is `null`. `null` — no limits set (not an empty list, which would read as "everything passed"). A search writes it at the top level |
| `thresholds[].method` | string? | The key of the row the limit judged, with a leading slash, the same as `methods[].method` of that row (`/pkg.Svc/Get (checkout, step 2)` for a repeated scenario method); `null` — a search or whole-iteration limit |
| `thresholds[].scenario` | string? | Optional scenario name; present only for a whole-iteration limit. (not released) |
| `thresholds[].key` | string | `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, `held_rps` |
| `thresholds[].verdict` | string | `pass`, `fail`, `unknown` |
| `thresholds[].reason` | string? | Why `unknown`, from the list: `incomplete`, `invalid`, `few_observations`, `run_limit`, `generator`, `stream`, `client_errors`, `nothing_sent`, `censored`; `null` for `pass` and `fail` |
| `thresholds[].limit_us` | int? | The latency limit, whole microseconds; `null` for the other keys |
| `thresholds[].value` | percentile? | The measured percentile compared against; `null` — not measured, or the key is not about latency |
| `thresholds[].limit_percent` | string? | The `errors` limit as written in the config, for example `"0.5%"`; `null` for the other keys |
| `thresholds[].bad`, `thresholds[].bad_client`, `thresholds[].total` | int? | The `errors` share: the unsuccessful calls (with the ones not sent because of the connection), of them those decided not by the target, all counted. `null` for the other keys and when no call was counted |
| `thresholds[].limit_rps`, `thresholds[].held_rps` | int? | The search's limit and how much it held; `null` for the other keys |
| `notes` | []string | The report's notes, text for a person in ASCII; do not parse |

### Method: `methods[]`

`<category>` — each of the four categories that have their own object with the reply time in the JSON:
`request_error`, `overload`, `failure`, `bad_response` ([categories](report.md#reading-the-report)).
The others are plain counters.

| Field | Type | Meaning |
|---|---|---|
| `methods[].method` | string | The row's key. A method that occurs once in the run — the method's full name; a method repeated in the run — `<method> (<scenario>, step <n>)`, where `n` is from 1. The first ordinary call of a method is written just as the method, the next as `<method> (call <k>)`, `k` from 1 among the ordinary calls |
| `methods[].grpc_method` | string | The full gRPC method name the row called. Equals `methods[].method` until the method is repeated |
| `methods[].scenario` | string? | The scenario the row belongs to; `null` — an ordinary call |
| `methods[].step` | int? | The step's number in the scenario, from 1; `null` — an ordinary call |
| `methods[].invalid_reason` | string? | The method measured nothing about the load: `request_error`, `client_error`, `bad_response`, `mixed`; `null` — it measured |
| `methods[].sent`, `methods[].failed`, `methods[].aborted`, `methods[].not_sent`, `methods[].not_sent_generator`, `methods[].not_sent_stream`, `methods[].not_sent_connection`, `methods[].warmup_sent`, `methods[].warmup_failed`, `methods[].warmup_not_sent` | int | The method's share of the same-named run fields |
| `methods[].rps` | float? | `sent/s`: the sent calls divided by the sending time of this method; `null` — no calls |
| `methods[].timeout_us` | int | The method's timeout |
| `methods[].planned_rps_low`, `methods[].planned_rps_high` | int | The lowest and the highest planned rate of the measured part of the plan, after the excluded window: a call with a ramp gives its `rps` twice |
| `methods[].planned_duration_us` | int | How long the method should have gone, as set, the ramp included. `0` for a scenario's step method (and `0` in `planned_rps_low`/`planned_rps_high`): it has no plan of its own; the steps are named in `scenarios[].steps[].method` |
| `methods[].start_after_ns` | int | Delay of this flow part before its first stage in nanoseconds. Omitted for an immediate start. (not released) |
| `methods[].profile` | object? | The stages of the row's call (not released); `null` without `load.calls[].stages` |
| `methods[].profile.call_index` | int | The call's number in the config, from 1 (not released) |
| `methods[].profile.stages` | []object | One per stage, in order (not released) |
| `methods[].profile.stages[].index`, `scenarios[].profile.stages[].index` | int | The stage's number, from 1 (not released) |
| `methods[].profile.stages[].start_us`, `scenarios[].profile.stages[].start_us` | int | When it starts, from the start of the run (not released) |
| `methods[].profile.stages[].duration_us`, `scenarios[].profile.stages[].duration_us` | int | How long it lasts (not released) |
| `methods[].profile.stages[].from_rps`, `scenarios[].profile.stages[].from_rps` | int | Planned rate at its start (not released) |
| `methods[].profile.stages[].to_rps`, `scenarios[].profile.stages[].to_rps` | int | Planned rate at its end (not released) |
| `methods[].profile.stages[].planned`, `scenarios[].profile.stages[].planned` | int | Full planned requests or iterations including warm-up (not released) |
| `methods[].profile.stages[].measured_planned`, `scenarios[].profile.stages[].measured_planned` | int | Planned ticks at or after warm-up; present when warm-up is set, including 0 (not released) |
| `methods[].profile.stages[].sent`, `scenarios[].profile.stages[].sent` | int | Measured requests sent or iterations started, excluding warm-up (not released) |
| `methods[].profile.stages[].failed`, `scenarios[].profile.stages[].failed` | int | Of them, failed (excluding aborted results) (not released) |
| `methods[].profile.stages[].samples`, `scenarios[].profile.stages[].samples` | int | Call or whole-iteration latency samples behind `p95_us` (not released) |
| `methods[].profile.stages[].p95_us`, `scenarios[].profile.stages[].p95_us` | int? | `null` without samples (not released) |
| `methods[].profile.stages[].p95_lower_bound`, `scenarios[].profile.stages[].p95_lower_bound` | bool | `true`: the p95 is above `p95_us` (not released) |
| `methods[].profile.stages[].state`, `scenarios[].profile.stages[].state` | string | `complete`, `partial` or `pending` (not released) |
| `methods[].request_bytes` | object? | The request body on average over the measured calls that went to the target; `null` without compression |
| `methods[].request_bytes.raw`, `methods[].request_bytes.wire` | float | Bytes before compression and on the wire (without the 5-byte frame) |
| `methods[].response_bytes` | float? | The reply body on average over the measured successful calls, after decompression; `0` for empty replies, `null` — there were no successes |
| `methods[].warmup` | object? | The warm-up, measured apart from the run; `null` — no observations are left |
| `methods[].warmup.calls` | int | The observations behind the percentiles: successes and those cut off by the timeout or interrupted, as lower bounds; not the `warmup_sent` count |
| `methods[].warmup.p50`, `methods[].warmup.p99` | percentile? | The latency from the planned moment, `lower_bound` as in `methods[].latency`; `p99` — `null` with fewer than 100 observations |
| `methods[].warmup.response_bytes` | float? | The reply body on average over the warm-up's successes; `null` — there were no successes |
| `methods[].latency` | object | The latency of successful calls, with timeouts and cut-off calls as lower bounds. A `DEADLINE_EXCEEDED` that the service sent before 90% of the call's timeout is its own reply: recorded as measured, not as a bound |
| `methods[].latency.min`, `methods[].latency.p50`, `methods[].latency.p90`, `methods[].latency.p95`, `methods[].latency.max` | percentile? | The minimum, the percentiles, the maximum |
| `methods[].latency.p99` | percentile? | The p99; null while the method has fewer than 100 observations (`observations`): then the p99 would be the maximum |
| `methods[].latency.p999` | percentile? | The p99.9 by the same rule; null while the method has fewer than 1000 observations (`observations`): then the p99.9 would be the maximum |
| `methods[].p99_without_client_waits` | percentile? | The p99 of the same calls without client-side waits; it may come out a little low |
| `methods[].observations` | int | The observations behind the percentiles of `latency` |
| `methods[].censored` | int | Of them, only a lower bound is known |
| `methods[].invalid_latencies` | int | Discarded as impossible (a negative latency) — a sign of a bug in the code, not in the target |
| `methods[].timed_out` | int | Sent and ended by the timeout: there is no reply within the timeout, or a `DEADLINE_EXCEEDED` from the service. The report's note "got no answer" counts only the first |
| `methods[].timed_out_after_wait` | int | Of `timed_out` — sent when less than half of the timeout was left |
| `methods[].cut_off` | int | Sent and got no status |
| `methods[].unreachable` | int | Did not reach the target |
| `methods[].unclassified` | int | The sender gave no category — a defect of the sender, not an observation about the target |
| `methods[].outside_timeline` | int | Not in `seconds`: the moment of the call did not land on the scale |
| `methods[].<category>` | object | The replies of this category |
| `methods[].<category>.count` | int | How many calls are in it |
| `methods[].<category>.p50`, `methods[].<category>.p90`, `methods[].<category>.p95`, `methods[].<category>.p99`, `methods[].<category>.max` | percentile? | Its reply time |
| `methods[].client_error` | int | The client refused to send |
| `methods[].expect_failures` | []object | Absent without checks; `[]` if no measured reply failed a rule. Sorted by field path, then operator; values, response bodies and regex patterns are not included. (not released) |
| `methods[].expect_failures[].path` | string | Protobuf field path (not released) |
| `methods[].expect_failures[].operator` | string | `equal`, `not_empty`, or `regex` (not released) |
| `methods[].expect_failures[].count` | int | Measured replies failing this rule; do not sum these counts as additional failed calls (not released) |
| `methods[].failure_codes` | []object | The failed calls by gRPC codes |
| `methods[].failure_codes[].code` | string | The canonical name of the code (`UNAVAILABLE`); the list may grow |
| `methods[].failure_codes[].count` | int | How many |
| `methods[].failure_codes[].from_target` | bool | `true` — the refusal came from the target: the status over the network or REFUSED_STREAM; `false` — the client set the code |
| `methods[].error_samples` | map | The masked examples by failure category (`request_error`, `overload`, `failure`, …), at most 3 per category, in the order they were accepted. `{}` without `-error-samples` and on a row with no examples. Each item: `status` — the code name as in `failure_codes`, `null` when there is none or it is not a gRPC code; `message` — `quota exceeded`, `invalid argument` or `[masked]` (not released) |
| `methods[].slowest_calls` | []object | Absent without `-slowest-calls`, `[]` when no call qualifies. Up to 10 per row, decreasing exact latency; ties by earlier send time, then ID. Examples of completed calls, not percentiles; no bodies or secret headers are retained (not released) |
| `methods[].slowest_calls[].sent_at` | string | RFC 3339, UTC, with up to 9 fractional-second digits (subject to clock resolution): when the generator transport took the body to send, not when it arrived at the service (not released) |
| `methods[].slowest_calls[].latency_ns` | int | Exact observed client-side duration of a completed call from its scheduled tick, in nanoseconds, not rounded to histogram buckets and not time spent inside the service (not released) |
| `methods[].slowest_calls[].category` | string | Canonical completed-call category name, as in the other counters (not released) |
| `methods[].slowest_calls[].request_id` | string | Sender-generated ID: 32 lowercase hexadecimal characters, exactly the value sent as `x-request-id` (not released) |
| `methods[].silent_from_s` | int? | The second from which the target answered none of the calls sent; `null` — there is no silence |
| `methods[].silent_sent_rps` | int? | How many calls went out in the second before it (the first one, if the silence began at the start) |
| `methods[].silent_planned_rps_low`, `methods[].silent_planned_rps_high` | int? | The planned rate of the stages in the same second; `null` also when no stage was running in it |
| `methods[].last_answer_at_us` | int? | When the last call that the target answered was sent; `null` — it never answered |
| `methods[].dataset` | object? | Request file of the call or scenario step; null when absent. In a step, coverage counts assignments to handed-out iterations, not reached steps. |
| `methods[].dataset.file` | string | The path, as written in the config |
| `methods[].dataset.sha256` | string | The file's SHA-256 as it lies on disk, with the byte-order mark, 64 hexadecimal digits |
| `methods[].dataset.records` | int | Requests in the file |
| `methods[].dataset.used` | int | Number of distinct records assigned at least once. |
| `methods[].dataset.used_max` | int | Maximum assignments to a single record; in a search, from the first search step to the end of this run. |
| `methods[].dataset.order` | string | Order or selection distribution of the records. |
| `methods[].dataset.seed` | int? | Seed of random selection, from 0 to 9007199254740991; null for file order. |
| `methods[].dataset.reuse` | bool | `false` — the call sends each record at most once (`dataset_reuse: false`); otherwise `true` |
| `methods[].templates` | object? | The call's templates (`templates: true`); `null` — there are none. An object, not a list. |
| `methods[].templates.placeholders` | []string | Which placeholders `data` uses, alphabetically: `seq`, `uuid`. |
| `methods[].templates.last_seq` | int | How many requests of the call were handed to the sender over the process, the ramp and the warm-up included: the number of the last. In a search it counts the whole search. |
| `methods[].seconds` | []object | The per-second scale, see below |
| `methods[].windows` | []object | The measured part of the run in at most 60 windows, see below; `[]` when there are no windows (a breaking-point search step, nothing measured, or a method outside the eight fastest by plan — see `windows_omitted`). |
| `windows_omitted` | []string | Methods that the memory limit gave no windows: the run has windows only for the eight methods with the highest planned rate; empty when there was nothing to cut |
| `recovery` | object | Optional client-side recovery observation; omitted without `load.recovery`. Does not affect ordinary run verdict or exit code (not released) |
| `recovery.call_index` | int | One-based index of the selected original call in `load.calls` (not released) |
| `recovery.method` | string | Method row key, as in `methods[].method` (not released) |
| `recovery.spike_stage` | int | One-based index of the selected constant spike stage (not released) |
| `recovery.window_us` | int | Configured full observation-window width in whole microseconds (not released) |
| `recovery.tolerance_percent` | string | Configured allowable p99 growth as a percentage string (not released) |
| `recovery.baseline_samples` | int | Sum of individually usable successful uncensored latency samples in the planned zero to three full baseline windows. It can include samples from incomplete or otherwise ineligible windows and be nonzero even when the merged baseline p99 bounds are `null` (not released) |
| `recovery.baseline_p99_low_ns` | int? | Lower bound of the merged baseline p99, widened by the observed clock step, in ns; `null` without valid baseline evidence (not released) |
| `recovery.baseline_p99_high_ns` | int? | Upper bound of the merged baseline p99, widened by the observed clock step, in ns; `null` without valid baseline evidence (not released) |
| `recovery.spike_planned` | int | Number of scheduled ticks in the selected spike stage (not released) |
| `recovery.spike_sent` | int | Number of calls counted as sent from those spike ticks; not a count of arrivals at the server (not released) |
| `recovery.spike_failed` | int | Failed sent calls among those spike ticks, excluding aborts (not released) |
| `recovery.post_tail_ns` | int | Duration of the final partial post-spike window excluded from observation, in ns (not released) |
| `recovery.status` | string | `confirmed`: two consecutive full windows definitely within tolerance; `not_confirmed`: adequate observation without such a pair; `insufficient_data`: no reliable decision. This is not a verdict about the target (not released) |
| `recovery.confirmation_us` | int? | End of the second consecutive definitely-in-tolerance full post-spike window measured from the spike end, in whole microseconds; `null` unless confirmed. Not the first faster reply (not released) |
| `recovery.reason` | string | Reason code: `invalid_run`, `generator_limited`, `clock_unreliable`, `baseline_incomplete`, `baseline_invalid`, `baseline_insufficient_samples`, `spike_incomplete`, `post_incomplete`, `post_invalid`, `post_insufficient_samples`, `threshold_uncertain`, `too_few_post_windows`, `no_confirmed_pair`, `confirmed_within_tolerance`, `first_two_within`. `first_two_within` confirms the pair but does not establish instant recovery (not released) |
| `recovery.windows` | []object | Planned full observation windows in order, at most three baseline and 60 post-spike windows; `[]` if none (not released) |
| `recovery.windows[].phase` | string | `baseline` or `post` (not released) |
| `recovery.windows[].index` | int | One-based window index within its phase (not released) |
| `recovery.windows[].start_ns` | int | Planned window start relative to the run schedule start, in ns; tick membership is by scheduled time (not released) |
| `recovery.windows[].width_ns` | int | Planned full window width in ns (not released) |
| `recovery.windows[].planned` | int | Number of scheduled ticks in the window (not released) |
| `recovery.windows[].sent` | int | Calls counted as sent from those scheduled ticks (not released) |
| `recovery.windows[].failed` | int | Failed sent calls from those ticks, excluding aborts (not released) |
| `recovery.windows[].samples` | int | Number of uncensored successful latency samples in the window (not released) |
| `recovery.windows[].p99_low_ns` | int? | Lower p99 bound widened by the observed clock step, in ns; `null` for a non-eligible window (not released) |
| `recovery.windows[].p99_high_ns` | int? | Upper p99 bound widened by the observed clock step, in ns; `null` for a non-eligible window (not released) |
| `recovery.windows[].quality` | string | `eligible`, `incomplete`, `invalid`, or `insufficient_samples`; an eligible window has full valid coverage, no failures and at least 1,000 successful exact samples (not released) |
| `recovery.windows[].relation` | string? | `within` if the whole widened p99 interval is within tolerance, `above` if definitely above, `uncertain` otherwise; `null` without both eligible post-spike and valid baseline evidence (not released) |

### Second: `methods[].seconds[]`

The scale covers the whole run, the warm-up included, up to the last second in which something happened. Unlike the totals,
every call is in it. Check: `Σ begun` + `outside_timeline` — all the calls of the method.

| Field | Type | Meaning |
|---|---|---|
| `methods[].seconds[].warmup` | bool | The second starts in the excluded window (the ramp and the warm-up). If the window ends in the middle of a second (`warmup: 1.5s`), this second is marked `true`, but it holds both warm-up calls and measured ones: the `Σ succeeded` over seconds with `warmup: false` is less than the total by the measured part of that second |
| `methods[].seconds[].begun` | int | Calls started in this second |
| `methods[].seconds[].succeeded`, `methods[].seconds[].overload`, `methods[].seconds[].failure`, `methods[].seconds[].client_error`, `methods[].seconds[].bad_response`, `methods[].seconds[].request_error`, `methods[].seconds[].timed_out`, `methods[].seconds[].unreachable`, `methods[].seconds[].cut_off`, `methods[].seconds[].aborted`, `methods[].seconds[].unclassified` | int | Calls that ended in this second, by category |
| `methods[].seconds[].not_sent_generator`, `methods[].seconds[].not_sent_stream`, `methods[].seconds[].not_sent_connection` | int | Timeouts before sending that ended in this second, by cause |
| `methods[].seconds[].in_flight` | int | Calls in flight at the end of the second |
| `methods[].seconds[].lag_calls`, `methods[].seconds[].lag_sum_us`, `methods[].seconds[].lag_max_us` | int | For the calls planned for this second: how many, the sum and the maximum of the start lag |
| `methods[].seconds[].observed_calls` | int | Of them, the successful ones |
| `methods[].seconds[].observed_lag_sum_us`, `methods[].seconds[].transport_wait_sum_us`, `methods[].seconds[].service_time_sum_us` | int | For the successful ones: the sum of the start lag, the wait before sending (connection and stream), the time from sending to the reply. Together — their latency |
| `methods[].seconds[].planned_rps` | float | The rate the plan offered in this second: the average over the part of the second covered by the plan and the sending, rounded to 3 digits; `0` where the plan had already ended |
| `methods[].seconds[].scheduled_sent` | int | Calls planned for this second that went out; the unsent ones are not counted |
| `methods[].seconds[].scheduled_failed` | int | Of them, the calls that failed, that is, ended outside `succeeded` and `aborted`. Counted by the planned second, unlike the category fields above, which count by the second of the end; calls still in flight at the end of the run are not included, so this is a lower bound |

### Window: `methods[].windows[]`

The windows cut the measured part of the run, from the end of the warm-up, into pieces of `max(1 s, measured part / 60)`,
rounded up. A call belongs to the window of its planned time, however it ended. This is only for display: neither the total,
nor a limit, nor a verdict reads them, and the p50 and p99 of the windows have two significant digits, so they are not compared
with the totals by the last digit. The row's `sent/s` is a rate truncated to the printed digit, never rounded up: a row does not
credit itself with calls that did not go out.

| Field | Type | Meaning |
|---|---|---|
| `methods[].windows[].start_us` | int | The start of the window in microseconds from the end of the warm-up. |
| `methods[].windows[].width_us` | int | How much of the run the window covers: the planned width, smaller for the last window of a run that stopped earlier. |
| `methods[].windows[].sent` | int | Calls planned in the window and sent, by the method's definition of `sent`. |
| `methods[].windows[].failed` | int | Of them, the unsuccessful ones, by the method's definition of `failed`. |
| `methods[].windows[].p50_us`, `methods[].windows[].p99_us` | int? | The window's latency percentiles in microseconds; `null` in a window without observations. |
| `methods[].windows[].p99_bound` | bool | The window's p99 is a lower bound: a call that did not finish reaches up to it. |

### Scenario: `scenarios[]`

One object per scenario. The unit of counting is the iteration: the call and the steps after it, started by one tick of the
schedule ([scenario](#scenario-steps-after-a-call)). The steps' methods are in `methods[]` as ordinary methods, so
`leettest compare` compares them the same way.

| Field | Type | Meaning |
|---|---|---|
| `scenarios[].name` | string | The name from `load.calls[].scenario`, as written |
| `scenarios[].iterations` | int | How many iterations ended; not the number of calls |
| `scenarios[].categories` | object | The outcome of each iteration by one of the 11 categories ([categories](report.md#reading-the-report)); all keys are always present, the sum equals `iterations` |
| `scenarios[].categories.success`, `scenarios[].categories.request_error`, `scenarios[].categories.overload`, `scenarios[].categories.failure`, `scenarios[].categories.timed_out`, `scenarios[].categories.cut_off`, `scenarios[].categories.unreachable`, `scenarios[].categories.client_error`, `scenarios[].categories.bad_response`, `scenarios[].categories.aborted`, `scenarios[].categories.unclassified` | int | How many iterations ended with this outcome |
| `scenarios[].latency` | object | The latency of an iteration: from the schedule tick to the end of the last step |
| `scenarios[].latency.p50`, `scenarios[].latency.p99` | percentile? | The percentiles over `observations`; `lower_bound` — as for `methods[].latency`: an iteration that the timeout or a stop cut off lasted at least that long. An iteration whose late step was not sent is a lower bound up to the moment the step gave up; an unsent first step is not measured. An early `DEADLINE_EXCEEDED` from the target is its own reply, measured, as in `methods[].latency`. `p99` — `null` with fewer than 100 observations |
| `scenarios[].observations` | int | Iterations that have a latency |
| `scenarios[].censored` | int | Of them, known only as a lower bound |
| `scenarios[].steps` | []object | The steps in order, the first is the call itself |
| `scenarios[].steps[].method` | string | The step's method, written as `methods[].method` |
| `scenarios[].steps[].reached` | int | Iterations that reached the step |
| `scenarios[].steps[].failed_here` | int | Of them, those that failed at this step |
| `scenarios[].steps[].aborted_here` | int | Of them, those interrupted at this step |
| `scenarios[].steps[].not_sent_here` | int | Of them, those not sent at this step |
| `scenarios[].steps[].not_reached` | int | Iterations that did not reach the step: `reached` + `not_reached` = `iterations`, and the next step's `reached` = this `reached` minus the three previous counters |
| `scenarios[].profile` | object | Optional stage profile of whole iterations; absent when no profile (not released) |
| `scenarios[].profile.call_index` | int | Original call number, from 1 (not released) |
| `scenarios[].profile.stages` | []object | Same fields as method profile stages, with rates and counts in iterations; `sent` is started iterations and `failed` started non-success/non-abort (not released) |
| `scenarios[].profile.stages[].iterations` | int | All measured iteration results in this stage, including an unsent first step (not released) |

### Breaking-point search: `mode: "breakpoint"`

The search writes another object: the fields `schema_version`, `leettest_version`, `target`, `started_at` are as in the run above,
and there are no ordinary-run fields at the top level. Each run lies in `breakpoint.runs` with its full report
([search](report.md#breaking-point-search)).

| Field | Type | Meaning |
|---|---|---|
| `method` | string | The method the search loaded |
| `breakpoint` | object | The search's result |
| `breakpoint.outcome` | string | The closed list: `broke`, `broke_at_first`, `held_all`, `run_limit`, `stopped`, `invalid` |
| `breakpoint.held_rps` | int? | The highest rate the target held; `null` — there was none that held |
| `breakpoint.broke_rps` | int? | The lowest rate at which the target broke or the run hit its limit; `null` — it did not break |
| `breakpoint.errors_limit` | string | The error limit the search ran with, as a percentage: `"1%"` by default. A step broke above it; `100%` — errors do not break a step |
| `breakpoint.why` | string? | The cause of the run that ended the search, from the closed list: `errors`, `p99_limit`, `p99_vs_base`, `connection`, `no_recovery`, `generator`, `in_flight_cap`, `stream_limit`, `stream_wait`, `client_errors`, `clock_step`, `request_errors`; `null` — there is no cause. `client_errors`: the limit was crossed only by client-side errors, the target's own errors are within it; the result is `run_limit` |
| `breakpoint.stop_reason` | string? | What ended the search: `dataset_exhausted` (the file ran out with `dataset_reuse: false`), `seq_overflow` (`{{seq}}` did not fit a field; only in builds newer than the last release), `requested` (the user stopped it); `null` — the search ended by itself |
| `breakpoint.scenario` | string? | The name of the scenario that was searched; `null` — a search of a single call |
| `breakpoint.rate_unit` | string | What the search's rates count: `iterations` — the scenario's iterations per second, `calls` — calls per second |
| `breakpoint.broke_step` | object? | The step that broke first in the run that ended the search; `null` — no call or step is named. `why` names the cause of the whole search, and `broke_step` — the step that first hit its knee or its errors, so they may name different steps: with `why: "errors"` and `broke_step.step: 1`, step 1 could have broken on its knee (p99 rose 3.4 times, no errors), while the 7% errors were at step 3 |
| `breakpoint.broke_step.step` | int | The step's place in the scenario, from 1: the head is 1 |
| `breakpoint.broke_step.method` | string | The method of the step's row, as in the run report's `methods[].method` |
| `breakpoint.notes` | []string | The search's notes, text for a person in ASCII; do not parse |
| `breakpoint.runs` | []object | All runs in order |
| `breakpoint.runs[].kind` | string | `step`, `repeat` or `probe` |
| `breakpoint.runs[].planned_rps` | int | The run's planned rate |
| `breakpoint.runs[].sent_rps` | int | The rate at which the calls actually went out: only what was sent counts |
| `breakpoint.runs[].broken` | bool | `true` — the run broke the target |
| `breakpoint.runs[].recovered` | bool? | For a `probe`: the target returned to a p99 within 1.5 of the original; for `step` and `repeat` — `null` |
| `breakpoint.runs[].why` | string? | The run's cause, the same closed list as `breakpoint.why`; `null` — there is no cause |
| `breakpoint.runs[].broke_step` | object? | The step that broke first in this run; `null` — no call or step is named |
| `breakpoint.runs[].broke_step.step` | int | The step's place in the scenario, from 1: the head is 1 |
| `breakpoint.runs[].broke_step.method` | string | The step row's method |
| `breakpoint.runs[].report` | object | The full report of this run, the same object as the ordinary run's JSON (the fields above) |

## Markdown summary: `leettest summary` (not released)

### Include method names

To include the RPC names in a summary for the service developers:

```sh
leettest summary -method-names report.json
```

Use this flag only if everyone who can read the summary may see those names. A missing or invalid name appears as a dash; thresholds still refer to the numbered rows.

### Without method names (default)

`leettest summary report.json` reads one `-json-file` report and prints a Markdown summary of it to
stdout — for a CI job's own page, where the build log is hard to read. The file is the only argument;
anything else is exit code `1`, and the file is not read.

| Exit code | What happened |
|---|---|
| `0` | The summary was written, whatever the report says: a missed limit or an invalid run is text on the page, not an error here |
| `1` | The file could not be read, or is not UTF-8 JSON that this LeetTest summarizes (a wrong `schema_version`, a `mode` other than `run` or `breakpoint`, a type that does not match) |

The output is deterministic: the same file always gives the same bytes. It holds only what the report
holds — method names, targets, notes and any other free text are never printed, so nothing of the run
reaches the page beyond the numbers. A reason code the summary does not know is printed as
`unrecognized`; the summary never invents a reason. Diagnostics name neither the file nor its content.

## Comparing reports: `leettest compare`

`leettest compare [flags] before.json after.json` reads two `-json-file` reports of one kind — two searches or two runs — and prints what changed.
Flags can go before, between, or after the files. Use `--` before a filename that starts with a dash.

| Flag | What it does |
|---|---|
| `-max-capacity-drop` | Two searches: the limit of the fall of capacity (`held_rps`) in percent of the "before" capacity, for example `10%`. Without it the capacity is printed but not judged |
| `-max-p99-rise` | Two runs: the limit of the rise of each method's p99 in percent of the "before" p99, for example `20%` |
| `-max-errors-rise` | Two runs: the limit of the rise of the share of failed calls in percentage points, for example `1%` |
| `-output` | The report's format on stdout: `text` (the default) or `json` for scripts and CI. Any other value — code 1, the files are not read |

The exit codes are the same for both formats: `0` — within the limits or there are no limits, `1` — a report was not read or the flags did not match,
`2` — the reports are not comparable or the limit cannot be decided, `4` — a limit is broken (and next to a check that cannot be decided).

The p99's rise is counted and judged by the printed `ns` — the top of the histogram bucket, as in the run's report; the bottom of the bucket, which fixed limits
(`pass`, `p99_limit`) compare against, is not substituted here. The real difference of the p99s lies in [the bottom of "after" − the top of "before", the top of "after" − the bottom of "before"],
where bottom and top are the edges of each p99's bucket.

The `scenarios` block of the `compare` report is not read: the steps' methods are compared as ordinary methods.

## Compare JSON

`leettest compare -output json` writes one object and a line break to stdout, nothing more; on exit code 1 stdout is empty. The exit codes and stderr are the same as for text.
The object holds the reports' own numbers and the verdicts; there is no change percentage in it — the script computes it itself from the values. The cause of `unknown` is a
value from the closed list in `checks[].reason`, and `why` is the same words the text prints.

Method names are written in two ways. In `differences` and in the text, a method without a leading `/` (`pkg.Svc/Do`). In `checks[].method` the name is as in the report: for a run, with a leading `/` (`/pkg.Svc/Do`); for a search, without it.

A field that a check does not have, given its kind, is `null`: for `capacity` the `*_p99` and `*_errors` are empty, for `p99` the others are empty. A verdict exists only when the check has a limit.

| Field | Type | Meaning |
|---|---|---|
| `schema_version` | int | The schema version, now `1` |
| `mode` | string | Always `"compare"` |
| `compared_mode` | string | The kind of the compared reports: `"run"` or `"breakpoint"` |
| `leettest_version` | string | The version of LeetTest that compared (not of the reports) |
| `base`, `new` | object | The "before" report and the "after" report |
| `base.path`, `new.path` | string | The path to the file, as given on the command line |
| `base.name`, `new.name` | string | The report's name; an empty one stays `""` |
| `base.started_at`, `new.started_at` | string | The start, as in the report |
| `base.leettest_version`, `new.leettest_version` | string | The LeetTest version that wrote the report |
| `base.labels`, `new.labels` | map | The passport's labels; `{}` without a passport or without labels |
| `comparable` | bool | `true` — the reports do not differ in anything that makes them incomparable, and the runs have a common method |
| `differences` | []object | What makes the reports incomparable, in the order of the comparison; `[]` if nothing |
| `differences[].field` | string | The field's name, as in the `differs:` line (`target`, `method`, `leettest_version`, `passport.config_sha256`, `schedule`, `methods`, `dataset <method>`). No passport — `passport` |
| `differences[].base` | string | The "before" value; `none` — the report has no dataset, passport or `schedule` |
| `differences[].new` | string | The "after" value; for `passport` — `present` where the passport exists |
| `verdict` | string? | The worst verdict of the checks that have a limit: `fail`, otherwise `unknown`, otherwise `pass`; `null` — no limit set |
| `checks` | []object | The checks in the order of the text: a search has one (`capacity`); a run has, for each common method in the "before" order, first `p99`, then `errors`; `[]` if there is nothing to compare |
| `checks[].method` | string | The check's method; the names — see above |
| `checks[].key` | string | `capacity`, `p99` or `errors` |
| `checks[].base_capacity`, `checks[].new_capacity` | object? | The search's capacity; `null` — not measured, or another kind of check |
| `checks[].base_capacity.rps`, `checks[].new_capacity.rps` | int | The capacity in rps |
| `checks[].base_capacity.bound`, `checks[].new_capacity.bound` | string | `exact` — the search broke; `rps` — the highest rate held; `lower` — it ended before a break, the capacity is at least `rps`; `upper` — it broke on the first step, the capacity is below `rps` |
| `checks[].base_outcome`, `checks[].new_outcome` | string? | The search's `breakpoint.outcome`; only for `capacity` |
| `checks[].base_p99`, `checks[].new_p99` | object? | The method's p99 — the same object as the run report's `latency.p99`; `null` — too few measurements, or another kind of check |
| `checks[].base_p99.us`, `checks[].new_p99.us` | int | The p99 in whole microseconds |
| `checks[].base_p99.ns`, `checks[].new_p99.ns` | int | The p99 in whole nanoseconds; the rise is counted by it. For a report without `ns` — `us` × 1000 |
| `checks[].base_p99.lower_bound`, `checks[].new_p99.lower_bound` | bool | `true` — the tail hit the timeout, the real p99 is larger |
| `checks[].base_errors`, `checks[].new_errors` | object? | The method's share of failed calls, in parts; `null` — another kind of check |
| `checks[].base_errors.bad`, `checks[].new_errors.bad` | int | All unsuccessful calls and those lost to the connection |
| `checks[].base_errors.bad_client`, `checks[].new_errors.bad_client` | int | The part of `bad` that says nothing about the target: rejected requests, client errors, our `bad_response` |
| `checks[].base_errors.total`, `checks[].new_errors.total` | int | The sent calls and those lost to the connection; `0` stays `0` |
| `checks[].limit_percent` | string? | The check's limit, as written in the flag (`"20%"`); `null` — no limit set |
| `checks[].verdict` | string? | `pass`, `fail` or `unknown`; `null` — there is no limit |
| `checks[].reason` | string? | Only for `unknown`, a value from the list below; otherwise `null` |
| `checks[].why` | string? | Only for `unknown`: the same words the text prints after `unknown, `; do not parse |

The causes of `unknown` are a closed list; of the first six, the first matching one wins:

- `not_comparable` — the reports are not comparable, the numbers are not matched;
- `method_invalid` — the method on one side is invalid;
- `invalid` — the run on one side is invalid;
- `incomplete` — the run on one side did not reach the end;
- `generator` — the generator itself held one side;
- `stream` — the stream cap held one side;
- `few_observations` — too few measurements for the p99;
- `base_zero` — the base is zero (p99 0 µs or capacity 0 rps), there is no fraction of it;
- `censored` — the p99 hit the timeout and does not decide the limit;
- `nothing_sent` — nothing was sent on one side;
- `client_errors` — the client's own errors decide it;
- `not_measured` — the capacity of one side was not measured;
- `broke_at_first` — the search broke on the first step, the fall is not visible;
- `lower_bound` — the search ended before a break, the capacity is a lower bound.

## Comparing connection counts: `leettest compare-connections` (not released)

Compare saved, separate runs of the same experiment:

```sh
leettest compare-connections -min-p99-improvement 5% -output json one.yaml one.json two.yaml two.json four.yaml four.json
```

Flags come first. Each pair is the original config file and its own saved `-json-file` report, in that order. The explicit threshold must be above 0% and below 100%, with at most three decimal places. Text is the default output. This command is offline: it does not connect to a target, run a test, read referenced data files, or change ordinary `leettest compare`.

The config bytes must match each report's `passport.config_sha256`; the parsed configurations must match except for `app.connections`. The first version supports one fixed-rate unary method resolved by reflection (ramp and warm-up are allowed), without profiles, scenarios, flows, searches, recovery, datasets, templates, DNS or metadata refresh, external descriptor/certificate files, or metadata substitutions. Use files up to 1 MiB for configs and 64 MiB for reports. Counts must be distinct, from separate runs, and the report must show the configured and opened connections, no reconnects, identical target, version, machine passport characteristics and in-flight cap. Only complete, valid, exact-schedule runs that sent all planned ticks successfully, with enough uncensored exact p99 observations, count. Reported wall-clock run intervals must not overlap, including the possible 999 ns of truncation in duration_us. The elapsed time must cover the last scheduled tick; enough measured ticks must have time to reach the lower endpoints of the p50 and p99 histogram buckets before the possible finish, after the exact ramp and warm-up cutoff. This is a necessary rank bound, not a reconstruction of actual per-call latencies. The saved p50 must be consistent and the clock step must obey the same per-method quarter-p50 limit as the run. Missing, ambiguous, unsupported, or invalid evidence makes the entire observation unknown; it is not silently discarded.

Points are sorted by connection count. The improvement from a to b is (p99(a) − p99(b)) / p99(a); reaching the threshold counts as an improvement. The command reports a tested plateau only if one count and at least two higher sampled counts have p99 values strictly within the threshold of each other in either direction. A substantial deterioration is not a plateau. The comparisons use exact integer nanoseconds and rational arithmetic; displayed percentage changes are rounded to three decimal places. Two usable counts are enough for a pair comparison, not for a plateau.

JSON mode writes one object with `schema_version: 1`, `mode: compare_connections`, `outcome` (`observed_plateau`, `no_plateau_observed`, or `unknown`), `min_p99_improvement`, nullable `plateau_connections`, `points` (input pair, connections, p99 in ns, observations, reason if unusable), adjacent `pairs` (from, to, p99 improvement as a percent, observation), the reason for an unknown result, and a caveat. Exit 0 means the plateau observation was decided, including no plateau observed; exit 2 is unknown; exit 1 is usage or write failure.

This is only the observed client-side result at the tested load and counts. A load balancer or DNS may send different connections to different backends. Repeat experiments to check noise; a plateau is neither a proven server bottleneck or capacity limit nor a recommended optimal connection count.

## Inspecting a schema: `leettest inspect` (not released)

`leettest inspect [flags]` reads a schema and prints its methods, or one method with its types. The
command calls nothing: neither the service's methods nor the load generator; it writes no config.
The schema source is exactly one: repeatable `-proto` (with optional repeatable `-import-path`), or
one `-protoset`, or one `-target` for reflection. Sources cannot be mixed; there is no implicit
`-target`.

| Flag | What it does |
|---|---|
| `-proto` | A `.proto` file; repeat for several. Imports are looked up in `-import-path`; services of imported files are listed too (not released) |
| `-import-path` | A directory imports are looked up in; repeat for several. `google/protobuf/…` needs no path (not released) |
| `-protoset` | A descriptor set, as `protoc --include_imports --descriptor_set_out` writes it (not released) |
| `-target` | A gRPC address to reflect over; reflection RPCs only, the service's methods are never called (not released) |
| `-tls` | TLS for `-target`, minimum version 1.2; without `-tls` the connection is insecure. Only with `-target` (not released) |
| `-method` | One method `package.Service/Method`: its signature and reachable type definitions instead of the listing (not released) |

Without `-method` each method is one line in lexical order of the full name:
`package.Service/Method input -> output kind`, where kind is `unary`, `server-streaming`,
`client-streaming` or `bidirectional`. An empty schema prints `no methods found`. The reflection
services themselves (`grpc.reflection.v1.ServerReflection`, `grpc.reflection.v1alpha.ServerReflection`)
are left out of the listing.

With `-method` the signature and the definitions of every reachable type are printed: types by full
name, fields by number (number, proto name, JSON name, type, repetition, requiredness, explicit
presence, real oneof membership). Maps print as `map<key, value>` without the synthetic entry
message; enums in declaration order, aliases included. Each type is defined once; cycles and shared
types print as references. `google.protobuf.Any` is not expanded. Comments, default values and
custom options are not printed.

Exit codes: `0` — a complete result, `1` — an error (unknown method, malformed name, missing import,
reflection off, timeout, write failure); on an error stdout is empty and the diagnostic goes to
stderr. A reflection lookup is bounded by 3 seconds, as `init`'s is.

## Recovery after a load spike (not released)

Use recovery only to observe one local, unary staged call, not to infer the server's state. Set all four keys in the optional block:

    load:
      recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}

Indices count the original calls and the selected call's explicit stages from one. The immediately previous and next stages hold the same positive rate; the spike holds a higher constant rate. Window is a positive duration in whole microseconds; tolerance is a string from 0% to 999999.999% with at most three fractional digits. At most 60 full post-spike windows are allowed, and at least three full baseline windows and two post windows with 1,000 successful exact samples each are needed to confirm. Partial evidence never adds load. No ramp, warmup, breakpoint, flows, scenarios, real mode, -fake, -dry-run or -repeat above one. The ordinary pass and exit behavior stays unchanged.

Every configured method, not just the observed call, must be resolved as unary using local `.proto` files, a protoset or server reflection. A run refuses an unresolved or streaming method rather than proceeding with a warning. Without a local schema, `check` is still only a partial offline check.

Check the configuration locally using `leettest check -c examples/recovery.yaml`. To observe the profile against your own local reference stand, start it first and then run `leettest -c examples/recovery.yaml -output json`. This example holds 200 requests/s, spikes to 500, and returns to 200; it does not prescribe or simulate a change to the server's latency. The reference stand may have no slowdown. Do not prescribe these rates to an unapproved target.

### Two request sizes at one rate (unreleased)

Use two separate runs, not a dataset that mixes sizes. From the repository root with the local reference stand running, the following sends 100 requests/s per run. Its `Transfer` method always returns the same reply, so a larger request does not also enlarge the reply.

```sh
dir=$(mktemp -d)
cp examples/wallet.protoset "$dir/"
cat > "$dir/small.yaml" <<'YAML'
app:
  target: {ip: 127.0.0.1, port: 50051}
  tls: false
  protoset: wallet.protoset
load:
  calls:
    - method: wallet.v1.WalletService/Transfer
      rps: 100
      duration: 10s
      timeout: 1s
      data: {from: aaa}
YAML
sed 's/from: aaa/from: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/' "$dir/small.yaml" > "$dir/large.yaml"
leettest -plain -c "$dir/small.yaml" -json-file "$dir/small.json" &&
  leettest -plain -c "$dir/large.yaml" -json-file "$dir/large.json" &&
  leettest compare-payloads "$dir/small.yaml" "$dir/small.json" "$dir/large.yaml" "$dir/large.json"
```

Only the last LeetTest command is offline. It prints each **configured uncompressed protobuf body** (5 B and 34 B here), the measured exact p99 and failed/sent counts. No filenames, credentials or body values are printed. A timing difference is an observation, not proof the size caused it.

Keep both original YAML files, both JSON reports and the unchanged local protoset. Each report must match the SHA-256 of its own YAML; the reports do not attest the historical protoset. With gzip, the observed mean raw request size must also match. Without gzip the size is reconstructed, not a wire measurement.

The command accepts one unary call at a constant rate and one top-level singular string or bytes field (use its unambiguous proto name). Well-known `google.protobuf.*` input messages are not supported. Use complete reports in the current LeetTest JSON format; unknown or case-altered JSON keys, omitted mandatory fields and inconsistent counters are refused. Only the keys shown above plus optional `app.compression: gzip` are supported; TLS and timeout can be omitted. Configs must agree outside the field value. The protoset must be a regular `.protoset` file beside its config. Limits: 1 MiB per config, 8 MiB per protoset, 32 MiB per report. Missing precision, unequal recorded settings or machine passports, incomplete call counts, invalid or overlapping runs, inexact scheduling and insufficient samples produce an error, not a comparison. Exact scheduling currently requires Linux; equal passports do not establish that the physical host or target conditions were identical. Ordinary `leettest compare` still refuses different config hashes.
