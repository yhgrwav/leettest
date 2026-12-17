# 什么是调用串联，为什么重要？

[← 返回文档](README.md)

> 译自 [docs/ru/chaining.md](../ru/chaining.md)，对应 46c2f53，2026-11-17。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../en/chaining.md)。

自 v0.9 起可用：`scenario`、`steps` 和 `extract`，见[参考手册](reference.md#场景调用之后的步骤)。

很多方法无法用静态数据调用。例如 `Transfer` 需要 `from` 和 `to`，而它们只能从 `CreateWallet` 的响应中获得。

数据常常可以提前准备，为此有[数据集](reference.md#每次调用不同的请求dataset)。但并非总能如此：一次性令牌、会话、针对创建过程本身的负载。而在同样两个钱包之间转账一千次，压的是数据库中的一行及其锁，不是转账。

可以写脚本，先创建钱包再立刻转账。但这样测到的是“创建加转账”的整体，每一步的贡献看不出来。

LeetTest 用场景解决这个问题。一个调用和它之后的步骤构成一次迭代，步骤按顺序进行，每个步骤在报告中各占一行。调用或步骤从应答中取出字段（`extract`），下一个步骤以 `{{extract.<name>}}` 写进自己的请求。这些值只在一次迭代内有效，每次迭代有自己的钱包。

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

字段路径会在启动时依据 schema（reflection、`app.proto` 或 `app.protoset`）检查。缺少字段，会在运行前报错。同时检查值是否适合下一步的字段：`int64` 到 `int32` 过不了，不会有任何值被悄悄截断。

应答中没有所需的值时，LeetTest 不会发出空值。这样的应答算 `bad response`：迭代结束，后面的步骤不执行，状态码仍是服务发来的 `OK`。如果某个方法的每次调用都这样应答，运行无效。

值不会在迭代之间传递，也不会累积。需要共用的数据时，用数据集。

字段类型和替换规则见[参考手册](reference.md#extract较早应答中的值)。测试台上的示例是
[`examples/ru/scenario-extract.yaml`](../../examples/ru/scenario-extract.yaml)（注释为俄文；英文版是
[`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml)）。
