# 限值

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/thresholds.md)。

运行通过的标准，也包括用于 CI。没有 `pass` 限值时，运行到结束就返回 `0`，无论服务如何应答。在调用下
设置 `pass` 限值，运行自己就会给出结论：每个限值是否达标。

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

报告末尾会出现一个 `Thresholds:` 块——最差的结论和每个限值一行。对于健康的服务（来自
[报告](../../en/report.md#pass-limits-a-run-as-a-check)（英文）的示例）：

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

键有 `p50`、`p90`、`p95`、`p99`、`p999` 和 `errors`。延迟限值旁边必须有 `errors`：否则一个立即以失败
应答的服务也会通过延迟限值。`errors: 100%` 会关掉失败检查——这时延迟限值也就毫无价值。`p999` 需要
1000 个被测量的请求。延迟限值要短于调用的超时。断点搜索的限值是 `breakpoint.pass.held_rps`：搜索必须
撑住不低于这个速率。

## 报告里会出现什么

- 每个限值一个结论：`pass`、`fail` 或 `unknown`；打印最差的那个。
- 退出码：所有限值 `pass`——`0`；已结束的运行未达标——`4`；限值无法判定——`2`。未达标高于无法判定：
  `fail` 和 `unknown` 同时出现时退出码为 `4`。
- 当数字不可信或没有数字时，限值无法判定：观测太少、压测机来晚了、请求在等空闲的 stream、尾部是没有
  应答的请求。原因取自封闭列表，在报告和 JSON 中。
- JSON 中——`thresholds` 字段：每个限值一个对象，带结论、原因和测量值。

所有键、结论和原因见[参考](../../en/reference.md#pass-limits)（英文）；包含全部键的示例是
[`examples/pass.yaml`](../../../examples/pass.yaml)。

## 常见错误

- **把没有 `pass` 的 `0` 当作“服务健康”。** 退出码 `0` 表示“计划执行完毕”；健康要由限值来检查。
- **延迟限值没有 `errors`。** 启动前的配置错误。
- **延迟限值旁边有 `errors: 100%`。** 失败检查被关掉，延迟限值毫无价值。
- **`errors` 中的数字没有 `%`。** 不会猜测：配置错误。
- **空的 `pass: {}`。** 同样是启动前的错误，而不是没有检查的运行。
- **用放宽限值来处理退出码 `2`。** 这种报告中的数字与目标所受的负载无关；要修的是环境——
  [无效运行](invalid.md)。

## 接下来

- [报告，限值](../../en/report.md#pass-limits-a-run-as-a-check)（英文）——完整解析。
- [CI](ci.md)——构建中的退出码和 JSON。
- [断点搜索](search.md)——限值 `breakpoint.pass.held_rps`。
