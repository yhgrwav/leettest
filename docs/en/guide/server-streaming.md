# Server-streaming RPCs (not released)

[English](../../en/guide/server-streaming.md) · [Русский](../../ru/guide/server-streaming.md) · [Deutsch](../../de/guide/server-streaming.md) · [简体中文](../../zh-CN/guide/server-streaming.md)

Each RPC starts once and occupies one in-flight slot while active. RPS is the rate of starting RPCs, not the rate of receiving messages. Use a standalone server-streaming method and a positive lifetime limit shorter than the RPC timeout. Reflection, `.proto` files and descriptor sets can identify the method. The client-streaming and bidirectional forms are rejected.

From the source repository root, start the scripted local target in one terminal:

```sh
go run ./examples/serverstream
```

In another terminal, at the same repository root:

```sh
go run ./cmd/leettest -c examples/server-stream.yaml
```

The local target sends two health updates, then ends normally. Read the first-message, stream-duration and message-gap observations in the report. The timing is illustrative and depends on the client and the machine; it is not a performance result. Stop the target with Ctrl+C (it also exits after one minute).

A local message-count or time limit stops a stream, but is not a successful server response and not a server error. An RPC deadline is an error. An unfinished stream at the end of draining is counted separately and excluded from full-duration observations. A silence longer than the optional threshold marks the stream as stalled; it does not stop it. An empty stream ending normally with OK is valid: no first-message observation is invented. The limit on reply size applies to each message, not to the total of all messages.

- [Server-streaming RPCs — Reference](../reference.md)
