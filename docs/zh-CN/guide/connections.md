# 多条连接

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/connections.md](../../ru/guide/connections.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/connections.md)。

默认 LeetTest 打开一条连接，并落在一个服务器上。在 L4 负载均衡器（Kubernetes ClusterIP、NLB）后面，
或 DNS 返回多个地址时，只有这个服务器承受负载，“扛不住 X”说的是它，而不是整个服务。
`app.connections` 会打开多条连接。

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

`connections` 为 1 到 256，默认 1。请求轮流走各条连接。DNS 中的名称只在启动前解析一次，连接按轮流
方式分配到各个地址：三条连接对两个地址——两条和一条。

L7 负载均衡器（Envoy、gRPC ingress）不需要这个：它分发的是请求，而不是连接。

## 报告里会出现什么

- `Connections:` 块——每条连接一行：地址、请求数、失败占比和 p99。落后的服务器一眼可见，不会被
  平均值掩盖。
- 连接重建了多少次，以及服务允许一条连接上有多少并发请求。
- JSON 中——`connections.per_connection` 和 `connections.resolved`。

如果请求在连接里等待空闲的 stream，报告会把它指为延迟尾部的原因。这时服务在“上限 × 连接数”之上的
容量没有被测到。详见[报告](../../en/report.md#reading-the-report)（英文）。

## 常见错误

- **L4 负载均衡器后只有一条连接。** 报告说的是一个服务器，结论却下给了整个服务。设置 `app.connections`。
- **用 `localhost` 而不是 IP。** 名称可能解析为 `::1`，而服务器只监听 `127.0.0.1`。运行无法启动，
  错误信息会给出地址。请指定 IP。
- **连接数多于 DNS 中的地址数。** 一个地址上会有多条连接，这在 `Connections:` 块中可见。

## 接下来

- [连接](connection.md)——地址、TLS、请求头和令牌。
- [参考，访问服务](../../en/reference.md#access-to-the-service)（英文）——连接及其空闲。
- [报告](../../en/report.md#reading-the-report)（英文）——如何阅读 `Connections:` 块。
