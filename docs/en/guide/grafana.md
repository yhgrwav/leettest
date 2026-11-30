# A run in real time: Grafana

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/grafana.md](../../ru/guide/grafana.md) at ca14bf8, 2026-11-30.
> If they differ, the Russian one is right.

While the load runs, the run serves metrics in the Prometheus format at a given address: Prometheus
scrapes them, Grafana draws them. There is no default address — it is given by the key
`export.prometheus.listen` or the flag `-metrics-listen`.

## Minimal config

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m

export:
  prometheus:
    listen: 127.0.0.1:9464
    linger: 15s
```

```sh
leettest -c leettest.yaml
```

The run goes as usual; at `127.0.0.1:9464` the `/metrics` endpoint opens. From another terminal,
while the load runs:

```sh
curl http://127.0.0.1:9464/metrics
```

In the response — text lines of metrics: the planned rate, requests by category, the latencies of
successful requests. The main series:

| Series | What it is |
|---|---|
| `leettest_planned_rps` | The method's planned rate at this moment |
| `leettest_calls_total` | Requests by the report's categories, without the warm-up |
| `leettest_latency_seconds` | Latencies of successful requests only, from the planned moment |
| `leettest_in_flight` | Requests with no answer right now, over all methods |
| `leettest_start_lag_seconds` | How much later than the plan the requests started |
| `leettest_not_sent_total` | Requests that did not leave the generator, by cause |

The labels from the config's `labels:` and `-label` are added to every series. All series are in the
[reference](../reference.md#prometheus-metrics).

## What will appear in the report

The report is the same as without the export. What to remember about the endpoint itself:

- The values are recomputed at most once a second. After the run ends the endpoint holds the final
  values for another `linger` (15 s by default) so the last scrape sees them. This delays the exit of
  every run; in CI set `linger: 0`.
- `127.0.0.1:9464` is heard only by this machine. `:9464` opens the port on all interfaces without a
  password, and the body carries the method names and your labels.
- The histogram buckets are fixed, `histogram_quantile` interpolates inside a bucket. Take the number
  for a conclusion from the report's p99: it is computed from a high-precision histogram and does not
  depend on the buckets. Grafana shows the shape of the distribution. An example query:

```text
histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))
```

- A drop of the load together with a rise of `leettest_start_lag_seconds` is the generator's fault,
  not the service's.
- The export does not work together with `load.breakpoint` and `-dry-run`.

## Common mistakes

- **`export.prometheus` without an address.** Neither `listen` nor `-metrics-listen` — a config
  error.
- **The default `linger` in CI.** Every run waits an extra 15 s; set `linger: 0`.
- **A Prometheus scrape interval longer than `linger`.** The last scrape may miss the window; set
  `linger` to at least the scrape interval.
- **A busy port.** The address is taken before the request to the service: an error before the start.
- **A conclusion from the p99 of `histogram_quantile` on a fast service.** The lowest bucket may hold
  a noticeable share of the requests; the number for a conclusion is the report's p99.

## Next

- [Reference, Prometheus metrics](../reference.md#prometheus-metrics) — all series and rules.
- An example: [`examples/export.yaml`](../../../examples/export.yaml).
- [Thresholds](thresholds.md) — the run's verdict for CI.
