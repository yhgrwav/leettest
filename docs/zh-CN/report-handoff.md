# 压测端没跟上时，怎么向开发者反馈

> 译自 [docs/en/report-handoff.md](../en/report-handoff.md)，对应 18226b6。

`Health/Check` 没有报错，但 p99 达到了 23.232 ms。该让开发者排查服务，还是先检查压测端？

这份[已保存的 JSON 报告](../../test/compare-perf/testdata/leettest-report.json)来自一次真实的容器内测试：每秒 1,000 个请求，持续 5 秒。[解析器测试](../../test/compare-perf/tools_test.go)说明了文件的来源，并核对了已发送的调用数、p50 和 p99。这里分析的是历史报告，不是重新跑出来的结果。

**核对数字。** 在仓库根目录用 `jq` 执行以下命令。它只读取文件，不会向服务发请求：

```sh
jq '. as $run | .methods[] | select(.method == "/grpc.health.v1.Health/Check") |
  {method, sent, failed, not_sent, p99_us: .latency.p99.us,
   p99_without_client_waits_us: .p99_without_client_waits.us,
   start_lag_p99_us: $run.start_lag.p99.us, tail_wait_cause: $run.tail_wait_cause,
   client_waits: $run.client_waits}' test/compare-perf/testdata/leettest-report.json
```

**解读结果。** 5,000 次调用全部发出，失败数为 0。实测 p99 为 23,232 µs；扣除客户端等待后，p99 为 19,218 µs。其中有 702 次调用晚于计划时间启动，启动延迟的 p99 为 7,118 µs。没有调用等待可用的流或连接。报告给出的原因是 `tail_wait_cause: "generator"`：尾延迟包含压测端自身的等待时间。两个 p99 之差不是某一次调用的等待时间。扣除等待后的 19,218 µs 仍包含网络耗时，不能当作服务端处理函数的执行时间。

**可以这样写工单：**

> 在每秒 1,000 个请求、持续 5 秒的测试中，5,000 次 Health/Check 调用均未报错。实测 p99 为 23.232 ms，但压测端有 702 次调用启动晚了。这次测试不能确定服务的容量上限。先保持测试目标、配置和负载曲线不变，换到空闲的压测机复测，对比启动延迟和两个 p99。如果客户端等待消失后 p99 仍然偏高，再对照同一时段的服务端调用链记录。

工单中附上前面提取的字段就足够了。如果要分享自己的完整报告，请先检查目标地址和标签是否会暴露内部基础设施信息。
