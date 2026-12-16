<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-zh-CN.svg">
    <img src="assets/readme/cover-zh-CN.svg" width="100%" alt="LeetTest — gRPC 服务负载测试。">
  </picture>
</p>

<div align="center">

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![支持项目](https://img.shields.io/badge/支持项目-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

LeetTest 是用于 gRPC 服务负载测试的命令行工具。

功能：

- 按设定速率（每秒请求数）施加负载，可同时压测多个方法；
- 延迟从计划发送时刻算起，而不是从实际发送时刻算起；
- p50–p99.9 百分位，以及按类别和 gRPC 状态码划分的错误；
- 通过 reflection、`.proto` 文件或 protoset 描述方法；
- 请求体可来自配置、JSON Lines 文件，或使用 `{{uuid}}` 和 `{{seq}}` 占位符；
- 场景：一串调用，下一步从上一步的响应中取值；
- 爬坡、预热，以及错误上升时停止；
- 延迟和错误限值，并为 CI 返回退出码；
- 搜索服务不再满足限值时的负载；
- TLS 和 mTLS，来自环境变量和文件的请求头，多个连接，gzip；
- 终端或 JSON 报告，两份报告的比较，运行期间的 Prometheus 指标。

## 安装

**Linux 和 macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**已安装 Go 的 Windows**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@v0.9.0
```

二进制文件会出现在当前目录。检查：`./leettest -version`。

## 试用

示例无需服务，针对内置的桩运行：

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

在 Windows 上使用 `curl.exe` 和 `./leettest.exe`。运行 20 秒后输出报告。

## 配置

包含大部分设置的示例。只有 `app.target` 以及每个调用中的 `method`、`rps` 和 `duration`
是必填项，其余均可省略。

```yaml
name: wallet-load                 # 报告中的运行名称
labels:                           # 用于区分报告的标签
  env: staging
  commit: "a1b2c3d"

app:
  target:
    ip: wallet.staging.internal
    port: 443
  tls: true                       # 默认为 true
  ca: certs/ca.pem                # 用自己的根证书代替系统证书
  cert: certs/client.pem          # mTLS 的客户端证书
  key: certs/client.key
  metadata:                       # 每次调用的请求头
    authorization: "Bearer ${WALLET_TOKEN}"   # 取自环境变量
  connections: 4                  # gRPC 连接数，默认 1
  compression: gzip               # 压缩请求体
  max_response_size: 8MiB         # 默认 4MiB
  protoset: wallet.protoset       # 方法描述；不设则用 reflection
  mode: real                      # 有真实用户的服务：必须设置 ramp 和 stop_on_errors

load:
  ramp: 30s                       # 从 0 爬坡到 rps
  warmup: 10s                     # 不计入统计
  stop_on_errors: 5%              # 某方法 5 秒内失败超过 5% 时停止
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 500
      duration: 5m                # 爬坡后保持设定速率的时间
      timeout: 500ms              # 默认 2s
      dataset: wallets.jsonl      # 请求体：文件中的一行
      dataset_order: random
      pass:                       # 限值；任一未满足则退出码为 4
        p99: 150ms
        errors: 1%

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 5m
      timeout: 1s
      templates: true             # 启用 {{uuid}} 和 {{seq}}
      data:
        from: "w-{{seq}}"
        to: "{{uuid}}"
        amount: 100
      pass:
        p99: 300ms
        p999: 800ms
        errors: 0.5%

    - method: wallet.v1.WalletService/GetBalance
      scenario: pay-and-check     # 场景：此调用是第 1 步
      rps: 20
      duration: 5m
      templates: true             # 后续步骤读取 {{extract.…}} 所必需
      data:
        wallet_id: "w-{{seq}}"
      extract:                    # 供后续步骤使用的响应值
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
    listen: 127.0.0.1:9464        # 运行期间的 /metrics
    linger: 0s                    # 结束后 /metrics 保留多久
```

崩溃点搜索：不设 `rps` 和 `duration`，由 LeetTest 逐级提高速率，直到服务超出限值。

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100                     # 第一级的速率
    to: 2000                      # 不超过此值
    factor: 1.25                  # 每一级是上一级 × 1.25
    hold: 10s                     # 每一级的时长
    settle: 2s                    # 每级开头不计入该级判定
    p99_limit: 200ms
    errors_limit: 1%
```

不使用交互界面运行，JSON 报告输出到 stdout：

```sh
./leettest -c leettest.yaml -plain -output json
```

所有字段、参数和退出码见[参考手册](docs/zh-CN/reference.md)，其余文档见[目录](docs/zh-CN/README.md)。

## 许可证

Apache 2.0，见 [LICENSE](LICENSE)。支持项目：[docs/support.md](docs/support.md)。
