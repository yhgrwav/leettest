# What to tell a developer when the generator falls behind

> Translated from [docs/ru/report-handoff.md](../ru/report-handoff.md) at 1c80c13.

`Health/Check` returned no errors, but its p99 was 23.232 ms. Should the service team investigate, or should you check the generator first?

The [saved JSON](../../test/compare-perf/testdata/leettest-report.json) comes from an actual container run at 1,000 requests/s for 5 s. The [parser test](../../test/compare-perf/tools_test.go) records where it came from and checks the sent count, p50 and p99. This is a historical report, not a new measurement.

**Check the numbers.** From the repository root, run this with `jq`. It reads the file without contacting a service:

```sh
jq '. as $run | .methods[] | select(.method == "/grpc.health.v1.Health/Check") |
  {method, sent, failed, not_sent, p99_us: .latency.p99.us,
   p99_without_client_waits_us: .p99_without_client_waits.us,
   start_lag_p99_us: $run.start_lag.p99.us, tail_wait_cause: $run.tail_wait_cause,
   client_waits: $run.client_waits}' test/compare-perf/testdata/leettest-report.json
```

**Read the result.** All 5,000 calls went out; none failed. The measured p99 was 23,232 µs; after excluding client-side waits it was 19,218 µs. The generator fell behind schedule on 702 calls. Its p99 start lag was 7,118 µs. No calls waited for a stream slot or a connection. The report identifies `tail_wait_cause: "generator"`: the tail includes time spent waiting on the client. Subtracting the two percentiles does not give the wait of any particular call. The adjusted 19,218 µs still includes network time, so it is not the handler's execution time.

**What to put in the issue:**

> At 1,000 requests/s for 5 s, all 5,000 Health/Check calls completed without errors. The measured p99 was 23.232 ms, but the generator fell behind on 702 calls. This run does not establish a service capacity limit. First repeat the same profile on an idle generator host, keeping the target and configuration fixed. Compare start lag and both p99s. If client waits disappear and p99 remains high, compare it with service traces from the same interval.

The fields above are enough to attach to the issue. Before sharing a full report of your own, check its target address and labels for internal infrastructure details.
