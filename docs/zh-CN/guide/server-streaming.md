# 服务端流式 RPC (未发布)

[English](../../en/guide/server-streaming.md) · [Русский](../../ru/guide/server-streaming.md) · [Deutsch](../../de/guide/server-streaming.md) · [简体中文](../../zh-CN/guide/server-streaming.md)

每个 RPC 只启动一次，且在活动期间占用一个并发槽。RPS 表示每秒启动的 RPC 数，而不是每秒收到的消息数。请单独配置服务端流式方法，设置大于零且小于 RPC 超时的时长上限。通过反射、`.proto` 文件或描述符集合识别方法。客户端流式 RPC 和双向流式 RPC 会被拒绝。

在源代码仓库根目录的一个终端中启动本地测试目标：

```sh
go run ./examples/serverstream
```

在同一目录下的另一个终端中执行：

```sh
go run ./cmd/leettest -c examples/server-stream.yaml
```

本地目标发送两条健康状态消息后正常结束。报告分别显示首条消息耗时、流的完整时长和消息间隔。具体时间取决于机器和客户端；这是演示而不是性能测量结果。按 Ctrl+C 停止目标（也会在一分钟后自动退出）。

因客户端的消息数量或时长上限而结束的流既不是服务端成功，也不是服务端错误。RPC 超时算错误。排空阶段结束时仍未完成的流单独计数，不进入完整时长的观测。超过可选静默阈值仅标记停滞，不会停止流。零条消息且以 OK 正常结束的流是有效的，不会虚构首条消息的观测值。响应大小限制适用于单条消息，而非所有消息之和。

- [服务端流式 RPC — 参考手册](../reference.md)
