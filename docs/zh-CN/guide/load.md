# 负载

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/load.md](../../ru/guide/load.md)，对应 a5d9a47，2026-12-01。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/load.md)。

对哪些方法施压、速率多少、持续多久。速率以每秒请求数给出。请求按计划发出，不等待前面请求的响应，延迟
从该请求被计划的时刻开始计算。

## 最小配置

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  ramp: 30s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      timeout: 500ms
      data:
        wallet_id: "w-123"

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

```sh
leettest -c leettest.yaml
```

- `method`——完整名称：`包.服务/方法`。一个方法可以用不同速率出现多次。报告中第一个就是 `方法`，后续的
  为 `方法 (call 2)`、`方法 (call 3)`。
- `rps`——每秒请求数，整数。`10.5` 不会取整，而是报错。
- `duration`——对该方法施压多久：`30s`、`5m`、`1h`。
- `timeout`——等待响应多久。未指定——`2s`。零不会关闭超时，而是报错。
- `warmup`——预热：请求发给服务，但不计入统计，以免冷缓存破坏统计。预热包含在 `duration` 内，并且
  必须短于每个调用。报告里是一行 `warm-up N sent`。
- `ramp`——爬升：方法从零线性升到它的 `rps`，然后开始 `duration`。整个运行持续 `ramp` + `duration`。
  爬升不计入统计，`pass` 限值和失败占比不含它。示例——[`examples/ramp.yaml`](../../../examples/ramp.yaml)。
- `data`——请求体，用普通 YAML 按消息的形状书写。没有 `data` 就发送空消息。

同一方法的所有请求带相同的请求体。如果方法有幂等键，只有第一个请求会创建记录，你测到的是重试。要让
请求各不相同，可用 `dataset` 文件（每行一个 JSON）或带 `{{uuid}}` 和 `{{seq}}` 的 `templates: true`，
见[参考](../../en/reference.md#request-body)（英文）。

## 报告里会出现什么

- 每个方法一行：`sent`、`failed`、`sent/s` 和百分位数。其下的 `plan:` 是你设定的速率和时长。
- `sent/s`——已发送的请求数除以发送时间。如果服务在结尾卡住，这个数字不会下降。
- 如果发出的请求少于 `plan:`，`not sent` 一行会说明数量和原因。
- `over time` 块按时间窗口显示速率、失败占比、p50 和 p99。使用 `ramp` 时，最初几行就是爬升，那里
  `sent/s` 低是正常的。请找速率还没到达平台期，p99 或失败就先上升的窗口。
- 如果服务卡住，表格下的一行会指出从哪一秒起没有应答。

每一部分如何阅读——[如何阅读报告](../../en/report.md#reading-the-report)（英文）。

## 启动前

配置在第一个请求之前检查。未知字段、错误的值、服务没有的方法、请求体中的错误——退出码 1，不会向服务
发出任何请求。

还会检查未响应请求的上限（in-flight）。卡住的服务会积累 `rps × timeout` 个这样的请求，各方法之和
必须不超过 `-max-in-flight`（默认 5000）。超过时，错误信息会提示合适的超时和需要的上限。

## 常见错误

- **`warmup` 长于或等于 `duration`。** 该调用将没有任何被测量的请求：配置错误。
- **想要平滑增长，却直接设置了 `rps`。** 没有 `ramp` 时方法以满速启动。要找服务在哪里崩溃，有
  [断点搜索](../../en/report.md#breaking-point-search)（英文）。
- **超时对上限来说太大。** 启动前报错，见上文。
- **超时太短。** 慢的响应会被中断，看起来像服务的失败。它们的百分位数显示为 `>500ms`，即“不小于
  500 毫秒”。
- **所有请求都一样，而需要不同的请求。** 见上文关于 `dataset` 和 `templates` 的说明。
- **通过 ssh 在没有终端的情况下运行。** 加上 `-plain`：用每秒一行的进度代替实时画面。

## 接下来

- [连接](connection.md)——TLS、请求头、令牌。
- [参考](../../en/reference.md)（英文）——每个字段和标志。
