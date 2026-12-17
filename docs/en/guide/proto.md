# Schema from `.proto`

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/proto.md](../../ru/guide/proto.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

By default LeetTest takes the schema from the service via gRPC server reflection. If reflection is
off, a method with `data` will not start. Then you can give the schema as a file: `app.proto`
(`.proto` files) or `app.protoset` (a descriptor set built with `protoc`).

## Minimal config

With `.proto` files (paths are relative to the config's directory, use your own):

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

Every file must lie inside one of the `import_paths`, where its imports are looked up too. The
default is the config's directory. `google/protobuf/…` needs no path. Methods and request bodies are
checked before the start, just as with reflection.

`protoc` builds a descriptor set:

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

A config with it:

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
- Without reflection and without a schema, a method without `data` still works: an empty message goes
  out. There is nothing to check it against, so you get a warning in stderr and a line in the report.

## Common mistakes

- **Reflection is off, there is `data`, no schema as a file.** An error before the start. Give
  `app.proto` or `app.protoset`, or remove `data`.
- **A `.proto` file outside `import_paths`.** A config error.
- **Paths relative to the current directory.** Paths are relative to the config's directory.
- **The set is built without `--include_imports`.** Without imports the set is useless; the flag is
  required.

## Next

- [Connection](connection.md#the-methods-schema-reflection-or-proto) — reflection and the schema as a
  file.
- Examples on a test service without reflection:
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).
- [Reference](../reference.md#config) — the keys `app.proto` and `app.protoset`.
