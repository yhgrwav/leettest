# 限值

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/thresholds.md)。

如何把一次运行变成检查，例如用于 CI。没有 `pass` 时，结束的运行无论服务如何应答都返回 `0`。在调用下设置 `pass`，
运行就会检查每个限值并给出结论。

## 最小配置

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c leettest.yaml
```

报告末尾会有 `Thresholds:` 块，含最差的结论和每个限值一行。对于健康的服务（[报告中的示例](../../en/report.md#pass-limits-a-run-as-a-check)，英文）：

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

键有 `p50`、`p90`、`p95`、`p99`、`p999` 和 `errors`。延迟限值不能没有 `errors`，否则一个立即以错误应答的服务也会通过
它。`errors: 100%` 会关掉失败检查，这时延迟限值就没有用了。`p999` 需要 1000 个被测量的请求。延迟限值
必须小于超时。断点搜索有自己的限值 `breakpoint.pass.held_rps`：搜索必须撑住的最低速率。

## 报告里有什么

- 每个限值一个结论：`pass`、`fail` 或 `unknown`。最上面打印最差的。
- 退出码：全是 `pass`——`0`，有 `fail`——`4`，有 `unknown` 而没有 `fail`——`2`。
- 当数字不可信或没有数字时出现 `unknown`：观测太少、压测机来晚了、请求在等空闲的 stream、尾部是没有
  应答的请求。原因在报告和 JSON 中。
- JSON 中的 `thresholds` 字段：每个限值一个对象，带结论、原因和值。

所有键、结论和原因见[参考](../../en/reference.md#pass-limits)（英文）；包含全部键的示例是
[`examples/pass.yaml`](../../../examples/pass.yaml)。

## 常见错误

- **把没有 `pass` 的 `0` 当作“服务健康”。** `0` 只表示“计划执行完毕”。
- **延迟限值没有 `errors`。** 配置错误。
- **`errors: 100%` 与延迟限值同时出现。** 不检查失败，延迟限值没有用。
- **`errors` 没有 `%`。** 配置错误。
- **空的 `pass: {}`。** 同样是配置错误。
- **遇到退出码 `2` 就放宽限值。** 问题不在限值而在环境，见[无效运行](invalid.md)。

## 接下来

- [报告，限值](../../en/report.md#pass-limits-a-run-as-a-check)（英文）——完整解析。
- [CI](ci.md)——构建中的退出码和 JSON。
- [断点搜索](search.md)——限值 `breakpoint.pass.held_rps`。
