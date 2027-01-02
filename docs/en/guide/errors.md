# CLI errors: before and after a run

> Translated from [docs/ru/guide/errors.md](../../ru/guide/errors.md) at aa532cb.

## Before the run: the CLI rejected the config

Run `leettest check -c leettest.yaml` before starting a load test. It reads local inputs and does not contact the target. Find the fragment from stderr below, fix the file, then repeat the same command.

| Message fragment | Why it appears | What to change |
|---|---|---|
| `config is empty: nothing to run` | The file passed to `-c` contains no config; comments alone do not count. | Check the path. Start with a config containing both the target and the calls; the [wallet example](../../../examples/protoset.yaml) has both. |
| `unknown field "rsp"` | The YAML key for the call rate is misspelled. | In the indicated call, replace `rsp: 50` with `rps: 50`. |
| `rps must be positive: 0` | This call sets a fixed rate of zero. | Set `rps` to the intended positive rate, or remove the call if it should never run. |
| `method not found on the target` | During **check**, the method was not found in the **local** schema. This is not a response from the server. | Match the package, service and method in the descriptor, e.g. `wallet.v1.WalletService/GetBalance`. If the service changed, update the schema too. |
| `request data does not fit the method` | The body does not match the RPC's input message. The rest of the line identifies the method and the reason. | For example, `unknown field "wallet_typo"` in the wallet request means the key under `data` should be `wallet_id`. Check the input message, not the response. |

**What counts as fixed?** From the repository root, `leettest check -c examples/protoset.yaml` prints `config OK: only local inputs were checked`. With **no local schema** it instead prints `config OK: no local schema; methods and request fields were not checked`: exit 0 does not verify your RPC or body in that case. Supply [a local schema](proto.md) to check them offline. Neither success message proves that the target is reachable.

## After the run: the report says the measurement is invalid

| Message fragment | Why it appears | What to do next |
|---|---|---|
| `invalid run: the generator fell behind its schedule` | The generator could not keep its schedule. Its own delay affected the tail, or it missed enough calls to invalidate the measurement. | Do not use this p99 to judge the service. Free resources on the generator or lower the offered rate and repeat. Keep the new rate in mind when comparing results. |
| `invalid run: clock step changed during the run` | The host clock became coarser. The threshold used to count waits was based on the earlier clock step. | Do not interpret the breakdown of waits by cause. Repeat the same config on a host with a stable high-resolution clock. |

These are two examples from the English text report. For other causes of exit code 2, see [invalid measurements](invalid.md).
