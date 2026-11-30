# 断点搜索

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/search.md](../../ru/guide/search.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/search.md)。

服务在多大负载下开始扛不住。`load.breakpoint` 段不用固定速率，而是分台阶提高负载，并指出服务撑住了
哪一级、在哪一级崩溃。配置中只能有一个调用，且不能有 `rps`、`duration` 和 `load.warmup`。

## 最小配置

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100         # 第一级，每秒请求数
    to: 2000          # 不会超过这个值
    factor: 1.25      # 下一级 = 上一级 × factor；或 step: 100 —— 每级多这么多
    settle: 5s        # 一级的开头部分，不计入判定；小于 hold 的一半
    hold: 30s         # 每级的时长
```

```sh
leettest -c leettest.yaml
```

第一级之前，stderr 会有一行 `breakpoint: up to N steps, at most T`：共有多少级，以及搜索最坏情况下
要多久。结束时——一份带搜索结果的报告。

一级在失败请求多于 `errors_limit`（默认 1%）或 p99 越过界线时判为崩溃。p99 是 100 个请求中 1 个
超过的延迟。不设 `p99_limit` 时，p99 超过已撑住各级最好 p99 的 3 倍即判该级崩溃。崩溃的级会在停顿后
重复：服务必须回到原来的 p99。一级只有在压测机发出了测量窗口内至少 99.9% 的计划请求时才算撑住：否则
这是本次运行的上限，而不是服务的上限。

## 报告里会出现什么

- 结果：撑住 X，在 Y 崩溃（`broke`）；在第一级就崩溃（`broke_at_first`——请从更低处开始）；一直撑到
  `to`（`held_all`）；压测机自己到了上限（`run_limit`——高于这个速率时服务的情况未知）。
- 第一级的 `ramp by second` 块：按秒给出计划速率、已发送请求和失败占比。
- JSON 中是另一种对象：`mode: "breakpoint"`，结果在 `breakpoint.outcome`，原因在 `breakpoint.why`，
  速率在 `breakpoint.held_rps` 和 `breakpoint.broke_rps`。每次运行连同其完整报告放在 `breakpoint.runs`。
- 退出码：`0` 表示发现（`broke`、`broke_at_first`、`held_all`、`run_limit`），`2` 表示无效运行，`3`
  表示停止，`4`——搜索撑住的低于 `breakpoint.pass.held_rps`。

所有键、结果和原因见[报告](../../en/report.md#breaking-point-search)（英文）和
[参考](../../en/reference.md#config)（英文）。搜索的限值——[限值](thresholds.md)。

## 常见错误

- **`breakpoint` 旁边有 `rps`、`duration` 或 `warmup`。** 配置错误：搜索自己设定速率。
- **第一级测到的请求少于 100。** 搜索在加压之前被拒绝：第一级的 p99 是后续各级的参照。提高 `from` 或
  `hold`，降低 `settle`；错误信息会给出数字。
- **`settle` 不小于 `hold` 的一半。** 启动前的配置错误。
- **只有客户端错误才超过上限。** 错误的请求或编码错误并不能证明服务崩溃：搜索以 `run_limit` 停止，
  撑住的速率保留在报告中。
- **L4 负载均衡器后只有一条连接。** 默认搜索走一条连接、给一个服务器施压；多条连接用 `app.connections`
  设置——[多条连接](connections.md)。搜索中不会重连：服务断开了连接——该级判为崩溃。

## 接下来

- [报告，断点搜索](../../en/report.md#breaking-point-search)（英文）——完整解析。
- [比较运行](compare.md)——改动前后的两次搜索。
- 示例：[`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml)（台阶 × `factor`）、
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml)（台阶 + `step`）。
- [参考](../../en/reference.md)（英文）——每个字段和标志。
