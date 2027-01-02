# 连接

[← 返回文档](../README.md)

> 已与俄文原文 [docs/ru/guide/connection.md](../../ru/guide/connection.md) 核对（提交 `52d4efc`）。

服务地址、加密、带令牌的请求头和方法的 schema。这些都在启动前检查：检查失败时退出码为 1，不会发送压测请求；检查 schema 时仍可能通过 gRPC reflection 访问服务。

## 最小配置

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # 路径相对于配置文件
  cert: certs/client.pem
  key: certs/client.key
  server_name: payments.internal
  metadata:
    authorization: Bearer ${PAYMENTS_TOKEN}
    x-api-key: ${PAYMENTS_KEY}

load:
  calls:
    - method: payments.v1.PaymentService/GetPayment
      rps: 100
      duration: 1m
```

- `target`——服务的地址：`ip`（名称或 IP）和 `port`。
- `tls`——未指定：加密开启。`tls: false`——不加密连接。
- `ca`——PEM 文件，用其中的证书代替系统证书验证服务。
- `cert` 和 `key`——PEM 格式的客户端证书和密钥，用于 mTLS。只能一起使用。
- `server_name`——证书里没有 `target` 中的地址时，用来验证证书的名称。
- `metadata`——每个请求的请求头：`authorization`、`x-api-key` 等。

每个字段见[参考](../reference.md#配置)。

## 令牌和机密

`${NAME}` 会从环境变量中替换，也包括值的内部：`Bearer ${TOKEN}`。

```sh
# 事先设置 PAYMENTS_TOKEN 和 PAYMENTS_KEY，例如通过 CI 的机密存储。
leettest -c leettest.yaml
```

- 变量未设置或为空——启动前报错并给出变量名。否则会发出空的 `Bearer `，你会得到 100% 的失败。
- 替换只在 `metadata` 中生效。无需在 `leettest` 的命令行参数中写入令牌。不要在 `export` 命令中直接输入真实令牌，shell 可能会将命令写入历史记录。
- 常规报告不显示请求头的值。在 `-dry-run` 的 `metadata:` 行中，普通请求头按 YAML 原样显示：`${PAYMENTS_TOKEN}` 仍是引用，但直接写进配置的真实令牌会暴露。以 `-bin` 结尾的请求头会被遮盖。
- 要字面写出 `${`，把美元符号写两遍：`$${`。
- 请求头名称会转为小写。以下属于配置错误：带 `grpc-` 的键、形如 `:path` 的伪请求头、
  `content-type`、`te`、`connection`、`keep-alive`、`proxy-connection`、`transfer-encoding`、`upgrade`，
  以及超出可打印 ASCII 的值。
- 以 `-bin` 结尾的键取 Base64 值，目标收到字节，见
  [参考](../reference.md)。

## 需要知道的

- 服务证书验证无法关闭。`ca` 取代系统根证书，而不是追加。不支持用密码保护的密钥，请事先解密。
- 设置了请求头而服务在检查时回 `Unauthenticated`，运行不会开始（“target rejected credentials”）。
  `PermissionDenied` 不会中止运行：令牌被接受，但方法标为未检查。没设请求头时的 `Unauthenticated` 也不会中止，
  报告里会有说明“target requires credentials; app.metadata is not set”。
- 一条连接只落在一个服务器上。在 L4 负载均衡器后面需要[多条连接](connections.md)，详见
  [参考](../reference.md#访问服务)。

## 方法的 schema：reflection 还是 .proto

默认 LeetTest 通过 gRPC server reflection 从服务获取 schema（服务自己提供方法和消息），不需要 `.proto`。
如果 reflection 关闭，带 `data` 的方法无法启动。办法：

- 去掉 `data`：发送空消息，方法不检查，会有一条警告；
- 用文件提供 schema：`app.proto`（文件和 `import_paths`，即查找导入的位置）或
  `app.protoset`（用 `protoc --include_imports` 生成的描述符集）——
  [`examples/proto.yaml`](../../../examples/proto.yaml)、
  [`examples/protoset.yaml`](../../../examples/protoset.yaml)。

## 常见错误

- **TLS 已开启，而服务不加密**（或相反）：启动前报错。设置或去掉 `tls: false`。
- **服务的证书不包含该地址。** 错误信息会提示 `server_name`。
- **服务在握手后立即关闭了连接。** 它拒绝了客户端证书，检查 `cert` 和 `key`。
- **证书找不到、不是 PEM、与密钥不匹配或已过期。** 第一个请求之前报错。
- **地址是 `localhost`，而服务只监听 `127.0.0.1`。** 名称可能解析为 `::1`；请指定 IP。
- **令牌直接写在配置里。** 这样它会进入仓库。请写成 `${NAME}`。
