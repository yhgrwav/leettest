# 从 `.proto` 获取 schema

[← 返回文档](../README.md)

> 译自 [docs/en/guide/proto.md](../../en/guide/proto.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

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

## 查看 schema：`leettest inspect`（未发布）

`leettest inspect` 读取 schema，不生成配置，也不调用业务方法。只需选择一个来源：`-proto` 和 `-protoset`
从本地文件读取；`-target` 则通过 gRPC reflection 向服务器查询。

从文件列出方法（字典序，每个方法标注 RPC 类型）：

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto
```

```text
wallet.v1.WalletService/GetBalance wallet.v1.GetBalanceRequest -> wallet.v1.Balance unary
wallet.v1.WalletService/Transfer wallet.v1.TransferRequest -> wallet.v1.TransferReply unary
```

同样的列表也可以来自描述符集合，或通过 reflection 来自运行中的服务：

```sh
leettest inspect -protoset wallet.protoset
leettest inspect -target localhost:50051
```

如果服务要求身份验证，请使用自己的可信配置。以下命令使用 `examples/tour-tls.yaml` 中的本地双向 TLS 测试服务：

```sh
leettest inspect -c examples/tour-tls.yaml
```

命令使用配置中的目标地址、TLS 设置和请求头，通过 reflection 列出方法；不会产生负载，也不会调用应用方法。若设置 `tls: false`，请求头会以明文传输。

单个方法及其签名和类型定义（字段按编号，map 为 `map<键, 值>`，enum 按声明顺序；每个类型只出现一次，
循环以引用表示，`google.protobuf.Any` 不展开）：

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto \
  -method wallet.v1.WalletService/GetBalance
```

退出码：`0` — 结果完整，`1` — 出错，stdout 为空，诊断在 stderr。详见
[参考手册](../reference.md#查看-schema-leettest-inspect未发布)。

## 接下来

- [连接](connection.md#方法的-schemareflection-还是-proto)——reflection 和文件 schema。
- 在没有 reflection 的测试服务上的示例：
  [`examples/proto.yaml`](../../../examples/proto.yaml)、
  [`examples/protoset.yaml`](../../../examples/protoset.yaml)。
- [参考](../../en/reference.md#config)（英文）——键 `app.proto` 和 `app.protoset`。
