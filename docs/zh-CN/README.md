<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="../../assets/readme/cover-mobile-zh-CN.svg">
    <img src="../../assets/readme/cover-zh-CN.svg" width="100%" alt="LeetTest — gRPC 服务负载测试。">
  </picture>
</p>

<div align="center">

[English](../en/) · [Русский](../ru/) · [Deutsch](../de/) · [简体中文](../zh-CN/)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](../../go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](../../LICENSE)
[![支持项目](https://img.shields.io/badge/支持项目-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](../support.md)

</div>

---

> 下面的中文索引与 [docs/ru/README.md](../ru/README.md) 核对（提交 `3a6c4ff`）。完整产品介绍见[中文主页](../../README.zh-CN.md)。

LeetTest 显示服务从多大负载起开始撑不住，以及此时延迟和错误如何变化。报告将计划负载与实际发出的负载并列，另外显示客户端等待，以便区分服务耗时和生成器延误。后续计划见[路线图](roadmap.md)。

## 中文文档索引

| 问题 | 指南 |
|---|---|
| 如何安装 LeetTest？ | [安装](guide/first-run.md#安装) |
| 每个配置字段和命令行参数分别是什么意思？ | [参考手册](reference.md) |
| LeetTest 回答哪些问题？ | [阅读](questions.md) |
| 它不做什么，数字在哪里不再成立？ | [阅读](limitations.md) |
| 1.x 版本内不会改变什么？ | [阅读](stability.md) |
| 如何在 CI 中运行 LeetTest，并在限值未达标时让构建失败？ | [阅读](ci.md) |
| 如何在 GitLab CI 中运行它？ | [阅读](ci-gitlab.md) |
| 如何在 Docker 中运行 LeetTest 和参考台架？ | [阅读](docker.md) |
| LeetTest 解决什么问题？ | [阅读](problem.md) |
| 与 ghz、k6 和 JMeter 有何区别？ | [阅读](why.md) |
| 它解决了压测中的哪些问题？ | [阅读](pitfalls.md) |
| 如何阅读报告、退出码和 JSON，如何对比两次运行？ | [报告](report.md) |
| 什么是调用串联，为什么重要？ | [阅读](chaining.md) |
| 会有付费版本吗？ | [阅读](commercial.md) |
| 在哪里提问或反馈？ | [阅读](feedback.md) |
| 接下来会有什么？ | [阅读](roadmap.md) |
| 如何完成第一次运行？ | [第一次运行](guide/first-run.md) |
| 如何不手写配置就得到配置文件？ | [init 向导](guide/init.md) |
| 如何设置地址、TLS、请求头和令牌？ | [连接](guide/connection.md) |
| 如何设置方法、负载和时长？ | [负载](guide/load.md) |
| 服务在多大负载下开始扛不住？ | [断点搜索](guide/search.md) |
| 如何让每个请求都不同：文件、模板？ | [请求中的数据](guide/data.md) |
| 如何给负载均衡器后的所有服务器施压？ | [多条连接](guide/connections.md) |
| 服务不提供 reflection 怎么办？ | [从 `.proto` 获取 schema](guide/proto.md) |
| 如何比较改动前后的运行？ | [比较运行](guide/compare.md) |
| 如何实时查看运行？ | [Grafana](guide/grafana.md) |
| 如何把运行变成带结论的检查？ | [限值](guide/thresholds.md) |
| 报告何时拒绝给出数字，为什么？ | [无效运行](guide/invalid.md) |
| 如何在 CI 中读懂退出码和 JSON？ | [CI](guide/ci.md) |

## 附录：原中文首页的操作示例

以下是原中文首页的说明和示例，不属于上述俄文索引的翻译。报告字段以[中文报告指南](report.md)和[参考手册](reference.md)为准。

> 译自当时的[俄文版](https://github.com/yhgrwav/leettest/blob/be211bea65b985a755cc0a82cdff4d8947dad6fb/README.md)，对应 be211be，2026-12-16。
> 原页面的段落链接及命令示例保留在本附录中。

LeetTest 是用于 gRPC 服务负载测试的命令行工具。

## 为什么需要负载测试？

普通测试检查服务的回答是否正确。负载测试检查请求很多时服务如何回答。

- 你写了一个个人项目，不知道它能承受多少请求、哪里先出问题。[第一次运行](guide/first-run.md)
- 你优化了代码，想确认是否变快了。[比较运行](guide/compare.md)
- 工作中的服务将迎来流量高峰，需要知道它还有多少余量。[断点搜索](guide/search.md)
- 服务对延迟和错误率有要求，需要检查它是否达标。[限值](guide/thresholds.md)
- 希望新版本变慢时构建失败。[CI](guide/ci.md) · [GitLab CI](ci-gitlab.md)
- 需要检查服务如何承受混合请求：读写同时进行，每个方法各有速率。[负载](guide/load.md)
- 相同的请求命中缓存，数字好得不真实，需要不同的数据。[请求中的数据](guide/data.md)
- 用户会经过一串调用，例如“创建订单 → 支付”，需要测试整条链路。[参考手册：场景](reference.md#场景调用之后的步骤)
- 服务位于负载均衡器之后，负载需要到达每个副本。[多条连接](guide/connections.md)
- 服务要求 TLS 和令牌，或者关闭了 reflection。[连接](guide/connection.md) · [从 .proto 获取 schema](guide/proto.md)
- 希望在运行期间而不只是结束时看到延迟和错误。[Grafana](guide/grafana.md)
- 希望在容器中运行一切，无需安装。[Docker](docker.md)

LeetTest 计划推出面向团队和组织的付费 Enterprise 版本。你可以通过[捐赠](../support.md)支持开发。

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

所有字段、参数和退出码见[参考手册](reference.md)，其余文档见[目录](#阅读报告)。

---

## 阅读报告

结束时——按方法给出报告：已发送、失败、`sent/s`、p50/p90/p95/p99。

- 调用从其**计划**时刻开始计时：如果目标或压测机让它延迟了，这段时间会计入延迟。
- `sent/s` 是已发送调用数除以发送时间：运行末尾挂起的目标不会拉低这个数字。
- 如果被超时截断的调用可能占据某个百分位的位置，该百分位会以**下界**形式输出：`>2.0s`。这不是
  数值，而是“至少”。
- 表格下方，每个方法有一个 `over time` 块：运行的测量部分，从预热结束算起，最多 12
  行；JSON 中最多 60 个窗口。调用归入其计划时刻所在的行，无论它何时结束。每行显示 `sent/s`、失败
  比例，以及两位有效数字的 p50 和 p99，因此某行的 p50 可能与表格的 p50 在最后一位上不同。`no calls`
  行表示该窗口内没有发出任何调用。如果速率低于每个窗口一次调用，这是计划本身，不是故障：请对照该
  方法的 `plan:`。爬坡阶段由 `ramp by second` 单独显示在 `over time` 之前，不属于后面的测量窗口。
- 运行头部的 `traffic:` 行显示消息体每秒移动了多少比特：发送和接收。这是下界：不含
  HTTP/2 帧、头部和 TLS；接收按解压前的大小计。方法下的 `response: N B per call` 是成功调用的
  平均响应大小；有预热时，`warm-up: N calls, p50, p99` 是预热自己的数字，与运行分开。
- 带 `dataset` 的方法下面有一行 `data:`：文件中的请求用了多少个，最常用的那个发出了
  多少次。这并不表示目标看到了这么多不同的请求。
- 默认情况下负载通过**一条连接**发出，并落在**一个后端**上：在 L4 负载均衡器（Kubernetes
  ClusterIP、NLB）后面，以及 DNS 返回多个地址时都是如此。“扛不住 X”说的是那个后端而不是整个
  服务，报告不会显示这一点。要给多个后端施压，请设置 `app.connections`：报告中的
  `Connections:` 块每条连接一行——地址、调用数、失败占比和 p99——落后的后端一目了然。按单个
  请求分发的 L7 负载均衡器（Envoy、gRPC ingress）即使只有一条连接也会分发。报告会输出连接重建的
  次数，以及目标声明的并发流上限。

**类别。** 除成功之外的应答按行拆分，每行有自己的百分位。状态可能来自目标前面的代理而不是目标
本身：没有可用后端的 nginx 会返回 `UNAVAILABLE`，客户端无法区分两者。

- `request error`：无论多大速率调用都会失败——请求有误，或目标、代理认为请求过大。
- `overload`：状态表示过载或不可用，即 `RESOURCE_EXHAUSTED` 或 `UNAVAILABLE`。这是状态本身的
  说法，不是对目标的诊断。
- `failure`：状态表示调用出错：`INTERNAL`、`UNKNOWN`、`DATA_LOSS`、对端发来的 `CANCELLED`、
  `ABORTED`（并发修改冲突，而不是容量不足）。
- `bad response`：收到了应答，但客户端不接受：超过 `app.max_response_size`，使用了客户端
  未声明的编码压缩，或违反单次应答的形式：没有消息的 OK，或多余的消息。
- `client error`：客户端自己拒绝发送：请求无法编码，或编解码器、拦截器出错。

从未到达目标的调用计为失败，但不进入百分位。已经发出却没有收到状态的请求——对端重置了流或断开了
连接——单独计为 `cut off`：目标或代理可能已经处理了它，对写操作来说这是检查重复的理由。被我们
自己停止（Ctrl+C、SIGTERM）截断的调用记为 `aborted`，与代码无关：这不是目标的拒绝。

| 代码 | 状态经网络传回 | 代码由客户端设置，请求已发出 | 代码由客户端设置，请求未发出 |
|---|---|---|---|
| `INVALID_ARGUMENT`、`NOT_FOUND`、`ALREADY_EXISTS`、`PERMISSION_DENIED`、`UNAUTHENTICATED`、`FAILED_PRECONDITION`、`OUT_OF_RANGE`、`UNIMPLEMENTED` | `request error` | `cut off` | `client error` |
| `RESOURCE_EXHAUSTED` | `overload`；grpc-go 的 “larger than max” 是 `request error` | `cut off`；超过我们上限的应答是 `bad response` | `client error` |
| `UNAVAILABLE` | `overload` | `cut off`；目标在处理前拒绝的流是 `overload` | `unreachable`；同样 |
| `CANCELLED`、`UNKNOWN`、`INTERNAL`、`DATA_LOSS`、`ABORTED` | `failure`；grpc-go 看到的没有应答的 OK 是 `bad response` | `cut off`；无法解压的应答是 `bad response` | `client error` |
| `DEADLINE_EXCEEDED` | 超时 | 超时 | 超时，未发送 |

请求过大是根据 grpc-go 的错误文本识别的。基于其他实现的目标（Envoy、Java）措辞不同，它的拒绝
会落入 `overload` 而不是 `request error`。

被拒绝的流上的 `UNAVAILABLE` 是 grpc-go 对目标发来的 RST_STREAM REFUSED_STREAM 的翻译：代码由
客户端设置，但拒绝来自目标，所以它在 “sent by the target” 一行。目标没有处理这样的流（RFC 9113
§8.7）。

报告下方，失败的调用按 gRPC 代码分两行列出。“sent by the target”——状态经网络传回，来自目标或
代理。“set by the client”——代码由客户端自己设置：没人应答、流被重置、我们的截止时间到了，或客户端
拒绝了应答。来自目标的 `DEADLINE_EXCEEDED` 通常就是我们自己的截止时间：它通过 `grpc-timeout`
请求头传给目标。类别说明是谁的问题，代码说明在目标日志里找什么。

**客户端侧的等待。** 延迟包含调用在我们这一侧等待的一切：压测机迟到、等待连接、等待空闲的流。
如果去掉这些等待后至少一个方法的 p99 下降 10% 或更多，或有调用根本没发出，报告会给出结论，指出
p99 尾部最常见的原因，并输出去掉等待后的 p99——即调用在目标处花费的时间。如果原因是流用尽，则
目标在“上限 × 连接数”之上的容量没有被测到。如果调用先等待了解析器，调用方的拦截器也会计入连接
等待，因此去掉等待后的 p99 可能略微偏低。从未发出的调用按原因拆分。低于 10% 的偏移不是结论，而是
附带数字的提示；当 p99 是下界时，偏移未知，也就没有提示。

**时钟。** 工具在运行前后测量主机时钟的步长。步长明显时输出一行
`clock step 502us on this host: every latency and wait is +/- 502us`。在 Linux 上步长为几十纳秒，
不会有这一行。

### 运行护照

报告上方有一份护照：这次运行是在哪台机器上、用什么配置做的，这样两份报告可以直接比较，不必猜测
它们差在哪里。运行和崩溃点搜索都有护照。

```text
machine: linux/amd64, 8 CPU, GOMAXPROCS 8, quota 4, go1.27.1; config sha256:3f9a1c0d2b7e
labels: commit=abc123, env=staging
```

- `quota` 是容器的 CPU 上限（cgroup），按设置值显示；没有上限时没有这一部分。
- 哈希是配置文件在磁盘上原样的 SHA-256，`sha256sum load.yaml` 也能得到同样的值；文本中显示前 12 位，
  JSON 中是全部。文件的任何改动，哪怕只是注释，都会改变哈希。哈希在替换 `${ENV}` 之前计算：
  `metadata` 中的密钥请通过 `${ENV}` 写，不要把值写在文件里。
- 标签是配置中的 `labels:` 和命令行的 `-label key=value`（可重复；命令行参数覆盖配置中的
  同名键）：

```sh
leettest -c load.yaml -label env=staging -label commit=abc123
```

键由拉丁字母、数字和 `_.-` 组成，最多 64 个字符；值是不超过 256 字节的字符串，YAML 中的数字请加引号
（`build: "1.10"`）。违反规则时在开始前退出码为 `1`。在 JSON 中护照是字段 `passport`，
`dataset` 的 `file` 旁边有 `sha256`；所有字段见[参考手册](reference.md#json-字段)。

## 运行何时无效

有报告，但其中的数字与目标所受的负载无关（退出码 2），如果：

- **触及了 `-max-in-flight` 上限。** 启动前会检查超时和上限，确保挂起的目标不会触及它；触及即
  说明压测机 CPU 不足。
- **某个方法所有被测量的调用都是 `request error`、`client error` 或 `bad response`。** 提示会
  指出方法、原因和应对办法。
- **主机时钟比某个方法 p50 的四分之一还粗**，或者结束时步长至少为 1 µs，且比起始测量值增大了至少 25%（`clock_step`）。
  请从 Linux 上测量。
- **压测机的延迟决定了 p99 尾部**（`generator_late`）：延迟中包含了这台机器自己的延迟，
  测的不是目标。给压测机更多 CPU、降低速率，或把速率分摊到多台机器上。按方法判定，至少 100 个
  观测。报告会指出方法。
- **某个 `pass` 限值无法判定**（`thresholds_undecided`）：观测太少、压测机来晚了、调用在等空闲的
  stream、尾部是没有应答的调用。`Thresholds:` 块会指出限值和原因。

## 限值：把运行当作检查

没有 `pass` 时，有效且完成计划的运行返回 `0`，无论目标如何应答。要让运行自己说出“扛得住 / 扛不住”，在
调用下设置限值：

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
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c pass.yaml
echo $?
```

报告末尾会出现一个块：最差的结论和每个限值一行。对于健康的服务：

```
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

键有 `p50`、`p90`、`p95`、`p99`、`p999` 和 `errors`；延迟限值旁边必须有 `errors`，而
`errors: 100%` 会关掉失败检查——这时延迟限值也就毫无价值。崩溃点搜索的限值是
`breakpoint.pass.held_rps`。未达标的限值给出退出码 `4`，无法判定的限值（观测太少、压测机来晚了、
尾部是没有应答的调用）给出 `2`。所有键、结论和原因见[参考手册](reference.md#pass-限值)；包含全部键的示例是
[`examples/pass.yaml`](../../examples/pass.yaml)。

## 退出码

没有 `pass` 时，有效且完成计划的运行返回 `0`，无论目标如何应答：**`0` 并不表示“服务健康”**。有 `pass`
时，`0` 表示每个限值都已检查并且达标。退出码有优先级：无效运行（`2`）高于未完成运行（`3`）；提前中止且生成了报告的运行只有在有效时才返回 `3`；已结束但未达标的运行是 `4`，限值不会把无效或被停止的运行变成 `4`。

| 代码 | 发生了什么 |
|---|---|
| `0` | 计划执行完毕，报告完整；有 `pass` 时所有限值都达标 |
| `1` | 没有得到所要求的报告：运行没有发生（命令行参数、配置、连接），或报告无法写入 `-json-file`。原因见 stderr |
| `2` | 运行无效（见上文），或某个 `pass` 限值无法判定。有报告，但数字与负载无关，或回答不了限值提出的问题 |
| `3` | 运行在计划结束前停止。有报告，只涵盖已完成的部分 |
| `4` | 已结束的运行没达到某个 `pass` 限值。有报告，JSON 中的 `outcome` 是 `complete` |
| `130` | Ctrl+C 后中止，没有报告 |
| `143` | SIGTERM 后中止，没有报告 |

停止如何工作见[参考手册](reference.md#停止)。

## 供脚本和 CI 使用的 JSON

使用 `-output json` 时，stdout 只输出一个 JSON 对象和一个换行；其他内容都输出到 stderr，因此
stdout 可以直接交给 `jq`。只有运行确实发生时（代码 `0`、`2`、`3`、`4`）才输出该对象；代码 `1`、
`130` 和 `143` 时 stdout 为空。字段 `outcome`（`complete`、`invalid` 或 `incomplete`）与退出码
`0`、`2`、`3` 一致；代码 `4` 是 `complete`，哪个限值未达标由字段 `thresholds` 说明。唯一的
例外：报告无法写入文件时，退出码为 `1`，stdout 中仍是该次运行的对象。

要在日志中保留文本、同时为下一步保留 JSON，可用 `-json-file`：

```sh
leettest -c load.yaml -json-file report.json
```

stdout 按 `-output` 的设定输出（默认文本），`report.json` 中是 `-output json` 所输出的同一个对象。
文件在开始前创建，且绝不覆盖：文件已存在或目录不存在时，退出码为 `1`，目标不会收到任何调用。
没有报告的运行（例如连接阶段的 `1`，或 `130`）不留下文件。运行后写入失败时，stderr 给出路径和
错误，退出码为 `1`。

结构按 `schema_version` 版本化，目前为 `1`，它是一份契约；屏幕文本不是：请解析 JSON，而不是
屏幕。规则：

- 新增字段不改变版本；重命名、删除字段或改变其类型会提高 `schema_version`；
- 枚举的取值（`outcome`、`unchecked[].reason`、`failure_codes` 中的代码）可以增加而不改变版本；
- 使用方必须跳过未知字段，并在遇到未知枚举值时不出错。

单位写在字段名里：`_us` 是整数微秒，`_s` 是整数秒；速率 `rps` 和平均请求体大小等字段可以是小数，各字段类型见[参考手册](reference.md#json-字段)。运行未产生的值是
`null`，不是 `0`。百分位是一个对象 `{"us": 1234, "ns": 1234567, "lower_bound": false}`：`ns` 是直方图的数值，
整数纳秒，`us` 是同一数值截断到微秒；`pass:` 按同一直方图桶的最低值判定（至多比 `ns` 低 0.1%），
`leettest compare` 按 `ns` 判定；对于在这个字段出现之前写下的报告则取 `us` × 1000。`lower_bound: true` 时它是下界，而不是数值。延迟是直方图在 3 位有效数字下的取值（误差不超过 0.1%），计数是精确的。
时间从 `started_at`（RFC 3339，UTC）即计划开始时刻算起，包括预热；`duration_us` 也包括预热。
某一秒的 `in_flight` 是该秒结束时在途的调用数。`failure_codes` 中的代码是规范名称
（`UNAVAILABLE`）。核对方式：运行的总数是各方法之和，一个方法各秒的 `Σ begun` 加上
`outside_timeline` 就是该方法的全部调用，包括预热。

结论以字段而不是文本给出：`invalid_reasons`（`in_flight_cap`、`nothing_measured`、
`clock_step`）、`methods[].invalid_reason`（`request_error`、`client_error`、`bad_response`、
`mixed` 或 `null`）、`tail_wait_cause`（`generator`、`stream`、`connection` 或 `null`），以及
`client_waits` 中按原因给出的数字。`notes` 和 `unchecked[].error` 是给人看的文本，措辞可以随意
修改：不要解析它们。

目标的沉默：`methods[].silent_from_s` 是目标从哪一秒起不再应答任何已发出的调用，
`methods[].silent_sent_rps` 是在那之前一秒发出了多少调用，`methods[].silent_planned_rps_low`
和 `_high` 是那一秒各阶段的计划速率。没有沉默时全部为 `null`；那一秒没有阶段在运行时，计划速率
也为 `null`。`planned_rps_low` 和 `_high` 是整个计划的速率。

英文文本报告使用 ASCII。其他语言的报告使用 UTF-8，并转义不安全的控制字符。无论报告使用哪种语言，JSON 中 `notes` 的文本都会转义为 ASCII。

### 崩溃点搜索

调用中用 `load.breakpoint` 段代替 `rps` 和 `duration`：LeetTest 分台阶提高负载，并指出
目标撑住了哪一级、在哪一级崩溃。只能有一个调用，且不能有 `rps`、`duration` 和 `load.warmup`。

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100         # 第一级，rps
    to: 2000          # 不会超过这个值
    factor: 1.25      # 下一级 = 上一级 × factor；或 step: 100 —— 每级多这么多 rps
    settle: 5s        # 一级的开头部分，不计入判定；小于 hold 的一半
    hold: 30s         # 每级的时长
    p99_limit: 200ms  # 可选；不设时，p99 超过最好的已撑住台阶的 3 倍即判该级崩溃
    errors_limit: 1%  # 可选；失败调用的占比超过它时该级崩溃
```

一级在失败调用多于 `errors_limit`（默认 1%；恰好这么多仍算撑住，`100%` 表示错误不会使一级崩溃）或
p99 越过界线时判为崩溃。因没有连接而未发出的调用，在任何 `errors_limit` 下都使该级崩溃。客户端一侧的
错误（`request_error`、`client_error`、`bad_response`）并不能证明目标崩了：如果只有算上它们才超过
上限，搜索会以 `run_limit` 停止，原因为 `client_errors`，而不是宣布一个崩溃点；`held_rps` 保留。崩溃的台阶会在停顿后重复，并且除第一级外，
还会先在第一级上做探测：目标必须回到原来的 p99。一级只有在压测机发出了计划的调用时才算撑住——
至少是测量窗口内调用数的 99.9%。否则这是本次运行的上限，而不是目标的上限。在第一级之前，stderr
会有一行 `breakpoint: up to N steps, at most T`：共有多少级，以及搜索最坏情况下要多久。整个搜索
只用一条连接；目标断开它时，该级判为崩溃，不会重连。

第一级必须测到足够算出 p99 的调用数：`from × (hold − settle)`，小数部分舍去，至少 100 次。第一级测到的
调用更少的搜索会在任何负载之前被拒绝：`invalid breakpoint: the first step measures 40 calls, a p99
needs 100: raise from, hold or lower settle`——后续各级和探测都以撑住的最好一级的 p99 为参照。
若某一级仍然没有 p99（带有测量延迟的调用太少），它不会设定这个参照；没有参照时做的探测视为已恢复，
报告会在一条注释中说明（`no baseline: the first step measured too few calls for a p99, the knee was
not checked`）。

结果（JSON 中的 `outcome`）是封闭列表：`broke`（撑住 X，在 Y 崩溃）、`broke_at_first`（在第一级就
崩溃——请从更低处开始）、`held_all`（一直撑到 `to`）、`run_limit`（压测机、某条连接的上限或
`-max-in-flight` 用尽：更高负载下目标的情况未知）、`stopped`（Ctrl+C）、`invalid`（某一级是无效
运行）。原因（`why`）也是封闭列表：`errors`、`p99_limit`、`p99_vs_base`、`connection`、
`no_recovery`、`generator`、`in_flight_cap`、`stream_limit`、`stream_wait`、`client_errors`、
`clock_step`、`request_errors` 或 `null`。错误上限是字符串 `breakpoint.errors_limit`。
没有对应值时，`held_rps` 和 `broke_rps` 为 `null`。在搜索模式下 JSON
是另一种对象：`mode: "breakpoint"`，普通运行的字段都不在顶层，每次运行连同其完整报告放在
`breakpoint.runs` 中（`kind`：`step`、`repeat`、`probe`；`planned_rps` 和 `sent_rps`）。
普通运行写 `mode: "run"`。

退出码：`broke`、`broke_at_first`、`held_all`、`run_limit` 为 `0`——它们是发现；`invalid` 为 `2`；
单次 Ctrl+C 停止为 `3`；搜索守住的低于 `breakpoint.pass.held_rps` 为 `4`。

### 比较两次搜索

用 `-json-file` 写下的两份搜索报告——改动之前和之后。`leettest compare` 会说出
容量（`held_rps`）下降了多少，并在给出 `-max-capacity-drop` 时据此判定。在参考测试台上，从仓库根目录
运行：先对容量 270 rps 的测试台做一次搜索（在测试台的终端里），然后在另一个终端里搜索并保存“之前”的
报告：

```sh
go run ./test/stand/cmd/stand -capacity 270 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file before.json
```

停掉测试台（Ctrl+C），以容量 200 rps 重新启动，并保存“之后”的报告：

```sh
go run ./test/stand/cmd/stand -capacity 200 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file after.json
```

比较（测试台可以停掉）：

```sh
leettest compare -max-capacity-drop 10% before.json after.json
```

```
base: before.json  Health  2026-10-19T19:25:28.941479Z
new:  after.json  Health  2026-10-19T19:26:46.1806268Z
capacity: 250 rps -> 200 rps, drop 20.0%, limit 10%: FAIL
```

容量从 250 降到 200 rps，即 20%，限值为 10%，退出码 `4`。你的时间和测试台会不同，数字取决于测试台的
容量。

两份报告只有在目标、方法、LeetTest 版本、运行护照（标签除外）和数据集都一致时才可比较；否则
`differs:` 行会指出字段，结论是 `unknown`。如果搜索在崩溃之前就结束了，容量是下界（`>= N rps`）；
如果目标在第一级就崩溃了，则是上界（`below N rps`）。这时下降幅度以界限形式输出
（`drop <= 33.4%`），只有当这个界限能够决定时，限值才会被判定。没有 `-max-capacity-drop` 时
什么都不判定。退出码：`0`——在限值内或没有限值，`1`——报告无法读取，`2`——报告不可比较或限值无法
判定，`4`——容量下降超过限值。

### 比较两次运行

同样的命令也能读取普通运行的报告（`-json-file`）：`-max-p99-rise` 判定每个方法 p99 相对于
“之前”p99 的增长百分比，`-max-errors-rise` 判定失败调用占比的增长（以百分点计）。没有限值时该行
会输出，但不判定。一次命令里同时给搜索报告和运行报告——退出码 `1`。在参考测试台上，从仓库根目录运行：
先在 20 ms 延迟下运行，再在 30 ms 下运行：

```sh
go run ./test/stand/cmd/stand -delay 20ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file before.json
```

测试台一分钟后会自行退出；以 30 ms 延迟重新启动它，并保存“之后”的报告：

```sh
go run ./test/stand/cmd/stand -delay 30ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file after.json
```

比较（测试台可以停掉）：

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

```
base: before.json  Health  2026-10-20T12:40:09.5222467Z
new:  after.json  Health  2026-10-20T12:40:42.469917Z
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

p99 从 21.2 升到 31.3 ms，即 47.3%，限值为 20%，退出码 `4`。你的时间和延迟会不同。

检查结果可能是 `unknown`（退出码 `2`），当报告不可比较（如上）、运行无效或未完成、测量太少、p99
撞上了超时（因此它比输出的更大，`>=`），或客户端自身的错误使人无法判断服务是否有责任时。不在两份
报告中同时出现的方法不参与比较。退出码与搜索相同。

供脚本和 CI 使用时，同样的结果也可以作为一个 JSON 对象输出：`-output json` 只把它输出到
stdout，退出码和 stderr 与文本相同；退出码为 `1` 时 stdout 为空。

```sh
leettest compare -max-p99-rise 20% -output json before.json after.json
```

对象中的 `verdict` 是有限值的检查中最差的结论（没有限值时为 `null`），`checks` 则包含每项检查及两份
报告的数字；`unknown` 的原因在 `reason` 中，取自封闭列表：

```json
{"schema_version":1,"mode":"compare","compared_mode":"run","comparable":true,"differences":[],"verdict":"fail","checks":[{"method":"/grpc.health.v1.Health/Check","key":"p99","base_p99":{"us":21381,"ns":21381472,"lower_bound":false},"new_p99":{"us":31358,"ns":31358109,"lower_bound":false},"limit_percent":"20%","verdict":"fail","reason":null,"why":null}]}
```

没有显示全部字段：这项检查为空的字段（`base_capacity` 和其他 `null`）以及报告的描述（`base`、
`new`）被省略了。对象中没有增长百分比——脚本自己根据 `us` 计算。每个字段都在
[参考手册，“对比 JSON”](reference.md#对比-json)中说明。

## 深入了解

我们有产品的发展计划——**[roadmap](roadmap.md)**。缺少某项功能——
[提交 issue](https://github.com/yhgrwav/leettest/issues/new/choose)。

**[参考手册 →](reference.md)**——每个配置字段和命令行参数。

**[Prometheus 指标 →](reference.md#prometheus-指标)**——运行在加压期间提供 `/metrics`，
Prometheus 把它和服务自身的指标放在一起抓取。没有默认地址，`15s` 的 `linger` 会拖延退出：请阅读该
节中的警告。

[返回本页文档索引](#中文文档索引)。

**[在同一测试台上与 ghz 对比 →](compare-ghz.md)**——表格和复现命令。

## 参与贡献

欢迎提交 issue 和参与讨论。签署 [CLA](../../CLA.md) 后接受 pull request——在 PR 中留一行评论
即可，会自动检查。如何开始——见 [CONTRIBUTING.md](../../CONTRIBUTING.md)：一条面向人的路径和一条
借助 AI 智能体的路径，给智能体的是 [AGENTS.md](../../AGENTS.md)。CLA 是许可，不是权利转让：
著作权仍归你所有。

## 支持项目

[地址和二维码](../support.md)。

## 许可证

Apache 2.0 + Commons Clause 1.0——见 [LICENSE](../../LICENSE)。

企业可以免费在内部使用 CLI 和核心库，包括在 CI 中使用，也可以用来测试商业产品。 [LeetTest 使用条款](commercial.md).
