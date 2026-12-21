# A run in real time: Grafana

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/grafana.md](../../ru/guide/grafana.md) at f0cea0f, 2026-12-20.
> If they differ, the Russian one is right.

During a run LeetTest can serve metrics in the Prometheus format: Prometheus scrapes them, Grafana
draws them. The address is set by the `export.prometheus.listen` key or the `-metrics-listen` flag.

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

The run goes as usual, and `/metrics` appears at `127.0.0.1:9464`. Check it from another terminal:

```sh
curl http://127.0.0.1:9464/metrics
```

The main series:

| Series | What it is |
|---|---|
| `leettest_planned_rps` | The method's planned rate at this moment |
| `leettest_calls_total` | Requests by the report's categories, without the warm-up |
| `leettest_latency_seconds` | Latencies of successful requests only, from the planned moment |
| `leettest_in_flight` | Requests with no answer right now, over all methods |
| `leettest_start_lag_seconds` | How much later than the plan the requests started |
| `leettest_not_sent_total` | Requests that did not leave the generator, by cause |

Labels from `labels:` and `-label` are added to every series. All series are in the
[reference](../reference.md#prometheus-metrics).

## Good to know

The report is the same as without the export. About the metrics themselves:

- Values are updated once a second. After the run they stay up for another `linger` (15 s by
  default) so Prometheus can collect them. The program's exit is delayed by that time; in CI set
  `linger: 0`.
- `127.0.0.1:9464` is reachable only from this machine. `:9464` opens the port to everyone without a
  password, and the metrics show method names and your labels.
- `histogram_quantile` interpolates inside fixed buckets, so it is approximate. Take p99 from the
  report for conclusions and use Grafana for the shape of the distribution. An example query:

```text
histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))
```

- If the load drops while `leettest_start_lag_seconds` rises, the generator is to blame, not the
  service.
- The export does not work with `load.breakpoint` and `-dry-run`.

## Common mistakes

- **`export.prometheus` without an address.** Neither `listen` nor `-metrics-listen` is a config
  error.
- **The default `linger` in CI.** Every run waits an extra 15 s; set `linger: 0`.
- **A Prometheus scrape interval longer than `linger`.** The final values may be lost. `linger`
  should be at least the scrape interval.
- **The port is busy.** An error before the start.
- **p99 from `histogram_quantile` on a fast service.** The lowest bucket may hold a large share of
  requests, and the number will be off. Take p99 from the report.

## Next

- [Reference, Prometheus metrics](../reference.md#prometheus-metrics) — all series and rules.
- An example: [`examples/export.yaml`](../../../examples/export.yaml).
- [Thresholds](thresholds.md) — the run's verdict for CI.
