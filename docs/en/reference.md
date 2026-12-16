# <img src="../../assets/icon.png" width="24" alt="" align="top"> Reference

[Русский](../ru/reference.md) · [English](reference.md) · [Deutsch](../de/reference.md) · [简体中文](../zh-CN/reference.md)
[← Home](README.md)

> Translated from [docs/ru/reference.md](../ru/reference.md) at 772218e, 2026-12-08. If they differ, the
> Russian one is right.

Every config field, every flag, and what the tool checks before the start. How to read the report
is in the [report page](report.md#reading-the-report).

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

The config, a dataset, a report for `compare` and the settings file are UTF-8; a leading byte-order mark, which Windows Notepad writes, is accepted. A UTF-16 file is refused with `file is UTF-16; save it as UTF-8`.

| Field | What it does |
|---|---|
| `name` | Optional. What to call the run in the header. Left out — the service name if every method belongs to one service, otherwise the config file name |
| `labels` | Optional. Pairs `key: "value"` the report's passport prints, for telling runs apart (`env: staging`, `commit: abc123`). A key is 1 to 64 characters of `A-Za-z0-9_.-`; a value is a YAML string of up to 256 bytes, so quote a number (`"1.10"`). `-label` adds a pair or replaces the config's |
| `app.target` | The service address, both keys required: `app.target.ip` and `app.target.port` |
| `app.target.ip` | The service address: an IP or a name (`127.0.0.1`, `localhost`). Empty or left out — `got empty IP`, exit 1. A name is resolved when connecting |
| `app.target.port` | The service port, a whole number from 1 to 65535. Left out or out of range — `got invalid port: 0` (or the value shown), exit 1 |
| `app.tls` | TLS. Left out — on. `false` — an unencrypted connection |
| `app.ca` | A PEM file of certificates to verify the service with instead of the system ones. Needs TLS |
| `app.cert`, `app.key` | A client certificate and its key in PEM, for a service with mTLS. Only together, needs TLS |
| `app.server_name` | The name to check the service's certificate against when it does not name the address in `target`. Needs TLS |
| `app.metadata` | Headers of every call: `authorization`, `x-api-key` and so on. `${NAME}` is taken from an environment variable, `${file:PATH}` from a file |
| `app.metadata_refresh` | (not released yet) How often to read the files named by `${file:PATH}` again during the run: `5m`, `30s`, at least `1s`. Left out — every file is read once, at the start. Needs a header that reads a file. The report prints a `metadata refresh:` line under `settings:` |
| `app.max_response_size` | The largest reply a call accepts: `16MiB`, `512KB`. The unit is required (`MB` = 10⁶ bytes, `MiB` = 2²⁰), below 2 GiB. Left out — 4 MiB, as in gRPC. A larger reply is a `bad response`. A call in flight may buffer up to twice the limit: by default up to 8 MiB each |
| `app.connections` | How many connections to open to the target, a whole number from 1 to 256. Left out — 1. Calls take the connections in turn, and the report prints a `Connections:` block, a row per connection |
| `app.compression` | Compress request bodies: `gzip`. Left out — none. The report prints `bytes: <raw> -> <wire> per call` under the method |
| `app.idle_timeout` | (not released yet) How long a connection may have no call on it before the client closes it: `50s`, `1m30s`, at least `1s` and at least `-connect-timeout`. Left out — 30 minutes, grpc-go's default. The next call opens the connection again. Set it below the idle limit of the proxy or balancer in front of the target. The value is printed in the `settings:` line. More under "Connection idle" below |
| `app.histograms_file` | (not released yet) The same as `-histograms-file`, the path relative to the config file; the flag wins. The key with no value is exit 1 |
| `app.mode` | `local` or `real`, written exactly so (`Real` is an error, so is a key with no value). Left out — `local`. `real` marks a run against a system that serves users and needs `load.ramp` (a ramp from 0 to `rps`) before it sends a call, otherwise exit 1; with `load.breakpoint` it asks for the ramp the same way: it runs from 0 to `breakpoint.from` before the search's first step, and without it the search does not start (exit 1). The report prints the mode under `name`, for `local` too. There is no flag for it, but a `real` run asks before the first call (see `-yes`). It also needs `load.stop_on_errors`, except for a search. |
| `app.proto.files` | The `.proto` files whose services to load, for a service without reflection. Paths are relative to the config file's directory. Each file must lie under one of `import_paths` |
| `app.proto.import_paths` | Where to look for the files and their imports, as `protoc -I`. Paths are relative to the config file's directory. Left out — that directory. The well-known types (`google/protobuf/…`) need no path |
| `app.protoset` | A descriptor set file instead of `.proto` files, built with `protoc --include_imports --descriptor_set_out=FILE`. The path is relative to the config file's directory. Not together with `app.proto`; neither of them — methods come from reflection |
| `load.warmup` | The first N seconds stay out of the percentiles and of `sent`: cold caches spoil them. Warm-up calls do reach the target; the report prints them on a line `warm-up N sent (M failed), excluded from stats` — `sent` plus that line is every call the generator attempted. The target got all of them except those counted as unreachable or client error; `cut off` and timed-out ones may not have fully reached it: a target that does not open its HTTP/2 window (flow control) gets the headers only, and its counters may not see the call. Counts toward `duration`, shorter than any call |
| `load.ramp` | Raise every call from 0 to its `rps`, linearly, over this long before its `duration` starts: the run lasts `ramp` + `duration`, and `duration` keeps its meaning (time at `rps`). Left out or `0s` — none. The ramp's calls stay out of the percentiles and of `sent`, like the warm-up's, which starts when the ramp ends; the report prints both on one line, `ramp and warm-up N sent, excluded from stats`. The limits in `pass` and the error share count the hold only: a target that fails during the ramp and recovers passes, and only that line shows it. The ramp begins with one call at moment 0. With `load.breakpoint` the ramp runs from 0 to `breakpoint.from` once, before the first step, and sits in that step's excluded window together with the `settle`; the later steps and the repeat of the first step go straight to their rate, with no ramp. |
| `load.stop_on_errors` | A percent such as `5%` or `0.5%`, up to three digits after the point, at most `100%` and above zero (`0%` is an error). The run stops when the share of failed calls of one method over the last 5 whole seconds is strictly above the limit and at least two calls failed; each method is judged on its own, and the stop line names it. Failed is any category but `success` and `aborted`; calls that never went out do not count. The window is by the second a call finished in and is checked once a second; the current second is not in it, and the ramp and the warm-up are. A hanging target is seen no sooner than the first call that ended in a timeout, about `timeout` plus the 5 s window. The stop is soft, like Ctrl-C: exit 3, `incomplete`; it outranks `pass`, which then reads `unknown/incomplete`, while `pass` and `stop_on_errors` are independent of each other. `100%` is off: the report prints `stop_on_errors: off (100%)`, the key validates and stops nothing. Left out — nothing is watched at all. Required by `app.mode: real` (except a search); together with `load.breakpoint` it is an error, the search has its own `breakpoint.errors_limit`. |
| `load.calls[].method` | The full method name: `package.Service/Method` |
| `load.calls[].rps` | Requests per second for this method |
| `load.calls[].duration` | How long to load it: `30s`, `5m`, `1h` |
| `load.calls[].timeout` | How long to wait for a reply. Left out — `2s`. Zero does not turn it off, it is an error. Below 1 h: `59m59s` is accepted, `1h` is an error, because the histogram keeps no latency of an hour or more |
| `load.calls[].data` | The request body, see [below](#request-body). Left out — an empty message |
| `load.calls[].dataset` | A file of request bodies instead of `data`, see [below](#a-different-request-each-call-a-dataset). Not together with `data` |
| `load.calls[].dataset_order` | `file` (left out) or `random`: the order of the dataset's requests. Needs `dataset` |
| `load.calls[].dataset_seed` | A whole number from 0 to 9007199254740991 that fixes a random order. Needs `dataset_order: random`. Left out — one is drawn and the report prints it |
| `load.calls[].dataset_reuse` | `true` (left out) or `false`: with `false` no record goes out twice, in the whole process. Needs `dataset` |
| `load.calls[].templates` | `true` or `false` (left out — `false`; a key with no value is an error): turns on the `{{uuid}}` and `{{seq}}` placeholders in `data`, see [below](#a-request-that-changes-templates). Needs at least one placeholder, in its `data` or in the `data` of a step with `templates: true`; not together with `dataset`. |
| `load.calls[].scenario` | The scenario's name: the call itself becomes step 1, the `steps` follow it. Needs `steps`, and the other way round. Not empty, printed in the report as written; it must not equal a method. See [below](#scenario-steps-after-a-call) |
| `load.calls[].steps` | A non-empty list of the steps after the call. Any key of a step other than the nine below is not supported yet and is an error |
| `load.calls[].extract` | A map `name: path`: values of this call's reply that the steps after it read as `{{extract.<name>}}`, see [below](#extract-a-value-from-an-earlier-reply). Only on a call with `steps`; a name is `[A-Za-z_][A-Za-z0-9_]*`, unique in the scenario and read by some later step. Not null, not empty |
| `load.calls[].steps[].method` | The step's method, the full name; required. It is checked before the load, like a call's method |
| `load.calls[].steps[].timeout` | How long to wait for the step's reply, as `load.calls[].timeout`; left out — `2s`, not the call's timeout |
| `load.calls[].steps[].data` | The step's request body, written as `load.calls[].data` (see [below](#request-body)) and checked before the load against the step's own method; a wrong field is a config error, as for a call. Left out — an empty message. `{{…}}` in it is text only with `templates: false` or in a call without `templates: true`; see the next row. Needs reflection, or `app.proto` / `app.protoset`, as a call's `data` does |
| `load.calls[].steps[].templates` | `true` or `false` (a key with no value, or anything but `true`/`false`, is an error): `true` turns on `{{uuid}}` and `{{seq}}` in the step's `data`, see [below](#templates-in-a-step). Needs `templates: true` on the call and a placeholder of its own in the step's `data`. Left out: the body is plain, and braces in `data` under a call with `templates: true` are an error — write `templates: true` on the step, or `templates: false` to send the braces as text |
| `load.calls[].steps[].dataset` | A file of request bodies for the step instead of its `data`, see [below](#dataset-in-a-step). Read and checked like a call's, against the step's own method. Not together with the step's `data` or `templates: true` |
| `load.calls[].steps[].dataset_order` | `file` (left out) or `random`: the order of the step's records. Needs the step's `dataset` |
| `load.calls[].steps[].dataset_seed` | The seed of a random order, a whole number from 0 to 9007199254740991, as `load.calls[].dataset_seed`. Needs `dataset_order: random` on the step |
| `load.calls[].steps[].extract` | As `load.calls[].extract`, for the step's own reply: a later step reads the names as `{{extract.<name>}}`, see [below](#extract-a-value-from-an-earlier-reply). A name is taken once in a scenario, by the call or by one step |
| `load.calls[].steps[].pass` | (not released yet) The limits of the step's own row, with the keys of `load.calls[].pass` (see [below](#pass-limits)); the call's own `pass` judges the first step and is not inherited. A latency limit is below the step's timeout, `p999` needs the call's `rps` and `duration` |
| `load.calls[].pass` | The limits a run must meet to pass: `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, see [below](#pass-limits). Left out — no limits |
| `load.breakpoint.from` | The first step's rate of a breaking-point search, calls a second. A whole number from 1; a fractional one is a config error (`rps must be a whole number of requests: 100.5`). Required: left out or below 1 — `invalid breakpoint: breakpoint.from: breaking-point plan: from 0, want at least 1 rps`, exit 1. The first step must measure at least 100 calls, `from` × (`hold` − `settle`), otherwise it is refused before any load with `invalid breakpoint: the first step measures 8 calls, a p99 needs 100: raise from, hold or lower settle`. With `app.mode: real` the ramp runs from 0 to `from` |
| `load.breakpoint.to` | No step goes above this rate. A whole number, at least `from` (equal to `from` — one step). Required: left out or below `from` — `invalid breakpoint: breakpoint.to: breaking-point plan: to 50 is below from 100`, exit 1. If the search reaches the last step and it holds, the outcome is `held_all` |
| `load.breakpoint.factor` | Each next step is the last × `factor`, rounded to a whole number and at least the last + 1. A number over 1 (`1.25`). Left out with no `step` — `1.25`. Not together with `step`. Errors: `factor 1, want over 1` and `factor and step both set; set one`, exit 1 |
| `load.breakpoint.step` | Each next step is the last + `step` calls a second, instead of `factor`. A whole number over 0 (`0` counts as left out). Left out — the steps grow by `factor`. Not together with `factor`. Below 0 — `step -5, want over 0`, exit 1 |
| `load.breakpoint.settle` | The start of each step this long stays out of its verdict, like a warm-up. A duration with a unit (`2s`): a number with no unit is a config error. Strictly under half the `hold`, otherwise `settle 5s, want under half the hold 10s`, exit 1. Left out — `0s`, a step is measured from its first second |
| `load.breakpoint.hold` | The length of one step. A duration with a unit (`10s`), above zero. Required: left out — `no hold`, exit 1. How many steps and how long the search takes at worst, stderr prints before the first step: `breakpoint: up to N steps, at most T` |
| `load.breakpoint.p99_limit` | A step breaks when its p99 is certainly above this limit. A duration with a unit (`200ms`), above zero; below zero — `invalid breakpoint: breakpoint.p99_limit -1s, want positive or left out`, exit 1. Left out (or `0s`) — a step breaks at the knee: a p99 over 3× the best p99 of the steps that held |
| `load.breakpoint.errors_limit` | A percent such as `1%` or `0.5%`, up to three digits after the point, at most `100%`. A search step breaks when more than this share of its calls failed; exactly that much holds. Left out — `1%` |
| `load.breakpoint.pass` | A breaking-point search's limit: `held_rps`, see [below](#pass-limits). Left out — no limit |
| `export.prometheus.listen` | The `host:port` the run serves `/metrics` on while the load goes, see [below](#prometheus-metrics); port `0` takes a free one, and the address taken is printed on stderr. No default: the address comes from this key or `-metrics-listen`, and `export.prometheus` with neither is an error. An example is `127.0.0.1:9464`. **`:9464` opens the port on all interfaces with no password**, and the body holds method names and your `labels`. A key without a value is an error. Not together with `load.breakpoint` and `-dry-run`. |
| `export.prometheus.linger` | How long after the run ends the endpoint keeps serving the final values, so that the last scrape sees them. Left out — `15s`; `0` — no hold. **`15s` delays the exit of every run, so set `0` in CI.** A key without a value is an error. Only together with `export.prometheus.listen` or `-metrics-listen`. |

The config is read strictly: a typo in a field name is an error with the line number, a wrong
value is an error with the call's number and method, not a run with an empty load. `rps` is a
whole number: `10.5` is refused, not silently rounded to ten. `warmup` must be shorter than every
call, or not a single measured request would be left of that call.

**Timeout and the in-flight cap.** If the service hangs, each method holds `rps × timeout`
requests in flight until the timeout fires, plus a margin: one request at the window's edge and
`rps × 100 ms` for the generator freeing a slot a little after the deadline. The sum over methods
must not exceed `-max-in-flight` (5000 by default). This is checked before the start, and the
error names both ways out: which timeout would fit and which cap is needed. So a hung service does
not hit the cap: the run reaches its end, and the report says how many calls got no reply within
the timeout and after which sent call the target answered no more. If the cap does run out, slots
were held past their deadline by more than 100 ms — that is the generator (not enough CPU) or the
sender, and the report declares the run invalid. Next to it the report prints how many slots were
held past their deadline at that moment.

## Pass limits

`pass` under a call says at what values the run counts as passed:

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

Every key is in [`examples/pass.yaml`](../../examples/pass.yaml), a search's limit in
[`examples/breakpoint.yaml`](../../examples/breakpoint.yaml).

| Key | Limit |
|---|---|
| `p50`, `p90`, `p95`, `p99`, `p999` | The latency is at most the limit: a duration with a unit (`200ms`), whole microseconds, above zero, below the call's `timeout` and below an hour. Needs `errors` next to it: a target that rejects calls at once would otherwise pass a latency limit. `p999` needs 1000 measured calls: `rps` × (`duration` − `warmup`) |
| `errors` | The share of failed calls is at most the limit: a percent with `%` (`1%`, `0.5%`), up to three digits after the point, at most `100%`. A number without `%` is not guessed. `errors: 100%` switches the failure check off, and then the latency limits are worth nothing |
| `breakpoint.pass.held_rps` | The search must hold at least this many calls a second. A whole number, one of the steps of the search's plan. A call's `pass` together with `load.breakpoint` is refused |

A config with a wrong `pass` is an error before the start (exit code 1), not a run without the
check. An empty `pass: {}` is an error too.

In a scenario (not released yet) `pass` also stands under a step, and the call's own judges the
head: the rules are in [Scenario](#scenario-steps-after-a-call) (`pass` in a scenario).

**Each limit gets a verdict**: `pass`, `fail` or `unknown`. The report prints a `Thresholds:` block
with the worst of them and a row per limit; the JSON has the `thresholds` field.

| Result | Exit code |
|---|---|
| Every limit is `pass` | `0` |
| A finished run missed a limit (`fail`) | `4`, `outcome` stays `complete` |
| No `fail`, but a limit cannot be decided (`unknown`) | `2`, `invalid_reasons` has `thresholds_undecided` |
| The run is invalid or stopped | `2` or `3`, as without limits: limits do not change them |

A miss outranks an undecided limit: with a `fail` and an `unknown` together the code is `4`.

A limit is `unknown` when the number cannot be trusted or is missing; the reason is from a closed
list: `incomplete` (the run was stopped), `invalid` (the run is invalid), `few_observations` (the
percentile was not measured), `run_limit` (the search hit the run's own limit), `generator` (the
generator was late), `stream` (calls waited for a free stream), `client_errors` (the client's own
failures decide it, not the target's), `nothing_sent` (not a single call was sent), `censored` (the
tail holds calls with no answer within the timeout: the value is only a lower bound, not above the
limit).

- Latency is compared in nanoseconds, at the lowest value of the percentile's histogram bucket: the
  report and the JSON (`value.ns`) carry the bucket's top, at most 0.1 % higher. A limit fails
  only when that lowest value is over it, so calls exactly at the limit pass, though the printed
  value may be a little above it (100.008 ms against `p99: 100ms`: `pass`). A script that compares
  `value.ns` with the limit itself can disagree with the verdict at that edge. `value.us` (cut at
  the microsecond) may equal `limit_us` beside a `fail`. A lower bound over the limit is a `fail`:
  the real value is larger still. Both bucket edges are held within 0.1 % by the test
  `TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent` in `pkg/metrics`: bucket edges up to one
  hour, worst error 0.0977 % — [measurements](../measurements.md).
- The share counts every failed call and every call not sent for lack of a connection, over all
  counted. For a `fail` only the failures the target decided count: requests the client rejected,
  client errors and bad responses say nothing of the target.
- A limit's row never contradicts its verdict: if the value rounded to three significant figures
  would land on the wrong side of the printed limit, the exact one is printed. Beside a FAIL it
  is the first of three that is over the limit: the three figures, the value at whole microseconds
  (the nearest; a lower bound rounded down), the value to the nanosecond (`100.4us` against
  `100us`). A share beside a
  FAIL is rounded to the nearest, never up: the first of 1, 2, 3 digits after the point that is
  over the limit (`1.004%` against `1%`); if three are not enough, `> ` and the limit as written
  is printed (`> 1%`).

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

**Secrets.** `${NAME}` is filled from an environment variable, inside a value too:
`Bearer ${TOKEN}`. A variable that is not set or set empty is an error before the start, naming
it. Otherwise `Bearer ` would go out without a token, and the run would show 100% failures as the
target's fault. To write `${` literally, double the dollar: `$${`. A single `$` stays as written.
Substitution works only in `app.metadata`: in `data`, `target` and every other field `${NAME}`
goes out as written. There is no flag for headers, so the token never lands in `ps` or in the
shell history. The tool prints header values nowhere: not in the report, not during the run, not
in errors.

**A token from a file.** `${file:PATH}` is replaced by the content of a file, inside a value too:
`Bearer ${file:token.txt}`. PATH is everything up to the first `}`, as written, with no `${NAME}`
and no `~`; a relative path is taken from the config file's directory. Exactly one line break at
the end of the file is cut, spaces are kept. An empty file, a line break inside, a byte outside
printable ASCII, a file over 64 KiB, a directory and a file that cannot be read are errors; the
message names the header and the file, never the value. `user-agent` cannot come from a file. The
file's permissions are not checked. `-fake` reads no files, and a dry run prints
`${file:PATH}` where the value was.

With `app.metadata_refresh` the files are read again at that interval during the run, and a
new value goes out with the calls made after the read; a call in flight and a stream opened before it keep the
old one. A read that fails is not applied: the last good
value stays in use, the run goes on, and the exit code does not change. The stderr gets one
line at the first failed read; the report counts them all: `metadata refresh: every 5m0s, 12
reads, 3 changed, 0 failed`, and with failures `…; the last good value stayed in use; last error:
…`. The counters run from the connection, reflection included. A token that went stale shows
itself as `Unauthenticated` from the target: for a long run set `load.stop_on_errors`. Write the
token atomically (rename), as Kubernetes and gcloud do: a file rewritten in place can be read half
written, half a token is still printable ASCII, and the target answers `Unauthenticated`, which the
report shows.

**Headers.** Names are lowercased, as HTTP/2 carries them anyway. A config error before the
start: a key starting with `grpc-` (reserved by gRPC), pseudo-headers such as `:path`, a key
ending in `-bin` (binary headers are not supported yet), `content-type` and `te` (the transport
writes them itself), `connection`, `keep-alive`, `proxy-connection`, `transfer-encoding`,
`upgrade` (not allowed in HTTP/2), a value outside printable ASCII. `user-agent` is allowed: the
target sees one header, your value followed by ` grpc-go/<version>`. The same
headers and certificate go into the method check before the start. If the target answered it
with `Unauthenticated` while headers are set, the run does not start: "target rejected
credentials". `PermissionDenied` does not stop the run: the token was accepted and may work for
calls while not letting it into reflection; the methods are marked unchecked. `Unauthenticated`
without headers does not stop it either, and a note says: "target requires credentials;
app.metadata is not set".

**Certificates.** `ca` replaces the system roots rather than adding to them. Checking the
target's certificate cannot be turned off by anything. `server_name` changes only the name the
certificate is checked against and that goes into SNI; `:authority` stays the address from
`target`. A password-protected key is not supported: decrypt it beforehand.

**Connections.** By default the generator holds one connection to one address. If DNS returns
several addresses or the target is behind an L4 balancer, only one backend is loaded, and the
report will not show it. `app.connections: N` opens N connections. A name that DNS
resolves to M addresses is resolved once before the start, and connection i goes to address i mod M:
three connections over two addresses are two and one. An address that does not serve the target
(`localhost` to `::1` while the server listens on `127.0.0.1` only) stops the start and is named in
the error: use its IP. The report's block shows each connection's address, calls, share failed and
p99, so a dead or slow backend behind a name is not averaged away. Calls are not retried.
The service's service config is ignored: retries and the balancing policy from it are not
applied. A production client that applies them will see other categories and p99.

**Connection idle.** (not released yet) `app.idle_timeout` is how long a connection may have no
call on it before the client closes it; the next call opens the connection again and waits for it.
Left out — 30 minutes, grpc-go's default. The key is a duration (`50s`, `1m30s`), at least `1s`:
`0s` and a negative one are errors (there is no off, leave the key out), and a bare number is an
error too. It cannot be shorter than `-connect-timeout` (10s by default): the idle timer would cut
the first connection; that is an error before the start, in `-dry-run` too. With `-fake` the key is
accepted and does nothing. Set it below the idle limit of the proxy or balancer in front of the
target: ALB, nginx and envoy each have their own, check the setting. Otherwise the proxy closes the
connection silently and the client learns of it only at the next call. With `connections: N` each
connection has its own timer and the calls go round, so a connection gets 1/N of the calls and its
pauses are N times longer. With `connections: 1` and a name from DNS, leaving the idle state
resolves the name again and may land on another address. The value is printed in the `settings:`
line (`idle_timeout 50s`) and is in the JSON as `settings.idle_timeout_us`.

The report says how the connections were closed in two lines of `notes`: `closed with no call on
it:` for those closed with no call on them, split into those closed by our `app.idle_timeout` and
those closed by the other side or the network, and `closed while calls were on it:` for those
closed with calls on them. A part with a zero is not printed, and when nothing was closed there is
no line. With the key left out our closes are named `by the default idle timeout 30m0s`. A connection
the other side closed before it sent a single byte (a refused connection, a failed handshake) is in
no count, and one that was told to drain (a GOAWAY) while a call was on it counts as closed with
calls on it, in whichever order the close and the end of the call came. For the closes by the
other side the line names the shortest idle time after which it happened and advises a value
below it: `set app.idle_timeout below 59s`. The advice is given only when a value below it would
be accepted: the rounded idle time is above `1s` and above `-connect-timeout`, and our own
`app.idle_timeout` is not already below it; otherwise there is no advice. The number is rounded
down, so the advice never overstates the limit. The same counters are in the JSON: `connections.closed_*` for a
run, the top-level `closes` for a search (one count for the whole search, none in its
`breakpoint.runs`).

**Errors before the start.** Everything that can be known before the run means exit code 1 and not
a single call to the target: a file not found or not PEM, a certificate that does not match its
key, the target's certificate expired or not naming the address (hint: `server_name`), the target
closing the connection right after the handshake (it did not accept the client certificate), TLS
on while the target has none, or the other way round.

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

`data` is plain YAML shaped like the message. The tool takes the schema from the service through
server reflection; no `.proto` is needed. The body is built once before the start, and any error
in it — an unknown field, a wrong type, a method that does not exist — shows at once, with the
method and field names, before the first request. No `data` — an empty message goes out, and such
a method needs no reflection.

**One body per method.** Every call of a method goes out with the same `data`. For a write with an
idempotency key this means the first call creates the record and every later one takes the repeat
path: the target returns the answer it already stored. That path is what gets measured, not
creating the record. A new key in every request is `templates: true` and `{{uuid}}` (see
[below](#a-request-that-changes-templates)); a different set of fields each time is a
[dataset](#a-different-request-each-call-a-dataset).

Value rules are the standard JSON rules for protobuf (`protojson`):

- a field name as in the `.proto` (`wallet_id`) or in its JSON form (`walletId`);
- an enum by name; `Timestamp`, `Duration` as a string in their format;
- `int64` and `uint64` arrive exactly, above 2^53 too (snowflake IDs, amounts in minor units): the
  number never passes through a float;
- a number with a leading zero (`0123`, `007`) is a config error: YAML would read it as octal.
  Need the zero — write it as a string, `"0123"`;
- **`bytes` as a base64 string.** `signature: abcd` is not the four bytes `abcd` but three other
  bytes: `abcd` is itself valid base64, and there will be no error. The four bytes `abcd` are
  written as `signature: YWJjZA==`.

**Method check.** Every method in the config is checked against the service before the start: a
typo in the name or a method the service does not have is an error before the first request, not
a run in which every call fails with `Unimplemented`. If reflection is off on the service, a method
with `data` will not start — the error says so plainly. A method without `data` works without
reflection too: there is nothing to check it with, and a warning says so — before the run on
stderr and once more as a line in the report. The warning says why the check was not possible:
reflection is off, it refused, or it did not answer at all.

## A request that changes: templates

```yaml
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # an int64 field: the number of the request
        idempotency_key: "key-{{uuid}}"    # a string: a new uuid in each request
        comment: "load-{{seq}}"
```

`templates: true` turns on two placeholders in `data`: `{{uuid}}` is a random version-4 uuid, lower
case, 36 characters; `{{seq}}` is the number of this call's request, from 1. Any other `{{...}}`
(`{{nope}}`, `{{ uuid }}` with spaces) is a config error with the field's path. Without
`templates: true` the braces go out as text. `templates: true` with no placeholder at all is an
error too. The body is built for each request, after its moment in the schedule; the time to build
it counts as start lag.

- **Quote the placeholder.** `'{{seq}}'` is a string; unquoted, YAML reads `{{` as the start of a
  mapping, and that is a YAML parse error.
- **A string** takes placeholders anywhere in its text and at any depth (a nested message,
  `repeated`, a `map` value). Two `{{uuid}}` in one body are two different values; `{{seq}}` is
  the same everywhere in one request. A string that is only `"{{seq}}"` in a string field is text.
- **A number** takes only a whole `"{{seq}}"` in quotes; `int64` arrives exactly. `{{uuid}}` in a
  number is an error.
- **Anything else is an error** with the method and the path `data.<field>`: `bool`, enum, `bytes`,
  `float`/`double`, a message field, the well-known types (`google.protobuf.*`), a `map` key.
- **`seq` starts at 1 in every run** and in `-dry-run` (it sends request number 1). It counts the
  requests handed to the sender, the ramp and the warm-up included; in a search the count goes on
  through every step. For a key that is unique across runs use `{{uuid}}`, not `{{seq}}`.
- **A 32-bit field** (`int32`, `sint32`, `sfixed32` up to 2147483647; `uint32`, `fixed32` up to
  4294967295) never wraps silently: a plan that hands out more requests than the field holds is
  refused before the first request (exit 1; the message names the method, the limit and the number
  of requests). If the number still reaches the limit (a search step), the request is not built and
  the run ends softly, like Ctrl-C (exit 3, `stop_reason: seq_overflow`), and the report is
  printed. Put `{{seq}}` into a 64-bit number or a string.
- **`-fake`** counts the numbers and builds no body (an empty message, no error); the syntax of
  the placeholders is checked there too.

Under the method's row the report says `data: templated, seq uuid (last seq 7, ramp and warm-up counted)`.
In JSON this is `methods[].templates`, an **object** `{"placeholders": ["seq", "uuid"], "last_seq": 7}`
and not a list; `null` — the call has no templates.

### Templates in a step

A step of a scenario takes the placeholders with its own `templates: true`;
the call needs `templates: true` too, because the counter lives on the call.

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

- **One `{{seq}}` for the whole iteration.** The call and every step of one iteration carry the
  same number: "order 5 created, order 5 paid". The counter moves once per iteration sent, not per
  step. `{{uuid}}` is new each time a body is built, so two steps do not share one.
- **The same rules as for a call:** an unknown `{{…}}` or braces in a key are an error with the
  path `load.calls[i].steps[k].data…`; a field the placeholder does not fit is an error before the
  run, naming the step's method and its place; `templates: true` on a step with no placeholder of
  its own is an error.
- **A call may be templated for the sake of its steps:** `templates: true` on the call counts the
  placeholders of its steps, so a call without any of its own is valid then.
- **Braces in a step that leaves `templates` out**, under a call with `templates: true`, are an
  error: they were most likely meant as a template. `templates: false` sends them as text. Under a
  call without `templates: true` braces in a step are text.
- **A 32-bit field in a step** is held to its limit too. The limit of the call is the narrowest
  over its own `data` and its steps; the refusal before the run and the line of a run the limit
  stopped name the step with the narrowest field (`steps[k]`). In JSON `seq_overflow.method` is
  still the call's method.
- **The body of a step is built in the worker** after the step before it ended; the time it takes
  counts as the step's start lag. `-dry-run` sends one iteration of a scenario: the call, then its
  steps in order (see «Checking before the load»).

### Extract: a value from an earlier reply

A step can send what an earlier reply of its own iteration held: "create a
wallet, then transfer from it". The call or a step names the fields of its reply with `extract`;
a later step writes them into `data` as `{{extract.<name>}}`.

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

A runnable one is [`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml) against
the reference stand.

- **The path** is field names joined by dots over the reply of the method (`balance.amount` is a
  field of a message), each name by its JSON name and then by its proto name, as `data` keys are
  looked up. It is checked before the load against the method's schema, so a typo is a config error
  naming the path, not a bad reply in the middle of the load. Needs reflection, or `app.proto` /
  `app.protoset`.
- **What a path may lead to:** a string, a bool, any integer, a `float`, a `double` or an enum.
  Refused: a repeated field, a map, a message (name one of its fields) and `bytes`, and a path that
  goes through a repeated or a map field. A path may go through a message.
- **The value is text:** a string as it is, an integer in decimal, a bool as `true`/`false`, an enum
  by the name of its value (a number the schema does not have, in decimal), a `float` or a `double`
  with the fewest digits that read back as the same number.
- **Where it goes.** A string field takes `{{extract.<name>}}` among other text and placeholders. A
  number field takes only a whole `"{{extract.<name>}}"`, and only from an integer that always fits
  it: the same sign and no wider (`uint32` into `int64` fits; `int64` into `int32`, `uint64` into
  `int64`, a signed into an unsigned and any float do not). So no value is ever cut or wrapped, and
  a combination that could be is refused before the load. A bool, enum, float or bytes field takes
  no placeholder, as before.
- **The step needs `templates: true`** (and so does the call), as for `{{seq}}`; an
  `{{extract.<name>}}` in a step without it is text, and the name read by nobody is an error, which
  catches the mistake. A step reads only names an earlier step (or the call) extracts: its own name,
  a later one or an unknown one is an error.
- **Values live in one iteration.** They are not shared between iterations, and the iteration that
  sent the reply is the one that uses it. A call without `steps` has nothing to read its extract.
- **A reply without the value.** If a field of the path is not in the reply, or the reply does not
  decode, the step is a `bad response`: the reply came and the client cannot use it. The iteration
  stops there, so the step is "failed here" in the scenario block, and the later steps are not
  reached. The code stays the `OK` the target sent (under "sent by the target" in the codes line;
  `from_target: true` in JSON), the text of the error is `extract <name>: <path> not in the
  response`. The proto3 rule applies: a field that holds zero is not on the wire and counts as
  missing, except a `proto3 optional` field that was set (`0` is a value then). If the same field
  comes twice, the last one is taken. When every call of a method misses, the run is invalid and
  the report says the extract found nothing.
- **Cost.** A step that extracts keeps its reply and decodes it in the worker; a call without
  `extract` pays nothing. The decode and the build of the next body count as that step's start lag,
  as with any template.
- `methods[].templates.placeholders` stays `seq` and `uuid`: extract names are not listed, and a
  call templated only for them shows an empty list.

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

- **The same file rules as for a call:** one JSON per line, a relative path from the config's
  directory, every line checked before the load against the step's own method; an error names
  `load.calls[i].steps[k].dataset: transfers.jsonl:3` and never prints the line.
- **The step has its own position in its file**, apart from the call's. It moves once per iteration
  sent, not once per step reached: iteration 5 takes the fifth record even if iteration 4 failed
  before the step.
- **Not together with the step's `data` or with `templates: true`** on it. The records of a file are
  not templated: under a call with `templates: true`, a record with `{{` is an error naming the
  line; write `templates: false` on the step to send the braces as text.
- **`dataset_reuse: false` is not supported in a step yet**, and neither are `rps` and `duration`.
- **In the report** the step's method row carries the dataset line and `methods[].dataset`.
  `used` counts the iterations handed out with the step, not the steps that were reached.

## A different request each call: a dataset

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

`dataset` is a file of request bodies, one JSON per line, in the form `data` takes. A relative
path is read from the config file's directory. Request one goes out with line one, request two
with line two, and after the last line it starts over. Blank lines are skipped. The file is read
and every line is checked against the method's message before the start, with `data`'s rules and
reflection; an error names the line, `wallets.jsonl:3`, and never prints what the line holds. A
file with no requests is an error.

Under the method's row the report says how much of the file was used:
`data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`. That is how often a request
was handed to the sender, not what the target saw: a request that stands twice in the file goes
out twice, and a call that never reached the target is counted too. In a breaking-point search
every step goes on where the one before ended, and the line counts the whole search.

`dataset_order: random` hands the requests out in a random order: every pass through the file is
a new shuffle in which each request goes out once, so the numbers above stay as they are. The
line then ends with `, random order, seed 42`. To repeat a run, put that number in
`dataset_seed` (a whole number from 0 to 9007199254740991): the same seed, file and number of
requests give the same order. Left out, a seed is drawn at the start, one per call.

`dataset_reuse: false` sends each record at most once, per call, in the whole process: warm-up,
every step of a search and every connection draw from one count (two calls on one file are two
counts). The line then reads `data: 3 of 3 requests from wallets.jsonl, each at most once`. A run
the file cannot cover is refused before anything is sent, with both numbers. A search that needs
a record the file no longer has stops like a Ctrl+C (exit code 3): the run in progress is not
judged and the report says which file ran out and at which rate. One process only: records are
not split between machines, and a stop leaves records unsent.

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

The unit of the schedule is an iteration, not a call: `rps` is iterations a second. An iteration
sends the call (step 1), then the steps in order; a step goes out when the one before it ends. If
a step fails, does not go out or is aborted, the iteration has no later steps. A step's message is
its `data`, the same every iteration, or the empty message of its method when it has none: a target
that needs fields then answers `request_error`, and the run turns invalid by the `request_error`
rule. The steps' methods are checked before the load like the calls' methods, and a step's `data`
against its own method: a typo in a step's method or field is a config error.

The in-flight need is counted over the sum of the step timeouts (`rps` × Σ step timeouts); when it
is above `-max-in-flight` the run does not start, and the only advice is `-max-in-flight <N>`.

**`pass` in a scenario** (not released yet) is a limit per row, not per iteration. The call's `pass`
judges the head, step 1, and the steps do not inherit it; `steps[].pass` judges the row of its
step. The keys and checks are the call's (see [Pass limits](#pass-limits)), with two substitutions
for a step: a latency limit is below the step's own `timeout`, and `p999` takes the call's `rps` and
`duration`. The limits are checked in the config's order: the head, its steps, the next call; the
`method` of a limit in the report and in JSON is the key of the row it judged (see below). A step's
`errors` share is counted over the calls that reached the step: iterations that failed earlier are
in the scenario block, not in the step's share. A step no call reached has nothing to judge:
`unknown`, `nothing_sent`, exit code `2`. A limit on the whole iteration is not supported yet.

A breaking-point search can take a scenario (`load.breakpoint` with the scenario's call, see
[the search](report.md#breaking-point-search)); then `breakpoint.p99_limit` and `pass` under the
call or its steps are refused, the limit of a search is `breakpoint.pass.held_rps`. The live screen
and the Prometheus metrics do not show a scenario; it is seen in the report only.

A method that appears more than once in the run (in several steps, or in a step and in a plain
call) gets rows with the key `<method> (<scenario>, step <n>)`, `n` from 1, the head is step 1.
A plain call may repeat too: the first stays the bare method, the next get the key
`<method> (call <k>)`, `k` counted from 1 among the plain calls of the method. Swapping two plain
calls changes which one is bare: a comparison with an older run pairs the rows differently. The key is in the method table, in the scenario block, in
`methods[].method`, `scenarios[].steps[].method`, `stop.method` and in the `method` label of the
Prometheus metrics; the gRPC method's path is in `methods[].grpc_method`. Known limit: a long key
shifts the table's columns; the column width does not change for it.

The text report has a scenario block after the method table: the iterations and their outcomes,
the iteration's latency (from the schedule's tick to the end of the last step; no p99 while there
are fewer observations than the minimum) and a row per step: how many iterations reached the step,
failed there, were aborted there, were not sent there and did not reach it. A step's latency is
counted from the end of the previous step. The steps' methods stay ordinary rows of the method
table, with no plan of their own. In the totals `sent` counts the steps' calls and `scheduled`
counts iterations; "at N rps scheduled" in the lag warning is the iteration rate too, while the
window counts the steps' calls.

## Flags

| Flag | What it does |
|---|---|
| `-c` | Path to the config |
| `-output` | Report format on stdout: `text` (the default) or `json` for scripts and CI |
| `-json-file` | Path of a new file: the JSON report (the same object `-output json` prints) is written to it, and stdout stays as `-output` says. An existing file or a missing directory is exit 1 before the start. A run with no report leaves no file. A failed write is exit 1 |
| `-histograms-file` | (not released yet) Path of a new file: after the run, the latency histograms of every row and of every scenario's iterations, warm-up excluded — what the report's percentiles are computed from — are written to it. Overrides `app.histograms_file`. An existing file or a missing directory is exit 1 before the start; a run stopped by Ctrl-C (exit 3) writes it too; a run with no report leaves no file. With a breakpoint search or `-dry-run` it is exit 1. Format and merging: [report](report.md#save-and-merge-histograms) |
| `-label` | A `key=value` label for the report's passport; repeat it for several. Wins over the same key in the config's `labels`. A key given twice, or one that breaks the key and value rules, is exit 1 before the start |
| `-metrics-listen` | `host:port`: serve `/metrics` on this address while the load goes; wins over `export.prometheus.listen` and turns the export on by itself, details [below](#prometheus-metrics). Port `0` takes a free one. **`:9464` opens the port on all interfaces with no password**; a safe example is `127.0.0.1:9464`. Not together with `-dry-run` and `load.breakpoint`. |
| `-connect-timeout` | How long to wait for a service that accepted the connection but stays silent. Default `10s`. A refused connection and a wrong address are not waited for |
| `-max-in-flight` | Cap on requests waiting for a reply. Default `5000` |
| `-plain` | No live screen: a progress line once a second on stderr, as without a terminal, and no first-run dialog. The report and exit codes are the same |
| `-lang` | (not released) The language of the text report for this run: `en`, `ru`, `de`, `zh-CN`. Without the flag, the language from the live screen's settings, else `en`. `en` is printed in ASCII, the others in UTF-8. JSON, exit codes and stderr lines are not translated; this reference names report lines in English. Any other value exits 1 |
| `-dry-run` | Check the config without a load: connect, check the methods, send one request per call and print the request, the status and the reply. No statistics, no report. Details in «Checking before the load» below. Not together with `-fake`, `-output`, `-json-file`, `-label`, `-plain` (exit 1). |
| `-yes` | Starts a run with `app.mode: real` without the question. Such a run prints its plan on stderr (target, planned peak, planned duration with the ramp inside; for a search the ramp and the range) and, on a terminal (stdin and stderr both), asks `Start? [y/N]` before the first call, the connection included: only `y` or `yes` starts it; anything else or the end of input is exit 1 with nothing sent, and so is Ctrl-C at the question. Off a terminal a real run needs `-yes` (exit 1 without it). `-dry-run` never asks; `-fake` asks like a real target. With `-yes` the plan line is still printed. Changes nothing with `app.mode: local`, which never asks. |
| `-fake` | Load a built-in stub instead of the service from the config — to look at the tool without a service. The report is marked `fake target` |
| `-fake-delay`, `-fake-jitter`, `-fake-fail-ratio` | The stub's behavior. Only together with `-fake` |
| `-version` | Print the version and exit. A build from source prints the commit |

## Prometheus metrics

A run with `export.prometheus.listen` or `-metrics-listen` serves `/metrics` (text
format 0.0.4) on that address while the load goes; there are no other paths. The address is taken
before the service is asked, so a busy port is an error before the start. The values are
recomputed at most once a second; after the run ends they are computed once more, the final ones,
and the endpoint holds them for `linger`. An example is
[`examples/export.yaml`](../../examples/export.yaml).

| Series | Type | Labels | What it is |
|---|---|---|---|
| `leettest_planned_rps` | gauge | `method` | The method's planned rate at this moment, calls per second; `0` after the plan ends |
| `leettest_calls_total` | counter | `method`, `category` | Measured calls in all 11 categories of the report. Warm-up is not in it. A call counts when it completes |
| `leettest_latency_seconds` | histogram | `method`, `le` | Latency of successful calls only, from the scheduled moment. Warm-up is not in it |
| `leettest_censored_total` | counter | `method`, `category` | `timed_out` and `aborted`: no answer, the latency is only a lower bound, and they are not in the histogram. The same calls are also in `leettest_calls_total` |
| `leettest_excluded_total` | counter | `method`, `category` | `unreachable`, `cut_off`, `client_error`, `unclassified`: no usable latency, and they are not in the histogram. The same calls are also in `leettest_calls_total` |
| `leettest_not_sent_total` | counter | `method`, `cause` | Calls that never left the generator, by the client-side cause: `generator`, `connection`, `stream` |
| `leettest_in_flight` | gauge | — | Calls in flight now, all methods |
| `leettest_start_lag_seconds` | histogram | `le` | How late calls began against their schedule, all methods together. Warm-up is not in it, calls that never went out are. A call counts when it completes |
| `leettest_warmup_sent_total` | counter | `method` | Sent during warm-up. These calls are in no other counter |
| `leettest_warmup` | gauge | — | `1` while the run is in its warm-up, else `0` |

The config's `labels` and `-label` are added to every series. A label name must be a Prometheus
label name: `[a-zA-Z_][a-zA-Z0-9_]*`, not starting with `__` and not `method`, `category`,
`cause` or `le`; otherwise it is an error before the start. The report also accepts keys with `.`
and `-`; the export does not.

**What to keep in mind.**

- There is no default address. `127.0.0.1:9464` is heard by this machine only; `:9464` is heard
  on every interface, with no password: the body holds method names and your labels.
- `linger` is `15s` by default and delays the exit of every run. In CI set `linger: 0`.
- If Prometheus's `scrape_interval` is longer than `linger`, the last scrape may miss the
  window. Set `linger` no smaller than the scrape interval.
- Ctrl-C or SIGTERM during `linger` ends it. The exit code stays the run's own.
- The histogram buckets are fixed: 1, 2.5 and 5 per decade, from 100 µs to 60 s, plus `+Inf`.
  `histogram_quantile` interpolates inside a bucket and tells nothing apart below 100 µs: on a
  stand with zero delay (Windows, loopback) 5.3% of the successful calls fell into the lowest
  bucket; on Linux the figure will differ, but on a fast target a noticeable share can land
  there. Take the numbers for a conclusion from the report's p99, which is computed from HDR and
  does not depend on the buckets; Grafana shows the shape of the distribution. An example
  query:
  `histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))`.
- `leettest_start_lag_seconds` shows, on the same axis as `leettest_planned_rps`, when the
  generator ran late: a dip in the load together with a rise of this series is the generator's
  fault, not the target's. It is one series per run, with no `method` label, all methods in it.
  It holds the same calls as the report's start-lag p99 (`start_lag.p99`): no warm-up, calls that never went out
  included. A call enters the series when it completes (an unsent one, at its own deadline), so
  a spike is shifted by the length of the call. Take the number for a conclusion from the
  report's p99: `histogram_quantile` is an estimate inside a bucket.

## Checking before the load

`leettest -c x.yaml -dry-run` connects and checks the methods as a run does, then
sends one request per entry of `load.calls`, one after another in the config's order, and prints
for each the request as it went out, the status and the reply as JSON. No load, no statistics, no
report: in a second it shows whether the config reaches the service with this data and this
authorization, before a load that would fill a report with one failure repeated a hundred thousand
times.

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

- **The first line of a call:** the category's name as in the report, the code, who set it
  (`sent by the target` or `set by the client`; none for a success), and the time from send to
  reply. A call that got no status (`unreachable`, `cut_off`) has no time.
- **`request:` and `response:`** are the bytes decoded with the method's schema, in the field names
  of the `.proto`, on one line. The request is what went on the wire, so a field at its default
  is absent. A failed call has `message:` (the status message, only when not empty) instead of
  `response:`. A reply that does not decode prints `response: N bytes, not decoded: <the error>`,
  and the call keeps its category. A method that reflection did not know goes out as an empty
  message, with a warning on stderr as in a run, and prints `request: {}`.
- **A body or message over 4096 bytes** is cut there and ends `… (N bytes in all)`, N being the
  length after the secrets are hidden. Control characters of a message are written as `\xNN`.
- **Data.** A call with a `dataset` sends its first record in file order, whatever `dataset_order`,
  `dataset_seed` and `dataset_reuse` say, and the block says `record 1 of N`.
- **A scenario** is one iteration: the call, then its steps in order, with the values the steps
  take from earlier replies (`extract`). Each step has its own block: `1/2 scenario pay, step 2 of
  3, wallet.Wallet/Check: success, OK, 1.20ms`; the number `k/N` is the number of the `load.calls`
  entry, one for all its steps. The first step that is not `success` (or whose reply lacks the value
  needed) stops the iteration, and the steps after it print as `… step 3 of 3, <method>: not
  reached`. Data are taken as for a plain call: record 1 and `seq` 1. Ctrl+C during a scenario
  prints none of its blocks, and it counts as a call not done.
- **Metadata** is one line after the blocks: keys in lower case as they go out, sorted, values as the
  config wrote them, so `${ENV}` stays unexpanded. None — no line.
- **Secrets.** The value of every `${NAME}` that the metadata substituted is replaced by `${NAME}`
  in `message:` and in `response:`: a service that echoes the header back does not put the secret
  on the screen or into the CI log, and a reply that carries it reads `{"tenant":"${TENANT}"}`,
  not `acme`. Not caught: a secret inside a `bytes` field, as base64. A secret written in the
  YAML itself is printed as written, in the metadata line too: to keep one off the screen, take it
  from the environment with `${ENV}`.
- **Checks as a run's.** What a run refuses before the network, a dry run refuses with the same
  text and exit code 1: a dataset too short for the plan, a call over the in-flight cap.
  `-max-in-flight` applies, as do `-c` and `-connect-timeout`. `-fake`, `-fake-delay`,
  `-fake-jitter`, `-fake-fail-ratio`, `-output`, `-json-file`, `-label` and `-plain` change nothing
  in a dry run and are refused: `-<name> with -dry-run: …`.
- **What the config says about the load** — `rps`, `duration`, `load.ramp`, `load.warmup`, `pass`,
  `load.breakpoint` — is accepted and not used: a `load.breakpoint` config gets its one request per
  call and no search. Each call's request has its `timeout`.
- **Exit code.** `0` when every call is `success`. `1` otherwise, with `dry run: 1 of 2 calls did
  not succeed` on stderr, and also for what stops a run before its start (config, files, an
  unreachable service). Ctrl+C or SIGTERM cancels the call in flight: the blocks already
  printed stay, nothing more is sent, `dry run: stopped after K of N calls` on stderr, exit `1`.
  A CI step reads `1` as "don't start the load".

## Stopping

`q` in the full-screen view, Ctrl+C without it:

- the first press — no new requests go out, requests in flight run to their timeout and land in
  the report as usual;
- the second — requests in flight are cut off and counted separately (`aborted`): not a service
  failure but a lower bound of the time; the report is printed;
- the third — exit at once, without a report.

In the full-screen view the top line walks through these steps.

SIGTERM (`docker stop`, Kubernetes, a cancelled CI job) cuts off the requests in flight at once
and prints the report, skipping the gentle stop: the orchestrator kills the process a few seconds
later, and the report must make it out. If a cut-off is already under way, SIGTERM does not
interrupt it.

A stopped run is marked incomplete in the report (exit 3): its numbers are honest but cover less
than was planned.

## Where to run

On Linux next to the target: in the same network, the same cluster, a CI runner. Everything between
the generator and the target goes into the latency and looks like the target's time: Docker Desktop
port forwarding adds latency compared to the Docker network (a run on our stand — [measurements](../measurements.md)).

- The exact call schedule is Linux-only. In a container with a CPU quota under two cores, rare start
  lags up to the quota period (usually 100 ms) are possible; the report shows them.
- Behind an L4 balancer one backend is loaded: one connection, one backend. See
  [reading the report](report.md#reading-the-report).
- On Windows the clock steps about 0.5 ms, and a run against a fast service will be declared invalid
  (`clock_step`, exit code 2).
- If the generator's own lag decided the p99 tail, the run is invalid (`generator_late`, exit code
  2): the report names the methods, the tail counts (`tail: N generator / N stream / N connection
  calls`) and the limit the generator hit
  (`generator_limit`: `gomaxprocs`, `cpu_quota`, `cpu`, `schedule` or `unknown`) and the one thing to
  change, then says to lower the rate or split it over several machines. The limit is named only
  from a generator CPU measured for a whole second; otherwise it is `unknown`. It is judged on methods with at least 100
  observations; with fewer, p99 is the maximum, and the run stays valid with the note and
  `tail_wait_cause: generator`. The run is also invalid when the generator never sent 1% or more
  of some method's calls, whatever the tail's cause says: such calls are latency the generator
  owes, and they are not the target's. Otherwise a tail decided by streams or connections does
  not make a run invalid. A
  breaking-point search is not affected: its steps keep their own `generator` cause.
- The generator's lag is warned of while the run goes on. Once a second the last
  five whole seconds of the run are looked at, warm-up included, by the second a call was done in.
  When more than 1% of the calls started later than the wait floor (1 ms or more, more on a coarse clock: max(1 ms, 4 × the clock step); the
  p99 rule: at least 100 starts, and 2 of 100, 3 of 200, 11 of 1000), or the generator left a call
  unsent at all, one line goes to stderr, once per run, in text and JSON mode alike: `warning: the
  generator is behind its schedule: 2140 of 60000 calls in the last 5 s (warm-up) started more than
  1.00ms late, at 12000 rps scheduled. If this holds, the latency measures this machine, not the
  target, and the run may end invalid (generator_late).` The live screen shows the line and repeats
  it on stderr after it closes. It is a hint, not a verdict: the report still decides whether the
  run is valid. A breaking-point search does not print it.

## Response size, traffic and warm-up in the report

- Under a method's row, `response: N B per call`: the mean reply body of the measured successful
  calls, after decompression, whole bytes. An empty reply is `0 B`, a size; a method with no
  success has no line.
- In the run's header block, `traffic: sent X, received Y (message bodies only, without HTTP/2,
  headers and TLS)`, in bit/s, kbit/s, Mbit/s or Gbit/s (steps of 10^3, 3 significant digits).
  Sent counts the request bodies of every measured call that went out, by their wire size;
  received counts the replies of successful calls by their size before decompression. Both are
  per second of the measured sending window, and a lower bound of what crossed the network. Sent
  takes the last attempt of a call: a transparent retry after `REFUSED_STREAM` may have put a first
  body on the wire, so it is a lower bound too.
- Under a method's row of a run with a warm-up, `warm-up: N calls, p50 …, p99 …, response …`: the
  warm-up measured apart from the run, in its own histogram, by the same rule as the measured
  latency (from the scheduled moment, timed-out and aborted calls as lower bounds, `>`). `N calls`
  is the observations behind the percentiles (successes plus those lower bounds), not the
  `warm-up N sent` of the run's line, which counts every call sent. Under 100 observations p99 is
  told as `too few observations (N of 100)`.

## The schedule line

When the generator did not wait to each call's moment exactly, the header has one more line, under
`machine:` (under `labels:` when there are labels):

```
schedule: not exact (no microsecond sleep on windows, clock step 1us or coarser, GOMAXPROCS below 2): calls may start late, and latencies include that delay (p99 without client-side waits does not). Start lag in this run: p99 1.30ms, max 2.10ms.
```

- The reasons stand in this order, each only if it holds: the host cannot sleep to a microsecond
  (`no microsecond sleep on <os>`), the clock steps by 1 µs or more, `GOMAXPROCS` is below 2. Without
  a passport the host reads `this host`.
- Only Linux has a microsecond sleep. On macOS and Windows the first reason always holds, and on
  macOS this comes from the code (the sleep is built for Linux only), not from a measurement.
- `clock_step` here is not the `clock_step` of `invalid_reasons`. Here it means the step is 1 µs or
  more, and it does not make the run invalid: a Windows run with a step of 0.5 ms and a p50 of 25 ms
  has `invalid_reasons: []` and `not_exact_reasons: ["no_precise_sleep", "clock_step"]`. In
  `invalid_reasons` it means the step is over a quarter of a method's p50, or grew by a quarter or
  more during the run; at a p50 of 1 ms the name is in both lists.
- The calls' latencies are measured from the scheduled moment, so a late start is inside them. The
  p99 without client-side waits takes the whole start lag off, and does not carry it.
- The last sentence is the run's own start lag, the numbers of the start lag note; a run with no
  start lag has no such sentence.
- An exact schedule prints nothing.
- A breaking-point search prints one line for the whole search: the reasons of all its steps, each
  step having a clock of its own. A reason that did not hold in every step says so, for instance
  `clock step 1us or coarser in 2 of 5 steps`. The line has no start lag sentence.
- The same facts are in the JSON as `schedule` (below). `leettest compare` names a difference of
  schedules as `differs: schedule: exact -> not exact (clock_step)`, and `none` for a report that
  was written before the field.

## JSON fields

The contract's rules — schema version, units, `null` rather than `0`, unknown fields — are in the
[JSON for scripts and CI](report.md#json-for-scripts-and-ci). Here is every field of `schema_version` 1. A type with
`?` may be `null`. Warm-up counters are in no other counter; `sent` and all its shares are
measured calls only. The first column is the field's full path.

**Percentile** — an object; `null` — not a single observation. `<percentile>` is any field typed
"percentile?" below.

| Field | Type | Meaning |
|---|---|---|
| `<percentile>.us` | int | The value, whole microseconds |
| `<percentile>.ns` | int | The histogram's value in whole nanoseconds, which the text report prints at three significant figures; `us` is the same value truncated to microseconds; `pass:` judges by the lowest value of the same histogram bucket, at most 0.1 % below `ns` (see [Pass limits](#pass-limits)), `leettest compare` by `ns`; beside a `fail` `us` can equal `limit_us` |
| `<percentile>.lower_bound` | bool | `true` — a lower bound, not a value ([reading the report](report.md#reading-the-report)) |

### Run

| Field | Type | Meaning |
|---|---|---|
| `schema_version` | int | Schema version, now `1` |
| `mode` | string | `run` for a plain run, `breakpoint` for a breaking-point search |
| `leettest_version` | string | The tool's version; a build from source gives the commit |
| `target` | string | The target address from the config, `fake target` with `-fake` |
| `name` | string | The run's name: the config's `name`, else the service name, else the config file name; always a string |
| `methods_source` | string? | Where the methods came from: `reflection`, `proto` (the `app.proto` files) or `protoset`; `null` with `-fake` |
| `outcome` | string | `complete`, `invalid`, `incomplete` — matches exit code `0`, `2`, `3`; a finished run that missed a `pass` limit is `complete` with code `4`; with `-json-file` and a failed write the code is `1` and `outcome` stays the run's |
| `invalid_reasons` | []string | Why the run is invalid: `in_flight_cap`, `nothing_measured`, `clock_step`, `generator_late` (the generator fell behind, since v0.7; see "Where to run"), `thresholds_undecided` (a `pass` limit cannot be decided, and not because the run was stopped or already invalid). Empty — valid |
| `tail_wait_cause` | string? | The client-side wait that set the tail: `generator`, `stream`, `connection`; `null` — no verdict |
| `generator_limit` | string? | Which limit of its own the generator hit, in a `generator_late` run: `gomaxprocs`, `cpu_quota`, `cpu`, `schedule`, `unknown`; `null` — the run is not `generator_late` |
| `clock_step_ns` | int | The host clock step, ns: every latency and wait is ± it |
| `stop_reason` | string? | `error_spike` when `load.stop_on_errors` stopped the run; otherwise `null`. |
| `stop` | object? | Where and on which numbers `load.stop_on_errors` stopped the run; `null` when it did not. |
| `stop.method` | string | The method whose share of failed calls passed the limit, written exactly as in `methods[].method`, leading `/` included. |
| `stop.failed` | int | Its failed calls over the last 5 seconds. |
| `stop.total` | int | Its calls over the same seconds (failed and successful). |
| `stop.limit` | string | The limit as written in the config: `"5%"`. |
| `stop.at_us` | int | The time from the start of the run to the stop, in whole microseconds. |
| `stop.in_flight` | int | The calls in flight at that moment (begun, not finished): on a hanging target, what the window cannot show. |
| `stop.planned_rps` | float? | The rate the plan of that method offered at the moment of the stop, calls per second, rounded to 3 places; the stop line prints it to whole calls: `the plan offered 1700 rps at that moment`. `null` when the stop came at or after the end of the method's plan, and the line says `the plan had ended`. The moment of the stop is the moment of judging, not of sending: the failed calls may have left earlier, by up to the call's timeout, so the rate they left at is the one the `ramp by second` block shows. |
| `seq_overflow` | object? | Where a `{{seq}}` did not fit its field and the run stopped; `null` when that did not happen. `stop_reason` is then `seq_overflow` and the run ends softly (exit 3). |
| `seq_overflow.method` | string | The method whose field overflowed, written as in `methods[].method`, leading `/` included. It is the call's method also when the narrow field is in one of its steps: the text report names the step, the JSON does not. |
| `seq_overflow.limit` | int | The largest `seq` the method's narrowest field holds. |
| `started_at` | string | Start of the schedule, RFC 3339 UTC, warm-up included. Every `_us` and `_s` counts from it |
| `duration_us` | int | How long the run went, warm-up included |
| `planned_us` | int | How long it was meant to go, the ramp included |
| `warmup_us` | int | The window the statistics leave out: the ramp and the warm-up. Without a ramp, the warm-up length; for the warm-up alone take `warmup_us` − `settings.ramp_us` |
| `settings` | object | What the run was started with, as configured, not as measured |
| `settings.mode` | string | The `app.mode` of the config: `"local"` or `"real"`. Not the top-level `mode`, which is the kind of report. |
| `settings.max_in_flight` | int; search: `int?` | The in-flight cap: the `-max-in-flight` value, else the default. A search: `null` without the flag (each run takes the smallest cap it can run with); in its runs, that run's cap |
| `settings.connections` | int | `app.connections` as configured, 1 by default; `connections.open` is what opened |
| `settings.warmup_us` | int | The warm-up as configured. A search: the settle |
| `settings.ramp_us` | int | `load.ramp` as configured, in whole microseconds; 0 without one. A search: the ramp before the first step; `breakpoint.runs[0].report.settings.ramp_us` is the same, the other runs have 0 |
| `settings.stop_on_errors` | string? | `load.stop_on_errors` as written: `"5%"`, `"100%"` stays `"100%"`; `null` — left out. |
| `settings.compression` | string? | `app.compression` as configured: `"gzip"`, `null` — left out |
| `settings.idle_timeout_us` | int? | (not released yet) `app.idle_timeout` in whole microseconds; `null` — left out, which is grpc-go's 30 minutes |
| `metadata_refresh` | object? | (not released yet) What the re-reading of the `${file:PATH}` files did, counted from the connection; `null` without `app.metadata_refresh`. A search has it once at the top level, its runs in `breakpoint.runs` carry `null` |
| `metadata_refresh.interval_us` | int | (not released yet) `app.metadata_refresh` in whole microseconds |
| `metadata_refresh.reads` | int | (not released yet) Reads after the start; the first one, at the load, is not counted |
| `metadata_refresh.changed` | int | (not released yet) Successful reads that gave a different value |
| `metadata_refresh.failures` | int | (not released yet) Reads that failed; the last good value stayed in use |
| `metadata_refresh.failing_at_end` | bool | (not released yet) `true` when the last read failed |
| `metadata_refresh.last_error` | string? | (not released yet) The text of the last failed read: the header, the file and the reason, never the value. `null` until a read failed; stays after a recovery |
| `closes` | object? | (not released yet) How the connections of a search were closed: one count for the whole search. `null` without a sender (`-fake`). A run has the same numbers in `connections`; the runs in `breakpoint.runs` carry none |
| `closes.closed_idle_ours` | int? | (not released yet) Connections with no call on them closed by our `app.idle_timeout`; `null` — the sender does not count |
| `closes.closed_idle_peer` | int? | (not released yet) Connections with no call on them closed by the other side or the network; `null` — the sender does not count |
| `closes.closed_busy` | int? | (not released yet) Connections closed with calls on them; `null` — the sender does not count |
| `closes.peer_idle_min_us` | int? | (not released yet) The shortest idle time without calls after which the other side closed a connection, in whole microseconds; `null` until there was such a close |
| `passport` | object? | The machine and the config the run was made with, for telling runs apart. A search has it once at the top level, its runs in `breakpoint.runs` do not |
| `passport.config_sha256` | string | SHA-256 of the config file's bytes as read, 64 hex digits |
| `passport.os`, `passport.arch` | string | `GOOS` and `GOARCH` of the generator, such as `linux` and `amd64` |
| `passport.num_cpu` | int | Logical CPUs the generator's process sees |
| `passport.gomaxprocs` | int | `GOMAXPROCS` at the start |
| `passport.cpu_quota` | float? | The cgroup CPU quota in CPUs as set (`4`, `0.5`), not capped by `gomaxprocs`; `null` — no quota, or not Linux |
| `passport.go_version` | string | The Go version the binary was built with |
| `passport.labels` | object | The labels, key to string; `{}` without any |
| `sent` | int | Measured calls, except `not_sent`. `unreachable` and `aborted` are in it |
| `failed` | int | Of `sent` — every call that did not succeed, except `aborted` |
| `aborted` | int | Cut off by our own stop |
| `not_sent` | int | The timeout ran out before sending: in neither `sent` nor `failed` |
| `not_sent_generator`, `not_sent_stream`, `not_sent_connection` | int | `not_sent` by cause: the generator was late, no free stream, no ready connection. They add up to `not_sent` |
| `warmup_sent`, `warmup_failed`, `warmup_not_sent` | int | The same for calls scheduled in the excluded window (the ramp and the warm-up) |
| `cap_hit` | object? | The `-max-in-flight` cap was hit; `null` — it was not |
| `cap_hit.at_us` | int | When |
| `cap_hit.unsent` | int | Calls the cap refused. Always `1`: the first refusal stops the run and makes it invalid |
| `cap_hit.over_deadline` | int | Calls in flight at that moment holding their slot past their deadline |
| `start_lag` | object | How late calls started against the schedule |
| `start_lag.p99` | percentile? | p99 of the lag |
| `start_lag.max` | percentile? | The maximum, always exact; `null` without calls |
| `schedule` | object | Whether the generator waited to each call's moment exactly |
| `schedule.exact` | bool | `true` — it did; the list below is empty |
| `schedule.not_exact_reasons` | []string | Why not, in this order: `no_precise_sleep` (only Linux has a microsecond sleep), `clock_step` (the step is 1 µs or more; not the `clock_step` of `invalid_reasons`, and it does not make the run invalid), `gomaxprocs`; `[]` when exact, never `null` |
| `connections` | object? | Connections; `null` when the sender does not report them |
| `connections.open` | int | How many connections carried calls at once |
| `connections.reconnects` | int | Successful handshakes after the first |
| `connections.first_limit`, `connections.last_limit` | int? | `MAX_CONCURRENT_STREAMS` at the first and last handshake; `null` — not announced (`0` — announced zero). Always `null` with several connections: each has its own limits |
| `connections.limit_changes` | int | Handshakes that announced a limit different from the one before |
| `connections.resolved` | []string? | The addresses the target stands for, in the resolver's order: all of them, even with fewer connections. An IP address stands for itself; `null` with one connection |
| `connections.in_flight_limit` | int? | How many calls the target lets the run have in flight: the one connection's limit, or the sum of all the limits; `null` while any connection announced none |
| `connections.per_connection` | []object? | One object per connection, in the report block's numbering; `null` with one connection |
| `connections.per_connection[].address` | string | The connection's address |
| `connections.per_connection[].calls` | int | Calls assigned to the connection, sent or not, warm-up left out |
| `connections.per_connection[].failed` | int | The connection's failures: the run's `failed` rule plus the calls that never went out because the connection was not ready |
| `connections.per_connection[].stream_waited`, `connections.per_connection[].not_sent_stream` | int | The connection's calls that waited for a free stream: those that went out after waiting and those that expired waiting |
| `connections.per_connection[].p99` | percentile? | p99 of the connection's calls; `null` without a call that has a latency |
| `connections.per_connection[].first_limit`, `connections.per_connection[].last_limit` | int? | The connection's stream limit at its first and last handshake; `null` — not announced |
| `connections.per_connection[].limit_changes` | int | Handshakes of the connection that announced a limit different from the one before |
| `connections.closed_idle_ours` | int? | (not released yet) Connections with no call on them closed by our `app.idle_timeout`; `null` — the sender does not count |
| `connections.closed_idle_peer` | int? | (not released yet) Connections with no call on them closed by the other side or the network; `null` — the sender does not count |
| `connections.closed_busy` | int? | (not released yet) Connections closed with calls on them; `null` — the sender does not count |
| `connections.peer_idle_min_us` | int? | (not released yet) The shortest idle time without calls after which the other side closed a connection, in whole microseconds; `null` until there was such a close |
| `client_waits` | object | Calls that waited on the client side over the floor, by cause ([reading the report](report.md#reading-the-report)) |
| `client_waits.generator_calls`, `client_waits.stream_calls`, `client_waits.connection_calls` | int | All such calls, sent or not. A sent call can count for several causes |
| `client_waits.generator_tail_calls`, `client_waits.stream_tail_calls`, `client_waits.connection_tail_calls` | int | Only among the p99 tail and the unsent: these pick `tail_wait_cause` |
| `generator_cpu` | object? | How much of the CPU available to LeetTest itself the run used, second by second; `null` when the process's CPU time could not be read. The report prints a line when some second is busy |
| `generator_cpu.available_cores` | float | The CPU the process may use: `GOMAXPROCS`, or the cgroup quota when that is smaller |
| `generator_cpu.share` | float | CPU time over wall time and `available_cores`, rounded to 2 decimals, over the planned seconds after the warm-up. Can pass 1: time in system calls runs outside the Ps |
| `generator_cpu.busy_seconds` | int | How many of those seconds have a `share` of 0.90 or more (compared as rounded). `0` when they total under a second |
| `generator_cpu.first_busy_s` | int? | The first such second, counted from the start of the run, warm-up included; `null` without one |
| `generator_cpu.seconds` | []float | The share of each second from the start of the run, warm-up and the timeout tail included: as many entries as the longest `methods[].seconds`. `null` for a second no reading covers, and for a last second under half a second that is counted with the one before |
| `traffic` | object? | Message bodies per second of the measured sending window; `null` without a window |
| `traffic.sent_bits_per_second`, `traffic.received_bits_per_second` | float | Bits per second, unscaled: request bodies of the measured calls that went out by wire size, replies of successful calls by size before decompression. Without HTTP/2 frames, headers and TLS |
| `methods` | []object | Methods, see below |
| `scenarios` | []object | The run's scenarios, see below; an empty array `[]`, not `null`, in a run without scenarios |
| `unchecked` | []object | Methods that could not be checked through reflection |
| `unchecked[].method` | string | The method |
| `unchecked[].reason` | string | `reflection_off` or `reflection_failed` |
| `unchecked[].error` | string | Text for people, changes with grpc-go |
| `thresholds` | []object? | Verdicts on the `pass` limits, an object per limit, all with the same keys; the ones that do not belong to a limit are `null`. `null` — no limits set (not an empty list, which would read as "all passed"). A search writes it at the top level |
| `thresholds[].method` | string? | The key of the row the limit judged, with its leading slash, the same as `methods[].method` of that row (`/pkg.Svc/Get (checkout, step 2)` for a repeated method of a scenario); `null` — a search's limit |
| `thresholds[].key` | string | `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, `held_rps` |
| `thresholds[].verdict` | string | `pass`, `fail`, `unknown` |
| `thresholds[].reason` | string? | Why `unknown`, from the list: `incomplete`, `invalid`, `few_observations`, `run_limit`, `generator`, `stream`, `client_errors`, `nothing_sent`, `censored`; `null` for `pass` and `fail` |
| `thresholds[].limit_us` | int? | A latency limit, whole microseconds; `null` for the other keys |
| `thresholds[].value` | percentile? | The measured percentile it was compared with; `null` — not measured, or the key is not about latency |
| `thresholds[].limit_percent` | string? | An `errors` limit as written in the config, such as `"0.5%"`; `null` for the other keys |
| `thresholds[].bad`, `thresholds[].bad_client`, `thresholds[].total` | int? | The `errors` share: failed calls (with those not sent for lack of a connection), of them the ones the target did not decide, all counted. `null` for the other keys and when not a single call was counted |
| `thresholds[].limit_rps`, `thresholds[].held_rps` | int? | A search's limit and what it held; `null` for the other keys |
| `notes` | []string | The report's notes, text for people in ASCII; do not parse |

### Method: `methods[]`

`<category>` is each of the four categories that have an object with answer times in JSON:
`request_error`, `overload`, `failure`, `bad_response` ([categories](report.md#reading-the-report)).
The rest are plain counters.

| Field | Type | Meaning |
|---|---|---|
| `methods[].method` | string | The row's key. A method that appears once in the run is the full method name; a method repeated in the run is `<method> (<scenario>, step <n>)`, `n` counted from 1. The first plain call of a method is written as the bare method, the next as `<method> (call <k>)`, `k` from 1 among the plain calls |
| `methods[].grpc_method` | string | (not released yet) The full name of the gRPC method the row called. Equals `methods[].method` while the method is not repeated |
| `methods[].scenario` | string? | (not released yet) The scenario the row belongs to; `null` for a plain call |
| `methods[].step` | int? | (not released yet) The step's number in the scenario, from 1; `null` for a plain call |
| `methods[].invalid_reason` | string? | The method measured nothing about load: `request_error`, `client_error`, `bad_response`, `mixed`; `null` — it did |
| `methods[].sent`, `methods[].failed`, `methods[].aborted`, `methods[].not_sent`, `methods[].not_sent_generator`, `methods[].not_sent_stream`, `methods[].not_sent_connection`, `methods[].warmup_sent`, `methods[].warmup_failed`, `methods[].warmup_not_sent` | int | The method's share of the run's fields of the same name |
| `methods[].rps` | float? | `sent/s`: calls sent divided by the sending time of this method; `null` — no calls |
| `methods[].timeout_us` | int | The method's timeout |
| `methods[].planned_rps_low`, `methods[].planned_rps_high` | int | Lowest and highest planned rate of the measured part of the plan, after the excluded window: a ramped call gives its `rps` twice |
| `methods[].planned_duration_us` | int | How long the method was meant to go, as configured, the ramp included. `0` on a scenario's step method (and `0` in `planned_rps_low`/`planned_rps_high`): it has no plan of its own, the steps are named in `scenarios[].steps[].method` |
| `methods[].request_bytes` | object? | The request body, mean over the measured calls that went out; `null` without compression |
| `methods[].request_bytes.raw`, `methods[].request_bytes.wire` | float | Bytes before compression and on the wire (without the 5-byte frame) |
| `methods[].response_bytes` | float? | The reply body, mean over the measured successful calls, after decompression; `0` for empty replies, `null` when none succeeded |
| `methods[].warmup` | object? | The warm-up measured apart from the run; `null` when it left no observation |
| `methods[].warmup.calls` | int | The observations behind the percentiles: successes and the timed-out or aborted calls as lower bounds; not the `warmup_sent` count |
| `methods[].warmup.p50`, `methods[].warmup.p99` | percentile? | Latency from the scheduled moment, `lower_bound` as in `methods[].latency`; `p99` is `null` under 100 observations |
| `methods[].warmup.response_bytes` | float? | The mean reply body of the warm-up's successes; `null` when none succeeded |
| `methods[].latency` | object | Latency of successful calls, with timeouts and aborted calls as lower bounds. A `DEADLINE_EXCEEDED` the target sent before 90% of the call's timeout is its own answer: recorded as measured, not as a bound |
| `methods[].latency.min`, `methods[].latency.p50`, `methods[].latency.p90`, `methods[].latency.p95`, `methods[].latency.max` | percentile? | Minimum, percentiles, maximum |
| `methods[].latency.p99` | percentile? | p99; null while the method has fewer than 100 observations (`observations`), where p99 would be the max |
| `methods[].latency.p999` | percentile? | p99.9 by the same rule; null while the method has fewer than 1000 observations (`observations`), where p99.9 would be the max |
| `methods[].p99_without_client_waits` | percentile? | p99 of the same calls without client-side waits; may come out slightly low |
| `methods[].observations` | int | Observations behind the `latency` percentiles |
| `methods[].censored` | int | Of them, only a lower bound is known |
| `methods[].invalid_latencies` | int | Rejected as impossible (a negative latency) — a sign of a bug in the code, not in the target |
| `methods[].timed_out` | int | Went out and ended as a timeout: no answer within the timeout, or a `DEADLINE_EXCEEDED` from the target. The report's «got no answer» note counts only the first kind |
| `methods[].timed_out_after_wait` | int | Of `timed_out` — went out with less than half the timeout left |
| `methods[].cut_off` | int | Went out and got no status |
| `methods[].unreachable` | int | Never reached the target |
| `methods[].unclassified` | int | The sender gave no category — a sender defect, not an observation of the target |
| `methods[].outside_timeline` | int | Left off `seconds`: a moment of the call did not fit the timeline |
| `methods[].<category>` | object | Answers of this category |
| `methods[].<category>.count` | int | Calls in it |
| `methods[].<category>.p50`, `methods[].<category>.p90`, `methods[].<category>.p95`, `methods[].<category>.p99`, `methods[].<category>.max` | percentile? | Its answer time |
| `methods[].client_error` | int | The client refused to send |
| `methods[].failure_codes` | []object | Failed calls by gRPC code |
| `methods[].failure_codes[].code` | string | The canonical code name (`UNAVAILABLE`); the list may grow |
| `methods[].failure_codes[].count` | int | How many |
| `methods[].failure_codes[].from_target` | bool | `true` — the target sent the refusal: a status over the wire or REFUSED_STREAM, `false` — the client set the code |
| `methods[].silent_from_s` | int? | The second from which the target answered none of the calls sent; `null` — no silence |
| `methods[].silent_sent_rps` | int? | Calls sent in the second before it (in the first, if the silence starts there) |
| `methods[].silent_planned_rps_low`, `methods[].silent_planned_rps_high` | int? | The planned rate of the stages in that second; `null` also when no stage ran in it |
| `methods[].last_answer_at_us` | int? | When the last call the target answered went out; `null` — it never answered |
| `methods[].dataset` | object? | The dataset file of the call or of the scenario step that sends this method; `null` — it has none. For a step, `used` and `used_max` count the iterations handed out with it, not the iterations that reached it (`scenarios[].steps[].reached`) |
| `methods[].dataset.file` | string | The path as the config wrote it |
| `methods[].dataset.sha256` | string | SHA-256 of the file as it lies on disk, a byte-order mark included, 64 hex digits |
| `methods[].dataset.records` | int | Requests in the file |
| `methods[].dataset.used` | int | How many of them were handed to the sender at least once |
| `methods[].dataset.used_max` | int | How many times the most used one was handed to the sender; in a search, counted from its first step to the end of this run |
| `methods[].dataset.order` | string | `file` or `random`: the order the requests went out in |
| `methods[].dataset.seed` | int? | The seed of a random order, 0 to 9007199254740991; `null` for file order |
| `methods[].dataset.reuse` | bool | `false` — the call sends each record at most once (`dataset_reuse: false`); otherwise `true` |
| `methods[].templates` | object? | The call's templates (`templates: true`); `null` — it has none. An object, not a list. |
| `methods[].templates.placeholders` | []string | The placeholders `data` uses, sorted: `seq`, `uuid`. |
| `methods[].templates.last_seq` | int | How many of the call's requests were handed to the sender in the process, the ramp and the warm-up included: the number of the last. In a search it counts the whole search. |
| `methods[].seconds` | []object | The per-second timeline, see below |
| `methods[].windows` | []object | The measured part of the run in at most 60 windows, see below; `[]` when the run has none (a breakpoint-search step, nothing measured, or the method is outside the eight fastest planned ones — see `windows_omitted`). |
| `windows_omitted` | []string | (not released yet) The methods the memory cap left without windows: a run windows its eight methods with the highest planned rate only; empty when nothing was cut |

### Second: `methods[].seconds[]`

The timeline covers the whole run, warm-up included, up to the last second anything happened in.
Unlike the totals it keeps every call. To reconcile: `Σ begun` + `outside_timeline` is every call
of the method.

| Field | Type | Meaning |
|---|---|---|
| `methods[].seconds[].warmup` | bool | The second begins in the excluded window (the ramp and the warm-up). When the window ends mid-second (`warmup: 1.5s`), that second is `true` but holds both warm-up and measured calls: `Σ succeeded` over the `warmup: false` seconds falls short of the total by the measured part of that second |
| `methods[].seconds[].begun` | int | Calls begun in this second |
| `methods[].seconds[].succeeded`, `methods[].seconds[].overload`, `methods[].seconds[].failure`, `methods[].seconds[].client_error`, `methods[].seconds[].bad_response`, `methods[].seconds[].request_error`, `methods[].seconds[].timed_out`, `methods[].seconds[].unreachable`, `methods[].seconds[].cut_off`, `methods[].seconds[].aborted`, `methods[].seconds[].unclassified` | int | Calls that finished in this second, by category |
| `methods[].seconds[].not_sent_generator`, `methods[].seconds[].not_sent_stream`, `methods[].seconds[].not_sent_connection` | int | Timeouts before sending that finished in this second, by cause |
| `methods[].seconds[].in_flight` | int | Calls in flight at the end of the second |
| `methods[].seconds[].lag_calls`, `methods[].seconds[].lag_sum_us`, `methods[].seconds[].lag_max_us` | int | Over calls scheduled in this second: how many, sum and maximum of the start lag |
| `methods[].seconds[].observed_calls` | int | Of them, the successful ones |
| `methods[].seconds[].observed_lag_sum_us`, `methods[].seconds[].transport_wait_sum_us`, `methods[].seconds[].service_time_sum_us` | int | Over the successful ones: sum of start lag, of the wait before sending (connection and stream), of the time from sending to the answer. Together — their latencies |
| `methods[].seconds[].planned_rps` | float | The rate the plan offered in this second: the mean over the part of the second the plan and the sending covered, rounded to 3 places; `0` where the plan was already over |
| `methods[].seconds[].scheduled_sent` | int | Calls scheduled for this second that went out; calls that never left are not counted |
| `methods[].seconds[].scheduled_failed` | int | Of them, the calls that failed, that is, finished in neither `succeeded` nor `aborted`. Counted by the scheduled second, unlike the category fields above, which count by the finishing second; calls still in flight at the end of the run are not in it, so it is a lower bound |

### Window: `methods[].windows[]`

The windows cut the measured part of the run, counted from the end of the warm-up, into slices of
`max(1 s, measured / 60)` rounded up. A call belongs to the window of its scheduled time, whenever
it finished. For display only: no total, threshold or verdict reads them, and their p50 and p99
have two significant digits, so they are not compared with the run's own by the last digit. The
displayed `sent/s` is the rate cut short, never rounded up: a row claims no calls that did not go out.

| Field | Type | Meaning |
|---|---|---|
| `methods[].windows[].start_us` | int | Start of the window in microseconds from the end of the warm-up. |
| `methods[].windows[].width_us` | int | The span of the run the window covers: the planned width, less for the last window of a run that stopped early. |
| `methods[].windows[].sent` | int | Calls scheduled in the window that went out, defined as the method's `sent`. |
| `methods[].windows[].failed` | int | Of them, the failed ones, defined as the method's `failed`. |
| `methods[].windows[].p50_us`, `methods[].windows[].p99_us` | int? | Percentiles of the window's latency in microseconds; `null` in a window with no observations. |
| `methods[].windows[].p99_bound` | bool | The window's p99 is a lower bound: a call that did not finish reaches it. |

### Scenario: `scenarios[]`

One object per scenario. The unit of counting is an iteration: the call and the steps after it,
sent by one tick of the schedule ([scenario](#scenario-steps-after-a-call)). The steps' methods are
in `methods[]` as ordinary methods, so `leettest compare` compares them the same way.

| Field | Type | Meaning |
|---|---|---|
| `scenarios[].name` | string | The name from `load.calls[].scenario`, as written |
| `scenarios[].iterations` | int | How many iterations ended; not the number of calls |
| `scenarios[].categories` | object | The outcome of each iteration in one of the 11 categories ([categories](report.md#reading-the-report)); every key is always there, the sum is `iterations` |
| `scenarios[].categories.success`, `scenarios[].categories.request_error`, `scenarios[].categories.overload`, `scenarios[].categories.failure`, `scenarios[].categories.timed_out`, `scenarios[].categories.cut_off`, `scenarios[].categories.unreachable`, `scenarios[].categories.client_error`, `scenarios[].categories.bad_response`, `scenarios[].categories.aborted`, `scenarios[].categories.unclassified` | int | How many iterations ended with this outcome |
| `scenarios[].latency` | object | The iteration's latency: from the schedule's tick to the end of the last step |
| `scenarios[].latency.p50`, `scenarios[].latency.p99` | percentile? | Percentiles over `observations`; `lower_bound` as in `methods[].latency`: an iteration cut by a timeout or a stop lasted at least that long. An iteration whose later step never went out is a lower bound up to the moment that step gave up; a not-sent first step is not timed. An early `DEADLINE_EXCEEDED` from the target is its own answer, measured, as in `methods[].latency`. `p99` is `null` under 100 observations |
| `scenarios[].observations` | int | Iterations that have a latency |
| `scenarios[].censored` | int | Of them, known from below only |
| `scenarios[].steps` | []object | The steps in order, the first is the call itself |
| `scenarios[].steps[].method` | string | The step's method, spelled as `methods[].method` |
| `scenarios[].steps[].reached` | int | Iterations that reached the step |
| `scenarios[].steps[].failed_here` | int | Of them, those that failed on this step |
| `scenarios[].steps[].aborted_here` | int | Of them, those aborted on this step |
| `scenarios[].steps[].not_sent_here` | int | Of them, those not sent on this step |
| `scenarios[].steps[].not_reached` | int | Iterations that did not reach the step: `reached` + `not_reached` = `iterations`, and the next step's `reached` = `reached` minus the three counters before it |

### Breaking-point search: `mode: "breakpoint"`

A search writes another object: `schema_version`, `leettest_version`, `target` and `started_at` are
as in the run above, a plain run's other fields are not at the top level. Every run is in
`breakpoint.runs` with its own full report ([the search](report.md#breaking-point-search)).

| Field | Type | What it means |
|---|---|---|
| `method` | string | The method the search loaded |
| `breakpoint` | object | The search's result |
| `breakpoint.outcome` | string | Closed list: `broke`, `broke_at_first`, `held_all`, `run_limit`, `stopped`, `invalid` |
| `breakpoint.held_rps` | int? | The highest rate the target held; `null` — none held |
| `breakpoint.broke_rps` | int? | The lowest rate the target broke at or a run limit stopped the search at; `null` — it did not break |
| `breakpoint.errors_limit` | string | The error limit the search used, as a percent: `"1%"` by default. A step broke over it; `100%` means errors do not break a step |
| `breakpoint.why` | string? | The cause of the run that ended the search, from a closed list: `errors`, `p99_limit`, `p99_vs_base`, `connection`, `no_recovery`, `generator`, `in_flight_cap`, `stream_limit`, `stream_wait`, `client_errors`, `clock_step`, `request_errors`; `null` — no cause. `client_errors`: the limit is crossed only with failures on the client's side, the target's own are within it; the outcome is `run_limit` |
| `breakpoint.stop_reason` | string? | Who ended the search: `dataset_exhausted` (a `dataset_reuse: false` file ran out), `seq_overflow` (a `{{seq}}` did not fit its field; only in builds newer than the last release), `requested` (stopped by the user); `null` — the search ended itself |
| `breakpoint.scenario` | string? | (not released yet) The name of the searched scenario; `null` — the search is over one call |
| `breakpoint.rate_unit` | string | (not released yet) What the rates of the search count: `iterations` — iterations of a scenario per second, `calls` — calls per second |
| `breakpoint.broke_step` | object? | (not released yet) The step that broke first in the run that ended the search; `null` — a call, or no step is named. `why` names the cause of the whole search and `broke_step` the step that first hit its own knee or errors, so they can name different steps: with `why: "errors"` and `broke_step.step: 1`, step 1 may have broken at the knee (its p99 3.4× up, no errors) while step 3 is the one with 7% errors |
| `breakpoint.broke_step.step` | int | (not released yet) The step's place in the scenario, from 1: the head is 1 |
| `breakpoint.broke_step.method` | string | (not released yet) The method of the step's row, as in `methods[].method` of the run's report |
| `breakpoint.notes` | []string | The search's notes, text for people in ASCII; do not parse |
| `breakpoint.runs` | []object | Every run in order |
| `breakpoint.runs[].kind` | string | `step`, `repeat` or `probe` |
| `breakpoint.runs[].planned_rps` | int | The run's planned rate |
| `breakpoint.runs[].sent_rps` | int | The rate the calls actually went out at: only what was sent counts as held |
| `breakpoint.runs[].broken` | bool | `true` — the run broke the target |
| `breakpoint.runs[].recovered` | bool? | For a `probe`: the target is back within 1.5× of the baseline p99; `null` for a `step` and a `repeat` |
| `breakpoint.runs[].why` | string? | The run's cause, the same closed list as `breakpoint.why`; `null` — no cause |
| `breakpoint.runs[].broke_step` | object? | (not released yet) The step that broke first in this run; `null` — a call, or no step is named |
| `breakpoint.runs[].broke_step.step` | int | (not released yet) The step's place in the scenario, from 1: the head is 1 |
| `breakpoint.runs[].broke_step.method` | string | (not released yet) The method of the step's row |
| `breakpoint.runs[].report` | object | This run's full report, the same object as a plain run's JSON (fields above) |

## Comparing reports: `leettest compare`

`leettest compare [flags] before.json after.json` reads two `-json-file` reports of one kind — two
searches or two runs — and prints what changed. Flags come before the files.

| Flag | What it does |
|---|---|
| `-max-capacity-drop` | Two searches: the limit of the capacity (`held_rps`) fall, in percent of the "before" capacity, such as `10%`. Without it the capacity is printed but not judged |
| `-max-p99-rise` | Two runs: the limit of each method's p99 rise, in percent of the "before" p99, such as `20%` |
| `-max-errors-rise` | Two runs: the limit of the rise of the share of failed calls, in percentage points, such as `1%` |
| `-output` | Report format on stdout: `text` (the default) or `json` for scripts and CI. Any other value is exit 1, no file is read |

The exit codes are the same for both formats: `0` within the limits or none given, `1` a report that
could not be read or flags that do not fit, `2` reports that cannot be compared or a limit that
cannot be decided, `4` a limit missed (also beside a check that cannot be decided).

The p99 rise is computed and judged by the printed `ns` — the top of the histogram bucket, as in the
run report; the bucket's bottom, which is what fixed limits (`pass`, `p99_limit`) are compared
against, is not substituted here. The true p99 difference lies in [after-low − before-high,
after-high − before-low], where low and high are the bucket edges of each p99.

`compare` does not read a report's `scenarios` block: the steps' methods are compared as ordinary
methods.

## Compare JSON

`leettest compare -output json` writes one object and a newline to stdout, nothing else; on exit
code 1 stdout is empty. Exit codes and stderr are those of text. The object holds the reports' own
numbers and the verdicts; it has no percentage of change — a script computes it from the values.
The cause of an `unknown` is a value from a closed list in `checks[].reason`, and `why` is the same
words the text prints.

Method names are written two ways. In `differences` and in the text a method has no leading `/`
(`pkg.Svc/Do`). In `checks[].method` the name is as the report has it: a run report with the leading
`/` (`/pkg.Svc/Do`), a search report without.

A field that a check's key does not use is `null`: a `capacity` check has no `*_p99` and `*_errors`,
a `p99` check has no others. A verdict exists only when the check has a limit.

| Field | Type | What it means |
|---|---|---|
| `schema_version` | int | Schema version, now `1` |
| `mode` | string | Always `"compare"` |
| `compared_mode` | string | The kind of the compared reports: `"run"` or `"breakpoint"` |
| `leettest_version` | string | The version of the LeetTest that compared (not of the reports) |
| `base`, `new` | object | The "before" report and the "after" report |
| `base.path`, `new.path` | string | The file path as given on the command line |
| `base.name`, `new.name` | string | The report's name; empty stays `""` |
| `base.started_at`, `new.started_at` | string | The start, as the report has it |
| `base.leettest_version`, `new.leettest_version` | string | The version of the LeetTest that wrote the report |
| `base.labels`, `new.labels` | map | The passport's labels; `{}` without a passport or labels |
| `comparable` | bool | `true` — nothing makes the reports incomparable and, for runs, there is a method in common |
| `differences` | []object | What makes the reports incomparable, in the order compared; `[]` if nothing |
| `differences[].field` | string | The field's name as in the `differs:` line (`target`, `method`, `leettest_version`, `passport.config_sha256`, `schedule`, `methods`, `dataset <method>`). A missing passport is `passport` |
| `differences[].base` | string | The "before" value; `none` — no dataset, no passport, or a report without `schedule` |
| `differences[].new` | string | The "after" value; for `passport`, `present` on the side that has one |
| `verdict` | string? | The worst verdict of the checks that have a limit: `fail`, else `unknown`, else `pass`; `null` — no limit given |
| `checks` | []object | The checks in the text's order: a search has one (`capacity`), a run has, per method in common in the "before" order, `p99` then `errors`; `[]` if there is nothing to compare |
| `checks[].method` | string | The check's method; names as above |
| `checks[].key` | string | `capacity`, `p99` or `errors` |
| `checks[].base_capacity`, `checks[].new_capacity` | object? | The search's capacity; `null` — not measured, or another kind of check |
| `checks[].base_capacity.rps`, `checks[].new_capacity.rps` | int | The capacity in rps |
| `checks[].base_capacity.bound`, `checks[].new_capacity.bound` | string | `exact` — the search broke, `rps` is the highest rate that held; `lower` — it ended before it broke, the capacity is at least `rps`; `upper` — it broke at the first step, the capacity is below `rps` |
| `checks[].base_outcome`, `checks[].new_outcome` | string? | The search's `breakpoint.outcome`; only for `capacity` |
| `checks[].base_p99`, `checks[].new_p99` | object? | The method's p99 — the same object as `latency.p99` of the run report; `null` — too few observations, or another kind of check |
| `checks[].base_p99.us`, `checks[].new_p99.us` | int | The p99 in whole microseconds |
| `checks[].base_p99.ns`, `checks[].new_p99.ns` | int | The p99 in whole nanoseconds; the rise is computed from it. For a report written without `ns`: `us` × 1000 |
| `checks[].base_p99.lower_bound`, `checks[].new_p99.lower_bound` | bool | `true` — the tail ran past the timeout, the true p99 is larger |
| `checks[].base_errors`, `checks[].new_errors` | object? | The method's share of failed calls in parts; `null` — another kind of check |
| `checks[].base_errors.bad`, `checks[].new_errors.bad` | int | Every failed call and every call lost to the connection |
| `checks[].base_errors.bad_client`, `checks[].new_errors.bad_client` | int | The part of `bad` that says nothing of the target: rejected requests, client errors, our `bad_response` |
| `checks[].base_errors.total`, `checks[].new_errors.total` | int | The calls sent and those lost to the connection; `0` stays `0` |
| `checks[].limit_percent` | string? | The check's limit as the flag has it (`"20%"`); `null` — no limit given |
| `checks[].verdict` | string? | `pass`, `fail` or `unknown`; `null` — no limit |
| `checks[].reason` | string? | Only for `unknown`, a value from the list below; otherwise `null` |
| `checks[].why` | string? | Only for `unknown`: the words the text prints after `unknown, `; do not parse |

The reasons of an `unknown` are a closed list; of the first six the first that applies wins:

- `not_comparable` — the reports are not comparable, the numbers are not put side by side;
- `method_invalid` — the method of one side is invalid;
- `invalid` — the run of one side is invalid;
- `incomplete` — the run of one side did not finish;
- `generator` — the generator itself held one side back;
- `stream` — the stream limit held one side back;
- `few_observations` — too few observations for a p99;
- `base_zero` — the base is zero (a p99 of 0 us or a capacity of 0 rps), there is no share of it;
- `censored` — the p99 ran into the timeout and does not decide the limit;
- `nothing_sent` — one side sent nothing;
- `client_errors` — the client's own errors decide it;
- `not_measured` — one side's capacity was not measured;
- `broke_at_first` — the search broke at its first step, no fall can be seen;
- `lower_bound` — the search ended before it broke, the capacity is a lower bound.
