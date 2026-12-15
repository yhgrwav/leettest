<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-zh-CN.svg">
    <img src="assets/readme/cover-zh-CN.svg" width="100%" alt="LeetTest：gRPC 服务负载测试。">
  </picture>
</p>

<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![支持项目](https://img.shields.io/badge/支持项目-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

### 两秒无响应

一次示例运行中，测试服务停止响应。LeetTest 仍以每秒 200 个请求的速度发送请求。两秒暂停结束时，已有 **约 400 个请求**在等待响应。

6,000 个请求全部成功，没有报错。但测试仍然失败了：测试要求 99% 的请求在 100 毫秒内完成。

<details>
<summary>查看响应时间变化</summary>

没有暂停时，99% 请求的响应时间（p99）为 **10.6 毫秒**。服务暂停后，p99 上升到 **1.71 秒**，超过了 100 毫秒的限值。

如果生成器必须等到收到响应才发送下一个请求，暂停期间的负载也会下降，测量结果可能掩盖问题。
[了解如何比较测试工具](docs/zh-CN/compare-ghz.md)

</details>

<details>
<summary>查看终端中的运行过程</summary>

<img src="assets/demo.gif" width="100%" alt="LeetTest 在终端中运行：负载界面、服务停止响应，报告显示未获响应的请求和较高的 p99">

</details>

### 首次运行

从[发布页面](https://github.com/yhgrwav/leettest/releases/latest)下载并解压 LeetTest。v0.9.0 之后的版本在程序旁的 `examples` 目录中附带示例配置。在程序目录中打开终端，然后运行：

```sh
./leettest -c examples/stand.yaml -fake
```

LeetTest 会模拟响应。运行结束后，你会看到延迟和错误报告。

Windows 用户请在 PowerShell 中运行：

```powershell
./leettest.exe -c examples/stand.yaml -fake
```

如果使用 v0.9.0，请在克隆的仓库中运行 `make demo`。

[第一次运行指南](docs/zh-CN/guide/first-run.md) · [如何阅读报告](docs/zh-CN/report.md)

### 编写自己的场景

示例配置包含两个方法：余额查询和转账。配置设定了请求速率、请求数据、持续时间以及可接受的响应时间和错误比例。

```yaml
name: wallet # 此次运行的名称
labels:                                              # 报告标签
  env: local # 添加到报告中的环境标签

app:                                                 # 服务连接设置
  target:                                            # 请求地址和连接参数
    ip: 127.0.0.1 # 服务主机名或 IP 地址
    port: 50051 # 服务端口
  tls: false # 不使用 TLS 加密
  connections: 2 # 并行连接数
  metadata:                                          # 每次请求发送的 gRPC 元数据
    x-request-source: leettest # 随请求发送的 gRPC 元数据
  max_response_size: 1MiB # 最大响应大小

load:                                                # 负载设置
  ramp: 5s # 将负载逐步提升到目标速率所用的时间
  warmup: 2s # 不计入统计的预热时间
  calls:                                             # 要调用的方法
    - method: wallet.v1.WalletService/GetBalance # 要调用的 gRPC 方法
      data:                                          # 请求内容
        wallet_id: w-42 # 请求中的钱包 ID
      rps: 180 # 每秒发送的请求数
      duration: 20s # 目标速率下的持续时间
      timeout: 500ms # 单个请求的超时时间
      pass:                                          # 此方法的通过条件
        p95: 80ms # 95% 的请求须在此时间内完成
        p99: 150ms # 99% 的请求须在此时间内完成
        errors: 1% # 允许的错误比例上限

    - method: wallet.v1.WalletService/Transfer # 要调用的 gRPC 方法
      data:                                          # 请求内容
        from: w-42 # 转出钱包 ID
        to: w-77 # 转入钱包 ID
        amount: 100 # 转账金额
      rps: 20 # 每秒发送的请求数
      duration: 20s # 目标速率下的持续时间
      timeout: 1s # 单个请求的超时时间
      pass:                                          # 此方法的通过条件
        p99: 250ms # 99% 的请求须在此时间内完成
        errors: 0.5% # 允许的错误比例上限
```

在程序目录打开终端，用内置模拟目标运行示例：

```sh
./leettest -c examples/wallet.yaml -fake
```

报告的 `Thresholds` 部分会显示每个方法是否满足设定的延迟和错误比例上限。若要向真实 gRPC 服务发送请求，请先阅读[连接配置指南](docs/zh-CN/guide/connection.md)。

没有交互式终端时，可使用纯文本进度；也可以将报告输出为 JSON，或跳过真实模式的确认提示：

```sh
./leettest -c examples/wallet.yaml -fake -plain
./leettest -c examples/wallet.yaml -fake -output json
./leettest -c examples/wallet.yaml -yes
```

在持续集成中使用时，请参阅 [CI 指南](docs/zh-CN/guide/ci.md)。

[全部配置参数](docs/zh-CN/reference.md) · [寻找负载上限](docs/zh-CN/guide/search.md) · [LeetTest 的用途](docs/zh-CN/why.md) · [完整文档](docs/zh-CN/)
