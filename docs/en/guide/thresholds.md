# Thresholds

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md) at 5ed9a1247ce4ba2a351a084aa676c3e84e9ff57f, 2027-01-02.
> If they differ, the Russian one is right.

How to turn a run into a check, for example for CI. Without `pass` a valid run that completes its plan returns `0`
however the service answered. With `pass` under a call, the run checks every limit and gives a
verdict.

## Minimal config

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
leettest -c leettest.yaml
```

The report ends with a `Thresholds:` block: the worst verdict and a row per limit. For a healthy
service ([example from the report](../report.md#pass-limits-a-run-as-a-check)):

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

Keys: `p50`, `p90`, `p95`, `p99`, `p999` and `errors`. A latency limit cannot be set without
`errors`, or a service that instantly answers with an error would pass it. `errors: 100%` turns the
failure check off, and then latency limits are useless. `p999` needs 1000 measured requests. A
latency limit must be below the timeout. The breaking-point search has its own limit,
`breakpoint.pass.held_rps`: the minimum rate the search must hold.

## What the report shows

- A verdict per limit: `pass`, `fail` or `unknown`. The worst is printed on top.
- Exit code: all `pass` — `0`, any `fail` — `4`, `unknown` without `fail` — `2`.
- `unknown` happens when the number cannot be trusted or is missing: too few observations, the
  generator was late, requests waited for a free stream, the tail holds requests with no answer. The
  cause is in the report and the JSON.
- In the JSON, the `thresholds` field has an object per limit, with the verdict, cause and value.

All keys, verdicts and causes are in the [reference](../reference.md#pass-limits); an example with
every key is [`examples/pass.yaml`](../../../examples/pass.yaml).

## Common mistakes

- **Code `0` without `pass` read as "the service is healthy".** `0` only means "the plan ran".
- **A latency limit without `errors`.** A config error.
- **`errors: 100%` together with latency limits.** Failures are not checked, so the latency limits
  are useless.
- **`errors` without `%`.** A config error.
- **An empty `pass: {}`.** Also a config error.
- **Loosening a limit because of code `2`.** The limit is not the problem, the environment is; see
  [invalid run](invalid.md).

## Next

- [Report, pass limits](../report.md#pass-limits-a-run-as-a-check) — the full breakdown.
- [CI](ci.md) — exit codes and the JSON in a build.
- [Breaking-point search](search.md) — the limit `breakpoint.pass.held_rps`.
