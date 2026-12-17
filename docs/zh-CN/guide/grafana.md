# 实时查看运行：Grafana

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/grafana.md](../../ru/guide/grafana.md)，对应 ca14bf8，2026-11-30。如有出入，以俄文版为准。
> **可能滞后：** 中文版在每次发布前同步，最新内容请看[英文版](../../en/guide/grafana.md)。

运行期间 LeetTest 可以提供 Prometheus 格式的指标：Prometheus 抓取，Grafana 绘图。地址由键
`export.prometheus.listen` 或标志 `-metrics-listen` 设置。

## 最小配置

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

运行照常进行，`127.0.0.1:9464` 上会出现 `/metrics`。从另一个终端检查：

```sh
curl http://127.0.0.1:9464/metrics
```

主要序列：

| 序列 | 含义 |
|---|---|
| `leettest_planned_rps` | 该方法此刻的计划速率 |
| `leettest_calls_total` | 按报告类别的请求，不含预热 |
| `leettest_latency_seconds` | 仅成功请求的延迟，从计划时刻算起 |
| `leettest_in_flight` | 当前所有方法中没有应答的请求 |
| `leettest_start_lag_seconds` | 请求比计划晚开始了多少 |
| `leettest_not_sent_total` | 没有离开压测机的请求，按原因 |

`labels:` 和 `-label` 的标签会加到每个序列上。所有序列见
[参考](../../en/reference.md#prometheus-metrics)（英文）。

## 需要知道的

报告与不导出时相同。关于指标本身：

- 数值每秒更新一次。运行结束后它们还会保留 `linger`（默认 15 秒），好让 Prometheus 来得及抓取。程序
  的退出会因此推迟，在 CI 中请设置 `linger: 0`。
- `127.0.0.1:9464` 只有本机能访问。`:9464` 会无密码地对外开放端口，而指标里有方法名和你的标签。
- `histogram_quantile` 在固定的分桶内插值，结果是近似的。下结论请取报告的 p99，Grafana 用来看分布的
  形状。示例查询：

```text
histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))
```

- 如果负载下跌的同时 `leettest_start_lag_seconds` 上升，是压测机的问题，不是服务的。
- 导出不能与 `load.breakpoint` 和 `-dry-run` 一起使用。

## 常见错误

- **`export.prometheus` 没有地址。** 既没有 `listen` 也没有 `-metrics-listen`——配置错误。
- **CI 中用默认 `linger`。** 每次运行多等 15 秒，请设置 `linger: 0`。
- **Prometheus 抓取间隔长于 `linger`。** 最后的数值可能丢失。`linger` 不应小于抓取间隔。
- **端口被占用。** 启动前报错。
- **在快速服务上用 `histogram_quantile` 的 p99。** 最低的分桶可能装着很大一部分请求，数字会不准。请取
  报告的 p99。

## 接下来

- [参考，Prometheus 指标](../../en/reference.md#prometheus-metrics)（英文）——所有序列和规则。
- 示例：[`examples/export.yaml`](../../../examples/export.yaml)。
- [限值](thresholds.md)——供 CI 使用的运行结论。
