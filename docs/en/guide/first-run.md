# First run

[← Back to docs](../README.md)

> Translated from [docs/ru/guide/first-run.md](../../ru/guide/first-run.md) at 8f569e062a45a5eea02f79acaaebc58d5fe63172, 2027-01-02.
> If they differ, the Russian one is right.

We will install LeetTest, describe the load on two methods, run it and read the report. You do not
need your own service: a test service ships with LeetTest. If you work through an AI agent, give it
[docs/agent.md](../../agent.md), and it will go through these steps itself.

## Where to run

On Linux or macOS, next to the service: in the same network, cluster or CI runner. Everything
between LeetTest and the service ends up in the latency. Docker Desktop port forwarding, for
example, adds noticeably to it ([measurements](../../measurements.md)).

On Windows you can try it, but do not measure with it: its clock steps about 0.5 ms, so a run
against a fast service may end as invalid (`clock_step`, exit code 2). More in the
[reference](../reference.md#where-to-run).

## Install

**Linux and macOS:**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | sh
```

The script downloads the latest release, verifies its checksum and puts `leettest` into
`~/.local/bin`. For another directory, set `LEETTEST_INSTALL_DIR=~/bin` before `sh`.

**Windows:** download the `.zip` from the [releases page](https://github.com/yhgrwav/leettest/releases/latest)
and put `leettest.exe` into a directory from your `PATH`.

**With Go 1.26+:**

```sh
go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

Check: `leettest -version`.

<details>
<summary>Install without the script</summary>

The same as `install.sh` does, but without running the downloaded code. You need `curl`, `tar` and
`sha256sum` (on macOS, `shasum`). A specific version: `v=v0.8.0` on the first line.

```sh
v=$(curl -fsSLI https://github.com/yhgrwav/leettest/releases/latest | tr -d '\r' | sed -n 's#.*/tag/##p')
f="leettest_${v#v}_$(uname -s | grep -qi darwin && echo darwin || echo linux)_$(uname -m)"
case $f in *_x86_64*) f=${f%_x86_64}_amd64 ;; *_aarch64*) f=${f%_aarch64}_arm64 ;; esac
f="$f.tar.gz"; d=${TMPDIR:-/tmp}/leettest-install; rm -rf "$d"; mkdir -p "$d"
for n in "$f" checksums.txt; do curl -fsSL -o "$d/$n" "https://github.com/yhgrwav/leettest/releases/download/$v/$n"; done
want=$(awk -v f="$f" '$2 == f || $2 == "*" f { print $1 }' "$d/checksums.txt")
got=$( (cd "$d" && sha256sum "$f" 2>/dev/null) || (cd "$d" && shasum -a 256 "$f") ); got=${got%% *}
[ -n "$want" ] && [ "$got" = "$want" ] || { echo "checksum mismatch for $f"; exit 1; }
mkdir -p "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}" && tar -xzf "$d/$f" -C "$d" leettest
mv "$d/leettest" "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest" && chmod 755 "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest"
rm -rf "$d"
export PATH="$PATH:${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}"
```

</details>

### Verify the signature

`install.sh` checks the checksum but not the signature. Releases after v0.7.0 have a signature for
`checksums.txt` and an SBOM. From the [releases page](https://github.com/yhgrwav/leettest/releases/latest),
download the archive, `checksums.txt` and `checksums.txt.sigstore.json` into one folder and run there
([cosign](https://docs.sigstore.dev/cosign/installation/)):

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/yhgrwav/leettest/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

On macOS the second command is `shasum -a 256 -c --ignore-missing checksums.txt`.

## Run

Save this as `leettest.yaml`, with your service's address and methods:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

- `tls: false` — the service has no encryption. Without this line TLS is on.
- `method` — the full name: `package.Service/Method`. No `.proto` is needed: LeetTest takes the schema
  from the service through gRPC server reflection. If reflection is off, see [connection](connection.md).
- `rps` — requests per second for this method, `duration` — how long to load it.
- `warmup` — warm-up, it stays out of the statistics.

Check the config without load (one request per method; it shows the request and the reply):

```sh
leettest -c leettest.yaml -dry-run
```

Run:

```sh
leettest -c leettest.yaml
```

Before the start LeetTest checks the methods and the request bodies. If something is wrong, the exit
code is 1 and nothing is sent to the service. More about access — in [connection](connection.md#good-to-know).

In a terminal you get a live screen: RPS, requests without an answer, errors and percentiles by
second, a tab for each method, `?` — help. The first `q` (or Ctrl+C) stops sending new requests, the
second one cuts off the sent ones, and the report is still written. A third one exits without a
report. Without a terminal (CI, ssh, output to a file) a line is printed to stderr once a second
instead of the screen; in a terminal, `-plain` turns it on:

```text
32.0s  sent 25600  rps 800  in-flight 47  failed 51  not-sent 0  p99 43ms
```

`in-flight` — sent, no answer yet. `not-sent` — should have gone out according to the plan but did
not, for example they waited for a free connection.

The report goes to stdout, progress and errors to stderr. On the first run in a terminal LeetTest asks
for a colour theme.

### Editor hints (not released)

For key suggestions and validation while editing YAML, save the [configuration JSON Schema](../../../config.schema.json)
for your LeetTest version beside the config. In an editor using YAML Language Server (such as VS Code with the
YAML extension), add this first line to your config:

```yaml
# yaml-language-server: $schema=./config.schema.json
```

The schema checks the documented YAML structure, not every parser rule. E.g. JSON Schema treats `10.0`
as an integer, but LeetTest requires whole-number spelling for RPS. Files, templates, protobuf fields and
relationships between settings still need LeetTest's checks. No schema is needed to run the config.

## What the report shows

At the end there is a line for each method: sent, failures, `sent/s`, p50, p90, p95, p99. The main points:

- Latency is counted from the **planned** moment. If the service or LeetTest itself made a request
  late, that goes into the latency.
- `>2.0s` means "at least 2 seconds": some requests were cut off by the timeout, and their real
  latency is larger.
- Errors are split by category (`overload`, `failure`, `timed out` and others). The gRPC codes under
  the report come in two lines: "sent by the target" — the status came from the service or a proxy,
  "set by the client" — there was no answer, and LeetTest set the status.
- Code `0` means "the plan ran", not "the service is healthy". For a verdict, set
  [limits](../report.md#pass-limits-a-run-as-a-check).

Details are in [Reading the report](../report.md#reading-the-report).

The report language is chosen in the terminal menu or with the `--lang` flag:

```sh
bin/leettest -c examples/ru/leettest.yaml -fake -plain --lang ru
```

Available: `en`, `ru`, `de` and `zh-CN`. The flag wins over the saved setting.

## A trial run on the test service

The repository has a test gRPC service that you can control. It answers
`grpc.health.v1.Health/Check` and `wallet.v1.WalletService`, and serves reflection. You know what it
does, so you can check the report against it. You need `git` and Go 1.26+.

```sh
git clone --depth 1 https://github.com/yhgrwav/leettest && cd leettest
go build -o bin/ ./cmd/leettest ./test/stand/cmd/stand
bin/stand -delay 20ms -hang-from 25s -life 3m > stand.log 2>&1 &
sleep 1
```

The service runs in the background and stops itself after 3 minutes (`-life 3m`). It answers in 20 ms,
and 25 seconds after the first request it goes silent, like a service that crashed under load.

The config [`examples/ru/tour.yaml`](../../../examples/ru/tour.yaml) uses every field that can be
checked locally:

```yaml
name: tour

app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  metadata:
    authorization: Bearer ${LEETTEST_TOKEN}
    x-request-source: leettest-tour
  max_response_size: 1MiB
  connections: 1

load:
  warmup: 3s
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 300
      duration: 40s
      timeout: 500ms
      data:
        service: wallet.v1.WalletService
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 40s
      timeout: 500ms
      dataset: wallets.jsonl
      dataset_order: random
      dataset_seed: 42
```

- `name` — the run's name in the report header and in the JSON.
- `metadata` — request headers. `${LEETTEST_TOKEN}` is taken from the environment, so the token is in
  neither the config, nor the shell history, nor the report. If the variable is not set, there is an
  error before the start.
- `max_response_size` — a reply larger than the limit counts as `bad response`.
- `timeout` — how long to wait for an answer, 2 s by default.
- `data` — the request body in YAML.
- `dataset` — a file with request bodies instead of `data`, one JSON per line
  ([`examples/ru/wallets.jsonl`](../../../examples/ru/wallets.jsonl)). `dataset_order: random` shuffles
  the lines, `dataset_seed` fixes the order.
- `connections` — how many connections to open, 1 by default. With two or more the report gets a
  `Connections:` block.

```sh
export LEETTEST_TOKEN=demo
bin/leettest -c examples/ru/tour.yaml
```

The run ends like this:

```text
run finished: 127.0.0.1:50051 in 40.5s
name: tour
settings: warm-up 3s, max in flight 5000, connections 1
sent 12950, failed 5248

method                                           sent   failed    sent/s       p50       p90       p95       p99
grpc.health.v1.Health/Check                     11100     4499       300    20.5ms    >500ms    >500ms    >500ms
  plan: 300 rps for 40s
wallet.v1.WalletService/GetBalance               1850      749        50    20.5ms    >500ms    >500ms    >500ms
  plan: 50 rps for 40s
  data: 4 of 4 requests from wallets.jsonl, each used up to 500 times, random order, seed 42

warm-up 1050 sent, excluded from stats

grpc.health.v1.Health/Check: at 300 rps, 4499 of 11100 calls (40.5%) got no answer within 500ms,
and nothing after the call sent at 25.0s of the run got one.
...
failed calls by gRPC code:
grpc.health.v1.Health/Check codes sent by the target: DeadlineExceeded 2
grpc.health.v1.Health/Check codes set by the client: DeadlineExceeded 4497
...
start lag, how late calls began against their schedule: p99 109us, max 225us.
...
5248 requests were abandoned before answering. A percentile shown as "> value"
is a lower bound: the real tail lies above it. Raise the timeout to see it.
```

(Linux, Docker, 9a08876.) What to look at:

- **`name:`, `settings:`, `plan:`** — the settings the run used. A report from a ticket can be compared
  with another one.
- **"at 300 rps … nothing after the call sent at 25.0s"** — the service went silent at second 25, as it
  should. The moment is counted from sending, so LeetTest's own lag is not taken for the service's silence.
- **`>500ms`** — "at least 500 ms": some requests did not wait for an answer.
- **`start lag`** — how far LeetTest fell behind the schedule. If it is large, the bottleneck is the
  machine with LeetTest. The report says itself if the latency tail is caused by this.
- **`clock step`** — the clock's accuracy. On Linux there is no such line. On Windows (ours is about
  0.5 ms) it appears, and if the step is coarser than a quarter of the p50, the run is invalid.

Next, the same config against other modes of the service. Each block stops the previous service
(`kill %%`) and starts a new one.

The service freezes for 2 seconds with a 500 ms timeout:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -freeze-at 10s -freeze-for 2s -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

p50 and p90 are about 21 ms, while the requests that fell into the pause got no answer: about 4%
`got no answer within 500ms`, and p99 is `>500ms`. A short freeze shows up in the tail, not lost in
the average.

Every tenth answer is a `RESOURCE_EXHAUSTED` error:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -fail-every 10 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

The category is `overload`, and the code is on the "sent by the target" line.

The service allows one stream per connection, and every answer takes 150 ms:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 150ms -max-streams 1 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

Through one connection the service answers no more than 6–7 requests per second. The report shows
`connections: 1; target stream limit 1` and `not sent N: waited for a stream N`: the requests waited
for a free stream and never went out. That is the limit of the connection, not a slow service.

With mTLS: a service started with `-mtls` writes certificates to `test/stand/certs` and requires a
client certificate; [`examples/ru/tour-tls.yaml`](../../../examples/ru/tour-tls.yaml) refers to them.

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -mtls -delay 20ms -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour-tls.yaml
```

Without any service at all: `-fake` loads a built-in stub, and the `target` from the config is not
used. The report is marked `fake target`.

```sh
bin/leettest -c examples/ru/leettest.yaml -fake -fake-delay 30ms -fake-jitter 10ms
```

## Common mistakes

- **Code `0` read as "the service is healthy".** `0` means "the plan ran". Health is checked by the
  `pass` limits and by the report itself.
- **A service without TLS while `tls: false` is not set.** TLS is on by default, and you get an error
  with code 1.
- **An incomplete method name.** It must be `package.Service/Method`; a typo is found before the start.
- **Reflection is off.** A method with `data` will not start; give the schema as a file, see
  [connection](connection.md).
- **Code 2 and "clock step" on Windows.** Run from Linux next to the service.
- **Docker Desktop port forwarding.** Its delay lands in the measurement.

## Next

- [Connection](connection.md) — TLS, headers, tokens.
- [Load](load.md) — methods, rate, ramp, request body.
- [Reference](../reference.md) — every field and flag.
- [Pitfalls](../pitfalls.md) — what breaks measurements.
