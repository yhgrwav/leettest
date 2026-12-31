<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-zh-CN.svg">
    <img src="assets/readme/cover-zh-CN.svg" width="100%" alt="LeetTest — gRPC 服务负载测试。">
  </picture>
</p>

<div align="center">

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](LICENSE)
[![LeetTest Enterprise](https://img.shields.io/badge/LeetTest-Enterprise-7C3AED)](https://leettest.pages.dev/)
[![支持项目](https://img.shields.io/badge/支持项目-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

> 译自 [README.md](README.md)，对应 c449b78，2026-12-21。如有出入，以英文版为准。

## 在用户之前，先了解系统的极限

LeetTest 是用于 gRPC 服务负载测试的命令行工具。

## 为什么需要负载测试？

普通测试检查服务的回答是否正确。负载测试检查请求很多时服务如何回答。

- 你写了一个个人项目，不知道它能承受多少请求、哪里先出问题。[第一次运行](docs/zh-CN/guide/first-run.md)
- 你优化了代码，想确认是否变快了。[比较运行](docs/zh-CN/guide/compare.md)
- 工作中的服务将迎来流量高峰，需要知道它还有多少余量。[断点搜索](docs/zh-CN/guide/search.md)
- 服务对延迟和错误率有要求，需要检查它是否达标。[限值](docs/zh-CN/guide/thresholds.md)
- 希望新版本变慢时构建失败。[CI](docs/zh-CN/guide/ci.md) · [GitLab CI](docs/zh-CN/ci-gitlab.md)
- 需要检查服务如何承受混合请求：读写同时进行，每个方法各有速率。[负载](docs/zh-CN/guide/load.md)
- 相同的请求命中缓存，数字好得不真实，需要不同的数据。[请求中的数据](docs/zh-CN/guide/data.md)
- 用户会经过一串调用，例如“创建订单 → 支付”，需要测试整条链路。[参考手册：场景](docs/zh-CN/reference.md#场景调用之后的步骤)
- 服务位于负载均衡器之后，负载需要到达每个副本。[多条连接](docs/zh-CN/guide/connections.md)
- 服务要求 TLS 和令牌，或者关闭了 reflection。[连接](docs/zh-CN/guide/connection.md) · [从 .proto 获取 schema](docs/zh-CN/guide/proto.md)
- 希望在运行期间而不只是结束时看到延迟和错误。[Grafana](docs/zh-CN/guide/grafana.md)
- 希望在容器中运行一切，无需安装。[Docker](docs/zh-CN/docker.md)

## LeetTest Enterprise

我们正在为团队和组织开发付费版。如需在内测开始时收到通知，请给我们发邮件。

[**在 Gmail 中打开预填邮件**](https://mail.google.com/mail/?view=cm&fs=1&to=leettest.enterprise%40gmail.com&su=LeetTest%20Enterprise%20beta&body=%E8%AF%B7%E5%9C%A8%20LeetTest%20Enterprise%20%E5%BC%80%E5%A7%8B%E5%86%85%E6%B5%8B%E6%97%B6%E9%80%9A%E7%9F%A5%E6%88%91%E3%80%82%0D%0A%0D%0A%E4%BB%A5%E4%B8%8B%E4%B8%BA%E9%80%89%E5%A1%AB%E9%A1%B9%0D%0A%E5%9B%A2%E9%98%9F%E8%A7%84%E6%A8%A1%3A%20%0D%0A%E5%BD%93%E5%89%8D%E4%BD%BF%E7%94%A8%E7%9A%84%E5%B7%A5%E5%85%B7%3A%20%0D%0A%E4%B8%BB%E8%A6%81%E5%9B%B0%E9%9A%BE%3A%20%0D%0A%E6%8C%89%E6%9C%88%E6%88%96%E6%8C%89%E5%B9%B4%3A%20)

使用其他邮箱时，请发送邮件至 `leettest.enterprise@gmail.com`，主题为 `LeetTest Enterprise beta`。

你可以通过[捐赠](docs/support.md)支持开发。

## 功能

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

## 限制

- 除一元 RPC 外，支持有明确时长上限的独立服务端流式 RPC（未发布）；不支持客户端流式 RPC 和双向流式 RPC。[详情](docs/zh-CN/limitations.md#目前还做不到的)
- 仅在配置 `expect` 时检查一元响应内容（未发布）。 [详情](docs/zh-CN/limitations.md#目前还做不到的)
- 负载来自单台机器。在一次测量中，生成器在单核上维持了 35,550 RPS，在 12 核上维持了 108,400 RPS。[测量](docs/zh-CN/limitations.md#生成器核心能撑住多少-rps)
- 只有 Linux 支持精确调度。在 Windows 上，对快速服务的运行可能无效。[详情](docs/zh-CN/limitations.md#数字在哪里不再说的是服务)
- 当目标地址没有 scheme 且有两个或更多连接时，只在启动时解析一次 DNS。自动扩缩容随后增加的 Pod 不会收到负载。[详情](docs/zh-CN/limitations.md#目前还做不到的)
- 报告只能看到客户端，无法判断服务的哪种资源成为瓶颈。[详情](docs/zh-CN/limitations.md#数字在哪里不再说的是服务)
- 不支持 Keepalive ping、二进制 `-bin` 请求头和受密码保护的私钥。[详情](docs/zh-CN/limitations.md#目前还做不到的)

## 安装

**Linux 和 macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**已安装 Go 的 Windows**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

二进制文件会出现在当前目录。检查：`./leettest -version`。

## 试用

示例无需服务，针对内置的桩运行：

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

在 Windows 上使用 `curl.exe` 和 `./leettest.exe`。运行 20 秒后输出报告。

![LeetTest 运行：实时界面与报告](assets/demo.gif)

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

Apache 2.0 + Commons Clause 1.0，见 [LICENSE](LICENSE)。支持项目：[docs/support.md](docs/support.md)。

企业可以免费在内部使用 CLI 和核心库，包括在 CI 中测试商业产品。 [LeetTest 使用条款](docs/zh-CN/commercial.md).
