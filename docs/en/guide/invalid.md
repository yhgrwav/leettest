# Invalid run

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/invalid.md](../../ru/guide/invalid.md) at f0cea0f, 2026-12-20.
> If they differ, the Russian one is right.

Sometimes LeetTest prints a report but warns that its numbers cannot be trusted: exit code `2`,
`outcome: "invalid"` in the JSON. The cause is always named. Fix the environment, not the limits.

For example, if a `pass` limit says there are too few observations, keep the same rate and run longer. Raising the threshold does not collect more samples.

## When a run is invalid

The causes:

- **The generator hit `-max-in-flight`.** The cap is checked before the start so a hung service
  cannot hit it. If it was hit, the generator ran short of CPU.
- **Every request of a method is a request error, a client error or a bad response.** Such a method
  measured nothing about the load. The note names the method, the cause and what to do.
- **The host clock is coarser than a quarter of some method's p50**, or the clock step grew to 1 µs
  or more during the run. Measure from Linux.
- **The p99 tail is the generator's lag, not the service.** Give the generator more CPU, lower the
  rate or split it over several machines. A method is judged once it has at least 100 observations.
  A run is also invalid when the generator did not send 1% or more of a method's requests.
- **A `pass` limit cannot be decided**, see [thresholds](thresholds.md).

## What the report shows

- Exit code `2` and the cause. The JSON has the `invalid_reasons` list.
- A line about the clock, for example `clock step 502us on this host: every latency and wait is +/-
  502us`.
- The `Thresholds:` block names the limit and why it cannot be decided.
- If the generator falls behind the schedule, a stderr line warns about it during the run.

The full list of causes and what to do is in the [report](../report.md#when-a-run-is-invalid) and the
[reference](../reference.md#where-to-run).

## Common mistakes

- **Measuring from Windows on a fast service.** The Windows clock step is about 0.5 ms, so you get
  `clock_step`. For measurements use Linux next to the service.
- **Docker Desktop port forwarding.** Its delay looks like the service's time. Run in the same
  network as the service.
- **Reading code `2` as a service failure.** It is about the measurement, not the service. The
  report says what to fix.
- **The generator is short of CPU.** Its lag ends up in p99, and the run is invalid even if the
  service is healthy.

## Next

- [Report, when a run is invalid](../report.md#when-a-run-is-invalid) — all the causes.
- [Reference, where to run](../reference.md#where-to-run) — the place of measurement and the clock.
- [Pitfalls](../pitfalls.md) — known measurement mistakes.
- [CI](ci.md) — why code `2` fails the build.
