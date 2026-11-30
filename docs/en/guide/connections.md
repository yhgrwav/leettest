# Several connections

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/connections.md](../../ru/guide/connections.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

By default the load goes over one connection, and it lands on one server. Behind an L4 balancer
(Kubernetes ClusterIP, NLB — it distributes connections, not requests) and when DNS returns several
addresses, only that server is loaded. The conclusion "does not hold X" is about it, not about the
whole service, and the report will not show this. `app.connections` opens several connections.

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

`connections` is a whole number from 1 to 256, 1 by default. Requests go over the connections in
turn. A name that DNS resolves to several addresses is resolved once before the start, and
connection i goes to address i mod M: three connections over two addresses — two and one.

An L7 balancer that distributes individual requests (Envoy, a gRPC ingress) spreads even one
connection: several connections are not needed for it.

## What will appear in the report

- A `Connections:` block — a row per connection: the address, requests, the share of failures and
  p99. A lagging server is visible, not averaged with the rest.
- How many times the connection was re-established and how many concurrent requests the service
  allows on one connection.
- In the JSON — `connections.per_connection` and `connections.resolved`.

If requests waited for a free stream inside a connection, the service's capacity above "limit ×
connections" is not measured: the report names the stream wait as the cause of the latency tail.
Details are in the [report](../report.md#reading-the-report).

## Common mistakes

- **One connection behind an L4 balancer.** The report is about one server, but the conclusion is
  made about the whole service. Set `app.connections` to load several.
- **An address the service does not serve.** `localhost` may resolve to `::1`, while the server
  listens only on `127.0.0.1`: the start stops, the error names the address. Give the IP.
- **More connections than addresses in DNS.** Several connections land on one address; this is
  visible in the `Connections:` block.

## Next

- [Connection](connection.md) — the address, TLS, headers and tokens.
- [Reference, access to the service](../reference.md#access-to-the-service) — connections and their
  idle.
- [Report](../report.md#reading-the-report) — how to read the `Connections:` block.
