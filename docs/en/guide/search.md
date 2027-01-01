# Breaking-point search

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/search.md](../../ru/guide/search.md) at f0cea0f, 2026-12-20.
> If they differ, the Russian one is right.

How to find the load at which the service stops coping. The `load.breakpoint` section raises the
rate in steps and tells you which step the service held and which one it broke at. The config has
one call, without `rps`, `duration` and `load.warmup`.

## Minimal config

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100         # first step, requests per second
    to: 2000          # never above it
    factor: 1.25      # next step = last × factor; or step: 100 — that many more
    settle: 5s        # the start of a step, out of its verdict; under half the hold
    hold: 30s         # a step's length
```

```sh
leettest -c leettest.yaml
```

Before the start stderr shows `breakpoint: up to N steps, at most T` — how many steps and how long
it takes at worst. At the end you get a report with the result.

A step is broken if failures exceed `errors_limit` (1% by default) or p99 is over the limit. Without
`p99_limit` the limit is three times the best p99 among held steps. The search repeats a broken step
after a pause: the service must come back to its old p99. A step counts as held only if the
generator sent at least 99.9% of the planned requests. Otherwise the generator hit its limit, not
the service.

## What will appear in the report

- The result: held X, broke at Y (`broke`); broke at the first step already (`broke_at_first` —
  start lower); held everything up to `to` (`held_all`); the generator itself ran out (`run_limit` —
  nothing is known about the service above this rate).
- A `ramp by second` block for the first step: the planned rate, the requests sent and the share of
  failures by second.
- In the JSON — another object: `mode: "breakpoint"`, the result in `breakpoint.outcome`, the cause
  in `breakpoint.why`, the rates in `breakpoint.held_rps` and `breakpoint.broke_rps`. Each run with
  its full report lies in `breakpoint.runs`.
- Exit codes: `0` for the findings (`broke`, `broke_at_first`, `held_all`, `run_limit`), `2` for an
  invalid run, `3` for a stop, `4` — the search held less than `breakpoint.pass.held_rps`.

All keys, outcomes and causes are in the [report](../report.md#breaking-point-search) and the
[reference](../reference.md#config). The search's limit — [thresholds](thresholds.md).

## Common mistakes

- **`rps`, `duration` or `warmup` next to `breakpoint`.** A config error: the search sets the rate
  itself.
- **Fewer than 100 measured requests on the first step.** An error before the start: the first
  step's p99 is the baseline for the rest. Raise `from` or `hold` or lower `settle`; the error
  suggests the numbers.
- **`settle` is not under half of `hold`.** A config error before the start.
- **The limit is crossed only by client errors.** A wrong request does not mean the service broke:
  the search stops with `run_limit`, and the held rate stays in the report.
- **One connection behind an L4 balancer.** One connection loads one server; you need
  [several connections](connections.md). The search does not reconnect: if the service drops the
  connection, the step is broken.

## Where p99 starts growing faster than load

The text report also estimates where p99 first grew faster than load for two consecutive increases. It shows an interval (not a precise point) and a confirming step. This is a client observation, not a diagnosis of the server. An invalid or stopped search, a missing or uncertain measurement, or an isolated jump cannot establish the interval. The result and exit code of the search do not change.

The rule needs four successive original steps with at least 10,000 successful observations each (100 in the top percentile by rank); warm-up, ramp, repeats and recovery probes do not count. It compares the full p99 bucket expanded by the clock uncertainty against a 10% margin over the actual load increase. It is an exploratory rule, not a statistical confidence guarantee. With a 30s hold and 5s settle, start at 400 requests/s or more if your test target can safely sustain it. For scenarios the observations are whole iterations, and rates count iterations/s. Rates that are not integers are shown as exact fractions.

For a controlled four-step test replace the breakpoint block with:

```yaml
  breakpoint:
    from: 500
    to: 800
    step: 100
    settle: 5s
    hold: 30s
    p99_limit: 300ms
```

```sh
leettest -c leettest.yaml
```

Even with this configuration the interval may be undetermined; a result is printed only if the measurements meet the rule.

## Next

- [Report, breaking-point search](../report.md#breaking-point-search) — the full breakdown.
- [Comparing runs](compare.md) — two searches before and after a change.
- Examples: [`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml) (step × `factor`),
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml) (step + `step`).
- [Reference](../reference.md) — every field and flag.
