# Data in requests

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/data.md](../../ru/guide/data.md) at 1b104bf04376be0ebdfbc87c31566ceb807908f4, 2027-01-02.
> If they differ, the Russian one is right.

By default all requests of a method go out with one `data` body. If the method has an idempotency
key, only the first request creates a record and you measure the repeats. Two keys give different
requests: `dataset`, a file of request bodies, and `templates: true`, the `{{uuid}}` and `{{seq}}`
substitutions.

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

Lines are used in order, and after the last one the first comes again. The path is relative to the
config's directory. All lines are checked before the start; an error names the line number but does
not print its content.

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
        amount: "{{int:1:500}}"            # a number: random, from 1 to 500
        comment: "{{str:12}} {{now}}"      # a string: 12 random characters and the time
```

Two generators started together would both send order numbers 1, 2, 3. To keep them apart, give each its own
offset: `"{{seq+1000000}}"` in the second config if the first generator uses at most a million numbers. More placeholders are in the
[reference](../reference.md#a-request-that-changes-templates).

`data` is plain YAML in the shape of the message: enums by name, `bytes` as a base64 string. LeetTest
takes the schema from the service via reflection, or [from `.proto`](proto.md) without it. All rules
are in the [reference](../reference.md#request-body).

## What will appear in the report

- Under a method with `dataset` — how much of the file was used, for example `data: 3 of 3 requests
  from wallets.jsonl, each used up to 5 times`. This counts requests handed to the sender, not what
  reached the service.
- `dataset_order: random` adds `, random order, seed 42`. The same seed, file and request count give
  the same order. `dataset_reuse: false` prints `each at most once`: every line goes out at most
  once.
- Under the row of a method with templates: `data: templated, seq uuid (last seq 7, ramp and warm-up
  counted)`.
- In the JSON — `methods[].dataset` and `methods[].templates`.

## Common mistakes

- **A placeholder without quotes.** YAML reads `{{` as the start of a mapping. Write `"{{seq}}"`.
- **`{{uuid}}` in a numeric field.** Use a string field for a UUID. An integer field can take, for example, `"{{seq}}"` or `"{{int:1:500}}"` if the range fits.
- **`data` and `dataset` together.** A config error: a body or a file, not both.
- **Not enough lines for the run with `dataset_reuse: false`.** An error before the start, with both
  numbers.
- **`{{seq}}` in a 32-bit field, with more requests than it holds.** An error before the start. Use a
  64-bit field or a string.
- **One body with an idempotency key.** You measure repeats, not record creation. Use `{{uuid}}` or
  `dataset`.

## Next

- [Reference: request body](../reference.md#request-body),
  [templates](../reference.md#a-request-that-changes-templates),
  [dataset](../reference.md#a-different-request-each-call-a-dataset) — all the rules.
- [Load](load.md) — methods, rate, duration.
- An example file: [`examples/wallets.jsonl`](../../../examples/wallets.jsonl).
