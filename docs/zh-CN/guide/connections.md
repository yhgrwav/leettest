# 多条连接

[← 返回文档](../README.md)

> 已与俄文原文 [docs/ru/guide/connections.md](../../ru/guide/connections.md) 核对（提交 `5ed9a12`）。

默认 LeetTest 打开一条连接，它落在一个服务器上。在 L4 负载均衡器（Kubernetes ClusterIP、NLB）后面，或
DNS 返回多个地址时，只有这个服务器承受负载，“扛不住 X”说的是它，而不是整个服务。`app.connections` 会
打开多条连接。

## 最小配置

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  connections: 4

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
```

```sh
leettest -c leettest.yaml
```

`connections` 取 1 到 256，默认 1。请求轮流走各条连接。当使用两条或更多连接、目标是没有 scheme 的 `host:port` 主机名时，LeetTest 在启动前解析名称并按地址轮流分配连接。例如，三条连接对应两个地址时，分别分得两条和一条。地址默认固定；设置 `app.dns_refresh_interval` 可在运行期间更新。只有一条连接时，名称由 grpc-go 解析。

L7 负载均衡器（Envoy、gRPC ingress）不需要这个：它分发的是请求，不是连接。

## 报告里会出现什么

- `Connections:` 块——每条连接一行：地址、请求数、失败占比和 p99。落后的服务器一眼就能看到，不会被平均掉。
- 连接重建了多少次，以及服务允许一条连接上有多少并发请求。
- JSON 中——`connections.per_connection` 和 `connections.resolved`。

如果请求在连接里等待空闲的 stream，报告会把它列为延迟尾部的原因。这时“上限 × 连接数”以上的容量没有测到。
详见[报告](../report.md#如何阅读报告)。

## 常见错误

- **L4 负载均衡器后只有一条连接。** 报告说的是一个服务器，结论却下给了整个服务。设置 `app.connections`。
- **用 `localhost` 而不是 IP。** 名称可能解析为 `::1`，而服务器只监听 `127.0.0.1`。运行不会开始，错误
  信息会给出地址。请指定 IP。
- **连接数多于 DNS 地址数。** 有的地址会分到多条连接，`Connections:` 块里能看到。

## 接下来

- [连接](connection.md)——地址、TLS、请求头和令牌。
- [参考，访问服务](../reference.md#访问服务)——连接及其空闲。
- [报告](../report.md#如何阅读报告)——如何阅读 `Connections:` 块。
