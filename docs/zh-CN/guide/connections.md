# 多条连接

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/connections.md](../../ru/guide/connections.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/connections.md)。

默认负载通过一条连接发出，并落在一个服务器上。在 L4 负载均衡器（Kubernetes ClusterIP、NLB——分发
连接，而不是请求）后面，以及 DNS 返回多个地址时，只有这个服务器承受负载。“扛不住 X”说的是它，而不是
整个服务，报告不会显示这一点。`app.connections` 会打开多条连接。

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

`connections` 是 1 到 256 的整数，默认 1。请求轮流走各条连接。DNS 解析为多个地址的名称只在启动前解析
一次，第 i 条连接连到第 i mod M 个地址：三条连接对两个地址——两条和一条。

按单个请求分发的 L7 负载均衡器（Envoy、gRPC ingress）即使只有一条连接也会分发：对它不需要多条连接。

## 报告里会出现什么

- `Connections:` 块——每条连接一行：地址、请求数、失败占比和 p99。落后的服务器一目了然，而不是被
  其余的平均掉。
- 连接重建了多少次，以及服务允许一条连接上有多少并发请求。
- JSON 中——`connections.per_connection` 和 `connections.resolved`。

如果请求在连接内部等待空闲的 stream，则服务在“上限 × 连接数”之上的容量没有被测到：报告会指出等待
stream 是延迟尾部的原因。详见[报告](../../en/report.md#reading-the-report)（英文）。

## 常见错误

- **L4 负载均衡器后只有一条连接。** 报告说的是一个服务器，结论却下给了整个服务。设置 `app.connections`
  来给多个服务器施压。
- **服务不监听的地址。** `localhost` 可能解析为 `::1`，而服务器只监听 `127.0.0.1`：启动会停止，错误
  信息给出地址。请指定 IP。
- **连接数多于 DNS 中的地址数。** 一个地址上会落多条连接；这在 `Connections:` 块中可见。

## 接下来

- [连接](connection.md)——地址、TLS、请求头和令牌。
- [参考，访问服务](../../en/reference.md#access-to-the-service)（英文）——连接及其空闲。
- [报告](../../en/report.md#reading-the-report)（英文）——如何阅读 `Connections:` 块。
