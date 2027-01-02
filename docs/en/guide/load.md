# Load

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/load.md](../../ru/guide/load.md) at 54dfd08a0d2b0e9476106f1a1bc9f6dffe56be6d, 2027-01-02. If they
> differ, the Russian one is right.

Which methods to load, at what rate and for how long. The rate is set in requests per second.
Requests go out on schedule and do not wait for earlier answers; latency is counted from the moment
a request was planned for.

## Minimal config

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  ramp: 30s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      timeout: 500ms
      data:
        wallet_id: "w-123"

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

```sh
leettest -c leettest.yaml
```

- `method` — the full name: `package.Service/Method`. The same method can be listed several times
  at different rates. The report shows the first as `method`, the next as `method (call 2)`,
  `method (call 3)`.
- `rps` — a whole number of requests per second. `10.5` is an error, not rounded.
- `duration` — how long to load the method: `30s`, `5m`, `1h`.
- `timeout` — how long to wait for an answer. Not set — `2s`. Zero does not turn the timeout off, it
  is an error.
- `warmup` — requests reach the service but stay out of the statistics, so cold caches do not spoil
  them. The warm-up is part of `duration` and must be shorter than every call. The report shows it
  as `warm-up N sent`.
- `ramp` — the method rises linearly from zero to its `rps`, then `duration` begins. The whole run
  lasts `ramp` + `duration`. The ramp stays out of the statistics; `pass` limits and the error share
  are counted without it. Example: [`examples/ramp.yaml`](../../../examples/ramp.yaml).
- `data` — the request body as plain YAML in the shape of the message. No `data` — an empty message
  goes out.

All requests of a method go out with the same body. If the method has an idempotency key, only the
first request creates a record and you measure the repeats. To vary requests, use a `dataset` file
(one JSON per line) or `templates: true` with `{{uuid}}` and `{{seq}}`, see the
[reference](../reference.md#request-body).

## What will appear in the report

- A row per method: `sent`, `failed`, `sent/s` and the percentiles. Under it `plan:` — the rate and
  the duration you set.
- `sent/s` is the requests sent divided by the sending time. A service hanging at the end does not
  lower it.
- If fewer requests went out than in `plan:`, a `not sent` line says how many and why.
- The `over time` block shows rate, failure share, p50 and p99 per time window. The ramp is shown separately before `over time`:
  use the ramp rows to compare the planned rate and failure share.
- If the service hung, a line under the table names the second after which no answers came.

How to read each part — [Reading the report](../report.md#reading-the-report).

## Before the start

The config and methods are checked before the first load request. An unknown field, a wrong value,
a method missing from the selected, available schema, or an invalid request body causes exit code 1. The schema check can contact the
service via gRPC reflection.

The cap on requests without an answer (in-flight) is checked too. A hung service piles up
`rps × timeout` of them, and the sum over methods must fit in `-max-in-flight` (5000 by default). If
it does not, the error suggests a timeout that fits and the cap that would be needed.

## Common mistakes

- **`warmup` is longer than or equal to `duration`.** Not a single measured request would be left
  of the call: a config error.
- **A gradual rise is wanted, but `rps` is set at once.** Without `ramp` a method starts at full
  rate. To find where the service breaks, use the
  [breaking-point search](../report.md#breaking-point-search).
- **The timeout is too large for the cap.** An error before the start, see above.
- **The timeout is too short.** Slow answers are cut off and look like service failures. Their
  percentile is printed as `>500ms`, meaning "at least 500 ms".
- **All requests are the same, but you need different ones.** See `dataset` and `templates` above.
- **A run over ssh without a terminal.** Add `-plain` for a progress line once a second instead of
  the live screen.

## Next

- [Connection](connection.md) — TLS, headers, tokens.
- [Reference](../reference.md) — every field and flag.
