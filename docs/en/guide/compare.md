# Comparing runs

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/compare.md](../../ru/guide/compare.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

What changed after an edit of the service: two reports of the same kind — two runs or two
[breaking-point searches](search.md), recorded before and after. `leettest compare` prints what
changed and, with a limit flag, judges the change. The comparison has no config of its own: it reads
two JSON reports.

## Minimal commands

A run before the change and after — with the report written to a file:

```sh
leettest -c leettest.yaml -json-file before.json
```

```sh
leettest -c leettest.yaml -json-file after.json
```

In stdout — the usual report, in the file — the same report in JSON. The comparison:

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

It prints a row per common method: p99 and the share of failures "before" and "after", the rise and
the verdict. An example from the [report](../report.md#compare-two-runs), on the test service; your
numbers will be your own:

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

p99 rose by 47.3% against a limit of 20% — exit code `4`. The limit flags:

- `-max-p99-rise` — the rise of a method's p99 in percent of the "before" p99;
- `-max-errors-rise` — the rise of the share of failed requests in percentage points;
- `-max-capacity-drop` — for two searches: the fall of capacity (`held_rps`) in percent of the
  "before" capacity.

Without a limit the row is printed but not judged.

## What will appear in the report

- A verdict per check: `pass`, `fail` or `unknown`. `unknown` — the number cannot be trusted: the
  reports are not comparable, the run is invalid or incomplete, there are few measurements, p99 hit
  the timeout.
- The reports are comparable only if the service, the method, the LeetTest version, the run's
  passport (except the labels) and the dataset match; otherwise the `differs:` rows name the field.
- For searches the capacity may be a bound: the search ended before the break — `>= N rps`, broke at
  the first step — `below N rps`. The limit is decided only if the bound decides it.
- For a script: `-output json` prints one object with `verdict` and `checks`; there is no rise
  percentage in it, the script computes it from the values.
- Exit codes: `0` — within the limit or no limit, `1` — a report not read, `2` — the reports are not
  comparable or the limit cannot be decided, `4` — the limit is missed.

## Common mistakes

- **A search report and a run report in one command.** Code `1`: two reports of the same kind are
  compared.
- **The config changed between the runs.** The config file's hash is part of the run's passport; any
  edit, even of a comment, changes it, and the verdict is `unknown`.
- **No limit flag.** The comparison is printed but not judged: code `0` means nothing.
- **p99 hit the timeout.** The printed value is a lower bound; the rise cannot be decided from it,
  the verdict is `unknown`.

## Next

- [Report: compare two runs](../report.md#compare-two-runs) and
  [two searches](../report.md#compare-two-searches) — full examples on the test service.
- [Reference, compare JSON](../reference.md#compare-json) — every field.
- [Breaking-point search](search.md) — how to get the service's capacity.
