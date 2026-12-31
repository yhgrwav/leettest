# 第一次运行

[← 返回文档](../README.md)

> 译自 [docs/en/guide/first-run.md](../../en/guide/first-run.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

安装 LeetTest，写好两个方法的负载配置，运行并读懂报告。不需要你自己的服务：随附有一个测试服务。如果你
通过 AI 智能体工作，把 [docs/agent.md](../../agent.md) 交给它，它会自己完成这些步骤。

## 在哪里运行

在 Linux 或 macOS 上、紧挨着服务运行：同一网络、同一集群或 CI 的 runner 上。位于 LeetTest 与服务之间的
一切都会计入延迟。例如，Docker Desktop 的端口转发会明显增加延迟（[测量](../../measurements.md)）。

在 Windows 上可以试用，但不要用来测量：那里的时钟步长约为 0.5 毫秒，对快速服务的运行可能以无效结束
（`clock_step`，退出码 2）。详见[参考](../../en/reference.md#where-to-run)（英文）。

## 安装

**Linux 和 macOS：**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | sh
```

脚本会下载最新版本，校验校验值，并把 `leettest` 放到 `~/.local/bin`。要换目录，在 `sh` 前加
`LEETTEST_INSTALL_DIR=~/bin`。

**Windows：**从[发布页面](https://github.com/yhgrwav/leettest/releases/latest)下载 `.zip`，把
`leettest.exe` 放到 `PATH` 中的某个目录。

**通过 Go 1.26+：**

```sh
go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

检查：`leettest -version`。

<details>
<summary>不用脚本安装</summary>

与 `install.sh` 做的事相同，但不运行下载的代码。需要 `curl`、`tar` 和 `sha256sum`（macOS 上是
`shasum`）。指定版本：把第一行改为 `v=v0.8.0`。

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

### 验证签名

`install.sh` 校验校验值，但不校验签名。v0.7.0 之后的发布有 `checksums.txt` 的签名和 SBOM。从
[发布页面](https://github.com/yhgrwav/leettest/releases/latest)把压缩包、`checksums.txt` 和
`checksums.txt.sigstore.json` 下载到同一个文件夹，在其中执行（[cosign](https://docs.sigstore.dev/cosign/installation/)）：

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/yhgrwav/leettest/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

在 macOS 上第二条命令是 `shasum -a 256 -c --ignore-missing checksums.txt`。

## 运行

保存为 `leettest.yaml`，换上你的服务的地址和方法：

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

- `tls: false`——不加密的服务。没有这一行时 TLS 是开启的。
- `method`——完整名称：`包.服务/方法`。不需要 `.proto`，LeetTest 通过 gRPC server reflection 从服务获取
  schema。如果 reflection 被关闭，见[连接](connection.md)。
- `rps`——该方法每秒的请求数，`duration`——对它施压多久。
- `warmup`——预热，不计入统计。

不加负载地检查配置（每个方法发一个请求，显示请求和响应）：

```sh
leettest -c leettest.yaml -dry-run
```

运行：

```sh
leettest -c leettest.yaml
```

启动前 LeetTest 会检查方法和请求体。如果有问题，退出码 1，不会向服务发出任何请求。关于访问的详情见
[连接](connection.md#报告里会出现什么)。

终端里会出现实时画面：RPS、未响应的请求、错误和按秒的百分位数，每个方法一个标签页，`?` 是帮助。第一次
`q`（或 Ctrl+C）不再发出新请求，第二次中断已发出的请求，报告仍会有。第三次不出报告直接退出。没有终端时
（CI、ssh、输出到文件）取代画面的是每秒一行写到 stderr 的进度，在终端里用 `-plain` 启用：

```text
32.0s  sent 25600  rps 800  in-flight 47  failed 51  not-sent 0  p99 43ms
```

`in-flight`——已发出，还没有响应。`not-sent`——按计划本该发出却没有发出，例如在等空闲连接。

报告输出到 stdout，进度和错误输出到 stderr。第一次在终端运行时，LeetTest 会询问配色主题。

### 编辑器提示（未发布）

要在编辑 YAML 时获得字段补全和校验提示，请将与 LeetTest 版本对应的[配置 JSON Schema](../../../config.schema.json)
保存到配置文件所在目录。使用支持 YAML Language Server 的编辑器（例如装有 YAML 扩展的 VS Code），在配置文件首行添加：

```yaml
# yaml-language-server: $schema=./config.schema.json
```

Schema 校验的是文档所述的 YAML 结构，并不覆盖解析器的所有规则。例如 JSON Schema 将 `10.0` 视为整数，
但 LeetTest 要求 RPS 使用整数字面量。文件、模板、Protobuf 字段和设置之间的关系仍由 LeetTest 检查。
运行配置不需要此 Schema。

## 报告里有什么

结尾每个方法一行：发出数、失败数、`sent/s`、p50、p90、p95、p99。要点：

- 延迟从**计划**时刻开始计算。如果请求被服务或 LeetTest 自己延迟，这会计入延迟。
- `>2.0s` 表示“不小于 2 秒”：一部分请求因超时而中断，它们真实的延迟更高。
- 错误按类别划分（`overload`、`failure`、`timed out` 等）。报告下方的 gRPC 状态码分成两行：“sent by the
  target”——状态由服务或代理发来，“set by the client”——没有响应，状态由 LeetTest 设定。
- 退出码 `0` 表示“计划已执行完”，而不是“服务健康”。要得到结论，请设置
  [限值](../../en/report.md#pass-limits-a-run-as-a-check)（英文）。

详见[如何阅读报告](../../en/report.md#reading-the-report)（英文）。

报告的语言在终端菜单中选择，或用 `--lang`：

```sh
bin/leettest -c examples/leettest.yaml -fake -plain --lang zh-CN
```

可用值为 `en`、`ru`、`de` 和 `zh-CN`。命令行选项优先于已保存的设置。

## 用测试服务试跑

仓库里有一个可控的测试 gRPC 服务。它响应 `grpc.health.v1.Health/Check` 和 `wallet.v1.WalletService`，
并提供 reflection。你知道它做了什么，可以用它核对报告。需要 `git` 和 Go 1.26+。

```sh
git clone --depth 1 https://github.com/yhgrwav/leettest && cd leettest
go build -o bin/ ./cmd/leettest ./test/stand/cmd/stand
bin/stand -delay 20ms -hang-from 25s -life 3m > stand.log 2>&1 &
sleep 1
```

服务在后台运行，3 分钟后自行停止（`-life 3m`）。它在 20 毫秒内响应，而在第一个请求后的 25 秒起沉默，
就像在负载下垮掉的服务。

配置 [`examples/tour.yaml`](../../../examples/tour.yaml) 使用了所有可以在本地检查的字段：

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

- `name`——运行在报告标题和 JSON 中的名称。
- `metadata`——请求头。`${LEETTEST_TOKEN}` 取自环境，所以令牌既不在配置、shell 历史中，也不在报告中。变量
  未设置时，启动前报错。
- `max_response_size`——超过上限的响应算作 `bad response`。
- `timeout`——等待响应多久，默认 2 秒。
- `data`——请求体，用 YAML。
- `dataset`——代替 `data` 的请求体文件，每行一个 JSON
  （[`examples/wallets.jsonl`](../../../examples/wallets.jsonl)）。`dataset_order: random` 打乱各行，
  `dataset_seed` 固定顺序。
- `connections`——打开多少条连接，默认 1。两条及以上时报告中会出现 `Connections:` 块。

```sh
export LEETTEST_TOKEN=demo
bin/leettest -c examples/tour.yaml
```

运行结束时是这样：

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

（Linux，Docker，9a08876。）看什么：

- **`name:`、`settings:`、`plan:`**——运行用了哪些设置。工单里的报告可以与另一份对比。
- **“at 300 rps … nothing after the call sent at 25.0s”**——服务在第 25 秒沉默，正如预期。这个时刻按
  发送时间计算，所以 LeetTest 自身的落后不会被当成服务的沉默。
- **`>500ms`**——“不小于 500 毫秒”，一部分请求没有等到响应。
- **`start lag`**——LeetTest 落后于计划多少。如果很大，瓶颈是运行 LeetTest 的机器。如果延迟的尾部是由此
  造成的，报告会自己说明。
- **`clock step`**——时钟的精度。在 Linux 上没有这一行。在 Windows 上（我们这里约 0.5 毫秒）会出现，如果
  步长比 p50 的四分之一粗，运行无效。

接下来是同样的配置，针对服务的其他模式。每个块先停止之前的服务（`kill %%`），再启动新的。

服务在 500 毫秒超时下冻结 2 秒：

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -freeze-at 10s -freeze-for 2s -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

p50 和 p90 约 21 毫秒，而落入暂停期的请求没有等到响应：约 4% 为 `got no answer within 500ms`，
p99 为 `>500ms`。短暂的冻结体现在尾部，不会被平均值掩盖。

每十个响应有一个是 `RESOURCE_EXHAUSTED` 错误：

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -fail-every 10 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

类别是 `overload`，状态码在“sent by the target”那一行。

服务每条连接只允许一个流，每个响应耗时 150 毫秒：

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 150ms -max-streams 1 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

通过一条连接，服务每秒最多响应 6–7 个请求。报告会显示 `connections: 1; target stream limit 1` 和
`not sent N: waited for a stream N`：请求在等空闲的流，最终没有发出。这是连接的限制，而不是服务慢。

使用 mTLS：带 `-mtls` 的服务把证书写到 `test/stand/certs` 并要求客户端证书，
[`examples/tour-tls.yaml`](../../../examples/tour-tls.yaml) 引用了它们。

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -mtls -delay 20ms -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour-tls.yaml
```

完全不需要服务：`-fake` 对内置的替身施压，配置中的 `target` 不会被使用。报告会标注 `fake target`。

```sh
bin/leettest -c examples/leettest.yaml -fake -fake-delay 30ms -fake-jitter 10ms
```

## 常见错误

- **把退出码 `0` 当成“服务健康”。** `0` 表示“计划已执行完”。健康状况由 `pass` 限值和报告本身判断。
- **服务没有 TLS，却没有设置 `tls: false`。** TLS 默认开启，会报错，退出码为 1。
- **方法名不完整。** 需要 `包.服务/方法`，拼写错误在启动前就会发现。
- **reflection 被关闭。** 带 `data` 的方法无法启动，请用文件提供 schema，见[连接](connection.md)。
- **在 Windows 上出现退出码 2 和 “clock step”。** 请从 Linux 上、紧挨着服务运行。
- **Docker Desktop 的端口转发。** 它的延迟会进入测量。

## 接下来

- [连接](connection.md)——TLS、请求头、令牌。
- [负载](load.md)——方法、速率、爬升、请求体。
- [参考](../../en/reference.md)（英文）——每个字段和标志。
- [常见陷阱](../pitfalls.md)——什么会破坏测量。
