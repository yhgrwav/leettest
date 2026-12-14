<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-en.svg">
    <img src="assets/readme/cover-en.svg" width="100%" alt="LeetTest — load testing for gRPC services.">
  </picture>
</p>

<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Support](https://img.shields.io/badge/support-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

### Two seconds of silence

The test service stopped responding. LeetTest kept sending 200 requests per second.
By the end of the two-second pause, **about 400 requests** were waiting for a response.

All 6,000 requests eventually completed without errors. The test still failed: its p99 limit was
100 ms, but p99 rose from **10.6 ms** to **1.71 s** during the pause. This illustrative run shows
why a test needs a latency limit as well as an error limit.

<details>
<summary>Why the result matters</summary>

A load generator that waits for each response before sending the next request also reduces its
load during a service pause. That can hide the service’s behavior under the requested load.
[Compare the methods](docs/en/compare-ghz.md)

</details>

<details>
<summary>Watch a run in the terminal</summary>

<img src="assets/demo.gif" width="100%" alt="LeetTest running in a terminal: load display, service stops responding, report shows unanswered requests and high p99">

</details>

### First run

[Download LeetTest](https://github.com/yhgrwav/leettest/releases/latest) and unpack the archive for
your platform. Releases after v0.9.0 include the configs in the `examples` folder next to the executable.
Open the extracted folder in a terminal and run the built-in example:

```sh
./leettest -c examples/stand.yaml -fake
```

On Windows PowerShell, run `./leettest.exe -c examples/stand.yaml -fake`.
LeetTest simulates responses and prints a report with latency and errors.

For v0.9.0, run `make demo` from a clone of the repository.

### Your own scenario

This example runs two wallet methods against LeetTest’s built-in fake target. It ramps up to
180 balance checks and 20 test transfers per second, then holds that rate for 20 seconds.
The first two seconds are warmup.

```yaml
name: wallet # Name shown in the report
labels: # Labels included in the report
  env: local # Environment label

app:                                                 # Service connection settings
  target: # Service address
    ip: 127.0.0.1 # Service IP address
    port: 50051 # Service port
  tls: false # Disable TLS
  connections: 2 # Number of connections
  metadata: # gRPC metadata sent with each request
    x-request-source: leettest # Metadata value identifying the request source
  max_response_size: 1MiB # Maximum response size

load:                                                # Request rate, duration, and methods
  ramp: 5s # Time to reach the configured request rates
  warmup: 2s # Warmup period excluded from results
  calls: # Methods to call
    - method: wallet.v1.WalletService/GetBalance # gRPC method
      data: # Request fields
        wallet_id: w-42 # Wallet to check
      rps: 180 # Requests per second
      duration: 20s # Run duration
      timeout: 500ms # Maximum wait for each response
      pass: # Limits this method must meet
        p95: 80ms # 95th percentile response time
        p99: 150ms # 99th percentile response time
        errors: 1% # Maximum error rate

    - method: wallet.v1.WalletService/Transfer # gRPC method
      data: # Request fields
        from: w-42 # Source wallet
        to: w-77 # Destination wallet
        amount: 100 # Transfer amount
      rps: 20 # Requests per second
      duration: 20s # Run duration
      timeout: 1s # Maximum wait for each response
      pass: # Limits this method must meet
        p99: 250ms # 99th percentile response time
        errors: 0.5% # Maximum error rate
```

Run the example against the built-in fake target:

```sh
./leettest -c examples/wallet.yaml -fake
```

The report’s `Thresholds` section shows whether each method stayed within its latency and
error-rate limits. To send requests to a real service, set its address and method details in the
config. See [Connection](docs/en/guide/connection.md) for the service address, TLS, headers, and tokens.

To run without the interactive display:

```sh
./leettest -c examples/wallet.yaml -fake -plain
```

Progress goes to standard error and the report to standard output. Add `-output json` for JSON.
Use `-yes` to skip the confirmation before a real load test. See the [CI guide](docs/en/guide/ci.md) for
running checks in automation.

[First run](docs/en/guide/first-run.md) · [Read the report](docs/en/report.md) · [All options](docs/en/reference.md) · [Find the breaking point](docs/en/guide/search.md) · [Why LeetTest](docs/en/why.md) · [Documentation](docs/en/)
