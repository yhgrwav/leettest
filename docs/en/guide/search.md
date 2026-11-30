# Breaking-point search

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/search.md](../../ru/guide/search.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

At what load the service stops coping. Instead of a fixed rate, the `load.breakpoint` section
raises the load in steps and names the step the service held and the step it broke at. Exactly one
call in the config, without `rps`, `duration` and `load.warmup`.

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

Before the first step stderr has the line `breakpoint: up to N steps, at most T`: how many steps and
how long the search takes at worst. At the end — a report with the search's result.

A step breaks when more than `errors_limit` of its requests failed (1% by default) or its p99
crossed the line. p99 is the latency 1 request in 100 exceeded. Without `p99_limit` a step breaks at
a p99 more than three times the best p99 of the held steps. A broken step is repeated after a pause:
the service must come back to its old p99. A step counts as held only if the generator sent at least
99.9% of the planned requests of the measured window: otherwise it is the run's limit, not the
service's.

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
- **The first step measures fewer than 100 requests.** The search is refused before the load: the
  first step's p99 is the baseline for the next ones. Raise `from` or `hold`, lower `settle`; the
  error names the numbers.
- **`settle` is not under half of `hold`.** A config error before the start.
- **The limit is crossed only by client errors.** A wrong request or an encoding error does not
  prove the service broke: the search stops as `run_limit`, the held rate stays in the report.
- **One connection behind an L4 balancer.** By default the search goes over one connection and
  loads one server; several connections are set by `app.connections` —
  [several connections](connections.md). There is no reconnect in the search: the service dropped
  the connection — the step is broken.

## Next

- [Report, breaking-point search](../report.md#breaking-point-search) — the full breakdown.
- [Comparing runs](compare.md) — two searches before and after a change.
- Examples: [`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml) (step × `factor`),
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml) (step + `step`).
- [Reference](../reference.md) — every field and flag.
