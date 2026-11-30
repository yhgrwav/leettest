# 请求中的数据

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/data.md](../../ru/guide/data.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/data.md)。

同一方法的所有请求都带着同一个 `data` 请求体。对于带幂等键的写入，这意味着只有第一个请求会创建记录，
其余走重试路径：被测量的就是这条路径。要每次发不同的请求，有两个键：`dataset`——装着请求体的文件，
以及 `templates: true`——在 `data` 中做 `{{uuid}}` 和 `{{seq}}` 替换。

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

第一个请求带第一行发出，第二个带第二行，最后一行之后——又回到第一行。文件路径从配置文件所在目录算起。
每一行在启动前都按该方法的消息检查；出错时给出行号，但不打印其内容。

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
```

LeetTest 通过 gRPC server reflection 从服务获取消息的 schema（服务自己提供方法和消息的列表）；
没有 reflection 时——[从 `.proto` 获取 schema](proto.md)。`data` 请求体是按消息形状书写的普通
YAML：enum 用名称，`bytes` 用 base64 字符串。值的规则见
[参考](../../en/reference.md#request-body)（英文）。

## 报告里会出现什么

- 带 `dataset` 的方法那一行下面——文件用了多少，例如：`data: 3 of 3 requests from wallets.jsonl,
  each used up to 5 times`。这是请求被交给发送器的次数，而不是服务看到了什么；数字取决于本次运行。
- `dataset_order: random` 会追加 `, random order, seed 42`；相同的 seed、文件和请求数给出相同的顺序。
  `dataset_reuse: false` 打印 `each at most once`：每条记录最多发出一次。
- 带模板的方法那一行下面：`data: templated, seq uuid (last seq 7, ramp and warm-up counted)`。
- JSON 中——`methods[].dataset` 和 `methods[].templates`。

## 常见错误

- **占位符没有加引号。** YAML 把 `{{` 读作映射的开始：解析错误。请写成 `"{{seq}}"`。
- **数字字段里用 `{{uuid}}`。** 数字只接受加引号的整数 `"{{seq}}"`；uuid 是配置错误。
- **`data` 和 `dataset` 同时使用。** 配置错误：请求体或文件，不能两者都要。
- **`dataset_reuse: false` 时运行比文件长。** 在发送之前被拒绝，并给出两个数字。
- **32 位字段里用 `{{seq}}`，而请求数超过它能容纳的。** 计划在第一个请求之前被拒绝；请把编号放进
  64 位数字或字符串。
- **带幂等键的写入用同一个请求体。** 测到的是重试路径，而不是创建记录：需要 `{{uuid}}` 或 `dataset`。

## 接下来

- [参考：请求体](../../en/reference.md#request-body)（英文）、
  [模板](../../en/reference.md#a-request-that-changes-templates)（英文）、
  [dataset](../../en/reference.md#a-different-request-each-call-a-dataset)（英文）——全部规则。
- [负载](load.md)——方法、速率、时长。
- 示例文件：[`examples/wallets.jsonl`](../../../examples/wallets.jsonl)。
