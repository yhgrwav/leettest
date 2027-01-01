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

## Optional same-RPC clock diagnostic

Only on an idle, authorized Linux test environment, without another load or benchmark
running, a test-only observer can measure both clocks on **the same** finite stream.
The normal test suite skips this diagnostic; it does not run as part of the accuracy
gate. From the repository root, using a fresh evidence directory:

```sh
trace_dir=$(mktemp -d)
LEETTEST_K27_TRACE_OUT="$trace_dir/timings.csv" \
  go test -count=1 -v -run '^TestK27PairedTimingDiagnostic$' ./test/accuracy/stream \
  > "$trace_dir/diagnostic.log" 2>&1
```

Check the command's exit code and keep the log alongside the CSV. This uses the
production Go engine and sender with an additional gRPC stats handler, the same
loopback script, rate, duration and timeout as the accuracy scenario, but not the
unmodified CLI. The observer adds timing overhead; its output is diagnostic evidence
only. It does not replace the ordinary LeetTest/ghz pair or its unchanged 2 ms gate.

The fixed buffer holds at most 201 RPCs. Each record is correlated by the RPC's
context, with one Begin and one End, no retry and a complete successful stream.
The original scheduled tick and gRPC Begin/End timestamps are checked against the
sender's reported completion. Missing, mismatched, canceled, duplicated or excessive
observations are rejected rather than estimated. The CSV is ordered by scheduled
tick and records only ordinal, relative scheduled offset, scheduled-to-Begin,
Begin-to-End and scheduled-to-End in nanoseconds. It contains no requests, replies,
metadata, wall-clock timestamps or raw error text. No per-call file I/O is performed;
the file is created only after validation and never overwrites an earlier result.

The raw p50/p90/p99 of scheduled-to-End must fall in the production histogram's
corresponding buckets. The log shows raw quantiles for all three intervals. Compare
same-RPC components in the high tail; never subtract unrelated quantiles to infer
scheduler delay. Comparing Begin-to-End to a separate ghz run can suggest a cause,
not prove that separate RPCs experienced identical conditions. Keep every untouched
accuracy pair and any diagnostic as separate evidence.
