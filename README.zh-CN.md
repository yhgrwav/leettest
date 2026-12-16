<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![支持项目](https://img.shields.io/badge/支持项目-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-zh-CN.svg">
    <img src="assets/readme/cover-zh-CN.svg" width="100%" alt="LeetTest：gRPC 服务负载测试。">
  </picture>
</p>

LeetTest 是一款用于 gRPC 服务负载测试的工具。

## 安装

**Linux 和 macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**已安装 Go 的 Windows**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@v0.9.0
```

二进制文件会出现在当前目录。运行 `./leettest -version` 检查安装是否成功。

## 试用

下载示例配置，并使用内置模拟目标运行测试。

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

在 Windows 上使用 `curl.exe` 和 `./leettest.exe`。20 秒后，LeetTest 会输出延迟和错误报告。

<img src="assets/demo.gif" width="100%" alt="LeetTest 在终端中运行及最终报告。">

## 配置测试

此配置会同时检查余额并发送转账请求。将其保存为 `leettest.yaml`。填写测试服务地址、要调用的方法和请求字段。

```yaml
name: wallet-load                                # 报告中显示的运行名称
labels:                                          # 用于比较报告的标签
  env: staging                                   # 环境

app:                                             # 连接设置
  target:                                        # gRPC 服务地址
    ip: 127.0.0.1                                # 主机名或 IP 地址
    port: 50051                                  # 端口
  tls: false                                     # 本地测试环境不使用 TLS
  connections: 2                                 # gRPC 连接数
  metadata:                                      # 每次调用的请求头
    x-request-source: leettest                   # 测试流量标记

load:                                            # 负载计划
  ramp: 10s                                      # 逐步升至目标速率
  warmup: 5s                                     # 目标速率下前 5 秒不计入测量
  stop_on_errors: 5%                             # 若某方法在 5 秒内错误率超过 5%，则停止
  calls:                                         # 同时调用这两个方法
    - method: wallet.v1.WalletService/GetBalance # 查询余额
      data: {wallet_id: w-42}                    # 要查询的钱包
      rps: 180                                   # 每秒请求数
      duration: 1m                               # 目标速率下的运行时长，包含预热时间
      timeout: 500ms                             # 等待响应的最长时间
      pass:                                      # 通过条件
        p99: 150ms                               # 第 99 百分位响应时间上限
        errors: 1%                               # 允许的错误率

    - method: wallet.v1.WalletService/Transfer   # 转账
      data:                                      # 请求内容
        from: w-42                               # 转出钱包
        to: w-77                                 # 转入钱包
        amount: 100                              # 转账金额
      rps: 20                                    # 每秒请求数
      duration: 1m                               # 目标速率下的运行时长，包含预热时间
      timeout: 1s                                # 等待响应的最长时间
      pass:                                      # 通过条件
        p99: 300ms                               # 第 99 百分位响应时间上限
        errors: 0.5%                             # 允许的错误率

export:                                          # 指标导出
  prometheus:                                    # 运行期间的指标
    listen: 127.0.0.1:9464                       # /metrics 的访问地址
    linger: 0s                                   # 测试结束后立即关闭 /metrics
```

不显示交互式界面地运行。JSON 报告会输出到 stdout。

```sh
./leettest -c leettest.yaml -plain -output json
```

TLS、请求集、多步骤场景和负载上限搜索请参阅[配置参考](docs/zh-CN/reference.md#配置)。
