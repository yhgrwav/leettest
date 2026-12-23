# The `leettest init` wizard

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/init.md](../../ru/guide/init.md) at cb6a78c, 2026-12-20.

If you would rather not write a config by hand, run the wizard. It asks a few short questions, writes
`leettest.yaml` with a comment on every line, checks it, and offers to run it at once.

```sh
leettest init
```

The questions: the service address, TLS, the method (listed through gRPC reflection; if reflection is
off or the service is down, the wizard says why and asks for the name by hand), the goal (a
breaking-point search or one fixed load), the limits (p99 and the share of errors) and the search range.

| Key | Action |
|---|---|
| Enter | accept the default in `[brackets]` |
| ↑/↓, a number | choose from a list |
| `?` | one sentence about the field |
| `q` (Esc in a text field) | quit without writing anything |

An existing file is never overwritten: remove it or pick another path, `leettest init -o my.yaml`.
Without a terminal (a script, a pipe) the wizard reads one answer per line.

After a run started from the wizard the report opens with one sentence you can forward to the
developers: "Your service held 487 rps and stopped coping at 610 rps." The report itself is unchanged.
Later, the same run:

```sh
leettest -c leettest.yaml
```
