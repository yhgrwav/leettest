# Data in requests

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/data.md](../../ru/guide/data.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

All requests of a method go out with the same `data` body. For a write with an idempotency key this
means that only the first request creates the record and the rest go down the repeat path: that is
what is measured. A different request each time is given by two keys: `dataset` — a file with the
request bodies, and `templates: true` — the `{{uuid}}` and `{{seq}}` substitutions in `data`.

## Minimal config

A file `wallets.jsonl` next to the config, one JSON per line:

```text
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
{"wallet_id": "w-3", "currency": "USD"}
```

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```sh
leettest -c leettest.yaml
```

The first request goes out with the first line, the second with the second, after the last — with
the first again. The path to the file is counted from the config file's directory. Every line is
checked against the method's message before the start; an error names the line number and does not
print its content.

Templates instead of a file — a new number and a new uuid in every request:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # a number: the request's number, from 1
        idempotency_key: "key-{{uuid}}"    # a string: a new uuid in every request
```

LeetTest takes the message's schema from the service through gRPC server reflection (the service
itself serves the list of its methods and messages); without reflection —
[schema from `.proto`](proto.md). The `data` body is plain YAML in the shape of the message: an enum
by name, `bytes` as a base64 string. The value rules are in the
[reference](../reference.md#request-body).

## What will appear in the report

- Under the row of a method with `dataset` — how much of the file was used, for example:
  `data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`. This is how many times a
  request was handed to the sender, not what the service saw; the numbers depend on the run.
- `dataset_order: random` adds `, random order, seed 42`; the same seed, file and number of requests
  give the same order. `dataset_reuse: false` prints `each at most once`: every record goes out at
  most once.
- Under the row of a method with templates: `data: templated, seq uuid (last seq 7, ramp and warm-up
  counted)`.
- In the JSON — `methods[].dataset` and `methods[].templates`.

## Common mistakes

- **A placeholder without quotes.** YAML reads `{{` as the start of a mapping: a parse error. Write
  `"{{seq}}"`.
- **`{{uuid}}` in a numeric field.** A number accepts only the whole `"{{seq}}"` in quotes; a uuid is
  a config error.
- **`data` and `dataset` together.** A config error: a body or a file, not both.
- **A run longer than the file with `dataset_reuse: false`.** Refused before sending, with both
  numbers.
- **`{{seq}}` in a 32-bit field, and more requests than it holds.** The plan is refused before the
  first request; put the number into a 64-bit number or a string.
- **The same body for a write with an idempotency key.** The repeat path is measured, not the creation
  of the record: you need `{{uuid}}` or `dataset`.

## Next

- [Reference: request body](../reference.md#request-body),
  [templates](../reference.md#a-request-that-changes-templates),
  [dataset](../reference.md#a-different-request-each-call-a-dataset) — all the rules.
- [Load](load.md) — methods, rate, duration.
- An example file: [`examples/wallets.jsonl`](../../../examples/wallets.jsonl).
