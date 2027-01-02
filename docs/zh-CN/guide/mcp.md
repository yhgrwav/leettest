# 用 `leettest mcp` 连接 AI 助手

[← 返回文档](../README.md)

> 译自 [docs/en/guide/mcp.md](../../en/guide/mcp.md)，对应 96cb2c8，2027-01-02。如有出入，以英文版为准。

*（尚未发布）*

`leettest mcp` 在本机提供 [Model Context Protocol](https://modelcontextprotocol.io)（MCP）服务。
Claude Code、Cursor、VS Code 等 AI 工具会自行启动这条命令，通过标准输入和标准输出与它通信。服务不监听网络端口，也不需要账号。

以 Claude Code 为例，在仓库的 `.mcp.json` 中加入以下配置：

```json
{ "mcpServers": { "leettest": { "command": "leettest", "args": ["mcp", "-root", "."] } } }
```

## 默认不向测试目标发送请求

| 工具 | 用途 |
| --- | --- |
| `check_config` | 检查配置是否有效，并列出测试目标、调用的方法和请求速率，不发送请求。 |
| `read_report` | 和 `leettest summary` 一样，汇总已保存的 JSON 报告，并列出方法名。 |
| `compare_reports` | 和 `leettest compare` 一样，比较两份报告：先传基准报告，再传新报告。 |

所有路径都必须位于 `-root` 指定的目录内，默认为当前目录。服务会先解析符号链接，再检查路径；如果实际路径指向目录外，就会被拒绝。
配置中 `ca`、`cert`、`key`、`protoset`、`proto` 和 `dataset` 引用的文件也受此限制。MCP 服务不接受 `metadata` 中的 `${file:...}`。

## 只有显式授权，才能运行压测

只有在 AI 工具的设置中同时指定以下三个选项，才会出现 `run_test` 工具。将上例中的 `args` 替换为：

```json
"args": ["mcp", "-root", ".", "-allow-target", "127.0.0.1:50051", "-max-rps", "100", "-max-duration", "60s"]
```

- `-allow-target host:port` 指定允许压测的目标。要允许多个目标，请重复使用该选项。
- `-max-rps` 限制配置中所有调用合计每秒可发出的请求数。场景中的每一步都按单独的请求计算。
- `-max-duration` 限制从开始到结束的总时长，包含逐步加压和预热阶段。

如果配置超出任一限制，整份配置都会被拒绝。`run_test` 没有可以放宽这些限制的参数。它也不接受 `app.mode: real`
（需要用户在终端确认）、`breakpoint`（搜索过程中会自动提高请求速率）、`export` 和 `app.histograms_file`。
同一时间只能运行一个测试。关闭标准输入后，服务会有序停止正在运行的测试。报告保存在 `-root` 目录下，文件名为 `leettest-mcp-<编号>.json`。

测量进程会自行核对它加载的配置内容、限制和路径。如果首次检查后配置被替换且内容发生变化，测试不会启动。`.proto` 的导入路径也必须位于 `-root` 内。
这里有一个限制：检查数据文件路径后，到实际读取文件前，服务无法防范符号链接被替换。

这些规则只约束 MCP 服务，不约束整台机器。如果 AI 助手有终端访问权限，它仍然可以直接运行 `leettest`。
