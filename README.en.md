<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Support](https://img.shields.io/badge/support-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-en.svg">
    <img src="assets/readme/cover-en.svg" width="100%" alt="LeetTest — load testing for gRPC services.">
  </picture>
</p>

LeetTest is a load testing tool for gRPC services.

## Install

**Linux and macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows with Go installed**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@v0.9.0
```

The binary will appear in the current folder. Verify the installation with `./leettest -version`.

## Try it

Download the example config and run a test with the built-in fake target.

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

On Windows, use `curl.exe` and `./leettest.exe`. After 20 seconds, LeetTest prints a report on latency and errors.

<img src="assets/demo.gif" width="100%" alt="LeetTest running in a terminal and the final report.">

## Configure a test

This config checks balances and sends transfers. Save it as `leettest.yaml`. Set the address of your test service, its methods, and request fields.

```yaml
name: wallet-load                                # Run name in the report
labels:                                          # Labels for comparing reports
  env: staging                                   # Environment

app:                                             # Connection
  target:                                        # gRPC service address
    ip: 127.0.0.1                                # Host name or IP
    port: 50051                                  # Port
  tls: false                                     # No TLS on the local stand
  connections: 2                                 # Number of gRPC connections
  metadata:                                      # Headers sent with each call
    x-request-source: leettest                   # Test traffic label

load:                                            # Load plan
  ramp: 10s                                      # Ramp up to the configured rate
  warmup: 5s                                     # First 5 s at the configured rate are excluded from measurement
  stop_on_errors: 5%                             # Stop if a method has more than 5% errors in 5 s
  calls:                                         # Both methods run at the same time
    - method: wallet.v1.WalletService/GetBalance # Check balance
      data: {wallet_id: w-42}                    # Wallet to check
      rps: 180                                   # Requests per second
      duration: 1m                               # Time at the configured rate, including warmup
      timeout: 500ms                             # How long to wait for a response
      pass:                                      # Pass criteria
        p99: 150ms                               # Latency limit for 99% of requests
        errors: 1%                               # Allowed error rate

    - method: wallet.v1.WalletService/Transfer   # Transfer
      data:                                      # Request body
        from: w-42                               # Sender wallet
        to: w-77                                 # Recipient wallet
        amount: 100                              # Transfer amount
      rps: 20                                    # Requests per second
      duration: 1m                               # Time at the configured rate, including warmup
      timeout: 1s                                # How long to wait for a response
      pass:                                      # Pass criteria
        p99: 300ms                               # Latency limit for 99% of requests
        errors: 0.5%                             # Allowed error rate

export:                                          # Metrics export
  prometheus:                                    # Metrics during the run
    listen: 127.0.0.1:9464                       # Address where /metrics is available
    linger: 0s                                   # Close /metrics immediately after the run
```

Run without the interactive display. The JSON report is written to stdout.

```sh
./leettest -c leettest.yaml -plain -output json
```

TLS, request sets, multi-step scenarios, and finding the maximum load are covered in the [reference](docs/en/reference.md#config).
