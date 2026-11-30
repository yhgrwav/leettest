# 从 `.proto` 获取 schema

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/proto.md](../../ru/guide/proto.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/proto.md)。

默认情况下 LeetTest 通过 gRPC server reflection 从服务获取方法和消息的 schema（服务自己提供方法和
消息的列表）。如果 reflection 被关闭，带 `data` 请求体的方法无法启动：错误信息会直接说明这一点。以文件
提供 schema——两个键：`app.proto`（`.proto` 文件）和 `app.protoset`（用 `protoc` 生成的、把方法描述
集于一个文件的描述符集）。

## 最小配置

`.proto` 文件；路径从配置文件所在目录算起，这里只是示例——请换成你自己的：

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

每个文件都必须位于某个 `import_paths` 之内；它的导入也在那里查找。未指定——配置文件所在目录。标准类型
（`google/protobuf/…`）不需要路径。方法和请求体在启动前按文件中的 schema 检查，与 reflection 时一样。

用 `protoc` 生成描述符集来代替文件（路径只是示例，请换成你自己的文件）：

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

`wallet.protoset` 文件是包含全部导入的方法描述集。使用它的配置：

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
- 没有 reflection 也没有文件 schema 时，不带 `data` 的方法可以工作：会发送空消息。没有办法检查它，
  并会就此打印一条警告——运行前在 stderr，以及报告中的一行。

## 常见错误

- **reflection 关闭、有 `data`、没有文件 schema。** 启动前报错。提供 `app.proto` 或 `app.protoset`，
  或者去掉 `data`。
- **`.proto` 文件在 `import_paths` 之外。** 配置错误：每个文件都必须位于某个路径之内。
- **路径从当前目录算起。** 它们是从配置文件所在目录算起的。
- **生成描述符集时没加 `--include_imports`。** 描述符集必须包含文件的导入；该标志是必需的。

## 接下来

- [连接](connection.md#方法的-schemareflection-还是-proto)——reflection 和文件 schema。
- 在没有 reflection 的测试服务上的示例：
  [`examples/proto.yaml`](../../../examples/proto.yaml)、
  [`examples/protoset.yaml`](../../../examples/protoset.yaml)。
- [参考](../../en/reference.md#config)（英文）——键 `app.proto` 和 `app.protoset`。
