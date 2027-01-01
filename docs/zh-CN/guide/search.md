# 断点搜索

[← 返回文档](../README.md)

> 译自 [docs/en/guide/search.md](../../en/guide/search.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

如何找到服务开始扛不住的负载。`load.breakpoint` 段分台阶提高速率，并告诉你服务撑住了哪一级、在哪一级
崩溃。配置中只有一个调用，不带 `rps`、`duration` 和 `load.warmup`。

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

启动前 stderr 会显示 `breakpoint: up to N steps, at most T`——共多少级，最坏要多久。结束时会有一份带结果
的报告。

失败超过 `errors_limit`（默认 1%）或 p99 超过限值时，该级判为崩溃。不设 `p99_limit` 时，限值是已撑住各级
中最好 p99 的 3 倍。崩溃的级会在停顿后重复：服务必须回到原来的 p99。只有压测机发出了至少 99.9% 的计划
请求，这一级才算撑住。否则碰到上限的是压测机，而不是服务。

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
- **第一级测到的请求少于 100。** 启动前报错：其余各级都以第一级的 p99 为参照。提高 `from` 或 `hold`，
  或降低 `settle`；错误信息会建议数字。
- **`settle` 不小于 `hold` 的一半。** 启动前的配置错误。
- **只有客户端错误超过了上限。** 请求错误不代表服务崩溃：搜索以 `run_limit` 停止，撑住的速率保留在报告中。
- **L4 负载均衡器后只有一条连接。** 一条连接只压一个服务器，需要[多条连接](connections.md)。搜索不会重连：
  服务断开连接，该级就判为崩溃。

## p99 何时开始比负载增长得更快

文本报告还会显示 p99 首次连续两次增长快于负载的区间，以及确认该增长的阶段。这是客户端观测，而不是对服务器的诊断。无效或中断的搜索、缺失或不确定的测量、单次突增均不能证明该区间。搜索结果和退出码保持不变。

规则要求连续四个原始阶段，每个至少有 10000 次成功观测（按排名计算，最高百分位中有 100 次）。升压、settle、重复验证和恢复探测不计入。比较包含时钟不确定性的完整 p99 桶边界，并在实际负载增长上留出 10% 的余量。这是一条探索性规则，不保证统计显著性。hold 为 30 秒、settle 为 5 秒时，只有当测试目标可以安全承受时才从每秒 400 个请求开始。场景测量完整迭代，速率单位为迭代/秒。非整数速率以精确分数显示。

要做受控的四阶段测试，请替换 breakpoint 配置块：

```yaml
  breakpoint:
    from: 500
    to: 800
    step: 100
    settle: 5s
    hold: 30s
    p99_limit: 300ms
```

```sh
leettest -c leettest.yaml
```

即使采用此配置，区间也可能无法确定；只有测量符合规则时才会给出结果。

## 接下来

- [报告，断点搜索](../../en/report.md#breaking-point-search)（英文）——完整解析。
- [比较运行](compare.md)——改动前后的两次搜索。
- 示例：[`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml)（台阶 × `factor`）、
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml)（台阶 + `step`）。
- [参考](../../en/reference.md)（英文）——每个字段和标志。
