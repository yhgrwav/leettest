# Several connections

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/connections.md](../../ru/guide/connections.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

By default LeetTest opens one connection, and it lands on one server. Behind an L4 balancer
(Kubernetes ClusterIP, NLB) or when DNS returns several addresses only that server is loaded, and
"does not hold X" is about it, not the whole service. `app.connections` opens several connections.

## Minimal config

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

`connections` is 1 to 256, 1 by default. Requests go over the connections in turn. A DNS name is
resolved once before the start, and connections are spread over the addresses in turn: three
connections over two addresses give two and one.

An L7 balancer (Envoy, a gRPC ingress) does not need this: it spreads requests, not connections.

## What will appear in the report

- A `Connections:` block — a row per connection: address, requests, failure share and p99. A lagging
  server stands out instead of disappearing in the average.
- How many times the connection was re-established and how many concurrent requests the service
  allows on one connection.
- In the JSON — `connections.per_connection` and `connections.resolved`.

If requests waited for a free stream in a connection, the report names this as the cause of the
latency tail. Capacity above "limit × connections" is then not measured. More in the
[report](../report.md#reading-the-report).

## Common mistakes

- **One connection behind an L4 balancer.** The report is about one server, but the conclusion is
  drawn about the whole service. Set `app.connections`.
- **`localhost` instead of an IP.** The name may resolve to `::1` while the server listens only on
  `127.0.0.1`. The run does not start, and the error names the address. Give the IP.
- **More connections than DNS addresses.** Some addresses get several connections; the
  `Connections:` block shows it.

## Next

- [Connection](connection.md) — the address, TLS, headers and tokens.
- [Reference, access to the service](../reference.md#access-to-the-service) — connections and their
  idle.
- [Report](../report.md#reading-the-report) — how to read the `Connections:` block.
