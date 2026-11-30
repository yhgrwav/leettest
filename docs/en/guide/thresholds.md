# Thresholds

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

The criteria for a run to pass, including for CI. Without `pass` limits a run that reaches its end
returns `0`, however the service answered. `pass` under the call sets limits, and the run itself
gives a verdict: whether every limit was held or not.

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

At the end of the report a `Thresholds:` block appears — the worst of the verdicts and a row per
limit. For a healthy service (an example from the
[report](../report.md#pass-limits-a-run-as-a-check)):

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

The keys: `p50`, `p90`, `p95`, `p99`, `p999` and `errors`. A latency limit needs `errors` next to it:
a service that instantly answers with a failure would otherwise pass the latency limit. `errors: 100%`
removes the failure check — then the latency limits are worth nothing too. `p999` needs 1000 measured
requests. A latency limit is shorter than the call's timeout. The breaking-point search's limit is
`breakpoint.pass.held_rps`: the search must hold at least this rate.

## What will appear in the report

- A verdict per limit: `pass`, `fail` or `unknown`; the worst is printed.
- Exit code: every limit `pass` — `0`; a finished run missed a limit — `4`; a limit cannot be decided
  — `2`. A miss outranks an undecided limit: with `fail` and `unknown` together the code is `4`.
- A limit cannot be decided when the number cannot be trusted or is absent: few observations, the
  generator was late, requests waited for a free stream, a tail of requests with no answer. The cause
  is from a closed list, in the report and in the JSON.
- In the JSON — the `thresholds` field: an object per limit, with the verdict, the cause and the
  measured value.

All keys, verdicts and causes are in the [reference](../reference.md#pass-limits); an example with
every key is [`examples/pass.yaml`](../../../examples/pass.yaml).

## Common mistakes

- **`0` without `pass` taken for "the service is healthy".** Code `0` means "the plan ran"; health is
  checked by the limits.
- **A latency limit without `errors`.** A config error before the start.
- **`errors: 100%` next to latency limits.** The failure check is removed, the latency limits are
  worth nothing.
- **A number without `%` in `errors`.** Not guessed: a config error.
- **An empty `pass: {}`.** Also an error before the start, not a run without a check.
- **Code `2` treated by loosening the limit.** The numbers in such a report are not about the load on
  the service; the environment is what needs fixing — [invalid run](invalid.md).

## Next

- [Report, pass limits](../report.md#pass-limits-a-run-as-a-check) — the full breakdown.
- [CI](ci.md) — exit codes and the JSON in a build.
- [Breaking-point search](search.md) — the limit `breakpoint.pass.held_rps`.
