# Saved reports from LeetTest v1.0.0

These are unedited JSON files written by the tagged command, not hand-built examples. The compatibility test feeds them to today's `summary`, `-report-html` and `compare`. It needs no historical binary, network or target.

## Capture

Use a clean checkout of tag `v1.0.0` (commit `3a5139ce9d22171b3ae8f47faf834b575900af98`). The capture used Go 1.27.1, windows/amd64, `GOMAXPROCS=2`. From the tag's source, build the binary outside the checkout:

```sh
go build -p 2 -buildvcs=false -trimpath -ldflags '-s -w -X main.version=v1.0.0' -o "$BIN" ./cmd/leettest
```

`-buildvcs=false` disables automatic VCS discovery in parent directories; the checked-out tag and release version are explicit. SHA-256 of the binary used: `eba6a19f427202a704a714caed9c9692543e7095cce986585eeafcaa53056f52`.

Copy the two YAML inputs into an empty directory and run the binary there. All calls use the built-in fake sender: there is no server and no connection to the configured endpoint.

```sh
"$BIN" -fake -fake-delay 1ms  -fake-jitter 0s -output json -json-file run.json          -c run.yaml
"$BIN" -fake -fake-delay 1ms  -fake-jitter 0s -output json -json-file breakpoint.json   -c breakpoint.yaml
"$BIN" -fake -fake-delay 25ms -fake-jitter 0s -output json -json-file run-complete.json -c run.yaml
```

| Saved file | Producer exit | Observed outcome | SHA-256 of saved bytes |
|---|---:|---|---|
| `run.json` | 2 | invalid: clock_step | `f0d1f332d983c2a761dcf975df3633b75567851ee93df7bec11f4854436c8bbb` |
| `breakpoint.json` | 2 | invalid: clock_step | `6f0de48eb6a2b888596b2dcaaf46ece73969f804d2f3bed244af6f15ab8b7df7` |
| `run-complete.json` | 0 | complete | `9ce256cd7cc68f6f5e98d60ece1fdc71bee7473a5a92332625fc5c5fb3fec1f8` |

The nonzero exits describe the original measurements, not a JSON read error. The stored files include the generator's verdict so that a reader cannot silently turn invalid results into successes. Timing, timestamps, host characteristics and even verdicts may differ on a new capture; the hashes identify the committed bytes, not a promised reproduction of those measurements.
