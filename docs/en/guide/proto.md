# Schema from `.proto`

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/proto.md](../../ru/guide/proto.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

By default LeetTest takes the schema of the methods and messages from the service through gRPC
server reflection (the service itself serves the list of its methods and messages). If reflection is
off, a method with a `data` body will not start: the error says so plainly. The schema as a file —
two keys: `app.proto` (`.proto` files) and `app.protoset` (a set of method descriptions in one file,
built with `protoc`).

## Minimal config

`.proto` files; the paths are counted from the config file's directory, here they are for example —
put your own:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  proto:
    files:
      - proto/wallet/v1/wallet.proto
    import_paths:
      - proto

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

```sh
leettest -c leettest.yaml
```

Every file must lie inside one of the `import_paths`; its imports are looked for there too. Not set —
the config file's directory. The standard types (`google/protobuf/…`) need no path. The methods and
request bodies are checked before the start against the schema from the files, as with reflection.

A descriptor set instead of files is built by `protoc` (the paths are for example, put your own
files):

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

The file `wallet.protoset` is a set of method descriptions with all the imports. A config with it:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  protoset: wallet.protoset

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

`app.proto` and `app.protoset` together — a config error.

## What will appear in the report

- In the JSON `methods_source` names where the methods came from: `reflection`, `proto` or
  `protoset`.
- Without reflection and without a schema as a file, a method without `data` works: an empty message
  goes out. There is nothing to check it with, and a warning is printed about this — in stderr before
  the run and as a line in the report.

## Common mistakes

- **Reflection is off, there is `data`, no schema as a file.** An error before the start. Give
  `app.proto` or `app.protoset`, or remove `data`.
- **A `.proto` file outside `import_paths`.** A config error: every file must lie inside one of the
  paths.
- **The paths are counted from the current directory.** They are counted from the config file's
  directory.
- **The set is built without `--include_imports`.** The set must contain the files' imports; the flag
  is required.

## Next

- [Connection](connection.md#the-methods-schema-reflection-or-proto) — reflection and the schema as a
  file.
- Examples on a test service without reflection:
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).
- [Reference](../reference.md#config) — the keys `app.proto` and `app.protoset`.
