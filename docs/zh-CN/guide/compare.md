# 比较运行

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/compare.md](../../ru/guide/compare.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/compare.md)。

改动服务之后有什么变化：两份同类的报告——两次运行或两次[断点搜索](search.md)，分别在改动前后记录。
`leettest compare` 打印发生了什么变化，并在给出限值标志时据此判定。比较没有自己的配置：它读取两份
JSON 报告。

## 最小命令

改动前和改动后的运行——把报告写入文件：

```sh
leettest -c leettest.yaml -json-file before.json
```

```sh
leettest -c leettest.yaml -json-file after.json
```

stdout 中是普通报告，文件中是同一份报告的 JSON。比较：

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

它为每个共同的方法打印一行：“之前”和“之后”的 p99 与失败占比、增长和结论。来自
[报告](../../en/report.md#compare-two-runs)（英文）的示例，在测试服务上；你的数字会不同：

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

p99 上升了 47.3%，限值 20%——退出码 `4`。限值标志：

- `-max-p99-rise`——方法 p99 相对“之前”p99 的增长百分比；
- `-max-errors-rise`——失败请求占比的增长（以百分点计）；
- `-max-capacity-drop`——用于两次搜索：容量（`held_rps`）相对“之前”容量的下降百分比。

没有限值时该行会打印，但不判定。

## 报告里会出现什么

- 每项检查一个结论：`pass`、`fail` 或 `unknown`。`unknown`——数字不可信：报告不可比较、运行无效或
  未完成、测量太少、p99 撞上了超时。
- 两份报告只有在服务、方法、LeetTest 版本、运行护照（标签除外）和数据集都一致时才可比较；否则
  `differs:` 行会指出字段。
- 搜索的容量可能是界限：搜索在崩溃之前结束——`>= N rps`，在第一级就崩溃——`below N rps`。只有当界限
  能够决定时，限值才会被判定。
- 供脚本使用：`-output json` 打印一个带 `verdict` 和 `checks` 的对象；其中没有增长百分比，脚本自己
  根据数值计算。
- 退出码：`0`——在限值内或没有限值，`1`——报告无法读取，`2`——报告不可比较或限值无法判定，`4`——
  超过限值。

## 常见错误

- **一条命令里同时给搜索报告和运行报告。** 退出码 `1`：比较的是两份同类报告。
- **两次运行之间配置变了。** 配置文件的哈希计入运行护照；任何改动，哪怕是注释，都会改变它，结论就是
  `unknown`。
- **没有限值标志。** 比较打印出来了，但不判定：退出码 `0` 什么都不表示。
- **p99 撞上了超时。** 打印的值是下界；无法据此判定增长，结论是 `unknown`。

## 接下来

- [报告：比较两次运行](../../en/report.md#compare-two-runs)（英文）和
  [两次搜索](../../en/report.md#compare-two-searches)（英文）——测试服务上的完整示例。
- [参考，对比 JSON](../../en/reference.md#compare-json)（英文）——每个字段。
- [断点搜索](search.md)——如何得到服务的容量。
