# 负载

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/load.md](../../ru/guide/load.md)，对应 a5d9a47，2026-12-01。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/load.md)。

对哪些方法施压、速率多少、持续多久。速率以每秒请求数给出。请求按计划发出，不等前面的响应；延迟从请求
被安排的时刻算起。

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

- `method`——完整名称：`包.服务/方法`。同一方法可以用不同速率列出多次。报告里第一个显示为`方法`，
  后面的为`方法 (call 2)`、`方法 (call 3)`。
- `rps`——每秒请求数，整数。`10.5` 不会被取整，而是报错。
- `duration`——对该方法施压多久：`30s`、`5m`、`1h`。
- `timeout`——等待响应多久。未指定——`2s`。零不会关闭超时，而是报错。
- `warmup`——预热：请求会到达服务，但不计入统计，免得冷缓存拉偏数字。预热包含在 `duration` 内，必须短于
  每个调用。报告里显示为 `warm-up N sent`。
- `ramp`——爬升：方法从零线性升到自己的 `rps`，然后开始 `duration`。整个运行时长为 `ramp` + `duration`。
  爬升不计入统计，`pass` 限值和失败占比都不含它。示例：[`examples/ramp.yaml`](../../../examples/ramp.yaml)。
- `data`——请求体，用普通 YAML 按消息的形状书写。没有 `data` 就发送空消息。

同一方法的所有请求都用同一个请求体。如果方法有幂等键，只有第一个请求会创建记录，你测到的是重复请求。要让
请求各不相同，可以用 `dataset` 文件（每行一个 JSON）或带 `{{uuid}}` 和 `{{seq}}` 的 `templates: true`，
见[参考](../../en/reference.md#request-body)（英文）。

## 报告里会出现什么

- 每个方法一行：`sent`、`failed`、`sent/s` 和百分位数。其下的 `plan:` 是你设定的速率和时长。
- `sent/s`——已发送请求数除以发送时间。服务在结尾卡住不会拉低它。
- 如果发出的请求少于 `plan:`，`not sent` 一行会说明少了多少、为什么。
- `over time` 块按时间窗口显示速率、失败占比、p50 和 p99。用了 `ramp` 时，前几行是爬升，`sent/s` 低是
  正常的。找速率还没到平台期、p99 或失败就开始上升的那个窗口。
- 服务卡住时，表格下的一行会指出从哪一秒起再没有响应。

每一部分如何阅读——[如何阅读报告](../../en/report.md#reading-the-report)（英文）。

## 启动前

配置在第一个请求之前检查。未知字段、错误的值、服务没有的方法、请求体错误——退出码 1，什么都不会发出。

还会检查未响应请求的上限（in-flight）。卡住的服务会积累 `rps × timeout` 个这样的请求，各方法之和要放得进
`-max-in-flight`（默认 5000）。放不下时，错误信息会建议一个合适的超时和所需的上限。

## 常见错误

- **`warmup` 长于或等于 `duration`。** 该调用将没有任何被测量的请求：配置错误。
- **想要逐步加压，却直接设了 `rps`。** 没有 `ramp` 时方法以满速启动。要找出服务在哪里崩溃，用
  [断点搜索](../../en/report.md#breaking-point-search)（英文）。
- **超时对上限来说太大。** 启动前报错，见上文。
- **超时太短。** 慢的响应会被中断，看起来像服务失败。它们的百分位数显示为 `>500ms`，即“至少 500 毫秒”。
- **所有请求都一样，而需要不同的请求。** 见上文的 `dataset` 和 `templates`。
- **通过 ssh 在没有终端的情况下运行。** 加上 `-plain`，用每秒一行进度代替实时画面。

## 接下来

- [连接](connection.md)——TLS、请求头、令牌。
- [参考](../../en/reference.md)（英文）——每个字段和标志。
