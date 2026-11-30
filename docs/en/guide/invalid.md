# Invalid run

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/invalid.md](../../ru/guide/invalid.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

When the report refuses its numbers, and why. There is a report, but its numbers are not about the
load on the service: exit code `2`, in the JSON `outcome: "invalid"`. The report names the cause; the
measurement environment is what needs fixing, not loosening the limits.

## When a run is invalid

Any config from the [first run](first-run.md) will do: any run can turn out invalid. The causes:

- **The generator hit the cap on requests with no answer (`-max-in-flight`).** Timeouts and the cap
  are checked before the start so that a hung service does not hit it; hitting it means the generator
  ran short of CPU.
- **Every measured request of a method is a request error, a client error or a bad response.** Such a
  method measured nothing about the load; the note names the method, the cause and what to do.
- **The host clock is coarser than a quarter of the p50 of some method**, or the step grew during the
  run to 1 µs or more. Numbers smaller than the clock step mean nothing. Measure from Linux.
- **The p99 tail was decided by the generator's lag.** The latencies include this machine's delay and
  do not measure the service. Give the generator more CPU, lower the rate, or split it over several
  machines. A method is judged from 100 observations. A run is also invalid when the generator did
  not send 1% or more of a method's requests.
- **A `pass` limit cannot be decided.** Few observations, the generator was late, requests waited for
  a free stream, a tail of requests with no answer — [thresholds](thresholds.md).

## What will appear in the report

- Exit code `2`; the report prints the cause, in the JSON — the `invalid_reasons` list.
- A line about the clock, for example: `clock step 502us on this host: every latency and wait is +/-
  502us` — every latency and wait plus or minus this step.
- The `Thresholds:` block names the limit and the reason it cannot be decided.
- The generator's lag is visible while the run goes too: one line in stderr warns that the generator
  is behind the schedule.

The full list of causes and what to do is in the [report](../report.md#when-a-run-is-invalid) and the
[reference](../reference.md#where-to-run).

## Common mistakes

- **Measuring from Windows against a fast service.** The Windows clock goes in steps of about 0.5 ms;
  the run is declared invalid (`clock_step`). For measurements take Linux next to the service.
- **Running through Docker Desktop's port forwarding.** The latencies include this path and look like
  the service's time; run in the same network as the service.
- **Code `2` taken for a failure of the service.** It is a refusal of the numbers: the numbers are not
  about the load. The report names what to change in the environment.
- **The generator on a machine with no CPU.** The generator's lag decides the p99 tail — the run is
  invalid even if the service is healthy.

## Next

- [Report, when a run is invalid](../report.md#when-a-run-is-invalid) — all the causes.
- [Reference, where to run](../reference.md#where-to-run) — the place of measurement and the clock.
- [Pitfalls](../pitfalls.md) — known measurement mistakes.
- [CI](ci.md) — why code `2` fails the build.
