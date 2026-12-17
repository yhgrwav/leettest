# 比较运行

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/compare.md](../../ru/guide/compare.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/compare.md)。

如何看出改动服务之后有什么变化。记录改动前后的两份报告：两次运行或两次[断点搜索](search.md)。`leettest compare` 显示差异，给出限值时还会作出结论。比较不需要配置，它读取两份 JSON 报告。

## 最小命令

改动前和改动后的运行，报告写入文件：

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

每个共同的方法一行：“之前”和“之后”的 p99 与失败占比、增长和结论。示例来自[报告](../../en/report.md#compare-two-runs)（英文），在测试服务上：

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

p99 上升了 47.3%，限值 20%，所以退出码是 `4`。限值：

- `-max-p99-rise`——方法 p99 相对“之前”p99 的增长百分比；
- `-max-errors-rise`——失败请求占比的增长（以百分点计）；
- `-max-capacity-drop`——用于两次搜索：容量（`held_rps`）相对“之前”容量的下降百分比。

没有限值时差异会打印，但没有结论。

## 输出里有什么

- 每项检查一个结论：`pass`、`fail` 或 `unknown`。`unknown` 表示数字不可信：报告不可比较、运行无效或未完成、测量太少、p99 撞上了超时。
- 服务、方法、LeetTest 版本、运行护照（标签除外）和数据集都一致时，报告才可比较。否则 `differs:` 行会指出哪里不同。
- 搜索的容量可能是界限：搜索结束时没有崩溃是 `>= N rps`，第一级就崩溃是 `below N rps`。只有这个界限足以判定时，限值才会被判定。
- 供脚本使用：`-output json` 打印一个带 `verdict` 和 `checks` 的对象。其中没有增长百分比，由脚本根据数值计算。
- 退出码：`0`——在限值内或没有限值，`1`——报告无法读取，`2`——报告不可比较或限值无法判定，`4`——超过限值。

## 常见错误

- **搜索报告对运行报告。** 退出码 `1`：只能比较同类报告。
- **两次运行之间配置变了。** 配置哈希计入运行护照，任何改动，哪怕在注释里，都会得到 `unknown`。
- **没有限值。** 差异打印出来了，但退出码 `0` 什么都不表示。
- **p99 撞上了超时。** 它只是下界，无法据此计算增长：`unknown`。

## 接下来

- [报告：比较两次运行](../../en/report.md#compare-two-runs)（英文）和
  [两次搜索](../../en/report.md#compare-two-searches)（英文）——测试服务上的完整示例。
- [参考，对比 JSON](../../en/reference.md#compare-json)（英文）——每个字段。
- [断点搜索](search.md)——如何得到服务的容量。
