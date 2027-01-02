# Connection

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/connection.md](../../ru/guide/connection.md) at 52d4efc6519287d83b00cb4d6a4d8abe3b1b66b7, 2027-01-02.
> If they differ, the Russian one is right.

The service address, encryption, headers with a token and the methods' schema. All of it is checked
before the run starts. A failed check exits with code 1 before any load requests are sent.
The schema check can contact the service via gRPC reflection.

## Minimal config

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # paths are relative to the config file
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

- `target` — the service's address: `ip` (a name or an IP) and `port`.
- `tls` — not set: encryption is on. `tls: false` — a connection without encryption.
- `ca` — a PEM file with the certificates to verify the service against instead of the system ones.
- `cert` and `key` — the client certificate and key in PEM, for mTLS. Only together.
- `server_name` — the name to check the certificate against if it does not contain the address from
  `target`.
- `metadata` — headers of every request: `authorization`, `x-api-key` and others.

Every field is in the [reference](../reference.md#config).

## Tokens and secrets

`${NAME}` is substituted from an environment variable, inside a value too: `Bearer ${TOKEN}`.

```sh
# PAYMENTS_TOKEN and PAYMENTS_KEY are already set, for example by your CI secret store.
leettest -c leettest.yaml
```

- An unset or empty variable is an error before the start, naming it. Otherwise an empty `Bearer `
  would go out and you would get 100% failures.
- Substitution works only in `metadata`. The token need not appear in the `leettest` arguments.
  Do not type a real token into an `export` command: the shell can save the command in its history.
- The ordinary report does not print header values. In `-dry-run`, the `metadata:` line displays
  ordinary headers as written in YAML: `${PAYMENTS_TOKEN}` stays a reference, but a token written
  as a literal is visible. Values of `-bin` headers are masked.
- To write `${` literally, double the dollar: `$${`.
- Header names are lowercased. A config error: a key starting with `grpc-`, pseudo-headers such as
  `:path`, `content-type`, `te`, `connection`, `keep-alive`,
  `proxy-connection`, `transfer-encoding`, `upgrade`, a value outside printable ASCII.
- A key ending in `-bin` takes Base64, and the target receives the bytes, see the
  [reference](../reference.md).

## Good to know

- The check of the service's certificate cannot be turned off. `ca` replaces the system roots
  rather than adding to them. A password-protected key is not supported; decrypt it beforehand.
- If headers are set and the service answers `Unauthenticated` to the check, the run does not start
  ("target rejected credentials"). `PermissionDenied` does not stop the run: the token is accepted,
  but the methods are marked unchecked. `Unauthenticated` without headers does not stop it either;
  the report gets the note "target requires credentials; app.metadata is not set".
- One connection lands on one server. Behind an L4 balancer you need
  [several connections](connections.md), more in the
  [reference](../reference.md#access-to-the-service).

## The methods' schema: reflection or .proto

By default LeetTest takes the schema from the service via gRPC server reflection (the service
serves its own methods and messages), so no `.proto` is needed. If reflection is off, a method with
`data` will not start. Options:

- remove `data`: an empty message goes out, the method is not checked, you get a warning;
- give the schema as a file: `app.proto` (files and `import_paths`, where to look up imports) or `app.protoset` (a descriptor set built with `protoc --include_imports`) —
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).

## Common mistakes

- **TLS is on, but the service has no encryption** (or the other way round): an error before the
  start. Set or remove `tls: false`.
- **The service's certificate does not name the address.** The error suggests `server_name`.
- **The service closed the connection right after the handshake.** It rejected the client
  certificate; check `cert` and `key`.
- **The certificate is missing, not PEM, does not match the key or has expired.** An error before
  the first request.
- **The address is `localhost`, but the service listens only on `127.0.0.1`.** The name may resolve
  to `::1`; give the IP.
- **The token written straight into the config.** It ends up in the repository. Write `${NAME}`.
