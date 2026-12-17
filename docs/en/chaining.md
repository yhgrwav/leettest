# What is call chaining and why does it matter?

[← Back to docs](README.md)

> Translated from [docs/ru/chaining.md](../ru/chaining.md) at 46c2f53, 2026-11-17, and updated
> with it. If they differ, the Russian one is right.

Works since v0.9: `scenario`, `steps` and `extract`, see the
[reference](reference.md#scenario-steps-after-a-call).

Many methods cannot be called with static data. `Transfer`, for example, needs `from` and `to`, and
those only come from a `CreateWallet` reply.

Often data can be prepared in advance; that is what the
[dataset](reference.md#a-different-request-each-call-a-dataset) is for. But not always: one-time
tokens, sessions, load on creation itself. And a thousand transfers between the same two wallets load
one database row and its lock, not transfers.

You could write a script that creates a wallet and transfers right away. But then you measure
"create plus transfer" together and cannot see each step.

LeetTest has scenarios for this. A call and the steps after it form an iteration, the steps run in
order, and each has its own row in the report. A call or step takes fields from its reply
(`extract`), and the next step puts them in as `{{extract.<name>}}`. Values live within one
iteration, so each iteration has its own wallet.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/CreateWallet
      rps: 5
      duration: 1m
      templates: true
      scenario: create-and-pay
      extract:
        wallet: wallet_id
      steps:
        - method: wallet.v1.WalletService/Transfer
          templates: true
          data:
            from: "{{extract.wallet}}"
            to: "{{uuid}}"
            amount: 100
```

The field path is checked at start against the schema (reflection, `app.proto` or `app.protoset`).
A missing field is an error before the run. The same check makes sure the value fits the next
step's field: `int64` into `int32` is refused, nothing is cut silently.

If the reply lacks the value, LeetTest does not send an empty one. Such a reply counts as
`bad response`: the iteration ends, later steps do not run, and the code stays the `OK` the service
sent. If every call of a method does this, the run is invalid.

Values do not pass between iterations and do not pile up. For shared data there is the dataset.

Field types and substitution rules are in the
[reference](reference.md#extract-a-value-from-an-earlier-reply). An example for the test stand:
[`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml).
