# Comparing runs

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/compare.md](../../ru/guide/compare.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

How to see what changed after an edit of the service. Record two reports, before and after: two runs
or two [breaking-point searches](search.md). `leettest compare` shows the difference and, with a
limit, gives a verdict. It needs no config: it reads two JSON reports.

## Minimal commands

A run before the change and after, with the report written to a file:

```sh
leettest -c leettest.yaml -json-file before.json
```

```sh
leettest -c leettest.yaml -json-file after.json
```

stdout gets the usual report, the file gets the same report in JSON. The comparison:

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

A row per common method: p99 and failure share before and after, the rise and the verdict. An
example on the test service from the [report](../report.md#compare-two-runs):

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

p99 rose by 47.3% against a 20% limit, so the exit code is `4`. The limits:

- `-max-p99-rise` — the rise of a method's p99 in percent of the "before" p99;
- `-max-errors-rise` — the rise of the share of failed requests in percentage points;
- `-max-capacity-drop` — for two searches: the fall of capacity (`held_rps`) in percent of the
  "before" capacity.

Without a limit the difference is printed, but there is no verdict.

## What the output shows

- A verdict per check: `pass`, `fail` or `unknown`. `unknown` means the number cannot be trusted:
  the reports are not comparable, a run is invalid or incomplete, there are too few measurements, or
  p99 hit the timeout.
- Reports are comparable if the service, method, LeetTest version, run passport (except labels) and
  dataset match. Otherwise `differs:` rows name what differs.
- A search's capacity may be a bound: `>= N rps` if the search reached the end without a break,
  `below N rps` if the first step broke. A limit is decided only if that bound is enough.
- For scripts, `-output json` prints one object with `verdict` and `checks`. There is no rise
  percentage in it; compute it from the values.
- Exit codes: `0` — within the limit or no limit, `1` — a report could not be read, `2` — the reports
  are not comparable or the limit cannot be decided, `4` — the limit is missed.

## Common mistakes

- **A search report against a run report.** Code `1`: only reports of the same kind can be compared.
- **The config changed between runs.** The config hash is part of the passport, and any edit, even
  in a comment, gives `unknown`.
- **No limit.** The difference is printed, but code `0` means nothing.
- **p99 hit the timeout.** It is only a lower bound, so the rise cannot be computed: `unknown`.

## Next

- [Report: compare two runs](../report.md#compare-two-runs) and
  [two searches](../report.md#compare-two-searches) — full examples on the test service.
- [Reference, compare JSON](../reference.md#compare-json) — every field.
- [Breaking-point search](search.md) — how to get the service's capacity.
