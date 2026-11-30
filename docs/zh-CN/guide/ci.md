# CI：退出码和 JSON

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/ci.md](../../ru/guide/ci.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/ci.md)。

在 CI 中，退出码是构建的结论，JSON 是供脚本使用的报告。有 `pass` 限值时，运行到结束只有在每个限值都
达标时才返回 `0`。现成的 GitHub Actions workflow——[CI 中的 LeetTest](../ci.md)；这里——它所依据的
退出码和 JSON。

## 最小配置

限值让退出码成为结论——[限值](thresholds.md)：

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 100
      duration: 10s
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c leettest.yaml -json-file report.json
```

stdout 中是文本报告，`report.json` 中是同一份报告的 JSON。文件在开始前创建，且不会覆盖：如果它已存在
或目录不存在，退出码为 `1`，且不会向服务发出任何请求。

## 退出码

| 代码 | 发生了什么 |
|---|---|
| `0` | 计划执行完毕，报告完整；有 `pass` 时所有限值都达标 |
| `1` | 没有得到报告：运行没有发生（命令行参数、配置、连接），或没有写入文件；原因见 stderr |
| `2` | 运行无效，或某个 `pass` 限值无法判定；数字与负载无关 |
| `3` | 运行在计划结束前停止；报告只涵盖已完成的部分 |
| `4` | 已结束的运行没达到某个 `pass` 限值；哪个——见 JSON 中的 `thresholds` |
| `130` | Ctrl+C 后中止，没有报告 |
| `143` | SIGTERM 后中止，没有报告 |

退出码有优先级：无效运行（`2`）高于未完成运行（`3`）。限值不会把无效或被停止的运行变成 `4`。退出码在
1.x 版本内不会改变——[不会改变的内容](../stability.md#退出码)。

## JSON 里会出现什么

- `-output json` 向 stdout 打印恰好一个 JSON 对象和一个换行；其他内容都输出到 stderr，因此 stdout
  可以直接交给 `jq`。对象为退出码 `0`、`2`、`3`、`4` 打印；`1`、`130` 和 `143` 时 stdout 为空。唯一的
  例外：报告无法写入 `-json-file`——退出码 `1`，而运行的对象仍留在 stdout。
- `outcome`——`complete`、`invalid` 或 `incomplete`——与退出码 `0`、`2`、`3` 一致；退出码 `4` 是
  `complete`，未达标的限值在 `thresholds` 中给出。
- 结构按 `schema_version` 字段版本化，目前为 `1`。新增字段不改变版本；重命名、删除或改变类型会提高它。
  使用方必须跳过未知字段，并且遇到新的枚举值时不出错。
- 单位写在字段名里：`_us`——整数微秒，`_s`——整数秒。运行未产生的值是 `null`，不是 `0`。
- 文本报告只以 ASCII 打印，它不是契约：请解析 JSON，而不是屏幕。

每个字段见[参考](../../en/reference.md#json-fields)（英文）；契约规则见
[报告](../../en/report.md#json-for-scripts-and-ci)（英文）。

## 常见错误

- **把没有 `pass` 的 `0` 当作“服务健康”。** 它对此什么都没说：本来就没有限值。
- **`report.json` 是上次运行留下的。** 文件不会覆盖：启动前退出码 `1`。每次运行都需要一个干净的目录。
- **`jq` 在没有 `-output json` 时读 stdout。** 默认 stdout 是文本；供脚本使用请设置 `-output json`，
  或读取 `-json-file` 文件。
- **把退出码 `2` 算作通过。** 这种报告中的数字与目标所受的负载无关；请修环境——[无效运行](invalid.md)。
- **用正则解析报告文本。** 文本会随意变化；契约是 JSON 和退出码。

## 接下来

- [CI 中的 LeetTest](../ci.md)——完整的 GitHub Actions workflow，每个 PR 都会检查。
- [报告，退出码](../../en/report.md#exit-codes)（英文）和
  [JSON](../../en/report.md#json-for-scripts-and-ci)（英文）。
- [限值](thresholds.md)——`pass` 限值。
