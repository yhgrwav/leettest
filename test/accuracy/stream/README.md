# Finite server-stream accuracy check

Run each tool separately on the same idle Linux machine. The runner creates a new stand
on a random loopback port per tool; it accepts no remote target. Each stream sends three
protobuf replies (one empty) and finishes OK. First response after 20 ms, then two 8 ms
gaps and a 28 ms wait before the trailer. These are requested waits, not timing results.

From the repository root, with the project's Go toolchain:

```sh
work=$(mktemp -d)
GOBIN="$work" go install github.com/bojand/ghz/cmd/ghz@v0.121.0
go build -o "$work/leettest" ./cmd/leettest
go build -o "$work/check" ./test/accuracy/stream
"$work/check" -mode ghz -bin "$work/ghz" -out "$work/pair"
"$work/check" -mode leettest -bin "$work/leettest" -out "$work/pair"
"$work/check" -mode compare -out "$work/pair"
```

The streams start at 20 calls/s for 10 seconds, one connection per tool. Each side
saves its raw report and independent stand counters. An existing measurement is never
overwritten. For a repeat use a fresh pair directory and reverse the tool order.

Compare checks p50/p90/p99 of **whole-stream duration** within 2 ms at each percentile.
ghz measures gRPC Begin to End; LeetTest measures from the scheduled tick, so generator
delay is included only by LeetTest. ghz does not report time to the first message or
inter-message gaps. Its first-message column is intentionally blank (`n/a`).
The stand checks how many RPCs started and messages/bytes were sent. The LeetTest
report must have one first and one complete duration per stream, two gaps per stream,
no errors and no censoring. The four displayed or compared LeetTest quantiles must
explicitly report nanoseconds (`ns`) and `lower_bound: false`; legacy microsecond-only
values are not accepted as streaming measurements. The stand must explicitly report
its active count and ghz must report an empty error distribution. Only regular evidence files up to 16 MiB each are read. Neither missing
measurements nor an invalid run can pass.
