# CI: exit codes and JSON

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/ci.md](../../ru/guide/ci.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

In CI the exit code decides the build and scripts read the JSON. With `pass` limits a run returns
`0` only if every limit held. A ready GitHub Actions workflow is in [LeetTest in CI](../ci.md); this
page covers the codes and the JSON.

## Minimal config

With [limits](thresholds.md):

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

stdout gets the text report, `report.json` gets the same in JSON. An existing file is not
overwritten: if it exists or the directory is missing, the code is `1` before the start.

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

When several codes apply, `2` wins over `3`. Limits never turn an invalid or stopped run into `4`.
The codes do not change within 1.x, see [what does not change](../stability.md#exit-codes).

## What the JSON contains

- `-output json` prints one JSON object to stdout and everything else to stderr, so stdout can go
  straight into `jq`. The object is there for codes `0`, `2`, `3`, `4`; on `1`, `130` and `143`
  stdout is empty. The exception: if `-json-file` could not be written, the code is `1` but the
  object is still in stdout.
- `outcome` is `complete`, `invalid` or `incomplete`, matching codes `0`, `2`, `3`. Code `4` gives
  `complete`, with the missed limit in `thresholds`.
- `schema_version` is now `1`. New fields are added without a version change; renaming, removing or
  changing a type raises it. Scripts must skip unknown fields and values.
- The unit is in the field name: `_us` — microseconds, `_s` — seconds, both whole. A missing value
  is `null`, not `0`.
- The text report may change; only the JSON is for scripts.

Every field is in the [reference](../reference.md#json-fields); the contract rules are in the
[report](../report.md#json-for-scripts-and-ci).

## Common mistakes

- **Code `0` without `pass` read as "the service is healthy".** Without limits it says nothing about
  the service.
- **`report.json` left from the previous run.** The file is not overwritten, so you get code `1`.
  Use a clean directory for every run.
- **`jq` reads stdout without `-output json`.** By default stdout is text. Set `-output json` or read
  `-json-file`.
- **Code `2` counted as a pass.** The numbers cannot be trusted; see [invalid run](invalid.md).
- **Parsing the text report with regexes.** The text changes; only the JSON and exit codes are
  stable.

## Next

- [LeetTest in CI](../ci.md) — the whole GitHub Actions workflow, checked on every PR.
- [Report, exit codes](../report.md#exit-codes) and [JSON](../report.md#json-for-scripts-and-ci).
- [Thresholds](thresholds.md) — the `pass` limits.
