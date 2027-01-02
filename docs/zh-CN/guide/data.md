# 请求中的数据

[← 返回文档](../README.md)

> 译自 [docs/en/guide/data.md](../../en/guide/data.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

默认同一方法的所有请求都用同一个 `data` 请求体。如果方法有幂等键，只有第一个请求会创建记录，你测到的是
重复请求。两个键能让请求各不相同：`dataset`，一个装请求体的文件；`templates: true`，`{{uuid}}` 和
`{{seq}}` 替换。

## 最小配置

配置文件旁的 `wallets.jsonl` 文件，每行一个 JSON：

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

各行按顺序使用，最后一行之后又从第一行开始。路径相对于配置所在目录。所有行都在启动前检查；出错时给出
行号，但不打印内容。

用模板代替文件——每个请求一个新的编号和新的 uuid：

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
        order_id: "{{seq}}"                # 数字：请求的编号，从 1 开始
        idempotency_key: "key-{{uuid}}"    # 字符串：每个请求一个新的 uuid
        amount: "{{int:1:500}}"            # 数字：随机，1 到 500
        comment: "{{str:12}} {{now}}"      # 字符串：12 个随机字符和时间
```

两个一起启动的生成器都会发出订单号 1、2、3。要把它们分开，给每个设置各自的偏移量：若第一个生成器使用的编号不超过一百万，可在第二份配置里写 `"{{seq+1000000}}"`。
更多占位符见[参考手册](../reference.md#会变化的请求模板)。

`data` 用普通 YAML 按消息形状书写：enum 用名称，`bytes` 用 base64 字符串。LeetTest 通过 reflection 从
服务获取 schema，没有 reflection 时[从 `.proto` 获取](proto.md)。全部规则见
[参考](../../en/reference.md#request-body)（英文）。

## 报告里会出现什么

- 带 `dataset` 的方法下面——文件用了多少，例如 `data: 3 of 3 requests from wallets.jsonl, each used up
  to 5 times`。这里数的是交给发送器的请求，而不是到达服务的请求。
- `dataset_order: random` 会追加 `, random order, seed 42`。相同的 seed、文件和请求数给出相同的顺序。
  `dataset_reuse: false` 打印 `each at most once`：每一行最多发出一次。
- 带模板的方法那一行下面：`data: templated, seq uuid (last seq 7, ramp and warm-up counted)`。
- JSON 中——`methods[].dataset` 和 `methods[].templates`。

## 常见错误

- **占位符没加引号。** YAML 会把 `{{` 当成映射的开始。请写成 `"{{seq}}"`。
- **数字字段里用 `{{uuid}}`。** UUID 应放在字符串字段中。整数字段可以使用 `"{{seq}}"` 或 `"{{int:1:500}}"` 等占位符，但取值范围不能超出字段容量。
- **`data` 和 `dataset` 同时使用。** 配置错误：请求体或文件，不能两者都要。
- **`dataset_reuse: false` 时行数不够这次运行。** 启动前报错，并给出两个数字。
- **32 位字段里用 `{{seq}}`，而请求数超过它能容纳的。** 启动前报错。请用 64 位字段或字符串。
- **有幂等键却只用一个请求体。** 测到的是重复请求，而不是创建记录。需要 `{{uuid}}` 或 `dataset`。

## 接下来

- [参考：请求体](../../en/reference.md#request-body)（英文）、
  [模板](../../en/reference.md#a-request-that-changes-templates)（英文）、
  [dataset](../../en/reference.md#a-different-request-each-call-a-dataset)（英文）——全部规则。
- [负载](load.md)——方法、速率、时长。
- 示例文件：[`examples/wallets.jsonl`](../../../examples/wallets.jsonl)。
