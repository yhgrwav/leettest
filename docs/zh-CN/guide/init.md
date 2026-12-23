# `leettest init` 向导

[← 返回文档](../README.md)

> 译自 [docs/en/guide/init.md](../../en/guide/init.md)，对应 cb6a78c，2026-12-20。如有出入，以英文版为准。

不想手写配置，就运行向导。它会问几个简短的问题，写出每一行都带注释的 `leettest.yaml`，检查它，
并提议立刻运行。

```sh
leettest init
```

问题依次是：服务地址、TLS、方法（列表通过 gRPC reflection 获取；如果 reflection 关闭或服务不可用，
向导会说明原因并请你手动输入名称）、目标（寻找崩溃点，或一次固定负载）、阈值（p99 和错误比例）以及搜索范围。

| 按键 | 作用 |
|---|---|
| Enter | 接受 `[方括号]` 里的默认值 |
| ↑/↓、数字 | 在列表中选择 |
| `?` | 用一句话说明该字段 |
| `q`（文本框中为 Esc） | 退出，不写入任何内容 |

已有的文件绝不会被覆盖：请删除它，或换一个路径，`leettest init -o my.yaml`。
没有终端时（脚本、管道），向导每行读取一个回答。

从向导启动的运行结束后，报告开头会有一句可以转给开发者的话：
“Your service held 487 rps and stopped coping at 610 rps.”报告本身不变。
之后再运行同样的测试：

```sh
leettest -c leettest.yaml
```
