# CI: exit codes and JSON

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/ci.md](../../ru/guide/ci.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

In CI the exit code is the build's verdict, and the JSON is the report for scripts. With `pass`
limits a run that reaches its end returns `0` only if every limit was held. A ready GitHub Actions
workflow — [LeetTest in CI](../ci.md); here — the exit codes and the JSON it stands on.

## Minimal config

The limits make the exit code a verdict — [thresholds](thresholds.md):

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 100
      duration: 10s
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c leettest.yaml -json-file report.json
```

In stdout — the text report, in `report.json` — the same report in JSON. The file is created before
the start and not overwritten: if it already exists or the directory does not, code `1` and not a
single request to the service.

## Exit codes

| Code | What happened |
|---|---|
| `0` | The plan ran, the report is complete; with `pass` — every limit held |
| `1` | The report was not produced: the run did not happen (flags, config, connection) or was not written to the file; the cause is in stderr |
| `2` | The run is invalid or a `pass` limit cannot be decided; the numbers are not about the load |
| `3` | The run stopped before its plan; the report is only about what got through |
| `4` | A finished run missed a `pass` limit; which one — in `thresholds` in the JSON |
| `130` | Aborted without a report after Ctrl+C |
| `143` | Aborted without a report after SIGTERM |

The codes are ranked: an invalid run (`2`) outranks an incomplete one (`3`). The limits never turn an
invalid or stopped run into `4`. The codes do not change within version 1.x —
[what does not change](../stability.md#exit-codes).

## What will appear in the JSON

- `-output json` prints to stdout exactly one JSON object and a newline; everything else goes to
  stderr, so stdout can go straight into `jq`. The object is printed for codes `0`, `2`, `3`, `4`; on
  `1`, `130` and `143` stdout is empty. The one exception: the report could not be written to
  `-json-file` — code `1`, and the run's object stays in stdout.
- `outcome` — `complete`, `invalid` or `incomplete` — matches codes `0`, `2`, `3`; code `4` is
  `complete`, and the missed limit is named in `thresholds`.
- The schema is versioned by the `schema_version` field, now `1`. A new field is added without a
  version change; renaming, removing or changing a type raises it. A consumer must skip unknown
  fields and not fail on a new enum value.
- The unit is in the field's name: `_us` — whole microseconds, `_s` — whole seconds. A value the run
  did not produce is `null`, not `0`.
- The text report is printed in ASCII only and is not a contract: parse the JSON, not the screen.

Every field is in the [reference](../reference.md#json-fields); the contract rules are in the
[report](../report.md#json-for-scripts-and-ci).

## Common mistakes

- **`0` without `pass` taken for "the service is healthy".** It says nothing about it: there were no
  limits.
- **`report.json` left over from the previous run.** The file is not overwritten: code `1` before the
  start. You need a clean directory for every run.
- **`jq` reads stdout without `-output json`.** By default stdout is text; for a script set
  `-output json` or read the `-json-file` file.
- **Code `2` counted as a pass.** The numbers in such a report are not about the load on the service;
  fix the environment — [invalid run](invalid.md).
- **Parsing the report's text with regexes.** The text changes freely; the contract is the JSON and
  the exit codes.

## Next

- [LeetTest in CI](../ci.md) — the whole GitHub Actions workflow, checked on every PR.
- [Report, exit codes](../report.md#exit-codes) and [JSON](../report.md#json-for-scripts-and-ci).
- [Thresholds](thresholds.md) — the `pass` limits.
