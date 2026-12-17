# 从 `.proto` 获取 schema

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/proto.md](../../ru/guide/proto.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/proto.md)。

默认 LeetTest 通过 gRPC server reflection 从服务获取 schema。如果 reflection 关闭，带 `data` 的方法无法
启动。这时可以用文件提供 schema：`app.proto`（`.proto` 文件）或 `app.protoset`（用 `protoc` 生成的描述符集）。

## 最小配置

使用 `.proto` 文件（路径相对于配置所在目录，换成你自己的）：

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  proto:
    files:
      - proto/wallet/v1/wallet.proto
    import_paths:
      - proto

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

```sh
leettest -c leettest.yaml
```

每个文件都必须位于某个 `import_paths` 之内，导入也在那里查找。默认是配置所在目录。`google/protobuf/…` 不需要
路径。方法和请求体在启动前检查，和用 reflection 时一样。

用 `protoc` 生成描述符集：

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

使用它的配置：

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  protoset: wallet.protoset

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

`app.proto` 和 `app.protoset` 同时使用——配置错误。

## 报告里会出现什么

- JSON 中 `methods_source` 指出方法来自哪里：`reflection`、`proto` 或 `protoset`。
- 没有 reflection 也没有 schema 时，不带 `data` 的方法照样能用：会发送空消息。没法检查它，所以 stderr 会有
  一条警告，报告里也会有一行。

## 常见错误

- **reflection 关闭、有 `data`、没有文件 schema。** 启动前报错。提供 `app.proto` 或 `app.protoset`，
  或者去掉 `data`。
- **`.proto` 文件在 `import_paths` 之外。** 配置错误。
- **路径从当前目录算。** 路径相对于配置所在目录。
- **生成描述符集时没加 `--include_imports`。** 没有导入的描述符集没法用，该标志是必需的。

## 接下来

- [连接](connection.md#方法的-schemareflection-还是-proto)——reflection 和文件 schema。
- 在没有 reflection 的测试服务上的示例：
  [`examples/proto.yaml`](../../../examples/proto.yaml)、
  [`examples/protoset.yaml`](../../../examples/protoset.yaml)。
- [参考](../../en/reference.md#config)（英文）——键 `app.proto` 和 `app.protoset`。
