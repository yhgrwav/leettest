<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-en.svg">
    <img src="assets/readme/cover-en.svg" width="100%" alt="LeetTest — load testing for gRPC services.">
  </picture>
</p>

<div align="center">

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](LICENSE)
[![LeetTest Enterprise](https://img.shields.io/badge/LeetTest-Enterprise-7C3AED)](https://leettest.pages.dev/)
[![Support](https://img.shields.io/badge/support-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

## Know your limits before your users do

LeetTest is a command-line tool for load testing gRPC services.

## Why load testing?

Ordinary tests check that a service answers correctly. A load test checks how it answers when
there are many requests.

- You wrote a pet project and don't know how many requests it will take or what breaks first. [First run](docs/en/guide/first-run.md)
- You work with an AI assistant and want it to read reports and check configs. [`leettest mcp`](docs/en/guide/mcp.md)
- You would rather not write a config by hand. [The `leettest init` wizard](docs/en/guide/init.md)
- You optimized the code and want to check whether it got faster. [Comparing runs](docs/en/guide/compare.md)
- A service at work faces a traffic peak, and you need to know its headroom. [Breaking-point search](docs/en/guide/search.md)
- The service has latency and error-rate requirements, and you need to check that it meets them. [Thresholds](docs/en/guide/thresholds.md)
- You want the build to fail if a new version got slower. [CI](docs/en/guide/ci.md) · [GitLab CI](docs/en/ci-gitlab.md)
- You need to check how the service handles a mix of requests: reads and writes at once, each method at its own rate. [Load](docs/en/guide/load.md)
- Identical requests hit the cache and give numbers that are too good, so you need varied data. [Data in requests](docs/en/guide/data.md)
- A user goes through a chain of calls, such as "create an order → pay", and the whole chain needs testing. [Reference: scenarios](docs/en/reference.md#scenario-steps-after-a-call)
- The service sits behind a load balancer, and the load has to reach every replica. [Several connections](docs/en/guide/connections.md)
- The service requires TLS and a token, or has reflection turned off. [Connection](docs/en/guide/connection.md) · [Schema from .proto](docs/en/guide/proto.md)
- You want to see latency and errors during the run, not only at the end. [Grafana](docs/en/guide/grafana.md)
- You want to run everything in a container, without installing anything. [Docker](docs/en/docker.md)

## LeetTest Enterprise

We’re working on a paid edition for teams and organizations. Email us to get notified when the beta opens.

[**Open a draft in Gmail**](https://mail.google.com/mail/?view=cm&fs=1&to=leettest.enterprise%40gmail.com&su=LeetTest%20Enterprise%20beta&body=Please%20notify%20me%20when%20the%20LeetTest%20Enterprise%20beta%20opens.%0D%0A%0D%0AOptional%0D%0ATeam%20size%3A%20%0D%0ACurrent%20tool%3A%20%0D%0AMain%20challenge%3A%20%0D%0AMonthly%20or%20annual%3A%20)

Using another email provider? Send a message to `leettest.enterprise@gmail.com` with the subject `LeetTest Enterprise beta`.

You can support development with a [donation](docs/support.md).

## Features

- load at a set rate, in requests per second, on several methods at once;
- latency is measured from the scheduled send time, not the actual one;
- p50–p99.9 percentiles and a breakdown of errors by category and gRPC code;
- methods described through reflection, `.proto` files or a protoset;
- request bodies from the config, from a JSON Lines file or with `{{uuid}}` and `{{seq}}` substitutions;
- scenarios: a chain of calls where the next step takes values from the previous reply;
- ramp-up, warm-up and a stop when errors grow;
- latency and error limits with an exit code for CI;
- a search for the load at which the service stops meeting its limits;
- TLS and mTLS, headers from environment variables and files, several connections, gzip;
- a report in the terminal or in JSON, comparison of two reports, Prometheus metrics during the run;
- `-dry-run`: one request per call before the load, to check the config, authorization and data ([details](docs/en/reference.md#check-before-the-load));
- honest numbers: a run the generator or the clock could not measure is declared invalid (exit code 2) instead of printing numbers that lie ([details](docs/en/report.md#when-a-run-is-invalid));
- the report separates client-side waits from the service's own latency and names what drives the slowest calls;
- `app.mode: real` for a system with live users: a ramp and an error stop are required, and the run asks before it starts;
- Ctrl-C stops softly and still prints the report; exit codes tell a finished, an incomplete and an invalid run apart.

## Limits

- Server-streaming is supported in bounded standalone calls (not released); client-streaming and bidirectional streaming are not. [Details](docs/en/limitations.md#what-it-does-not-do-yet)
- Unary reply content is checked only when you configure `expect` (not released). [Details](docs/en/limitations.md#what-it-does-not-do-yet)
- Load comes from a single machine. In a measurement the generator held 35,550 RPS on one core and 108,400 RPS on 12 cores. [Measurement](docs/en/limitations.md#how-many-rps-the-generators-cores-hold)
- Exact scheduling is Linux-only. On Windows a run against a fast service may be invalid. [Details](docs/en/limitations.md#where-the-numbers-stop-being-about-the-service)
- For a target address without a scheme and two or more connections, DNS is resolved once at startup. Pods added later by autoscaling receive no load. [Details](docs/en/limitations.md#what-it-does-not-do-yet)
- The report sees only the client side and cannot identify which service resource became the bottleneck. [Details](docs/en/limitations.md#where-the-numbers-stop-being-about-the-service)
- Keepalive pings, binary `-bin` headers and password-protected private keys are unsupported. [Details](docs/en/limitations.md#what-it-does-not-do-yet)

## Install

**Linux and macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows with Go installed**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

The binary appears in the current folder. Check: `./leettest -version`.

## Try it

The example runs without a service, against the built-in fake target:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

On Windows use `curl.exe` and `./leettest.exe`. The run takes 20 seconds, then the report is printed.

![A LeetTest run: the live screen and the report](assets/demo.gif)

## Config

An example with most settings. Only `app.target` and, in each call, `method`, `rps` and `duration`
are required; everything else can be left out.

```yaml
name: wallet-load                 # run name in the report
labels:                           # labels to tell reports apart
  env: staging
  commit: "a1b2c3d"

app:
  target:
    ip: wallet.staging.internal
    port: 443
  tls: true                       # true by default
  ca: certs/ca.pem                # own root certificate instead of the system ones
  cert: certs/client.pem          # client certificate for mTLS
  key: certs/client.key
  metadata:                       # headers of every call
    authorization: "Bearer ${WALLET_TOKEN}"   # value from an environment variable
  connections: 4                  # number of gRPC connections, 1 by default
  compression: gzip               # compress request bodies
  max_response_size: 8MiB         # 4MiB by default
  protoset: wallet.protoset       # method descriptions; without it, reflection
  mode: real                      # a service with live users: ramp and stop_on_errors required

load:
  ramp: 30s                       # ramp-up from 0 to rps
  warmup: 10s                     # not counted in the statistics
  stop_on_errors: 5%              # stop if over 5% of a method's calls failed within 5 s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 500
      duration: 5m                # time at the set rate, after the ramp-up
      timeout: 500ms              # 2s by default
      dataset: wallets.jsonl      # request body: a line of the file
      dataset_order: random
      pass:                       # limits; any one missed gives exit code 4
        p99: 150ms
        errors: 1%

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 5m
      timeout: 1s
      templates: true             # turns on {{uuid}} and {{seq}}
      data:
        from: "w-{{seq}}"
        to: "{{uuid}}"
        amount: 100
      pass:
        p99: 300ms
        p999: 800ms
        errors: 0.5%

    - method: wallet.v1.WalletService/GetBalance
      scenario: pay-and-check     # scenario: this call is step 1
      rps: 20
      duration: 5m
      templates: true             # needed for steps to read {{extract.…}}
      data:
        wallet_id: "w-{{seq}}"
      extract:                    # values from the reply for the next steps
        wallet: wallet_id
      steps:
        - method: wallet.v1.WalletService/Transfer
          timeout: 1s
          templates: true
          data:
            from: "{{extract.wallet}}"
            to: w-77
            amount: 1

export:
  prometheus:
    listen: 127.0.0.1:9464        # /metrics during the run
    linger: 0s                    # how long to keep /metrics after the end
```

Breaking-point search: instead of `rps` and `duration`, LeetTest raises the rate in steps until the
service exceeds its limits.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100                     # rate of the first step
    to: 2000                      # never go above it
    factor: 1.25                  # each step is the previous one × 1.25
    hold: 10s                     # length of a step
    settle: 2s                    # the start of a step is not part of its verdict
    p99_limit: 200ms
    errors_limit: 1%
```

Run without the interactive screen, JSON report to stdout:

```sh
./leettest -c leettest.yaml -plain -output json
```

Every field, flag and exit code is in the [reference](docs/en/reference.md); the rest of the docs
is in the [index](docs/en/README.md).

## License

Apache 2.0 + Commons Clause 1.0, see [LICENSE](LICENSE). Support the project: [docs/support.md](docs/support.md).

Companies can use the CLI and core internally for free, including in CI and to test commercial products. [Using LeetTest](docs/en/commercial.md).
