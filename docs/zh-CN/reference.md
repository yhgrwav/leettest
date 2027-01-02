# <img src="../../assets/icon.png" width="24" alt="" align="top"> 参考手册

[English](../en/reference.md) · [Русский](../ru/reference.md) · [Deutsch](../de/reference.md) · [简体中文](reference.md)
[← 首页](README.md)

> 译自 [docs/en/reference.md](../en/reference.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

每个配置字段、每个命令行参数，以及工具在启动前检查什么。如何阅读报告见
[阅读报告](../en/report.md#reading-the-report)（英文）。

## 配置

```yaml
name: wallet                     # 可选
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
      timeout: 2s
```

配置、dataset、`compare` 的报告文件和设置文件均为 UTF-8；文件开头的字节序标记（Windows 记事本会写入）是允许的。UTF-16 文件会被拒绝：`file is UTF-16; save it as UTF-8`。

| 字段 | 作用 |
|---|---|
| `name` | 可选。运行在标题中的名称。省略时——如果所有方法属于同一个服务，则为服务名，否则为配置文件名 |
| `labels` | 可选。报告“护照”打印的 `key: "value"` 键值对，用于区分不同的运行（`env: staging`、`commit: abc123`）。键为 1 到 64 个 `A-Za-z0-9_.-` 字符；值是不超过 256 字节的 YAML 字符串，数字请加引号（`"1.10"`）。`-label` 可添加键值对，或替换配置中的同名键值对 |
| `app.target` | 服务地址，两个键都必填：`app.target.ip` 和 `app.target.port` |
| `app.target.ip` | 服务地址：IP 或名称（`127.0.0.1`、`localhost`）。为空或未写时报 `got empty IP`，退出码 1。名称在连接时解析 |
| `app.target.port` | 服务端口，1 到 65535 的整数。未写或超出范围时报 `got invalid port: 0`（或所显示的值），退出码 1 |
| `app.tls` | TLS。省略时开启。`false`——不加密的连接 |
| `app.ca` | 用于校验服务的 PEM 证书文件，替代系统证书。需要 TLS |
| `app.cert`、`app.key` | PEM 格式的客户端证书及其私钥，用于要求 mTLS 的服务。必须同时设置，需要 TLS |
| `app.server_name` | 当服务证书不包含 `target` 中的地址时，用来校验证书的名称。需要 TLS |
| `app.authority` | 每次调用的 HTTP/2 `:authority`，用于按主机名路由、而该主机名不在地址中的 ingress：`orders.example.test` 或 `orders.example.test:8443`。DNS 名称、IPv4 或带方括号的 IPv6 地址，可带端口；不带协议和路径。未设置时使用 `target` 中的地址。启用 TLS 时需要 `app.server_name`（未发布） |
| `app.metadata` | 每次调用的请求头：`authorization`、`x-api-key` 等。`${NAME}` 取自环境变量，`${file:PATH}` 取自文件 |
| `app.request_id` | （尚未发布） `true` 为每个逻辑一元负载调用发送一个随机的 32 字符十六进制 `x-request-id`，透明重试复用该 ID。服务需要自行记录此请求头。省略或设为 false 不添加请求头，原有元数据保持不变。启用时请勿在 `app.metadata` 中设置此请求头。如果没有显式指定 `-slowest-calls`，报告不会包含生成的 ID。试运行会遮蔽响应、错误以及后续请求预览中的原样回显。模拟发送器不经过网络。 |
| `app.metadata_refresh` | 运行期间多久重新读取一次 `${file:PATH}` 的文件：`5m`、`30s`，不小于 `1s`。省略时——每个文件只在启动时读取一次。需要一个读取文件的请求头。报告在 `settings:` 下打印 `metadata refresh:` 行 |
| `app.max_response_size` | 一次调用接受的最大应答：`16MiB`、`512KB`。单位必填（`MB` = 10⁶ 字节，`MiB` = 2²⁰），小于 2 GiB。省略时为 4 MiB，与 gRPC 相同。更大的应答算作 `bad response`。在途的调用最多可能缓冲上限的两倍：默认每个最多 8 MiB |
| `app.connections` | 向目标打开多少条连接，1 到 256 的整数。省略时为 1。调用在这些连接间轮流进行，报告打印一个 `Connections:` 块，每条连接一行 |
| `app.compression` | 压缩请求体：`gzip`。省略时不压缩。报告在方法下打印 `bytes: <raw> -> <wire> per call` |
| `app.idle_timeout` | 一条连接上多久没有任何调用后客户端就关闭它：`50s`、`1m30s`，不小于 `1s`，且不小于 `-connect-timeout`。省略时——30 分钟，grpc-go 的默认值。下一次调用会重新打开连接。请把它设到目标前面的代理或负载均衡器的空闲上限之下。该值打印在 `settings:` 行中。详见下文「连接空闲」 |
| `app.dns_refresh_interval` | 运行期间多久重新解析一次目标名字，并把连接迁移到它现在代表的地址：`5m`、`30s`，必须大于零。省略或 `0s` 时——地址保持固定，和以前一样。仅适用于 `app.connections` 为 2 或更多、且目标是裸 `host:port` 的情况：IP 字面量、带 scheme 的目标或单连接都会在拨号之前报错。槽位逐个替换：就绪的替代连接承接新调用，已在途的调用按自己的截止时间在旧连接上完成，之后旧连接才被关闭。解析失败时保留上一个池。报告行仍按连接槽位各一行，显示它当前持有的地址；一行的数字是该槽位持有过的所有地址之和。`notes` 说明刷新做了什么，并在失败后给出警告；没有单独的 JSON 字段（未发布） |
| `app.keepalive` | 在压测连接上发送 HTTP/2 keepalive ping，见下文“Keepalive”。省略时——不发 ping（未发布） |
| `app.keepalive.time` | 连接上多久没有读到数据后发送一次 ping；写了该块就必填，不小于 `10s` 且不小于 `server_min_time`（未发布） |
| `app.keepalive.timeout` | 关闭连接前等待 ping 确认的时间；默认 `20s`（未发布） |
| `app.keepalive.permit_without_stream` | `true` 时没有调用的连接也发 ping；默认 `false`（未发布） |
| `app.keepalive.server_min_time` | 就你所知对端允许的最短 ping 间隔；默认 `5m`。仅用于启动时检查 `time`（未发布） |
| `app.histograms_file` | 与 `-histograms-file` 相同，路径相对于配置文件；标志优先。键没有值时退出码 1 |
| `app.mode` | `local` 或 `real`，必须原样书写（`Real` 是错误，没有值的键也是）。省略时为 `local`。`real` 表示对有人在使用的系统施压，并且在发出第一个调用之前要求有 `load.ramp`（从 0 爬升到 `rps`），否则退出码为 1；配合 `load.breakpoint` 时同样要求爬升：它在搜索第一级之前从 0 爬升到 `breakpoint.from`，没有它搜索不会启动（退出码 1）。报告在 `name` 下打印该模式，`local` 也一样。没有对应的命令行参数，但 `real` 运行在第一次调用之前会询问（见 `-yes`）。还要求有 `load.stop_on_errors`（搜索除外）。 |
| `app.proto.files` | 提供服务定义的 `.proto` 文件，用于没有 reflection 的服务。路径从配置文件所在目录算起。每个文件必须位于某个 `import_paths` 之内 |
| `app.proto.import_paths` | 在哪里查找这些文件及其 import，与 `protoc -I` 相同。路径从配置文件所在目录算起。省略时为该目录。标准类型（`google/protobuf/…`）不需要路径 |
| `app.protoset` | 用描述符集文件代替 `.proto` 文件，由 `protoc --include_imports --descriptor_set_out=FILE` 生成。路径从配置文件所在目录算起。不能与 `app.proto` 同时使用；两者都没有时，方法通过 reflection 获取 |
| `load.warmup` | 前 N 秒不计入百分位和 `sent`：冷缓存会扭曲它们。预热调用确实会到达目标；报告用一行 `warm-up N sent (M failed), excluded from stats` 输出它们——`sent` 加上这一行就是压测机尝试过的全部调用。除计为 unreachable 或 client error 的调用外，目标都收到了；`cut off` 和超时的调用可能没有完整到达：不打开 HTTP/2 窗口（流量控制）的目标只会收到请求头，它的计数器可能看不到这次调用。计入 `duration`，必须短于每个调用 |
| `load.ramp` | 在此时间内把每个调用从 0 线性提升到它的 `rps`，之后才开始它的 `duration`：运行时长为 `ramp` + `duration`，而 `duration` 的含义和以前一样（以 `rps` 运行的时间）。不写或 `0s` 表示没有爬升。爬升期间的调用和预热一样不计入百分位和 `sent`，预热在爬升结束时才开始；报告把两者打印在同一行：`ramp and warm-up N sent, excluded from stats`。`pass` 限值和错误占比只按保持阶段计算：在爬升中垮掉后又恢复的目标会通过，只有这一行能看出来。爬升从时刻 0 的一次调用开始。配合 `load.breakpoint`，爬升只在第一级之前从 0 到 `breakpoint.from` 进行一次，并与 `settle` 一起算入它被排除的窗口；之后的各级以及第一级的重复直接按各自速率运行，没有爬升。 |
| `load.recovery` | 本地一元调用负载峰值后的可选观测（尚未发布）。启用时必须提供下面四个字段；省略此块即关闭。不改变运行判定；参见下方的峰值恢复章节 |
| `load.recovery.call_index` | 具有显式负载阶段的原始调用编号，从 1 开始，不加引号的整数 (未发布) |
| `load.recovery.spike_stage` | 恒定高负载阶段编号，从 1 开始；相邻的基准和峰值后阶段保持相同的正速率 (未发布) |
| `load.recovery.window` | 整微秒计的正时长，例如 `10s`；峰值后最多 60 个完整窗口 (未发布) |
| `load.recovery.tolerance_percent` | p99 允许增长的百分比字符串，例如 `25%`；范围 `0%` 至 `999999.999%`，最多三位小数 (未发布) |
| `load.stop_on_errors` | 形如 `5%` 或 `0.5%` 的百分数，小数点后最多三位，不超过 `100%` 且大于 0（`0%` 是错误）。当某个方法在最近 5 个完整秒内失败调用的占比严格高于该限值，并且失败调用至少有两个时，运行停止；各方法分别判断，停止行会写出方法名。失败指除 `success` 和 `aborted` 之外的任何类别；没有发出的调用不计入。窗口按调用结束所在的秒计算，每秒检查一次，当前这一秒不在窗口内，爬升和预热在内。卡死的目标最早在第一个以超时结束的调用之后才能被发现，大约是 `timeout` 加 5 秒窗口。停止是软停止，和 Ctrl-C 一样：退出码 3，`incomplete`；它优先于 `pass`（此时 `pass` 为 `unknown/incomplete`），而 `pass` 和 `stop_on_errors` 相互独立。`100%` 表示关闭：报告打印 `stop_on_errors: off (100%)`，该键通过校验但什么也不停止。省略则完全不观察。`app.mode: real` 必须有它（搜索除外）；与 `load.breakpoint` 同用是错误，搜索有自己的 `breakpoint.errors_limit`。 |
| `load.calls[].method` | 方法全名：`package.Service/Method` |
| `load.calls[].rps` | 该方法每秒的请求数 |
| `load.calls[].duration` | 施压时长：`30s`、`5m`、`1h` |
| `load.calls[].stages` | 代替 `rps` 和 `duration` 的负载曲线：`{duration, from, to}` 的列表，三个键都必填。见“负载曲线：阶段”；未发布 |
| `load.calls[].stages[].duration` | 阶段持续时间；必填，大于 0；未发布 |
| `load.calls[].stages[].from` | 阶段开始时的计划速率，从 0 起的整数；必填；未发布 |
| `load.calls[].stages[].to` | 阶段结束时的计划速率，从 0 起的整数；`from` 和 `to` 不能同时为 0；必填；未发布 |
| `load.calls[].timeout` | 等待应答的时长。省略时为 `2s`。零不会关闭超时，而是错误。短于一小时：`59m59s` 被接受，`1h` 是错误，因为直方图不存一小时及以上的延迟 |
| `load.calls[].data` | 请求体，见[下文](#请求体)。省略时为空消息 |
| `load.calls[].dataset` | 用请求体文件代替 `data`，见[下文](#每次调用不同的请求dataset)。不能与 `data` 同时使用 |
| `load.calls[].dataset_format` | 文件格式：`jsonl`（默认）或 `csv`。需要 `dataset`，文件扩展名不决定格式。 (未发布) |
| `load.calls[].dataset_order` | `file`（省略时）或 `random`：文件中请求的顺序；为每个请求抽取一条记录的顺序见下文。需要 `dataset` |
| `load.calls[].dataset_weights` | 0 到 9007199254740991 的整数列表，按文件顺序每条记录一个数字——如 `[3, 0, 1]`。第 `i` 条记录发出的次数是权重为 1 的记录之 `weight[i]` 倍；`0` 让该记录不被使用。总和须在 1 到 9007199254740991 之间。需要 `dataset_order: weighted`；未发布 |
| `load.calls[].dataset_seed` | 0 到 9007199254740991 的整数，固定随机顺序。需要 `dataset_order` 为 `random`、`weighted` 或 `zipf`。省略时自行选取并在报告中输出 |
| `load.calls[].dataset_reuse` | `true`（省略时）或 `false`：为 `false` 时，整个进程中没有任何一条记录会发出两次。需要 `dataset` |
| `load.calls[].templates` | `true` 或 `false`（省略时为 `false`；写了键却没有值是错误）：在 `data` 中启用占位符 `{{uuid}}` 和 `{{seq}}`，见[下文](#会变化的请求模板)。至少需要一个占位符——在它自己的 `data` 中，或在带 `templates: true` 的步骤的 `data` 中；不能与 `dataset` 同用。 |
| `load.calls[].scenario` | 场景名称：调用本身成为第 1 步，后面跟着 `steps`。需要 `steps`，反之亦然。名称不能为空，报告中原样打印；不能与某个方法同名。见[下文](#场景调用之后的步骤) |
| `load.calls[].iteration_pass` | 可选的场景整次迭代限值，从计划开始到最后一个已执行步骤结束。仅与 `scenario` 一起使用，不支持断点搜索。 (未发布) |
| `load.calls[].iteration_pass.p50`、`load.calls[].iteration_pass.p99` | 对应整次迭代延迟百分位的上限：小于 1h 的正整数微秒值。 (未发布) |
| `load.calls[].iteration_pass.errors` | 设置迭代限值时必填；测得的失败迭代所占比例上限，用百分比表示。不含预热。 (未发布) |
| `load.calls[].steps` | 调用之后的非空步骤列表。步骤的任何键，除下列键外，暂不支持——是错误 |
| `load.calls[].expect` | 检查此调用的一元响应字段；所有规则都必须通过。 (尚未发布) |
| `load.calls[].extract` | 字典 `名称: 路径`：取自这个调用应答的值，其后的步骤把它们读作 `{{extract.<name>}}`，见[下文](#extract较早应答中的值)。只用于带 `steps` 的调用；名称为 `[A-Za-z_][A-Za-z0-9_]*`，在场景内唯一，并被后面的某个步骤读取。不能是 null，也不能为空 |
| `load.calls[].steps[].method` | 步骤的方法，完整名称；必填。在压测前检查，与调用的方法一样 |
| `load.calls[].steps[].timeout` | 等待步骤应答的时长，同 `load.calls[].timeout`；省略时为 `2s`，而不是调用的超时 |
| `load.calls[].steps[].data` | 步骤的请求体，写法同 `load.calls[].data`（见[下文](#请求体)），并在压测前按步骤自己的方法检查；字段有误是配置错误，与调用相同。省略时为空消息。其中的 `{{…}}` 仅在 `templates: false` 或调用没有 `templates: true` 时是文本；见下一行。需要 reflection，或 `app.proto` / `app.protoset`，与调用的 `data` 相同 |
| `load.calls[].steps[].templates` | `true` 或 `false`（键没有值，以及除 `true`/`false` 之外的任何值，都是错误）：`true` 在步骤的 `data` 中启用 `{{uuid}}` 和 `{{seq}}`，见[下文](#步骤中的模板)。需要调用有 `templates: true`，且步骤的 `data` 中有自己的占位符。省略时：请求体是普通的，而带 `templates: true` 的调用的 `data` 中的花括号是错误：在步骤上写 `templates: true`，或写 `templates: false` 让花括号按文本发出 |
| `load.calls[].steps[].dataset` | 用请求体文件代替步骤的 `data`，见[下文](#步骤中的-dataset)。读取和检查方式与调用相同，按步骤自己的方法。不能与步骤的 `data` 以及 `templates: true` 同用 |
| `load.calls[].steps[].dataset_format` | 文件格式：`jsonl`（默认）或 `csv`。需要 `dataset`，文件扩展名不决定格式。 (未发布) |
| `load.calls[].steps[].dataset_order` | 步骤记录的顺序或选择分布，见步骤中的 dataset。需要步骤的 dataset。 |
| `load.calls[].steps[].dataset_weights` | 权重列表，规则与调用相同。仅用于带 `dataset_order: weighted` 的步骤；未发布 |
| `load.calls[].steps[].dataset_seed` | 随机选择的种子（0 到 9007199254740991），规则与调用相同。 |
| `load.calls[].steps[].expect` | 同样的规则，检查当前步骤自己的响应。 (尚未发布) |
| `load.calls[].steps[].extract` | 同 `load.calls[].extract`，针对步骤自己的应答：下一个步骤把这些名称读作 `{{extract.<name>}}`，见[下文](#extract较早应答中的值)。一个名称在场景内只取一次：由调用或某一个步骤取 |
| `load.calls[].steps[].pass` | 步骤自己那一行的限值，键同 `load.calls[].pass`（见[下文](#pass-限值)）；调用自己的 `pass` 评判第一个步骤，不会传给其他步骤。延迟限值须低于该步骤的超时，`p999` 取调用的 `rps` 和 `duration` |
| `load.flows` | 流程列表：各部分有自己的 `rps`，通过池互相传递值，见[下文](#流程各有自己速率的部分)。未设置——没有流程。不能与 `load.breakpoint` 同用 (未发布) |
| `load.flows[].name` | 流程名，打印在报告里；必填，非空，在各流程中唯一 (未发布) |
| `load.flows[].pools` | 字典 `池名: {max_records, consume}`。`max_records`——池保留的记录数（未设置——`10000`，最多 `1000000`；池满时新记录替换最旧的）。`consume: true` 每条记录只给出一次，未设置——`false`，记录可重复使用。没有任何部分写入或读取的池是错误 (未发布) |
| `load.flows[].parts` | 非空的部分列表。部分是带自己速率的普通调用，在报告里是单独的一行 (未发布) |
| `load.flows[].parts[].method` | 该部分的方法，全名；必填。在加压前检查，与调用的方法相同 (未发布) |
| `load.flows[].parts[].rps` | 该部分的速率，每秒调用数，同 `load.calls[].rps` (未发布) |
| `load.flows[].parts[].duration` | 该部分运行多久，同 `load.calls[].duration` (未发布) |
| `load.flows[].parts[].start_after` | 从运行开始计算的延迟（如 `250ms`，默认为 `0s`）。整个部分及其爬升阶段一起后移，持续时间不变。开始之前不会调度请求。预热仍从整个运行开始计时。 若延迟使所有方法的逐秒计数器需要额外预分配超过 64 MiB，则拒绝该配置。 (未发布) |
| `load.flows[].parts[].timeout` | 等待响应多久，同 `load.calls[].timeout` (未发布) |
| `load.flows[].parts[].templates` | `true` 打开 `data` 中的占位符；带 `take` 的部分必填 (未发布) |
| `load.flows[].parts[].data` | 该部分的请求体，写法同 `load.calls[].data`；带 `take` 的部分在其中读取 `{{take.<别名>.<字段>}}` (未发布) |
| `load.flows[].parts[].put` | 字典 `池: {字段: 路径}`：成功响应后，该部分把响应的这些字段（路径同 `extract`）作为一条记录放入池。值超过 256 字节是该调用的错误，记录不保存。所有写入同一个池的部分必须写相同的字段 (未发布) |
| `load.flows[].parts[].take` | 字典 `别名: 池`：每次调用前，该部分对每个别名从池中取一条记录（同一个池的两个别名得到不同的记录），并以 `{{take.<别名>.<字段>}}` 读取其字段。找到的记录不足的 tick 不发送任何内容，并计入报告 (未发布) |
| `load.calls[].pass` | 运行要通过必须满足的限值：`p50`、`p90`、`p95`、`p99`、`p999`、`errors`，见[下文](#pass-限值)。省略时没有限值 |
| `load.breakpoint.from` | 崩溃点搜索第一级的速率，每秒调用数。从 1 起的整数；小数是配置错误（`rps must be a whole number of requests: 100.5`）。必填：缺少或小于 1 时报 `invalid breakpoint: breakpoint.from: breaking-point plan: from 0, want at least 1 rps`，退出码 1。第一级必须测得至少 100 个调用，即 `from` × (`hold` − `settle`)，否则在加压前报 `invalid breakpoint: the first step measures 8 calls, a p99 needs 100: raise from, hold or lower settle`。配合 `app.mode: real`，爬升从 0 到 `from` |
| `load.breakpoint.to` | 速率高于它就不再有级。整数，不小于 `from`（等于 `from` 即只有一级）。必填：缺少或低于 `from` 时报 `invalid breakpoint: breakpoint.to: breaking-point plan: to 50 is below from 100`，退出码 1。搜索走到最后一级且它撑住了，结果为 `held_all` |
| `load.breakpoint.factor` | 下一级 = 上一级 × `factor`，取整后不小于上一级 + 1。大于 1 的数（`1.25`）。没写且没有 `step` 时为 `1.25`。不能与 `step` 同用。错误：`factor 1, want over 1` 和 `factor and step both set; set one`，退出码 1 |
| `load.breakpoint.step` | 下一级 = 上一级 + `step` 每秒调用，代替 `factor`。大于 0 的整数（`0` 视为没写）。没写时各级按 `factor` 增长。不能与 `factor` 同用。小于 0 时报 `step -5, want over 0`，退出码 1 |
| `load.breakpoint.settle` | 每一级开头这么长的时间不计入该级的判定，如同预热。带单位的时长（`2s`）：不带单位的数字是配置错误。必须严格小于 `hold` 的一半，否则 `settle 5s, want under half the hold 10s`，退出码 1。省略时为 `0s`，该级从第一秒起就被测量 |
| `load.breakpoint.hold` | 一级的时长。带单位的时长（`10s`），大于零。必填：缺少时报 `no hold`，退出码 1。有多少级、搜索最坏要多久，stderr 在第一级之前打印：`breakpoint: up to N steps, at most T` |
| `load.breakpoint.p99_limit` | 某级的 p99 明确高于这个限值时，该级崩溃。带单位的时长（`200ms`），大于零；小于零时报 `invalid breakpoint: breakpoint.p99_limit -1s, want positive or left out`，退出码 1。省略（或 `0s`）时，该级在拐点处崩溃：p99 比撑住的各级中最好的 p99 高出三倍以上 |
| `load.breakpoint.errors_limit` | 形如 `1%` 或 `0.5%` 的百分数，小数点后最多三位，不超过 `100%`。失败调用占比超过它时，搜索的这一级就崩溃；恰好等于它则算撑住。省略时为 `1%` |
| `load.breakpoint.pass` | 崩溃点搜索的限值：`held_rps`，见[下文](#pass-限值)。省略时没有限值 |
| `export.prometheus.listen` | 运行在加压期间提供 `/metrics` 的 `host:port`，见[下文](#prometheus-指标)；端口 `0` 取一个空闲端口，选中的地址会打印到 stderr。没有默认值：地址来自这个键或 `-metrics-listen`，只写 `export.prometheus` 而两者皆无是错误。示例：`127.0.0.1:9464`。**`:9464` 会在所有网卡上开放端口且没有密码**，响应体中有方法名和你的 `labels`。写了键却没有值是错误。不能与 `load.breakpoint` 和 `-dry-run` 同用。 |
| `export.prometheus.linger` | 运行结束后，端点继续提供最终数值多久，好让最后一次抓取看到它们。省略时为 `15s`；`0` 表示不保留。**`15s` 会拖延每次运行的退出，在 CI 中请设为 `0`。** 写了键却没有值是错误。只能与 `export.prometheus.listen` 或 `-metrics-listen` 一起使用。 |

配置严格解析：字段名拼写错误会报错并给出行号，取值错误会报错并给出调用的序号和方法，而不是以空负载
运行。`rps` 是整数：`10.5` 会被拒绝，而不是悄悄取整为十。`warmup` 必须短于每个调用，否则该调用
不会剩下任何被测量的请求。

**超时与在途上限。** 如果服务挂起，每个方法在超时触发前会有 `rps × timeout` 个请求在途，另加余量：
窗口边缘的一个请求，以及 `rps × 100 ms`，用于压测机在截止时间稍后才释放名额的情况。各方法之和不得
超过 `-max-in-flight`（默认 5000）。这会在启动前检查，错误信息会给出两条出路：多大的超时能放得下，
需要多大的上限。这样挂起的服务不会触及上限：运行会走到结束，报告会说明有多少调用在超时内没有得到
应答，以及目标在哪次发出的调用之后不再应答。如果上限仍被耗尽，说明有名额被占用超过截止时间 100 ms
以上——原因在压测机（CPU 不足）或发送方，报告会判定运行无效。同时报告会输出当时有多少名额被占用
超过了截止时间。

## Pass 限值

调用下的 `pass` 规定运行在什么取值下算通过：

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

所有键都在 [`examples/pass.yaml`](../../examples/pass.yaml) 中，搜索的限值在
[`examples/breakpoint.yaml`](../../examples/breakpoint.yaml) 中。

| 键 | 限值 |
|---|---|
| `p50`、`p90`、`p95`、`p99`、`p999` | 延迟不超过限值：带单位的时长（`200ms`），整数微秒，大于零，小于该调用的 `timeout`，且小于一小时。旁边必须有 `errors`：否则立即拒绝调用的目标也能通过延迟限值。`p999` 需要 1000 个被测量的调用：`rps` ×（`duration` − `warmup`） |
| `errors` | 失败调用的占比不超过限值：带 `%` 的百分数（`1%`、`0.5%`），小数点后最多三位，不超过 `100%`。不带 `%` 的数字不会被猜测。`errors: 100%` 会关掉失败检查，这时延迟限值就毫无价值 |
| `breakpoint.pass.held_rps` | 搜索必须至少守住这么多每秒调用。整数，且是搜索计划中的某一级。调用下的 `pass` 不能与 `load.breakpoint` 同时出现 |

`pass` 写错的配置会在启动前报错（退出码 1），而不是不做检查就运行。空的 `pass: {}` 同样报错。

在场景中，`pass` 也可以写在步骤下面，而调用自己的 `pass` 判定头部：规则见
[场景](#场景调用之后的步骤)一节（场景中的 `pass`）。

**每个限值都有一个结论**：`pass`、`fail` 或 `unknown`。报告会输出 `Thresholds:` 块，给出最差的结论，
并为每个限值一行；JSON 中是 `thresholds` 字段。

| 结果 | 退出码 |
|---|---|
| 所有限值都是 `pass` | `0` |
| 已结束的运行没达到某个限值（`fail`） | `4`，`outcome` 仍为 `complete` |
| 没有 `fail`，但某个限值无法判定（`unknown`） | `2`，`invalid_reasons` 含 `thresholds_undecided` |
| 运行无效或被停止 | `2` 或 `3`，与没有限值时相同：限值不改变它们 |

未达标比未判定更重：同时有 `fail` 和 `unknown` 时，退出码为 `4`。

当数字不可信或缺失时，限值为 `unknown`；原因来自封闭列表：`incomplete`（运行被停止）、`invalid`
（运行无效）、`few_observations`（百分位未被测量）、`run_limit`（搜索触及运行自身的上限）、
`generator`（压测机来晚了）、`stream`（调用在等空闲的 stream）、`client_errors`（起决定作用的是
客户端自己的失败，而不是目标的）、`nothing_sent`（一个调用也没发出）、`censored`（尾部有在超时内没有
应答的调用：该值只是下界，且不高于限值）。

- 延迟按纳秒比较，取该百分位所在直方图桶中的最小值：报告和 JSON（`value.ns`）给出的是桶的上沿，
  最多高出 0.1 %。只有这个最小值高于限值时才算超限，所以恰好在限值上的调用算通过，尽管打印的值可能
  略高于限值（100.008 ms 对 `p99: 100ms`：`pass`）。自行把 `value.ns` 与限值比较的脚本，在这个边界上
  可能与结论不一致。`fail` 旁边的 `value.us`（截断到微秒）可能等于 `limit_us`。高于限值的下界算
  `fail`：真实值还要更大。两个边界均由 `pkg/metrics` 中的测试
  `TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent` 保持在 0.1 % 以内：桶边缘最大到一小时，
  最差误差 0.0977 % — [测量](../measurements.md)。
- 占比统计所有失败的调用，以及因没有连接而未发出的调用，除以所有被统计的调用。对 `fail` 只计由目标
  决定的失败：被客户端拒绝的请求、客户端错误和错误的响应都说明不了目标。
- 限值那一行绝不与其结论矛盾：如果四舍五入到三位有效数字的值会落在所输出限值的错误一侧，就输出精确值。
  在 FAIL 旁边，取下面三者中第一个高于限值的：三位有效数字；整数微秒的值（四舍五入到最近；下界向下取）；
  精确到纳秒的值（限值为 `100us` 时为 `100.4us`）。FAIL 旁边的占比四舍五入到最近，不向上取：在小数点后
  1、2、3 位中取第一个使数字高于限值的（限值为 `1%` 时为 `1.004%`）；三位也不够时，输出 `> ` 加上按原样
  书写的限值（`> 1%`）。

## 访问服务

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # 路径相对于配置文件
  cert: certs/client.pem
  key: certs/client.key
  server_name: payments.internal
  metadata:
    authorization: Bearer ${PAYMENTS_TOKEN}
    x-api-key: ${PAYMENTS_KEY}
```

**机密。** `${NAME}` 由环境变量填充，也可以出现在值的内部：`Bearer ${TOKEN}`。变量未设置或设置为
空都是启动前的错误，并会指出变量名。否则 `Bearer ` 会不带 token 发出，运行会显示 100% 的失败并
归咎于目标。要原样写出 `${`，把美元符号写两次：`$${`。单个 `$` 保持原样。替换只在 `app.metadata`
中生效：在 `data`、`target` 和其他字段中，`${NAME}` 按原样发出。请求头没有对应的命令行参数，因此
token 不会出现在 `ps` 或 shell 历史中。工具不会在任何地方输出请求头的值：报告中、运行期间、错误
信息中都不会。

**来自文件的 token。** `${file:PATH}` 会被替换为文件的内容，也可以出现在值的内部：
`Bearer ${file:token.txt}`。PATH 是到第一个 `}` 为止的全部内容，按原样书写，不含 `${NAME}`，也不含
`~`；相对路径从配置文件所在目录算起。恰好裁掉文件末尾的一个换行，空格保留。空文件、内部有换行、
超出可打印 ASCII 的字节、超过 64 KiB 的文件、目录，以及无法读取的文件，都是错误；错误信息会点名
请求头和文件，绝不输出值。`user-agent` 不能来自文件。不检查文件的权限。`-fake` 不读取文件，dry run
会在原本放值的地方打印 `${file:PATH}`。

设置 `app.metadata_refresh` 后，运行期间会按这个间隔重新读取文件，新值随读取之后发出的调用一起
发出；读取之前已在途的调用和已打开的流仍用旧值。读取失败不会生效：最后一个好的值继续使用，运行
继续，退出码不变。第一次读取失败时 stderr 给出一行；报告统计全部：
`metadata refresh: every 5m0s, 12 reads, 3 changed, 0 failed`，有失败时则是
`…; the last good value stayed in use; last error: …`。计数从连接起算，包括 reflection。过期的 token
会表现为目标返回的 `Unauthenticated`：长时间运行请设置 `load.stop_on_errors`。请像 Kubernetes 和
gcloud 那样原子地写入 token（rename）：就地改写的文件可能被读到写了一半的内容，半个 token 仍是可打印
ASCII，目标会回答 `Unauthenticated`，这会显示在报告里。

**请求头。** 名称转为小写，HTTP/2 本来也是这样传输的。以下是启动前的配置错误：以 `grpc-` 开头的
键（gRPC 保留）、`:path` 之类的伪请求头、`content-type` 和 `te`（由传输层自己写入）、
`connection`、`keep-alive`、`proxy-connection`、`transfer-encoding`、`upgrade`（HTTP/2 中没有这些）、
超出可打印 ASCII 的值。`user-agent` 是允许的：目标只会看到一个请求头，即你的值，后面跟着
` grpc-go/<版本>`。启动前的方法检查也会带上同样的请求头和证书。如果设置了请求头而目标对检查返回
`Unauthenticated`，运行不会开始：“target rejected credentials”。`PermissionDenied` 不会阻止运行：
token 已被接受，可能可以用于调用，只是不允许访问 reflection；这些方法会被标记为未检查。没有请求头时
返回 `Unauthenticated` 也不会阻止运行，并有提示：“target requires credentials; app.metadata is not
set”。

**二进制请求头** (未发布)。以 `-bin` 结尾的键（大小写不限）的值写作 Base64：标准字母表，带 `=` 填充，
不含空格和换行；目标收到解码后的字节。空字符串表示零字节的请求头。

```yaml
app:
  metadata:
    X-Trace-Bin: "AP+A"
    x-context-bin: "${TRACE_CONTEXT}"
```

先拼出完整的值（文本、`${NAME}`、`${file:PATH}`），再解码一次。其他写法，例如缺少填充的 `AQ`、`_w==`
或带空格的值，是连接之前就报出的配置错误，并指明键名；启用 `metadata_refresh` 时则算一次读取失败，继续使用
上一组正确的请求头。文件规则保持不变：空文件是错误。`-dry-run` 的元数据行显示 `x-trace-bin: <binary>`；
回显该值（解码后或 Base64 形式）的响应或消息中，该处显示 `<binary>` 或 `${NAME}`。

**证书。** `ca` 替换系统根证书，而不是追加。对目标证书的校验无法以任何方式关闭。`server_name`
只改变用来校验证书并写入 SNI 的名称；`:authority` 仍是 `target` 中的地址。不支持带密码的私钥：
请事先解密。

**虚拟主机。** `authority` 设置每个连接上每次调用（包括反射）的 `:authority`。该名称不会被解析，也不会被拨号：
连接仍然指向 `target`。启用 TLS 时必须设置 `server_name`，证书只按它校验。ingress 监听 `127.0.0.1:50051`，
并按 `orders.example.test` 路由（未发布）：

```yaml
app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  authority: orders.example.test
```

**连接。** 默认压测机对一个地址保持一条连接。如果 DNS 返回多个地址，或目标位于 L4 负载均衡器
之后，只有一个后端承受负载，报告不会显示这一点。`app.connections: N` 打开 N 条连接。
DNS 解析为 M 个地址的名字在启动前解析一次，第 i 条连接使用第 i mod M 个地址：三条连接对两个
地址是两条加一条。不为目标提供服务的地址（`localhost` 解析到 `::1`，而服务只监听 `127.0.0.1`）会
中止启动并在错误中点名：请改用它的 IP。报告中的块按连接给出地址、调用数、失败比例和 p99，名字
背后的宕机或缓慢的后端不会被平均掉。调用不会重试。
服务下发的 service config 会被忽略：其中的重试和负载均衡策略不会生效。应用这些策略的生产客户端
会看到不同的类别和 p99。

**连接空闲。**`app.idle_timeout` 是一条连接上多久没有任何调用后客户端就关闭它；下一次
调用会重新打开连接并等待它就绪。省略时——30 分钟，grpc-go 的默认值。这个键是一个时长（`50s`、
`1m30s`），不小于 `1s`：`0s` 和负值都是错误（没有关闭这一说，把键去掉即可），裸数字也是错误。它不能
短于 `-connect-timeout`（默认 10s）：否则空闲定时器会掐断第一条连接；这是启动前的错误，`-dry-run`
也一样。配合 `-fake` 时这个键会被接受但不起任何作用。请把它设到目标前面的代理或负载均衡器的空闲
上限之下：ALB、nginx 和 envoy 各有自己的上限，请检查相应设置。否则代理会悄悄关闭连接，客户端只有在
下一次调用时才会发现。设置 `connections: N` 时，每条连接有自己的定时器，调用轮流进行，所以一条连接
得到 1/N 的调用，其上的空闲间隔是 N 倍长。设置 `connections: 1` 且地址来自 DNS 名字时，退出空闲状态
会重新解析名字，可能落到另一个地址上。该值打印在 `settings:` 行中（`idle_timeout 50s`），在 JSON 中是
`settings.idle_timeout_us`。

报告在 `notes` 的两行中说明连接是如何关闭的：`closed with no call on it:` 对应上面没有任何调用就被
关闭的连接，分为被我们的 `app.idle_timeout` 关闭的和被对端或网络关闭的；
`closed while calls were on it:` 对应上面还有调用时被关闭的连接。为零的部分不打印，如果没有任何关闭
就没有这一行。省略这个键时，我们的关闭记作 `by the default idle timeout 30m0s`。对端在发出哪怕一个字节之前就关闭的连接（被拒绝的
连接、失败的握手）不计入任何计数；而在还有调用时被要求收尾（GOAWAY）的连接，无论关闭和调用结束谁先
谁后，都算作上面有调用时被关闭。对于对端关闭的情况，这一行会给出发生关闭前最短的空闲时间，并建议设
一个低于它的值：`set app.idle_timeout below 59s`。只有当低于它的值能被接受时才给出建议：舍入后的空闲
时间大于 `1s` 且大于 `-connect-timeout`，而我们自己的 `app.idle_timeout` 还没有低于它；否则没有建议。
数字向下舍入，使建议不会高估上限。同样的计数也在 JSON 中：运行是 `connections.closed_*`，搜索是顶层的
`closes`（整个搜索一份计数，`breakpoint.runs` 中没有）。

**Keepalive**（未发布）。一次调用可能几分钟收不到任何数据；ping 让客户端能在这段静默中发现已经失效的连接。ping 会增加流量，对端也可能关闭 ping 过于频繁的连接。

```yaml
app:
  keepalive:
    time: 6m
    timeout: 20s
    permit_without_stream: false
    server_min_time: 5m
```

不写该块则一切不变。块内 `time` 必填；时长必须带单位且为正数；`time` 小于 `10s` 或小于 `server_min_time` 是启动前错误（`-dry-run` 同样如此），错误信息会给出实际采用的最小值。`server_min_time` 是你对服务或代理策略的声明：它不会发送出去，也无法验证。默认值 `5m` 是 grpc-go 服务器的默认值。

默认情况下，没有调用的连接不发 ping。设置 `permit_without_stream: true` 之前，请确认对端允许无调用时的 ping：grpc-go 服务器默认不允许。`app.idle_timeout` 仍然生效，可能在第一次 ping 之前就关闭连接。`app.keepalive` 作用于所有承载压测流量的连接；经由这些连接的 reflection 请求与之共用。

如果对端回复带 `too_many_pings` 的 GOAWAY `ENHANCE_YOUR_CALM`，文本报告会提示一次对端拒绝了 ping 策略（搜索的 JSON 中也在 `notes` 里），即使客户端已经重连。被拒绝后，grpc-go 会把后续连接的 ping 间隔加倍，因此本次运行并不会保持你写的 `time`。请增大 `time`、关闭 `permit_without_stream` 或删除该块。其他关闭原因和 ping 超时不会产生这一行。

**启动前的错误。** 运行前能知道的一切都意味着退出码 1，且不会向目标发出任何调用：文件不存在或
不是 PEM、证书与私钥不匹配、目标证书过期或不包含该地址（提示：`server_name`）、目标在握手后立即
关闭连接（它不接受客户端证书）、开启了 TLS 而目标没有，或者相反。

## 请求体

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
        currency: USD                         # 枚举——按名称
        filter:
          since: "2026-01-01T00:00:00Z"       # google.protobuf.Timestamp
```

`data` 是按消息结构书写的普通 YAML。工具通过 server reflection 从服务获取结构；不需要 `.proto`。
请求体在启动前构建一次，其中的任何错误——未知字段、类型错误、不存在的方法——都会立即暴露，并给出
方法名和字段名，早于第一个请求。没有 `data` 时发出空消息，这样的方法不需要 reflection。

**每个方法一个请求体。** 一个方法的每次调用都使用同一份 `data`。对于带幂等键的写操作，这意味着
第一次调用创建记录，之后每次调用都走重复请求的路径：目标返回它已保存的应答。测到的是这条路径，
而不是创建记录。要让每个请求带新的键，用 `templates: true` 和 `{{uuid}}`（见[下文](#会变化的请求模板)）；
每次换一组字段，用 [dataset](#每次调用不同的请求dataset)。

取值规则是 protobuf 的标准 JSON 规则（`protojson`）：

- 字段名可以用 `.proto` 中的写法（`wallet_id`）或其 JSON 形式（`walletId`）；
- 枚举按名称；`Timestamp`、`Duration` 用各自格式的字符串；
- `int64` 和 `uint64` 精确传递，超过 2^53 也一样（snowflake ID、以最小单位计的金额）：数字从不
  经过浮点数；
- 带前导零的数字（`0123`、`007`）是配置错误：YAML 会把它当作八进制。需要前导零——写成字符串
  `"0123"`；
- **`bytes` 用 base64 字符串表示。** `signature: abcd` 不是 `abcd` 这四个字节，而是另外三个
  字节：`abcd` 本身就是合法的 base64，不会报错。四个字节 `abcd` 应写作 `signature: YWJjZA==`。

**方法检查。** 启动前会对照服务检查配置中的每个方法：名称拼写错误或服务没有的方法是第一个请求
之前的错误，而不是一次所有调用都以 `Unimplemented` 失败的运行。如果服务关闭了 reflection，带
`data` 的方法无法启动——错误会明确说明。不带 `data` 的方法没有 reflection 也能运行：没有东西可以
用来检查它，并会有警告说明——运行前在 stderr 输出，并在报告中再写一行。警告会说明为什么无法检查：
reflection 已关闭、拒绝了请求，或根本没有应答。

## 会变化的请求：模板

```yaml
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # int64 字段：请求的序号
        idempotency_key: "key-{{uuid}}"    # 字符串：每个请求一个新的 uuid
        comment: "load-{{seq}}"
```

`templates: true` 在 `data` 中启用两个占位符：`{{uuid}}` 是随机的 4 版 uuid，小写，36 个字符；
`{{seq}}` 是该调用的请求序号，从 1 开始。其他任何 `{{...}}`（`{{nope}}`，或带空格的 `{{ uuid }}`）
都是配置错误，并给出字段路径。没有 `templates: true` 时，花括号按文本原样发出。写了
`templates: true` 却一个占位符都没有，同样是错误。请求体按每个请求构建，在它的计划时刻之后；
构建所花的时间计入启动延迟。

其他占位符，必须按原样书写（不能有空格；写错的，例如 `{{int:5:1}}`，是配置错误）：

| 占位符 | 请求得到什么 | 用在哪里 |
|---|---|---|
| `{{seq+1000000}}` | `seq` 加偏移量（1 到 2^62）：偏移量不同的生成器不会重复号码 | 同 `{{seq}}` |
| `{{int:1:100}}` | 1 到 100 的随机整数，两端都包含；数值范围 -2^63 到 2^63-1 | 字符串，或能容纳整个范围的数字字段 |
| `{{str:16}}` | 16 个随机字符 `a-z`、`A-Z`、`0-9`；长度 1 到 1024 | 字符串 |
| `{{now}}` | 请求的 UTC 时间，`2026-01-31T12:00:00Z` | 字符串 |
| `{{now:unix}}`、`{{now:unixms}}` | 自 1970 年起的整秒或整毫秒 | 字符串，或 64 位数字字段 |

随机值不是保密的：不要把它们当作密钥或密码。在 32 位字段中，偏移量会占用它的空间：`int32` 里的 `{{seq+1000}}` 最多容纳 2147483647 − 1000 个请求，偏移量与字段一样大则是错误。

- **占位符要加引号。** `'{{seq}}'` 是字符串；不加引号时，YAML 把 `{{` 读作映射的开头，
  这是 YAML 解析错误。
- **字符串**接受文本中任意位置、任意深度的占位符（嵌套消息、`repeated`、`map` 的值）。同一个请求体
  里的两个 `{{uuid}}` 是两个不同的值；`{{seq}}` 在一个请求里处处相同。字符串字段里只有 `"{{seq}}"` 的值是文本。
- **数字**只接受带引号的整个 `"{{seq}}"`、`"{{seq+N}}"` 或 `"{{int:MIN:MAX}}"`（64 位字段里还可用 `"{{now:unix}}"`）；`int64` 精确送达。数字里放 `{{uuid}}`、`{{str:N}}`，或在占位符周围加文本，都是错误。
- **其余都是错误**，给出方法和路径 `data.<字段>`：`bool`、枚举、`bytes`、`float`/`double`、
  消息字段、well-known 类型（`google.protobuf.*`）、`map` 的键。
- **`seq` 每次运行都从 1 开始**，`-dry-run` 也是（它发送第 1 号请求）。它统计交给发送方的请求，
  爬坡和预热也算在内；搜索中计数贯穿所有步骤。要跨运行唯一的键，用 `{{uuid}}`，不要用 `{{seq}}`。
- **32 位字段**（`int32`、`sint32`、`sfixed32` 最大 2147483647；`uint32`、`fixed32` 最大 4294967295）
  不会悄悄回绕：计划发出的请求数超过字段所能容纳时，在第一个请求之前就被拒绝（退出码 1，
  信息中给出方法、上限和请求数）。若序号仍然到达上限（搜索的某一步），该请求不会被构建，
  运行像 Ctrl-C 一样平稳结束（退出码 3，`stop_reason: seq_overflow`），报告照常打印。
  请把 `{{seq}}` 放进 64 位数字或字符串。
- **`-fake`** 只计数，不构建请求体（空消息，不报错）；占位符的语法在那里同样会检查。

方法行下面，报告会写 `data: templated, seq uuid (last seq 7, ramp and warm-up counted)`。
在 JSON 中它是 `methods[].templates`，一个**对象** `{"placeholders": ["seq", "uuid"], "last_seq": 7}`，
而不是列表；`null`——该调用没有模板。

### 步骤中的模板

场景步骤用它自己的 `templates: true` 启用占位符；调用也需要 `templates: true`，
因为计数器在调用上。

```yaml
    - method: orders.v1.OrderService/Create
      rps: 100
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"
      scenario: create-and-pay
      steps:
        - method: orders.v1.OrderService/Pay
          templates: true
          data:
            order_id: "{{seq}}"
            payment_key: "{{uuid}}"
```

- **整个迭代共用一个 `{{seq}}`。** 同一次迭代的调用和每个步骤带同一个数字：“订单 5 已创建，订单 5
  已支付”。计数器每发出一次迭代前进一次，而不是每个步骤一次。`{{uuid}}` 每次构建请求体都是新的，
  所以两个步骤不会共用同一个。
- **规则与调用相同：** 未知的 `{{…}}` 或键中的花括号是错误，附路径 `load.calls[i].steps[k].data…`；
  占位符放不进去的字段，是启动前的错误，附步骤的方法及其位置；没有自己占位符的步骤写
  `templates: true` 是错误。
- **调用可以为了它的步骤而成为模板调用：** 调用的 `templates: true` 会统计其步骤的占位符，
  所以此时调用自己没有占位符也是允许的。
- **在带 `templates: true` 的调用上，没有 `templates` 键的步骤中的花括号**是错误：多半是想写成模板。
  `templates: false` 让它们按文本发出。调用没有 `templates: true` 时，步骤中的花括号是文本。
- **步骤中的 32 位字段**同样守住它的上限。调用的上限取其 `data` 和各步骤中最窄的；启动前的拒绝，以及
  关于被上限停止的运行的那一行，都会点出字段最窄的步骤（`steps[k]`）。JSON 中的 `seq_overflow.method`
  仍然是调用的方法。
- **步骤的请求体在 worker 中构建**，在上一个步骤结束之后；构建所花的时间计入该步骤的启动延迟。
  `-dry-run` 发送场景的一次迭代：调用，然后按顺序发出它的各步骤（见「压测前检查」）。

### 检查一元 RPC 的响应内容 (尚未发布)

gRPC 返回 `OK` 并不保证内容正确。在调用或场景步骤的 `expect` 中指定 protobuf 字段路径。标量按类型和值比较，不会将字符串转换为数字。枚举接受精确名称或已声明的数值。用 `not_empty: true` 检查字符串、字节串、列表或映射是否非空。`regex` 使用 Go 正则表达式查找子串，不进行 Unicode 规范化；要匹配整个字符串，请使用 `^` 和 `$`。

可选字段或中间消息缺失时，检查失败。对于无法区分缺失状态的 proto3 标量，按默认值比较。传输失败或响应超过 `app.max_response_size` 时不检查。如果步骤配置了 `extract`，必须先成功提取。检查失败就结束本次迭代，不再发出下一步请求。RPC 延迟不包括检查耗时。

在另一终端运行 `make stand` 后，试试[测试服务示例](../../examples/expect.yaml)。测试服务返回的余额是 1000。将预期金额改为 999，无效响应行下面就会显示 `expect amount equal`。即使一个响应违反多条规则，也只计为一次无效响应。

```sh
leettest -c examples/expect.yaml
```

启动测试服务之前，可先用示例附带的描述符离线检查字段路径：

```sh
leettest check -c examples/expect.yaml
```

### Extract：较早应答中的值

步骤可以发送同一次迭代中较早的应答里带的内容：“创建钱包，然后从它转账”。调用或步骤
用键 `extract` 给它应答中的字段命名，下一个步骤在 `data` 中把它们写成 `{{extract.<name>}}`。

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      templates: true
      data:
        wallet_id: "wallet-{{seq}}"
      extract:
        wallet: wallet_id
        funds: amount
      scenario: pay
      steps:
        - method: wallet.v1.WalletService/Transfer
          templates: true
          data:
            from: "{{extract.wallet}}"
            amount: "{{extract.funds}}"
```

在参考测试台上可直接运行的示例是
[`examples/ru/scenario-extract.yaml`](../../examples/ru/scenario-extract.yaml)（注释为俄文；英文版是
[`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml)）。

- **路径**——沿方法的应答、用点连接的字段名（`balance.amount`——消息的一个字段），每个名称先按 JSON
  名查找，再按 proto 名查找，与查找 `data` 的键的方式相同。它在压测前依据方法的 schema 检查，所以拼写
  错误是附带路径的配置错误，而不是压测中途的坏应答。需要 reflection，或 `app.proto` / `app.protoset`。
- **路径可以指向：** 字符串、bool、任意整数、`float`、`double` 或 enum。不可以：重复字段、map、消息
  （请指明其中一个字段）和 `bytes`，以及穿过重复字段或 map 的路径。路径可以穿过消息。
- **值是文本：** 字符串原样，整数用十进制，bool 为 `true`/`false`，enum 用值的名称（schema 中没有的
  数字用十进制），`float` 和 `double` 用能读回同一个数的最少位数。
- **它填到哪里。** 字符串字段接受夹在其他文本和占位符之间的 `{{extract.<name>}}`。数字字段只接受整个的
  `"{{extract.<name>}}"`，并且只来自总能放得下的整数：同符号且不更宽（`uint32` 放进 `int64`；`int64`
  放进 `int32`、`uint64` 放进 `int64`、有符号放进无符号以及任何 float 都不行）。这样值永远不会被
  截断或回绕，可能出现这种情况的组合在压测前就被拒绝。bool、enum、float 或 bytes 字段和以前一样不接受
  占位符。
- **步骤需要 `templates: true`**（调用也需要），与 `{{seq}}` 相同；没有它的步骤中，`{{extract.<name>}}`
  是文本，而没有人读取的名称是错误，这个错误恰好能抓住这种情况。步骤只能读取较早的步骤（或调用）
  取出的名称：自己的名称、较晚的名称和未知的名称都是错误。
- **值只在一次迭代内有效。** 迭代之间不共享，用到应答的是收到它的那次迭代。没有 `steps` 的调用，没有人
  去读取它的 extract。
- **应答中没有值。** 如果路径指向的字段不在应答中，或应答无法解析，该步骤为 `bad response`：应答到了，
  但客户端无法使用它。迭代到此结束：该步骤在场景块中“在此失败”，后面的步骤没有到达。状态码仍是目标
  发来的 `OK`（在状态码行中是 “sent by the target”，在 JSON 中是 `from_target: true`），错误文本为
  `extract <name>: <path> not in the response`。适用 proto3 规则：值为零的字段不会出现在线路上，视为
  缺失，已设置的 `proto3 optional` 字段除外（此时 `0` 是一个值）。如果同一个字段出现两次，取最后一个。
  如果某个方法的每次调用都这样应答，运行无效，报告会说明 extract 什么也没找到。
- **代价。** 带 extract 的步骤保存它的应答并在 worker 中解析；没有 `extract` 的调用不付出任何代价。
  解析和构建下一个请求体计入该步骤的启动延迟，与任何模板一样。
- `methods[].templates.placeholders` 仍然是 `seq` 和 `uuid`：extract 的名称不会被列出，而仅为它们才成为
  模板的调用会显示空列表。

### 步骤中的 dataset

步骤像调用一样从文件取请求体。

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      scenario: pay-and-check
      steps:
        - method: wallet.v1.WalletService/Transfer
          dataset: transfers.jsonl
          dataset_order: random
          dataset_seed: 42
```

- **文件规则与调用相同：** 默认每行一个 JSON，相对路径从配置文件所在目录算起，每一行在压测前按步骤自己的
  方法检查；错误会指出 `load.calls[i].steps[k].dataset: transfers.jsonl:3`，并且不打印该行内容。
- **步骤在文件中有自己的位置**，与调用的位置分开。它每发出一次迭代前进一次，而不是每到达一个步骤
  前进一次：第 5 次迭代取第五条记录，即使第 4 次迭代在到达该步骤之前就失败了。
- **不能与步骤的 `data` 或步骤上的 `templates: true` 同用。** 文件中的记录不做替换：在带
  `templates: true` 的调用上，含 `{{` 的记录是错误，附行号；在步骤上写 `templates: false`，让花括号
  按文本发出。
- **步骤中的 `dataset_reuse: false` 暂不支持**，`rps` 和 `duration` 也一样。
- **在报告中**，步骤的方法行包含 dataset 和 `methods[].dataset`。JSON 中 `used` 统计分配过的不同记录数，`used_max` 统计单条记录被分配的最多次数；两者都不是到达步骤的次数。

步骤的 weighted 和 zipf（未发布）遵循下文调用的规则：每次发出的迭代进行一次有放回抽取，即使该迭代未到达该步骤。每个步骤都有自己的种子和抽取顺序。对于这两种顺序，文本报告统计分配了记录的迭代；JSON 中的 `used` 为被分配的不同记录数，`used_max` 为同一记录被分配的最大次数。它们不代表步骤实际发出的请求。

## 每次调用不同的请求：dataset

在使用 CSV 文件的调用或步骤上指定格式：

```yaml
      dataset: wallets.csv
      dataset_format: csv
```

```csv
wallet_id,currency
w-1,USD
w-2,EUR
```

首条记录是表头，使用顶层 protobuf 字段名或其 JSON 名称。每个列名必须唯一对应一个字段。此后每条记录对应一个请求。含逗号、双引号或换行的字段要用双引号包裹，字段内的双引号写两次。类型由模式决定：字符串字段中的 `001` 保持不变；十进制整数不会被舍入；布尔值写 `true` 或 `false`；枚举用名称，字节字段用 base64。嵌套字段、列表、映射，以及具有特殊 protobuf JSON 表示的请求类型（如包装类型、Timestamp 或 Any）请用 JSONL。报错显示问题记录或表头起始处的物理行号。文件扩展名不会改变默认的 JSONL 格式。

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
```

`dataset` 是请求体文件，默认每行一个 JSON，形式与 `data` 相同。相对路径从配置文件所在目录算起。第一个
请求用第一行，第二个请求用第二行，用完最后一行后从头再来。空行会被跳过。启动前会读取文件，并把
每一行对照方法的消息进行检查——按 `data` 的规则并通过 reflection；错误会指出行号，如
`wallets.jsonl:3`，但绝不会打印那一行的内容。没有任何请求的文件是错误。

报告在方法那一行下面说明文件用了多少：
`data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`。这是请求交给发送方的次数，而不是
目标看到了什么：在文件中出现两次的请求会发出两次，没有到达目标的调用也会被计入。在崩溃点搜索中，
每一级都从上一级结束的地方继续，这一行统计整个搜索。

`dataset_order: random` 按随机顺序给出请求：每遍文件都是一次新的排列，其中每个请求恰好发出一次，
所以上面的数字不变。这一行此时以 `, random order, seed 42` 结尾。要重复这次运行，把这个数填进
`dataset_seed`（0 到 9007199254740991 的整数）：相同的 seed、文件和请求数量给出相同的顺序。省略时
seed 在启动时选取，每个调用各有一个。

`dataset_reuse: false` 让每条记录最多发送一次，按调用并在整个进程范围内：预热、搜索的每一级和每条
连接都从同一个计数中取记录（两个调用用同一个文件——两个计数）。这一行此时是：
`data: 3 of 3 requests from wallets.jsonl, each at most once`。文件无法覆盖的运行会在发送前被拒绝，
并给出两个数字。搜索需要一条记录而文件中已没有时，像按 Ctrl+C 一样停止（退出码 3）：正在进行的
运行不做判定，报告会指出文件和速率。只限一个进程：记录不会在机器之间共享，停止会让记录保持未发送。

### 按权重选取记录（未发布）

`dataset_order: weighted` 和 `dataset_order: zipf` 为每个请求抽取一条记录，而不是逐行遍历文件：一条记录可能发出
很多次，另一条一次也不发。两者都要求 `dataset_reuse` 省略或为 `true`：为 `false` 时每条记录最多给出一次，这与抽取
相矛盾。对于场景步骤，每次迭代分配一条记录，而不是按实际发送的请求抽取。

`dataset_weights` 是 `weighted` 的权重列表，按文件顺序每条记录一个整数。一条记录发出的次数等于它的权重除以所有
权重之和：三条记录配 `[3, 0, 1]`，第一条占 4 个请求中的 3 个，第二条永不发出，第三条占 4 个中的 1 个。全部相同的
权重给出均匀的、抽后放回的顺序——与 `random` 不同，后者每遍文件把每条记录恰好发出一次。

`zipf` 不需要权重：rank 1 就是文件的第一行，记录的份额随 rank 递减（指数固定为 1）。三条记录的份额是 6/11、3/11
和 2/11。文件除了自身行的次序外从不排序。

两种顺序沿用 `random` 的 seed 规则：`dataset_seed` 固定抽取序列（0 到 9007199254740991 的整数），省略时在启动时
选取并打印出来。相同的版本、文件、顺序、权重和 seed，无论连接数多少，都在序列的同一位置给出同一条记录；一个调用
在预热和搜索的每一级之间保持同一个序列，两个调用各自独立。这一行给出抽取过记录的请求数
（含预热）、文件大小、模式和 seed：
`数据：1200 个请求为有放回抽取，来自 wallets.jsonl（文件记录数：4），顺序 weighted，种子 42`。
它不说明文件中有多少内容发了出去，也不代表目标收到了什么；JSON 中的 `methods[].dataset.used` 和 `used_max`
按记录逐条计数。此时 JSON 中的 `methods[].dataset.order` 为 `weighted` 或 `zipf`，`seed` 为抽取所用的 seed。

权重不是整数、列表长度与文件记录数不符、全为 0 的列表、没有 `dataset_order: weighted` 却写了权重，或者写了模式
却没有权重，都会在发送前终止运行，并指出调用的方法与出错的索引——绝不引用记录的内容。

## 负载曲线：阶段（未发布）

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      stages:
        - {duration: 2s, from: 10, to: 10}
        - {duration: 1s, from: 50, to: 50}
        - {duration: 2s, from: 50, to: 10}
        - {duration: 2s, from: 10, to: 10}
```

`from` 和 `to` 相等时保持速率，不同时线性变化。下一阶段从不同速率开始时立即跳转。示例在 7 秒内计划 150 次请求。每个调用拥有自己的阶段，所有调用同时开始。每阶段计划 `duration × (from + to) / 2` 次请求（时长单位为秒），向上取整，而且每阶段从一个节拍开始，因此短阶段的计划数可能超过写出的速率所暗示的数量。请查看 `planned`。

以下情况在首次发送前以退出码 1 拒绝：空列表、缺少或未知键、`from` 和 `to` 都为 0、负数或小数速率、非正时长、一次运行超过 100 个阶段、`stages` 旁有 `rps` 或 `duration`、非零 `load.ramp`、`load.breakpoint`、`app.mode: real`。`load.warmup` 必须短于每个调用的总阶段时长；它属于已有阶段，并非额外时间。`pass` 只判断各阶段的已测量调用。

场景可以在首个调用上设置阶段。速率表示**每秒迭代数**；每次迭代所有步骤的阶段归属及预热归属均按迭代开始的计划节拍决定。离线检查完整示例，不发送任何请求：

```sh
leettest check -c examples/scenario-stages.yaml
```

报告每个阶段占一行。`planned` 是完整计划；设置预热时，`measured_planned` 仅统计预热结束及之后的节拍（包括恰好位于边界的节拍）。`sent`、`failed`、`samples` 和 p95 不包含预热。若设置了预热，用 `measured_planned - sent`，否则用 `planned - sent` 查看计划内但未发送的测量节拍。请求归属原计划节拍，即使后来才发送或收到回复。`complete` 表示区间已经经过，`partial` 表示在区间内停止，`pending` 表示尚未进入区间就停止；这些状态不表示实际交付或目标容量。方法的 `sent/s` 是测量区间的平均值，并非保持的速率。`*` 表示 p95 样本少于 20，`-` 表示无样本，`>` 表示下界。拒绝的调用及首步未发送的迭代没有延迟样本；删失观测保留下界。

场景的 `started`（JSON 中为 `sent`）统计首步未被标为未发送的迭代，`failed` 统计已启动但既未成功也未中止的迭代，`iteration results` 统计所有已测量的迭代结果，包括首步未发送。p95 使用整个迭代的延迟，而不是各步骤百分位的平均值。单独的 RPC 行保持分开。

JSON（未发布）：普通调用使用 `methods[].profile`，完整迭代使用 `scenarios[].profile`，见“JSON 字段”。

## 场景：调用之后的步骤

```yaml
load:
  calls:
    - method: pay.v1.Wallet/Check
      rps: 40
      duration: 1m
      scenario: pay
      steps:
        - method: pay.v1.Wallet/Transfer
          timeout: 500ms
          data: {from: wallet-1, to: wallet-2, amount: 100}
        - method: pay.v1.Wallet/History
```

计划的单位是迭代，而不是调用：`rps` 是每秒迭代数。一次迭代发出调用（第 1 步），然后按顺序发出各步骤；
步骤在上一步结束后开始。如果某个步骤失败、没有发出或被中止，这次迭代就没有后面的步骤了。步骤的消息是它的
`data`，每次迭代都一样，没有 `data` 则是其方法的空消息：需要字段的目标会回答 `request_error`，运行按
`request_error` 规则变为无效。步骤的方法与调用的方法一样在压测前检查，步骤的 `data` 则按它自己的方法检查：
步骤的方法或字段中的拼写错误是配置错误。

在途等待按各步骤超时之和计算（`rps` × 各步骤超时之和）；如果它高于 `-max-in-flight`，运行不会启动，
建议只有一条：`-max-in-flight <N>`。

**场景中的 `pass`**是按行而不是按迭代的限值。调用的 `pass` 判定头部（第 1 步），各步骤
不继承它；`steps[].pass` 判定其所在步骤的行。键和检查与调用相同（见 [Pass 限值](#pass-限值)），对步骤
有两处替换：延迟限值低于步骤自己的 `timeout`，`p999` 取调用的 `rps` 和 `duration`。限值按配置顺序检查：
头部、它的各步骤、下一个调用；报告与 JSON 中某个限值的 `method` 是它所判定的行的键（见下文）。步骤的
`errors` 占比按到达该步骤的调用计算：更早失败的迭代落在场景块里，而不是步骤的占比里。没有任何调用到达
的步骤无从判定：`unknown`、`nothing_sent`，退出码 `2`。在 `scenario` 旁边而非 `steps` 下添加 `iteration_pass` 来设置整次迭代限值。仅支持 `p50`、`p99` 和必填的 `errors`。延迟取自已测得的迭代分布（从调度到最后一步结束），而不是各步骤百分位的总和。延迟限值须为小于 1h 的正整数微秒值。每个测量迭代只计一次，包括任一步骤失败或连接丢失；不计预热。客户端错误不能证明目标未达标；迭代中止或生成器/流造成的原因不明确的丢失使限值无法判定。整个迭代的限值在 RPC 行的限值之后检查，断点搜索不支持此功能。

崩溃点搜索可以带一个场景（`load.breakpoint` 配上场景的调用，见[搜索](../en/report.md#breaking-point-search)）；
此时 `breakpoint.p99_limit` 以及调用或其步骤下的 `pass` 都会被拒绝，搜索的限值是 `breakpoint.pass.held_rps`。
实时屏幕和 Prometheus 指标不显示场景，只能在报告中看到。

在运行中出现不止一次的方法（在多个步骤中，或在一个步骤和一个普通调用中）会得到键为
`<方法> (<场景>, 步骤 <n>)` 的行，`n` 从 1 起，头部是第 1 步。普通调用也可能重复：第一个保持为裸方法，
后续获得键 `<方法> (call <k>)`，`k` 从 1 起计数该方法的所有普通调用。交换两个普通调用会改变哪一个是裸的：
与旧运行的比较会以不同方式配对行。该键位于方法表、场景块、`methods[].method`、
`scenarios[].steps[].method`、`stop.method` 以及 Prometheus 指标的 `method` 标签中；gRPC 方法的路径在
`methods[].grpc_method` 中。已知局限：长键会移动表格的列；列宽不会因此改变。

文本报告中，方法表之后是场景块：迭代及其结果、迭代的延迟（从计划的节拍到最后一步结束；观测数少于最小值时
不打印 p99），以及每个步骤一行：有多少次迭代到达该步骤、有多少在其上失败、被中止、没有发出、没有到达。
步骤的延迟从上一步结束时算起。步骤的方法仍是方法表中的普通行，但没有自己的计划。在汇总中，`sent`
统计步骤的调用，`scheduled` 统计迭代；关于落后的警告中的“at N rps scheduled”也是迭代的速率，
而窗口统计的是步骤的调用。

## 流程：各有自己速率的部分

```yaml
load:
  flows:
    - name: wallets
      pools:
        wallets: {max_records: 1000}
      parts:
        - method: wallet.v1.WalletService/GetBalance
          rps: 40
          duration: 1m
          templates: true
          data: {wallet_id: "wallet-{{seq}}"}
          put:
            wallets: {id: wallet_id, funds: amount}
        - method: wallet.v1.WalletService/Transfer
          rps: 20
          duration: 1m
          templates: true
          take: {from: wallets, to: wallets}
          data:
            from: "{{take.from.id}}"
            to: "{{take.to.id}}"
            amount: "{{take.from.funds}}"
```

在参考靶机上的可运行示例——[`examples/flows.yaml`](../../examples/flows.yaml)。没有 `flows` 的旧配置不受影响。

部分就是带自己 `rps` 的调用。与场景（整条链一个速率，值只在一次迭代内有效）不同，各部分独立运行，并通过**池**交换值：带 `put`
的部分在每次成功响应后向池中添加一条记录，带 `take` 的部分从池中读取记录。每个部分在报告中是单独的一行。

- **内存。** 池最多保留 `max_records` 条记录（默认 10000，最多 1000000）；池满时替换最旧的记录。一个值最多 256 字节。所有池
  按最坏情况合计最多 256 MiB，否则配置在加压前被拒绝。
- **记录。** 默认记录可以反复取用；`consume: true` 时只取一次。同一部分的两个别名得到不同的记录。
- **带 `put` 的部分调用失败**时不放入任何内容（失败、响应缺少该字段或值超过 256 字节：后两种计为 `bad_response`）。
- **空池。** 带 `take` 的部分，tick 发现记录不足时被跳过而不是等待，并计入报告的池行（`ticks skipped (no record)`）和 JSON
  字段 `empty`。如果池从未得到任何记录，或某个部分在每个 tick 都没有取到足够的记录、
  什么也没发送，本次运行无效（退出码 2，`invalid_reasons` 中为 `flow_starved`）。
- **不支持：** 流程与拐点搜索不能同时使用（`load.breakpoint` 与 `flows` 同用会报错）。
- `-dry-run` 按 schema 检查各部分的方法和请求体，但不发送。`-fake` 运行流程时没有池。
- **机密。** 响应中的值不会打印到报告、日志或 JSON 中；报告里只有计数。

报告为每个流程打印一个块：`pool wallets: 40 put, 76 taken, 0 replaced, 2 ticks skipped (no record), most held 40 of 100`。

## 命令行参数

`leettest -h` 列出命令和运行参数。`leettest help compare` 显示指定命令的帮助而不执行命令。`leettest version` 与 `leettest -version` 等效。对于拼写相近但无法识别的命令，仅提示建议，不自动执行。

拼写错误的配置键仅在已知封闭配置对象中获得建议。本地模式中的方法或已经通过 reflection 解析的服务中的方法拼写错误时，可能获得已知方法名称的建议。不会为了生成建议发起额外的发现请求。

为当前终端会话启用 shell 补全（脚本不读取配置，也不发送 RPC）：

Bash:

```bash
source <(leettest completion bash)
```

Zsh:

```zsh
autoload -Uz compinit
compinit
source <(leettest completion zsh)
```

Fish:

```fish
leettest completion fish | source
```

| 参数 | 作用 |
|---|---|
| `-c` | 配置文件路径 |
| `-output` | stdout 上的报告格式：`text`（默认）或供脚本和 CI 使用的 `json` |
| `-repeat` | 同一计划依次运行的次数：1（默认）到 100 的整数，见[下文](#重复运行未发布)（未发布） |
| `-json-file` | 新文件的路径：JSON 报告（与 `-output json` 输出的对象相同）写入该文件，stdout 仍按 `-output` 的设定。文件已存在或目录不存在，则在开始前退出码 1。没有报告的运行不留下文件。写入失败为退出码 1 |
| `-histograms-file` | 新文件的路径：运行结束后，把每一行以及每个场景迭代的延迟直方图（不含预热）——报告百分位所依据的数据——写入该文件。覆盖 `app.histograms_file`。文件已存在或目录不存在，则在开始前退出码 1；按 Ctrl+C 停止的运行（退出码 3）也会写入；没有报告的运行不留下文件。与断点搜索或 `-dry-run` 一起使用时退出码 1。格式与合并见[报告](report.md#保存并合并直方图) |
| `-label` | 给报告“护照”的 `key=value` 标签；可重复使用。与配置 `labels` 中的同名键冲突时以它为准。同一个键给两次，或违反键、值规则，都在开始前退出码 1 |
| `-metrics-listen` | `host:port`：在加压期间于该地址提供 `/metrics`；优先于 `export.prometheus.listen`，并自动开启导出，详见[下文](#prometheus-指标)。端口 `0` 取一个空闲端口。**`:9464` 会在所有网卡上开放端口且没有密码**；安全的示例是 `127.0.0.1:9464`。不能与 `-dry-run` 和 `load.breakpoint` 同用。 |
| `-connect-timeout` | 服务接受了连接却不应答时等待多久。默认 `10s`。连接被拒绝和地址错误不会等待 |
| `-max-in-flight` | 等待应答的请求数上限。默认 `5000` |
| `-plain` | 不用实时屏幕：每秒一行进度输出到 stderr，与没有终端时相同，并且没有首次运行的对话。报告和退出码不变 |
| `-lang` | 本次运行文本报告的语言：`en`、`ru`、`de`、`zh-CN`。不加该标志时使用实时屏幕设置中的语言，否则为 `en`。`en` 以 ASCII 输出，其余以 UTF-8 输出。JSON、退出码和 stderr 行不翻译；本参考中的报告行均以英文命名。其他取值以退出码 1 结束 |
| `-error-samples` | 在报告中加入已屏蔽的失败示例：每一行、每个失败类别保留前 3 个不同的“状态 + 消息”组合。只有与 `quota exceeded` 和 `invalid argument` 完全一致的整条消息原样保留；其他消息（包括空消息）一律变为 `[masked]`。屏蔽无法关闭。示例不代表出现频率：频率以计数器为准。只出现在最终文本报告和 JSON 中，不出现在实时屏幕和日志里。默认关闭；不能与 `-dry-run` 同用 (未发布) |
| `-slowest-calls` | 要求 `app.request_id: true`。最终文本和 JSON 中每个方法行最多加入 10 个观测到的最慢已完成一元调用：生成器端发送时间（UTC）、从计划时刻起的精确延迟、类别和生成的 ID。不包括预热、未发送、中止、自身截止超时以及缺少实际发送或完成事件的调用。极限搜索的每次运行各有独立列表。不能与 `-fake`、`-dry-run` 或大于 1 的 `-repeat` 一同使用。默认关闭 (未发布) |
| `-dry-run` | 不加压地检查配置：建立连接、检查方法、每个调用发送一个请求，并打印请求、状态和响应。没有统计，没有报告。详见下面的“压测前检查”一节。不能与 `-fake`、`-output`、`-json-file`、`-label`、`-plain` 一起使用（退出码 1）。 |
| `-yes` | 不经提问直接启动 `app.mode: real` 的运行。这类运行会在 stderr 打印计划（目标、计划峰值、含爬坡在内的计划时长；搜索则为爬升和区间），并在终端上（stdin 与 stderr 都是终端）于第一次调用之前（含建立连接）询问 `Start? [y/N]`：只有 `y` 或 `yes` 才会启动；其他任何回答或输入结束都以退出码 1 结束且不发送任何请求，在提问时按 Ctrl-C 同样如此。没有终端时，`real` 运行必须加 `-yes`（否则退出码 1）。`-dry-run` 从不询问；`-fake` 与真实目标一样会询问。加了 `-yes` 仍会打印计划行。对 `app.mode: local` 不起作用，它从不询问。 |
| `-fake` | 用内置的桩代替配置中的服务施压——无需服务即可查看工具。报告会标记为 `fake target` |
| `-fake-delay`、`-fake-jitter`、`-fake-fail-ratio` | 桩的行为。只能与 `-fake` 一起使用 |
| `-version` | 输出版本并退出。从源码构建时输出提交哈希 |
| `-report-html` | 把已保存 JSON 报告的离线 HTML 页面打印到 stdout 后退出。不读取配置、不发送请求；不能与其他标志同时使用（退出码 1）。详见[报告](report.md#html-页面)（未发布） |

## 重复运行（未发布）

查看同一计划在本机多次运行之间 p99 和发送/秒相差多少：

```sh
leettest -c leettest.yaml -repeat 5
```

每次运行在 `第 1/5 次运行`、`第 2/5 次运行` 等标题下打印普通报告；之后按方法给出各次运行中 p99 和发送/秒的最小值与最大值。如果某次运行缺少该值（调用太少算不出 p99、p99 只知道下限、没有该方法），这一行显示为不可用，并指明是哪一次。

范围只是这几次运行的结果，不是下一次运行的界限：运行次数越多，范围只会更宽。各次运行共用开始时读取的配置、schema 和 dataset 顺序；两次运行之间不会重置目标服务。

遇到第一次未完成或无效的运行，序列即停止，使用该次运行的退出码，不给出范围；在两次运行之间中断，退出码为 3。未达到 `pass:` 限值不会停止序列，此时退出码为 4。

`-repeat` 大于 1 时没有实时屏幕，只有进度行。不能与 `-json-file`、`-histograms-file` 或 `app.histograms_file`、`-dry-run`、指标导出、`load.breakpoint`、`app.mode: real` 或来自 stdin 的输入同用：在任何调用之前以退出码 1 结束。

供脚本使用：`leettest -c leettest.yaml -repeat 5 -output json`。stdout 只输出一个 JSON 对象，包含 `schema_version: 1`、`mode: "repeat"`、`leettest_version`、`requested_runs`、`completed_runs`、`outcome` 和 `run_exit_codes`（每个产生报告的运行对应一个退出码）。退出码为 0 或 4 时，`spread` 按方法首次出现的顺序列出方法，使用与普通 JSON 运行报告相同的方法键。每行的 `p99_ns`（整数纳秒）和 `sent_per_second`（数值）都是包含 `min` 和 `max` 的对象。范围不可用时为 `null`，并由 `p99_unavailable` 或 `sent_per_second_unavailable` 标明首次缺失的测量：`run`（从 1 开始）和 `reason`（`too_few_observations`、`lower_bound`、`no_method`、`no_measured_window`、`nonfinite`）。范围可用时原因对象为 null。退出码为 2 或 3 时，对象记录已完成的运行数和退出码，但 `spread` 为 null；退出码为 1 时不生成报告。这是实际观测到的范围，不是下次运行的界限。不保存各次运行的报告或历史；进度输出到 stderr。使用 `-repeat 1` 时仍输出普通运行 JSON 报告。

## Prometheus 指标

带有 `export.prometheus.listen` 或 `-metrics-listen` 的运行，会在加压期间于该地址提供
`/metrics`（文本格式 0.0.4），没有其他路径。地址在询问服务之前就被占用，所以端口被占用时在开始前
报错。数值每秒最多重新计算一次；运行结束后再计算一次，即最终数值，端点在 `linger` 期间保持它。示例
见 [`examples/ru/export.yaml`](../../examples/ru/export.yaml)（注释为俄文；英文版是
[`examples/export.yaml`](../../examples/export.yaml)）。

| 序列 | 类型 | 标签 | 含义 |
|---|---|---|---|
| `leettest_planned_rps` | gauge | `method` | 该方法此刻的计划速率，每秒调用数；计划结束后为 `0` |
| `leettest_calls_total` | counter | `method`, `category` | 报告全部 11 个类别的已测量调用。不含预热。调用在完成时计数 |
| `leettest_latency_seconds` | histogram | `method`, `le` | 仅成功调用的延迟，从计划时刻算起。不含预热 |
| `leettest_censored_total` | counter | `method`, `category` | `timed_out` 和 `aborted`：没有应答，延迟只是下界，不在直方图中。这些调用同样计入 `leettest_calls_total` |
| `leettest_excluded_total` | counter | `method`, `category` | `unreachable`、`cut_off`、`client_error`、`unclassified`：没有可用的延迟，不在直方图中。这些调用同样计入 `leettest_calls_total` |
| `leettest_not_sent_total` | counter | `method`, `cause` | 未离开生成器的调用，按客户端一侧的原因分：`generator`、`connection`、`stream` |
| `leettest_in_flight` | gauge | — | 此刻在途的调用，所有方法合计 |
| `leettest_start_lag_seconds` | histogram | `le` | 调用比计划晚开始多久，所有方法合计。预热不计入，从未发出的调用计入。调用在结束时计入 |
| `leettest_warmup_sent_total` | counter | `method` | 预热期间发出的调用。这些调用不在任何其他计数器中 |
| `leettest_warmup` | gauge | — | 运行处于预热时为 `1`，否则为 `0` |

配置的 `labels` 和 `-label` 会加到每个序列上。标签名必须是合法的 Prometheus 标签名：
`[a-zA-Z_][a-zA-Z0-9_]*`，不能以 `__` 开头，也不能是 `method`、`category`、`cause`、`le`；否则在
开始前报错。报告也接受含 `.` 和 `-` 的键，导出不接受。

**需要记住的几点。**

- 没有默认地址。`127.0.0.1:9464` 只有本机能连；`:9464` 所有网卡都能连，且没有密码：响应体中有
  方法名和你的标签。
- `linger` 默认为 `15s`，会拖延每次运行的退出。在 CI 中请设 `linger: 0`。
- 如果 Prometheus 的 `scrape_interval` 比 `linger` 长，最后一次抓取可能落在窗口之外。请把 `linger`
  设得不小于抓取间隔。
- 在 `linger` 期间按 Ctrl-C 或收到 SIGTERM 会结束它。退出码仍是运行本身的退出码。
- 直方图的桶是固定的：每个数量级取 1、2.5、5，从 100 µs 到 60 s，再加 `+Inf`。
  `histogram_quantile` 在桶内插值，低于 100 µs 的差别它分辨不出：在零延迟的测试台上（Windows，
  回环），5.3% 的成功调用落进了最低的桶；在 Linux 上数字会不同，但对很快的目标，可能有可观的比例
  落在那里。下结论用的数字请取报告的 p99，它由 HDR 算出，与桶无关；Grafana 显示的是分布的形状。
  查询示例：
  `histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))`。
- `leettest_start_lag_seconds` 与 `leettest_planned_rps` 在同一条时间轴上，显示生成器何时来不及：
  负载下跌的同时这条序列上升，责任在生成器，不在目标。每次运行一条序列，没有 `method` 标签，
  所有方法都在里面。它包含的调用与报告中启动延迟的 p99（`start_lag.p99`）相同：不含预热，
  包含从未发出的调用。调用在结束时计入序列（未发出的在它自己的截止时间计入），所以峰值会比实际
  晚一个调用的时长。下结论用的数字请取报告的 p99：`histogram_quantile` 只是桶内的估计。

## 压测前检查

`leettest -c x.yaml -dry-run` 像一次压测那样建立连接并检查方法，然后对 `load.calls` 的每个条目按配置顺序依次发送一个请求，
并为每个调用打印实际发出的请求、状态和 JSON 形式的响应。没有负载、没有统计、没有报告：一秒钟就能看出这份配置带着这些数据和这个授权能否到达服务，
免得压测把报告填满同一个重复十万次的错误。

```
dry run: 2 calls, one request each, nothing measured
1/2 grpc.health.v1.Health/Check: success, OK, 1.20ms
  request: {"service":"wallet"}
  response: {"status":"SERVING"}
2/2 wallet.Wallet/Transfer: failure, InvalidArgument sent by the target, 800us
  request (record 1 of 500): {"from":"a-1","amount":"-5"}
  message: amount must be positive
metadata: authorization: Bearer ${TOKEN}, x-tenant: acme
```

- **调用的第一行：** 与报告相同的类别名、状态码、谁设置的它（`sent by the target` 或 `set by the client`；成功时没有），
  以及从发送到响应的时间。没有收到状态的调用（`unreachable`、`cut_off`）没有时间。
- **`request:` 和 `response:`** 是按方法的 schema 解码的字节，使用 `.proto` 的字段名，写在一行里。请求是实际发到线路上的内容，
  所以取默认值的字段不会出现。失败的调用没有 `response:`，而是 `message:`（状态消息，仅在非空时）。无法解码的响应打印为
  `response: N bytes, not decoded: <错误>`，调用的类别不变。reflection 不认识的方法以空消息发出，并像压测一样在 stderr 给出警告，
  打印 `request: {}`。
- **超过 4096 字节的正文或消息** 在此处截断，并以 `… (N bytes in all)` 结尾，N 是隐藏密钥之后的长度。消息中的控制字符写成 `\xNN`。
- **数据。** 带 `dataset` 的调用发送文件的第一条记录，无论 `dataset_order`、`dataset_seed` 和 `dataset_reuse` 怎么写；
  该块会写明 `record 1 of N`。
- **场景** 是一次迭代：调用，然后按顺序发出它的各步骤，带上步骤从更早响应中取到的值（`extract`）。
  每个步骤有自己的块：`1/2 scenario pay, step 2 of 3, wallet.Wallet/Check: success, OK, 1.20ms`；编号
  `k/N` 是 `load.calls` 条目的编号，它的所有步骤共用一个。第一个不是 `success` 的步骤（或其响应缺少所需
  值的步骤）会终止迭代，其后的步骤打印为 `… step 3 of 3, <方法>: not reached`。数据按普通调用取：第 1 条
  记录、`seq` 为 1。场景期间按 Ctrl+C 不打印它的任何块，它算作一个未完成的调用。
- **元数据** 是块之后的一行：键为小写（与实际发出的一致）并排序，值与配置中所写一致，所以 `${ENV}` 保持未展开。没有元数据就没有这一行。
- **密钥。** 元数据中代入的每个 `${NAME}` 的值，在 `message:` 和 `response:` 中都会被替换为 `${NAME}`：把请求头原样回显的服务，
  不会把密钥带到屏幕或 CI 日志里，带有它的响应读作 `{"tenant":"${TENANT}"}`，而不是 `acme`。无法识别的是 `bytes` 字段中的 base64 密钥。
  直接写在 YAML 里的密钥会原样打印，元数据那一行也是如此：要避免它出现在屏幕上，请用 `${ENV}` 从环境变量中取。
- **与压测相同的检查。** 压测在接触网络之前拒绝的内容，dry run 以相同的文字和退出码 1 拒绝：文件对计划来说太短、调用超过在途请求上限。
  `-max-in-flight` 生效，`-c` 和 `-connect-timeout` 也生效。`-fake`、`-fake-delay`、`-fake-jitter`、
  `-fake-fail-ratio`、`-output`、`-json-file`、`-label` 和 `-plain` 在 dry run 中不起任何作用，因而被拒绝：`-<名称> with -dry-run: …`。
- **配置中有关负载的部分**——`rps`、`duration`、`load.ramp`、`load.warmup`、`pass`、`load.breakpoint`——会被接受但不使用：
  带 `load.breakpoint` 的配置每个调用得到一个请求，不做搜索。每个调用的请求使用它自己的 `timeout`。
- **退出码。** 每个调用都是 `success` 时为 `0`。否则为 `1`，stderr 输出 `dry run: 1 of 2 calls did not succeed`；
  在开始前就会让压测停止的情况（配置、文件、服务不可达）同样是 `1`。Ctrl+C 或 SIGTERM 会取消正在进行的调用：已打印的块保留，
  不再发送任何请求，stderr 输出 `dry run: stopped after K of N calls`，退出码 `1`。CI 步骤把 `1` 理解为“不要开始压测”。

## 离线检查：`leettest check`（未发布）

`leettest check -c
scenario.yaml`（未发布）检查配置和本地数据集，不连接目标、不监听指标端口，也不写报告。对于平时通过服务器反射获取模式的配置，即使没有本地模式，也可以检查负载参数、数据集语法和记录数，但无法验证方法和请求字段。指定
`app.proto` 或 `app.protoset` 后，还会依据模式验证各调用、场景步骤和流程组成部分的方法及请求内容。显式指定的模式无效时，检查失败。两种模式都不验证目标的可达性或凭据。

```console
$ leettest check -c examples/proto.yaml
config OK: only local inputs were checked

$ leettest check -c examples/leettest.yaml
config OK: no local schema; methods and request fields were not checked
```

- **参数。** 恰好一个 `-c`。可选的 `-machine` 增加本地进程信息（见下文）。
  其他标志——`-dry-run`、`-output`、`-json-file` 等等——以及多余的位置参数都以退出码 1 拒绝；
  `check -h` 打印用法并以 0 退出。文件缺失、配置不可读、未知键、速率非法，失败方式与压测启动时相同。
- **退出码。** `0`，stdout 输出一行说明检查范围；如有请求，还会输出机器信息。任何一处有问题都是 `1`：
  stdout 保持为空，stderr 点名有问题的选项、配置路径、方法或数据集文件
  及行号——例如 `check: load.calls[1].method wallet.Wallet/Ping: method not found`，或数据集最后一行损坏报 `users.jsonl:3`。请求体、
  元数据值和密钥永远不会被回显。
- **有本地模式时。** 除了基本配置，还会检查以下内容：模式文件存在且可解析，每个方法存在且是 unary（流式方法被拒绝），内联请求体、
  模板和字段绑定都能按模式解码，数据集每条记录都合适——所有行都查，所以最后一行坏了整个文件就失败——导出与直方图设置只作为设置校验：
  被占用的 `export.prometheus.listen` 或已存在的 `-histograms-file` 路径在这里都不会被发现，因为既不监听也不打开任何文件。
- **搜索**（`load.breakpoint`）按其第一次运行来计量，与压测自己校验引擎选项的方式一致；阶梯的其余部分是压测的事，`check` 对此不作任何
  断言。

### 本地机器检查（未发布）

```sh
leettest check -c examples/leettest.yaml -machine
```

完成离线配置检查后，输出还包括 Go 运行时启动时可见的逻辑 CPU 数量、`GOMAXPROCS`、检测到的
本进程所属 Linux cgroup 的 CPU 配额、配置的连接数以及当前进程打开文件描述符的软上限
（Linux/macOS；无法获取时显示 `unknown`，包括 Windows）。CPU 配额显示 `not detected`
并不意味着没有限制。

如果检测到的 CPU 限制小于 2，会提示降低负载或使用限制较少的压测机。如果有限的文件描述符软上限
不大于配置的连接数，会警告：若每个连接都需要一个描述符，就没有额外的描述符余量。配置的连接数
并非实际已打开的套接字数；`unlimited` 表示观测到的软上限值，而非无限容量。警告不会改变退出码
或系统设置。此检查不测量空闲 CPU、未使用的描述符数、可持续负载、网络或目标服务。没有警告也不
代表所需速率一定可达。`-machine=false` 保留原来的输出。

## 停止

全屏界面中按 `q`，没有全屏界面时按 Ctrl+C：

- 第一次——不再发出新请求，在途请求一直等到各自超时，并照常计入报告；
- 第二次——在途请求被截断，单独计数（`aborted`）：这不是服务的失败，而是时间的下界；输出报告；
- 第三次——立即退出，不输出报告。

在全屏界面中，顶部一行会逐步提示这些步骤。

SIGTERM（`docker stop`、Kubernetes、被取消的 CI 任务）会立即截断在途请求并输出报告，跳过温和
停止：编排器会在几秒后杀死进程，报告必须来得及输出。如果截断已在进行中，SIGTERM 不会打断它。

停止的运行在报告中标记为未完成（退出码 3）：数字是诚实的，但涵盖的内容少于计划。

## 在哪里运行

在 Linux 上、紧挨着目标：同一网络、同一集群、CI runner。压测机与目标之间的一切都会计入延迟，看起来
像目标的耗时：Docker Desktop 端口转发相比 Docker 网络会增加延迟（我们的测试台运行——[测量](../measurements.md)）。

- 精确的调用调度只在 Linux 上提供。在 CPU 配额低于两个核的容器里，偶尔会出现最长为配额周期
  （通常 100 ms）的启动延迟；报告会显示出来。
- 在 L4 负载均衡器后面只有一个后端承受负载：一条连接——一个后端。见
  [阅读报告](../en/report.md#reading-the-report)（英文）。
- 在 Windows 上时钟步长约 0.5 ms，针对快速服务的运行会被判为无效（`clock_step`，退出码 2）。
- 如果生成器自己的延迟决定了 p99 尾部，运行无效（`generator_late`，退出码 2）：报告会列出
  相关方法、p99 尾部的计数（`tail: N generator / N stream / N connection calls`）、生成器撞上的上限（`generator_limit`：`gomaxprocs`、`cpu_quota`、`cpu`、`schedule` 或
  `unknown`）以及要改的那一项，然后建议降低速率，或把速率分摊到多台机器上。只有生成器的 CPU 测满
  一整秒时才会给出上限，否则为 `unknown`。只评判有 100 个及以上
  观测的方法；少于 100 个时 p99 就是最大值，运行仍然有效，只给出提示和 `tail_wait_cause: generator`。
  生成器没有发出任何一个方法 1% 及以上的调用时，运行同样无效，不论尾部原因怎么说：这样的调用是
  生成器欠下的延迟，不是目标的错。除此之外，由流或连接决定的尾部不会使运行无效。断点搜索不受影响：它的各步保留自己的原因 `generator`。
- 运行进行中就会预警生成器的延迟。每秒查看一次运行最近五个完整的秒，包含预热，按调用
  结束所在的那一秒计。如果超过 1% 的调用比等待阈值（至少 1 ms；时钟粗糙时更大：max(1 ms, 4 × 时钟步长)）更晚开始（按 p99 的规则：至少
  100 次启动，100 次中 2 次、200 次中 3 次、1000 次中 11 次），或者生成器有调用根本没发出，就会向
  stderr 输出一行，每次运行一次，文本和 JSON 模式相同：`warning: the generator is behind its
  schedule: 2140 of 60000 calls in the last 5 s (warm-up) started more than 1.00ms late, at 12000
  rps scheduled. If this holds, the latency measures this machine, not the target, and the run may
  end invalid (generator_late).` 实时画面显示这一行，并在关闭后再向 stderr 重复一次。这是提示，
  不是裁决：运行是否有效由报告决定。断点搜索不输出这一行。

## 报告中的响应大小、流量和预热

- 方法行下的 `response: N B per call`：被测成功调用的平均响应体大小，解压后，整数字节。空响应是
  `0 B`，这是一个大小；没有成功调用的方法没有这一行。
- 运行头部块中的 `traffic: sent X, received Y (message bodies only, without HTTP/2, headers and
  TLS)`，单位为 bit/s、kbit/s、Mbit/s 或 Gbit/s（以 10^3 为进位，三位有效数字）。sent 统计所有被测
  且已发出的调用的请求体，按线上大小；received 统计成功调用的响应，按解压前的大小。两者都按被测
  发送窗口的每秒计，是实际经过网络的数据量的下界。sent 取一次调用的最后一次尝试：`REFUSED_STREAM`
  之后的透明重试可能已经把第一份消息体发上了线路，所以它同样是下界。
- 在有预热的运行中，方法行下的 `warm-up: N calls, p50 …, p99 …, response …`：预热在单独的直方图中
  与运行分开测量，规则与被测延迟相同（从计划时刻算起，超时结束和被中止的调用作为下界，`>`）。
  `N calls` 是百分位背后的观测数（成功加这些下界），不是运行行里的 `warm-up N sent`，后者统计每个
  已发出的调用。观测少于 100 个时，p99 显示为 `too few observations (N of 100)`。

## 计划行

如果生成器没有在每个调用的计划时刻精确等待，报告头部会多一行，位于 `machine:` 之下（有标签时位于 `labels:` 之下）：

```
schedule: not exact (no microsecond sleep on windows, clock step 1us or coarser, GOMAXPROCS below 2): calls may start late, and latencies include that delay (p99 without client-side waits does not). Start lag in this run: p99 1.30ms, max 2.10ms.
```

- 原因按此顺序列出，只列成立的：主机不能睡到微秒精度（`no microsecond sleep on <os>`）、时钟步长不小于 1 µs、`GOMAXPROCS` 小于 2。没有护照时主机写作 `this host`。
- 只有 Linux 有微秒级 sleep。在 macOS 和 Windows 上第一个原因始终成立；macOS 上这是由代码得出的（该 sleep 只为 Linux 构建），不是测量结果。
- 这里的 `clock_step` 与 `invalid_reasons` 中的 `clock_step` 不是同一条规则。这里指步长不小于 1 µs，不会使运行无效：步长 0.5 ms、p50 为 25 ms 的 Windows 运行，`invalid_reasons: []`，而 `not_exact_reasons: ["no_precise_sleep", "clock_step"]`。在 `invalid_reasons` 中指步长超过某个方法 p50 的四分之一，或运行期间步长增长了四分之一及以上；p50 为 1 ms 时，该名称同时出现在两个列表中。
- 调用的延迟从计划时刻起算，所以晚启动已包含在内。不含客户端等待的 p99 会扣掉全部启动延迟，因此不包含它。
- 最后一句是本次运行自己的启动延迟，数字与启动延迟说明中的相同；没有启动延迟时没有这一句。
- 精确的计划不打印任何内容。
- 拐点搜索只为整个搜索打印一行：所有步骤的原因合并，每一步有自己的时钟。并非每一步都成立的原因会注明，例如 `clock step 1us or coarser in 2 of 5 steps`。这一行没有启动延迟这句话。
- 同样的信息在 JSON 中是 `schedule`（见下）。`leettest compare` 这样表示计划的差异：`differs: schedule: exact -> not exact (clock_step)`；对于在该字段出现之前写成的报告，则是 `none`。

## JSON 字段

契约的规则——结构版本、单位、用 `null` 而不是 `0`、未知字段——见
[供脚本使用的 JSON 一节](../en/report.md#json-for-scripts-and-ci)（英文）。这里列出 `schema_version` 1 的每个字段。带 `?` 的类型
可能为 `null`。预热计数不包含在任何其他计数中；`sent` 及其所有组成部分只包括被测量的调用。第一列是
字段的完整路径。

**百分位**——一个对象；`null`——没有任何观测。`<percentile>` 指下文中类型为 “percentile?” 的任一字段。

| 字段 | 类型 | 含义 |
|---|---|---|
| `<percentile>.us` | int | 数值，整数微秒 |
| `<percentile>.ns` | int | 直方图的数值，整数纳秒，文本报告按三位有效数字打印；`us` 是同一数值截断到微秒；`pass:` 按同一直方图桶中的最小值判定，最多比 `ns` 低 0.1 %（见 [Pass 限值](#pass-限值)），`leettest compare` 按 `ns` 判定；`fail` 旁边的 `us` 可能等于 `limit_us` |
| `<percentile>.lower_bound` | bool | `true`——下界，而不是数值（[阅读报告](../en/report.md#reading-the-report)） |

### 运行

| 字段 | 类型 | 含义 |
|---|---|---|
| `schema_version` | int | 结构版本，目前为 `1` |
| `mode` | string | 普通运行为 `run`，崩溃点搜索为 `breakpoint` |
| `leettest_version` | string | 工具版本；从源码构建时为提交哈希 |
| `target` | string | 配置中的目标地址，使用 `-fake` 时为 `fake target` |
| `name` | string | 运行的名称：配置中的 `name`，否则为服务名，否则为配置文件名；始终是字符串 |
| `methods_source` | string? | 方法的来源：`reflection`、`proto`（`app.proto` 的文件）或 `protoset`；使用 `-fake` 时为 `null` |
| `outcome` | string | `complete`、`invalid`、`incomplete`——对应退出码 `0`、`2`、`3`；已结束但没达到 `pass` 限值的运行是 `complete`，退出码 `4`；使用 `-json-file` 且写入失败时退出码为 `1`，`outcome` 仍是该次运行的 |
| `invalid_reasons` | []string | 运行无效的原因：`in_flight_cap`、`nothing_measured`、`clock_step`、`generator_late`（生成器落后于计划，自 v0.7 起；见“在哪里运行”）、`flow_starved`（流程的某个部分从未取到可发送的记录，自 v1.1 起）、`thresholds_undecided`（某个 `pass` 限值无法判定，且原因不是运行被停止或已经无效）。为空——有效 |
| `tail_wait_cause` | string? | 决定尾部的客户端侧等待：`generator`、`stream`、`connection`；`null`——没有结论 |
| `generator_limit` | string? | 在 `generator_late` 运行中，生成器撞上了自身的哪个上限：`gomaxprocs`、`cpu_quota`、`cpu`、`schedule`、`unknown`；`null`——该运行不是 `generator_late` |
| `clock_step_ns` | int | 主机时钟步长，纳秒：每个延迟和等待都有 ± 这个值的误差 |
| `stop_reason` | string? | 由 `load.stop_on_errors` 停止运行时为 `error_spike`；否则为 `null`。 |
| `stop` | object? | `load.stop_on_errors` 在何处、依据哪些数字停止了运行；没有停止则为 `null`。 |
| `stop.method` | string | 失败调用占比超过限值的方法，写法与 `methods[].method` 完全相同，包括开头的 `/`。 |
| `stop.failed` | int | 它在最近 5 秒内的失败调用数。 |
| `stop.total` | int | 它在同样这几秒内的调用数（失败和成功）。 |
| `stop.limit` | string | 按配置书写的限值：`"5%"`。 |
| `stop.at_us` | int | 从运行开始到停止所经过的时间，单位为整微秒。 |
| `stop.in_flight` | int | 此刻在途的调用数（已开始、未结束）：目标卡死时，这是窗口看不到的数字。 |
| `stop.planned_rps` | float? | 停止那一刻该方法的计划给出的速率，每秒调用数，保留 3 位小数；停止行把它打印为整数个调用：`the plan offered 1700 rps at that moment`。停止发生在该方法计划结束时或之后则为 `null`，此时停止行写 `the plan had ended`。停止的时刻是判断的时刻，不是发送的时刻：失败的调用可能更早发出，最多早一个调用超时的长度；它们发出时的速率见 `ramp by second` 块。 |
| `seq_overflow` | object? | `{{seq}}` 放不进字段而运行停止的位置；没有发生时为 `null`。此时 `stop_reason` 为 `seq_overflow`，运行平稳结束（退出码 3）。 |
| `seq_overflow.method` | string | 字段溢出的方法，写法同 `methods[].method`，含开头的 `/`。当窄字段位于它的某个步骤中时，这仍是调用的方法：文本报告点出步骤，JSON 不点。 |
| `seq_overflow.limit` | int | 该方法最窄的字段所能容纳的最大 `seq`。 |
| `started_at` | string | 计划开始时刻，RFC 3339 UTC，包括预热。所有 `_us` 和 `_s` 都从它算起 |
| `duration_us` | int | 运行实际持续时间，包括预热 |
| `planned_us` | int | 计划持续时间，包括爬升 |
| `warmup_us` | int | 统计不计入的时间窗口：爬升和预热。没有爬升时就是预热时长；只要预热，取 `warmup_us` − `settings.ramp_us` |
| `settings` | object | 运行启动时的设置，按配置而非测量值 |
| `settings.mode` | string | 配置中的 `app.mode`：`"local"` 或 `"real"`。不是顶层的 `mode`，后者是报告的种类。 |
| `settings.max_in_flight` | int；搜索：`int?` | 在途请求上限：`-max-in-flight` 的值，否则为默认值。搜索：未设该参数时为 `null`（每次运行取其能运行的最小上限）；在其各次运行中为该次运行的上限 |
| `settings.connections` | int | 按配置的 `app.connections`，默认 1；`connections.open` 是实际打开的数量 |
| `settings.warmup_us` | int | 按配置的预热。搜索：`settle` 时长 |
| `settings.ramp_us` | int | 按配置的 `load.ramp`，单位为整微秒；没有爬升时为 0。搜索：第一级之前的爬升；在 `breakpoint.runs[0].report.settings.ramp_us` 中相同，其余运行为 0 |
| `settings.stop_on_errors` | string? | 按配置书写的 `load.stop_on_errors`：`"5%"`，`"100%"` 保持 `"100%"`；`null` 表示省略。 |
| `settings.compression` | string? | 按配置的 `app.compression`：`"gzip"`，`null` 表示省略 |
| `settings.idle_timeout_us` | int? | `app.idle_timeout`，以整微秒计；`null` 表示省略，即 grpc-go 的 30 分钟 |
| `metadata_refresh` | object? | 重新读取 `${file:PATH}` 文件的情况，从连接起计；没有 `app.metadata_refresh` 时为 `null`。搜索只在顶层有一个，`breakpoint.runs` 中的各次运行为 `null` |
| `metadata_refresh.interval_us` | int | `app.metadata_refresh`，以整微秒计 |
| `metadata_refresh.reads` | int | 启动之后的读取次数；加载时的第一次不计 |
| `metadata_refresh.changed` | int | 得到不同值的成功读取次数 |
| `metadata_refresh.failures` | int | 失败的读取次数；最后一个有效值继续使用 |
| `metadata_refresh.failing_at_end` | bool | 最后一次读取失败时为 `true` |
| `metadata_refresh.last_error` | string? | 最后一次失败读取的文本：请求头、文件和原因，绝不含值。在出现失败前为 `null`，恢复后保留 |
| `closes` | object? | 搜索中的连接是如何关闭的：整个搜索只有一份计数。没有发送器（`-fake`）时为 `null`。运行的同样数字在 `connections` 中；`breakpoint.runs` 中的各次运行不带 |
| `closes.closed_idle_ours` | int? | 上面没有调用、被我们的 `app.idle_timeout` 关闭的连接；`null` 表示发送器不计数 |
| `closes.closed_idle_peer` | int? | 上面没有调用、被对端或网络关闭的连接；`null` 表示发送器不计数 |
| `closes.closed_busy` | int? | 上面还有调用时被关闭的连接；`null` 表示发送器不计数 |
| `closes.peer_idle_min_us` | int? | 对端关闭连接前，连接上没有调用的最短空闲时间，以整微秒计；在出现这样的关闭前为 `null` |
| `passport` | object? | 这次运行所用的机器和配置，用于区分不同的运行。搜索只在顶层有一个，`breakpoint.runs` 中的各次运行没有 |
| `passport.config_sha256` | string | 配置文件读入时字节的 SHA-256，64 位十六进制 |
| `passport.os`、`passport.arch` | string | 生成器的 `GOOS` 和 `GOARCH`，如 `linux` 和 `amd64` |
| `passport.num_cpu` | int | 生成器进程看到的逻辑 CPU 数 |
| `passport.gomaxprocs` | int | 启动时的 `GOMAXPROCS` |
| `passport.cpu_quota` | float? | cgroup 的 CPU 配额（按 CPU 数，如 `4`、`0.5`），不受 `gomaxprocs` 限制；`null`——没有配额或不是 Linux |
| `passport.go_version` | string | 构建该二进制所用的 Go 版本 |
| `passport.labels` | object | 标签，键到字符串；没有时为 `{}` |
| `sent` | int | 被测量的调用，不含 `not_sent`。包括 `unreachable` 和 `aborted` |
| `failed` | int | `sent` 中所有未成功的调用，不含 `aborted` |
| `aborted` | int | 被我们自己的停止截断 |
| `not_sent` | int | 发送前超时已耗尽：既不在 `sent` 中也不在 `failed` 中 |
| `not_sent_generator`、`not_sent_stream`、`not_sent_connection` | int | 按原因拆分的 `not_sent`：压测机迟到、没有空闲的流、没有就绪的连接。三者之和等于 `not_sent` |
| `warmup_sent`、`warmup_failed`、`warmup_not_sent` | int | 在被排除的窗口（爬升和预热）内计划的调用的同类数值 |
| `cap_hit` | object? | 触及了 `-max-in-flight` 上限；`null`——没有触及 |
| `cap_hit.at_us` | int | 何时 |
| `cap_hit.unsent` | int | 被上限拒绝的调用。始终为 `1`：上限的第一次拒绝就会停止运行并使其无效 |
| `cap_hit.over_deadline` | int | 当时在途、占用名额超过截止时间的调用 |
| `start_lag` | object | 调用相对计划开始得晚了多少 |
| `start_lag.p99` | percentile? | 延迟的 p99 |
| `start_lag.max` | percentile? | 最大值，始终精确；没有调用时为 `null` |
| `schedule` | object | 生成器是否在每个调用的计划时刻精确等待 |
| `schedule.exact` | bool | `true` — 是；下面的列表为空 |
| `schedule.not_exact_reasons` | []string | 原因，按此顺序：`no_precise_sleep`（只有 Linux 有微秒级 sleep）、`clock_step`（步长不小于 1 µs；不是 `invalid_reasons` 中的 `clock_step`，不会使运行无效）、`gomaxprocs`；精确时为 `[]`，绝不为 `null` |
| `connections` | object? | 连接；发送方不报告时为 `null` |
| `connections.open` | int | 同时承载调用的连接数 |
| `connections.reconnects` | int | 第一次之后成功的握手次数 |
| `connections.first_limit`、`connections.last_limit` | int? | 第一次和最后一次握手时的 `MAX_CONCURRENT_STREAMS`；`null`——未声明（`0`——声明为零）。多条连接时始终为 `null`：每条连接有自己的上限 |
| `connections.limit_changes` | int | 声明的上限与上一次不同的握手次数 |
| `connections.resolved` | []string? | 目标对应的地址，按解析器的顺序：全部，即使连接更少。IP 地址就是它自己；一条连接时为 `null` |
| `connections.in_flight_limit` | int? | 目标允许同时在途的调用数：单条连接的上限，或所有连接上限之和；只要有连接未声明上限就为 `null` |
| `connections.per_connection` | []object? | 每条连接一个对象，编号与报告中的块一致；一条连接时为 `null` |
| `connections.per_connection[].address` | string | 连接的地址 |
| `connections.per_connection[].calls` | int | 分配给该连接的调用，已发送与否，不含预热 |
| `connections.per_connection[].failed` | int | 该连接的失败：运行的 `failed` 规则，加上因连接未就绪而未发出的调用 |
| `connections.per_connection[].stream_waited`、`connections.per_connection[].not_sent_stream` | int | 该连接上等待空闲流的调用：等待后发出的，和等待中过期的 |
| `connections.per_connection[].p99` | percentile? | 该连接调用的 p99；没有带延迟的调用时为 `null` |
| `connections.per_connection[].first_limit`、`connections.per_connection[].last_limit` | int? | 该连接第一次和最后一次握手时的流上限；`null`——未声明 |
| `connections.per_connection[].limit_changes` | int | 该连接声明的上限与上一次不同的握手次数 |
| `connections.closed_idle_ours` | int? | 上面没有调用、被我们的 `app.idle_timeout` 关闭的连接；`null` 表示发送器不计数 |
| `connections.closed_idle_peer` | int? | 上面没有调用、被对端或网络关闭的连接；`null` 表示发送器不计数 |
| `connections.closed_busy` | int? | 上面还有调用时被关闭的连接；`null` 表示发送器不计数 |
| `connections.peer_idle_min_us` | int? | 对端关闭连接前，连接上没有调用的最短空闲时间，以整微秒计；在出现这样的关闭前为 `null` |
| `client_waits` | object | 在客户端侧等待超过阈值的调用，按原因（[阅读报告](../en/report.md#reading-the-report)） |
| `client_waits.generator_calls`、`client_waits.stream_calls`、`client_waits.connection_calls` | int | 所有此类调用，无论是否发出。一个已发出的调用可能同时计入多个原因 |
| `client_waits.generator_tail_calls`、`client_waits.stream_tail_calls`、`client_waits.connection_tail_calls` | int | 只统计 p99 尾部和未发出的调用：由它们决定 `tail_wait_cause` |
| `generator_cpu` | object? | 运行占用了 LeetTest 自身可用 CPU 的多少，按秒给出；无法读取进程的 CPU 时间时为 `null`。有繁忙的秒时，报告会打印一行 |
| `generator_cpu.available_cores` | float | 进程可使用的 CPU：`GOMAXPROCS`，或 cgroup 配额（若更小） |
| `generator_cpu.share` | float | CPU 时间除以墙钟时间和 `available_cores`，四舍五入到 2 位小数，范围是预热之后的计划秒数。可能超过 1：系统调用中的时间发生在 P 之外 |
| `generator_cpu.busy_seconds` | int | 其中 `share` 不低于 0.90 的秒数（按四舍五入后的值比较）。这些秒加起来不足一秒时为 `0` |
| `generator_cpu.first_busy_s` | int? | 第一个这样的秒，从运行开始算起，预热计入；没有则为 `null` |
| `generator_cpu.seconds` | []float | 从运行开始算起每一秒的占比，预热和超时尾部都包含：条目数与最长的 `methods[].seconds` 相同。没有任何读数覆盖的秒为 `null`，与前一秒合并计算的不足半秒的最后一秒也为 `null` |
| `traffic` | object? | 发送窗口内每秒的消息体流量；无窗口时为 `null` |
| `traffic.sent_bits_per_second`, `traffic.received_bits_per_second` | float | 每秒比特数，未换算单位：请求体按线上大小，成功调用的响应体按解压前大小。不含 HTTP/2 帧、头部和 TLS |
| `methods` | []object | 方法，见下文 |
| `scenarios` | []object | 本次运行的场景，见下文；没有场景时是空数组 `[]`，不是 `null` |
| `flows` | []object | 本次运行的流程，每个 `load.flows` 流程一个，带其池的计数；没有流程时是空数组 `[]`，不是 `null`。其中没有响应中的值 (未发布) |
| `flows[].name` | string | 流程名 (未发布) |
| `flows[].pools` | []object | 其池 (未发布) |
| `flows[].pools[].name` | string | 池名 (未发布) |
| `flows[].pools[].max_records` | int | 按配置的池大小 (未发布) |
| `flows[].pools[].consume` | bool | 每条记录是否只给出一次 (未发布) |
| `flows[].pools[].put` | int | 放入的记录数 (未发布) |
| `flows[].pools[].taken` | int | 给出的记录数 (未发布) |
| `flows[].pools[].replaced` | int | 池满时被更新记录挤出的记录数 (未发布) |
| `flows[].pools[].empty` | int | 因记录不足而未发送任何内容的 tick 数 (未发布) |
| `flows[].pools[].peak` | int | 池同时保存的最大记录数 (未发布) |
| `unchecked` | []object | 无法通过 reflection 检查的方法 |
| `unchecked[].method` | string | 方法 |
| `unchecked[].reason` | string | `reflection_off` 或 `reflection_failed` |
| `unchecked[].error` | string | 给人看的文本，随 grpc-go 变化 |
| `thresholds` | []object? | `pass` 限值的结论，每个限值一个对象，键都相同；不属于该限值的键为 `null`。`null`——没有设置限值（不是空列表，空列表会被读成“全部通过”）。搜索把它写在顶层 |
| `thresholds[].method` | string? | 该限值所判定的行的键，带前导斜杠，与那一行的 `methods[].method` 相同（场景重复方法形如 `/pkg.Svc/Get (checkout, step 2)`）；`null`——搜索或整次迭代的限值 |
| `thresholds[].scenario` | string? | 仅用于整次迭代限值的场景名称。 (未发布) |
| `thresholds[].key` | string | `p50`、`p90`、`p95`、`p99`、`p999`、`errors`、`held_rps` |
| `thresholds[].verdict` | string | `pass`、`fail`、`unknown` |
| `thresholds[].reason` | string? | 为什么是 `unknown`，取自列表：`incomplete`、`invalid`、`few_observations`、`run_limit`、`generator`、`stream`、`client_errors`、`nothing_sent`、`censored`；`pass` 和 `fail` 时为 `null` |
| `thresholds[].limit_us` | int? | 延迟限值，整数微秒；其他键为 `null` |
| `thresholds[].value` | percentile? | 用来比较的被测百分位；`null`——未被测量，或该键与延迟无关 |
| `thresholds[].limit_percent` | string? | `errors` 限值，按配置中的写法，如 `"0.5%"`；其他键为 `null` |
| `thresholds[].bad`、`thresholds[].bad_client`、`thresholds[].total` | int? | `errors` 的占比：失败的调用（含因没有连接而未发出的）、其中不由目标决定的、所有被统计的调用。其他键以及一个调用也没被统计时为 `null` |
| `thresholds[].limit_rps`、`thresholds[].held_rps` | int? | 搜索的限值和它守住的值；其他键为 `null` |
| `notes` | []string | 报告中的提示，给人看的 ASCII 文本；不要解析 |

### 方法：`methods[]`

`<category>` 指在 JSON 中带有应答时间对象的四个类别之一：`request_error`、`overload`、`failure`、
`bad_response`（[类别](../en/report.md#reading-the-report)）。其余类别只是计数。

| 字段 | 类型 | 含义 |
|---|---|---|
| `methods[].method` | string | 行的键。在运行中只出现一次的方法写作方法全名；在运行中重复出现的方法写作 `<方法> (<场景>, 步骤 <n>)`，`n` 从 1 起。方法的第一个普通调用写作裸方法，后续调用写作 `<方法> (call <k>)`，`k` 从 1 起计数该方法的普通调用 |
| `methods[].grpc_method` | string | 该行调用的 gRPC 方法全名。方法未重复时与 `methods[].method` 相同 |
| `methods[].scenario` | string? | 该行所属的场景；普通调用为 `null` |
| `methods[].step` | int? | 场景中的步骤号，从 1 起；普通调用为 `null` |
| `methods[].invalid_reason` | string? | 该方法没有测到任何与负载相关的内容：`request_error`、`client_error`、`bad_response`、`mixed`；`null`——测到了 |
| `methods[].sent`、`methods[].failed`、`methods[].aborted`、`methods[].not_sent`、`methods[].not_sent_generator`、`methods[].not_sent_stream`、`methods[].not_sent_connection`、`methods[].warmup_sent`、`methods[].warmup_failed`、`methods[].warmup_not_sent` | int | 该方法在运行同名字段中所占的部分 |
| `methods[].rps` | float? | `sent/s`：已发送调用数除以该方法的发送时间；`null`——没有调用 |
| `methods[].timeout_us` | int | 该方法的超时 |
| `methods[].planned_rps_low`、`methods[].planned_rps_high` | int | 计划中被测量部分（被排除的窗口之后）最低和最高的计划速率：带爬升的调用会给出两次它的 `rps` |
| `methods[].planned_duration_us` | int | 该方法计划运行多久，按配置，包括爬升。场景步骤的方法为 `0`（`planned_rps_low`/`planned_rps_high` 中也为 `0`）：它没有自己的计划，步骤列在 `scenarios[].steps[].method` 中 |
| `methods[].start_after_ns` | int | 该流程部分在第一个阶段开始前的延迟，单位为纳秒。立即启动时不输出此字段。 (未发布) |
| `methods[].profile` | object? | 该行调用的阶段（未发布）；没有 `load.calls[].stages` 时为 `null` |
| `methods[].profile.call_index` | int | 调用在配置中的序号，从 1 起 （未发布） |
| `methods[].profile.stages` | []object | 按顺序每个阶段一个对象 （未发布） |
| `methods[].profile.stages[].index`, `scenarios[].profile.stages[].index` | int | 阶段序号，从 1 起 （未发布） |
| `methods[].profile.stages[].start_us`, `scenarios[].profile.stages[].start_us` | int | 从运行开始计的起始时间 （未发布） |
| `methods[].profile.stages[].duration_us`, `scenarios[].profile.stages[].duration_us` | int | 持续时间 （未发布） |
| `methods[].profile.stages[].from_rps`, `scenarios[].profile.stages[].from_rps` | int | 开始时的计划速率 （未发布） |
| `methods[].profile.stages[].to_rps`, `scenarios[].profile.stages[].to_rps` | int | 结束时的计划速率 （未发布） |
| `methods[].profile.stages[].planned`, `scenarios[].profile.stages[].planned` | int | 完整计划请求或迭代数，包括预热（未发布） |
| `methods[].profile.stages[].measured_planned`, `scenarios[].profile.stages[].measured_planned` | int | 预热结束及之后的计划节拍；有预热时显示，包括 0（未发布） |
| `methods[].profile.stages[].sent`, `scenarios[].profile.stages[].sent` | int | 已发送的测量请求或已启动的迭代数，不包括预热（未发布） |
| `methods[].profile.stages[].failed`, `scenarios[].profile.stages[].failed` | int | 其中失败的数量，不包括中止结果（未发布） |
| `methods[].profile.stages[].samples`, `scenarios[].profile.stages[].samples` | int | `p95_us` 背后的调用或完整迭代延迟样本数（未发布） |
| `methods[].profile.stages[].p95_us`, `scenarios[].profile.stages[].p95_us` | int? | 没有样本时为 `null` （未发布） |
| `methods[].profile.stages[].p95_lower_bound`, `scenarios[].profile.stages[].p95_lower_bound` | bool | `true`：p95 高于 `p95_us` （未发布） |
| `methods[].profile.stages[].state`, `scenarios[].profile.stages[].state` | string | `complete`、`partial` 或 `pending` （未发布） |
| `methods[].request_bytes` | object? | 已发出的被测调用的请求体平均大小；无压缩时为 `null` |
| `methods[].request_bytes.raw`, `methods[].request_bytes.wire` | float | 压缩前与线上的字节数（不含 5 字节帧头） |
| `methods[].response_bytes` | float? | 已测成功调用的响应体平均大小，解压后；空响应为 `0`，无成功时为 `null` |
| `methods[].warmup` | object? | 与运行分开测量的预热；没有任何观测时为 `null` |
| `methods[].warmup.calls` | int | 百分位背后的观测数（成功，以及超时或中止的调用作为下界），不是 `warmup_sent` 的计数 |
| `methods[].warmup.p50`, `methods[].warmup.p99` | percentile? | 自计划时刻起的延迟，`lower_bound` 同 `methods[].latency`；观测少于 100 时 `p99` 为 `null` |
| `methods[].warmup.response_bytes` | float? | 预热成功调用的响应体平均大小；无成功时为 `null` |
| `methods[].latency` | object | 成功调用的延迟，超时和被截断的调用作为下界。目标在调用超时的 90% 之前发来的 `DEADLINE_EXCEEDED` 是它自己的应答：记为已测量，而不是下界 |
| `methods[].latency.min`、`methods[].latency.p50`、`methods[].latency.p90`、`methods[].latency.p95`、`methods[].latency.max` | percentile? | 最小值、百分位、最大值 |
| `methods[].latency.p99` | percentile? | 方法的观测数（`observations`）少于 100 时，p99 为 null，因为此时 p99 只会是最大值。 |
| `methods[].latency.p999` | percentile? | 按同一规则得出的 p99.9；方法的观测数（`observations`）少于 1000 时为 null，此时 p99.9 只会是最大值 |
| `methods[].p99_without_client_waits` | percentile? | 同一批调用去掉客户端侧等待后的 p99；可能略微偏低 |
| `methods[].observations` | int | `latency` 百分位背后的观测数 |
| `methods[].censored` | int | 其中只知道下界的数量 |
| `methods[].invalid_latencies` | int | 被判为不可能而丢弃的（负延迟）——说明代码有缺陷，而不是目标 |
| `methods[].timed_out` | int | 已发出并以超时结束：超时内没有应答，或目标发来 `DEADLINE_EXCEEDED`。报告的「got no answer」备注只统计前一种 |
| `methods[].timed_out_after_wait` | int | `timed_out` 中发出时剩余时间不到超时一半的调用 |
| `methods[].cut_off` | int | 已发出但没有得到状态 |
| `methods[].unreachable` | int | 从未到达目标 |
| `methods[].unclassified` | int | 发送方没有给出类别——发送方的缺陷，而不是对目标的观测 |
| `methods[].outside_timeline` | int | 未计入 `seconds`：调用的某个时刻落在时间线之外 |
| `methods[].<category>` | object | 该类别的应答 |
| `methods[].<category>.count` | int | 其中的调用数 |
| `methods[].<category>.p50`、`methods[].<category>.p90`、`methods[].<category>.p95`、`methods[].<category>.p99`、`methods[].<category>.max` | percentile? | 其应答时间 |
| `methods[].client_error` | int | 客户端拒绝发送 |
| `methods[].expect_failures` | []object | 未配置检查时省略此字段；没有被测响应违反规则时为 `[]`。按字段路径和运算符排序；不包含值、响应正文或正则表达式。 (未发布) |
| `methods[].expect_failures[].path` | string | Protobuf 字段路径 (未发布) |
| `methods[].expect_failures[].operator` | string | `equal`、`not_empty` 或 `regex` (未发布) |
| `methods[].expect_failures[].count` | int | 违反本条规则的被测响应数；不要把这些计数累加为额外的失败调用 (未发布) |
| `methods[].failure_codes` | []object | 按 gRPC 代码统计的失败调用 |
| `methods[].failure_codes[].code` | string | 规范的代码名（`UNAVAILABLE`）；列表可能扩充 |
| `methods[].failure_codes[].count` | int | 数量 |
| `methods[].failure_codes[].from_target` | bool | `true`——拒绝来自目标：经网络传回的状态或 REFUSED_STREAM，`false`——代码由客户端设置 |
| `methods[].error_samples` | map | 按失败类别（`request_error`、`overload`、`failure` 等）分组的已屏蔽示例，每类最多 3 个，按接收顺序排列。未使用 `-error-samples` 或该行没有示例时为 `{}`。每一项：`status`——与 `failure_codes` 中相同的代码名，没有代码或不是 gRPC 代码时为 `null`；`message`——`quota exceeded`、`invalid argument` 或 `[masked]` (未发布) |
| `methods[].slowest_calls` | []object | 未指定 `-slowest-calls` 时省略，无符合条件的调用时为 `[]`。每行最多 10 个，按精确延迟降序排列；相同延迟按较早发送时间，再按 ID 排列。是已完成调用的示例，而非分位数；不保留消息体或秘密请求头 (未发布) |
| `methods[].slowest_calls[].sent_at` | string | RFC 3339、UTC，秒的小数部分最多 9 位（受时钟分辨率限制）：生成器传输层接收待发送消息体的时刻，并非服务收到消息的时刻 (未发布) |
| `methods[].slowest_calls[].latency_ns` | int | 从计划时刻到调用完成的精确客户端观测耗时，单位为纳秒，不按直方图桶舍入；并非服务内部处理时间 (未发布) |
| `methods[].slowest_calls[].category` | string | 已完成调用的规范类别名称，与其他计数器一致 (未发布) |
| `methods[].slowest_calls[].request_id` | string | 发送端生成的 ID：32 个小写十六进制字符，与实际发送的 `x-request-id` 值完全相同 (未发布) |
| `methods[].silent_from_s` | int? | 目标从哪一秒起不再应答任何已发出的调用；`null`——没有沉默 |
| `methods[].silent_sent_rps` | int? | 在那之前一秒发出的调用数（如果沉默从第一秒开始，则为第一秒） |
| `methods[].silent_planned_rps_low`、`methods[].silent_planned_rps_high` | int? | 那一秒各阶段的计划速率；那一秒没有阶段在运行时也为 `null` |
| `methods[].last_answer_at_us` | int? | 目标应答过的最后一个调用的发出时刻；`null`——从未应答 |
| `methods[].dataset` | object? | 调用或场景步骤的请求文件；没有时为 null。步骤的覆盖率统计分配给已发出迭代的记录，而非实际到达的步骤。 |
| `methods[].dataset.file` | string | 配置里写的路径 |
| `methods[].dataset.sha256` | string | 文件在磁盘上原样的 SHA-256（含字节序标记），64 位十六进制 |
| `methods[].dataset.records` | int | 文件中的请求数 |
| `methods[].dataset.used` | int | 至少被分配一次的不同记录数。 |
| `methods[].dataset.used_max` | int | 单条记录被分配的最大次数；搜索中从第一个搜索阶段至本次运行结束。 |
| `methods[].dataset.order` | string | 记录的顺序或选择分布。 |
| `methods[].dataset.seed` | int? | 随机选择的种子，0 到 9007199254740991；文件顺序时为 null。 |
| `methods[].dataset.reuse` | bool | `false`——该调用每条记录最多发送一次（`dataset_reuse: false`）；否则为 `true` |
| `methods[].templates` | object? | 该调用的模板（`templates: true`）；`null`——没有。是对象，不是列表。 |
| `methods[].templates.placeholders` | []string | `data` 用到的占位符，已排序：`seq`、`uuid`。 |
| `methods[].templates.last_seq` | int | 该调用在进程内交给发送方的请求数，爬坡和预热计入在内：即最后一个的序号。搜索中统计整个搜索。 |
| `methods[].seconds` | []object | 按秒的时间线，见下文 |
| `methods[].windows` | []object | 运行的测量部分，最多分为 60 个窗口，见下文；运行没有窗口时为 `[]`（崩溃点搜索的一步、没有测到任何内容，或该方法不在计划速度最快的八个之内——见 `windows_omitted`）。 |
| `windows_omitted` | []string | 内存上限未给窗口的方法：运行只为计划速度最高的八个方法记窗口；没有削减时为空 |
| `recovery` | object | 可选的客户端恢复观测；未设置 `load.recovery` 时省略。不影响原有运行判定或退出码 (未发布) |
| `recovery.call_index` | int | 在 `load.calls` 中选定的原始调用编号，从 1 开始 (未发布) |
| `recovery.method` | string | 方法行键，与 `methods[].method` 一致 (未发布) |
| `recovery.spike_stage` | int | 选定的恒定高负载阶段编号，从 1 开始 (未发布) |
| `recovery.window_us` | int | 配置的完整观测窗口宽度，以整微秒计 (未发布) |
| `recovery.tolerance_percent` | string | 配置的 p99 允许增长量，以百分比字符串表示 (未发布) |
| `recovery.baseline_samples` | int | 零至三个计划完整基线窗口中单个可用、成功且未删失的延迟样本总数。可以包括来自不完整或其他不合格窗口的可用样本；即使合并后的基线 p99 边界为 `null`，该值也可能大于零（未发布） |
| `recovery.baseline_p99_low_ns` | int? | 考虑观测到的时钟步长而扩展后的合并基线 p99 下界，单位 ns；无有效基线证据时为 `null` (未发布) |
| `recovery.baseline_p99_high_ns` | int? | 考虑观测到的时钟步长而扩展后的合并基线 p99 上界，单位 ns；无有效基线证据时为 `null` (未发布) |
| `recovery.spike_planned` | int | 所选峰值阶段的计划发送时刻数 (未发布) |
| `recovery.spike_sent` | int | 这些峰值计划时刻中计为已发送的调用数，不代表服务端实际收到的调用数 (未发布) |
| `recovery.spike_failed` | int | 这些时刻中已发送且失败的调用数，不含中止的调用 (未发布) |
| `recovery.post_tail_ns` | int | 峰值之后被排除的最后不完整窗口的时长，单位 ns (未发布) |
| `recovery.status` | string | `confirmed`：两个连续完整窗口确定处于容差内；`not_confirmed`：充分观测但没有此窗口对；`insufficient_data`：无法可靠判断。这不是目标运行判定 (未发布) |
| `recovery.confirmation_us` | int? | 自峰值结束起，至第二个连续完整且确定处于容差内的窗口结束的整微秒数；未确认时为 `null`。不是首次较快回复的时间 (未发布) |
| `recovery.reason` | string | 原因代码：`invalid_run`, `generator_limited`, `clock_unreliable`, `baseline_incomplete`, `baseline_invalid`, `baseline_insufficient_samples`, `spike_incomplete`, `post_incomplete`, `post_invalid`, `post_insufficient_samples`, `threshold_uncertain`, `too_few_post_windows`, `no_confirmed_pair`, `confirmed_within_tolerance`, `first_two_within`。`first_two_within` 表示确认了窗口对，但不能证明瞬间恢复 (未发布) |
| `recovery.windows` | []object | 按时间顺序排列的完整计划观测窗口，最多三个基线窗口和 60 个峰值后窗口；没有时为 `[]` (未发布) |
| `recovery.windows[].phase` | string | `baseline` 或 `post` (未发布) |
| `recovery.windows[].index` | int | 该阶段内的窗口编号，从 1 开始 (未发布) |
| `recovery.windows[].start_ns` | int | 窗口计划起点相对于运行调度起点的偏移，单位 ns；按计划时刻归属窗口 (未发布) |
| `recovery.windows[].width_ns` | int | 计划的完整窗口宽度，单位 ns (未发布) |
| `recovery.windows[].planned` | int | 窗口中计划发送时刻数 (未发布) |
| `recovery.windows[].sent` | int | 这些计划时刻中计为已发送的调用数 (未发布) |
| `recovery.windows[].failed` | int | 这些时刻中已发送且失败的调用数，不含中止的调用 (未发布) |
| `recovery.windows[].samples` | int | 窗口内未删失的成功延迟样本数 (未发布) |
| `recovery.windows[].p99_low_ns` | int? | 考虑观测到的时钟步长而扩展后的 p99 下界，单位 ns；不合格的窗口为 `null` (未发布) |
| `recovery.windows[].p99_high_ns` | int? | 考虑观测到的时钟步长而扩展后的 p99 上界，单位 ns；不合格的窗口为 `null` (未发布) |
| `recovery.windows[].quality` | string | `eligible`、`incomplete`、`invalid` 或 `insufficient_samples`；合格窗口必须完整、有效、无失败且至少有 1000 个成功的精确样本 (未发布) |
| `recovery.windows[].relation` | string? | `within` 表示扩展后的整个 p99 区间在容差内，`above` 表示确定超过容差，否则为 `uncertain`；无合格的峰值后窗口和有效基线证据时为 `null` (未发布) |

### 秒：`methods[].seconds[]`

时间线覆盖整个运行，包括预热，直到最后一个发生了事情的秒。与总数不同，它保留每一个调用。核对方式：
`Σ begun` + `outside_timeline` 就是该方法的全部调用。

| 字段 | 类型 | 含义 |
|---|---|---|
| `methods[].seconds[].warmup` | bool | 该秒开始于被排除的窗口（爬升和预热）内。窗口在秒的中间结束（`warmup: 1.5s`）时，这一秒标为 `true`，但其中既有预热调用也有被测调用：`warmup: false` 各秒的 `Σ succeeded` 比总数少这一秒的被测部分 |
| `methods[].seconds[].begun` | int | 在该秒开始的调用 |
| `methods[].seconds[].succeeded`、`methods[].seconds[].overload`、`methods[].seconds[].failure`、`methods[].seconds[].client_error`、`methods[].seconds[].bad_response`、`methods[].seconds[].request_error`、`methods[].seconds[].timed_out`、`methods[].seconds[].unreachable`、`methods[].seconds[].cut_off`、`methods[].seconds[].aborted`、`methods[].seconds[].unclassified` | int | 在该秒结束的调用，按类别 |
| `methods[].seconds[].not_sent_generator`、`methods[].seconds[].not_sent_stream`、`methods[].seconds[].not_sent_connection` | int | 在该秒结束的发送前超时，按原因 |
| `methods[].seconds[].in_flight` | int | 该秒结束时的在途调用 |
| `methods[].seconds[].lag_calls`、`methods[].seconds[].lag_sum_us`、`methods[].seconds[].lag_max_us` | int | 对计划在该秒的调用：数量、启动延迟之和与最大值 |
| `methods[].seconds[].observed_calls` | int | 其中成功的调用 |
| `methods[].seconds[].observed_lag_sum_us`、`methods[].seconds[].transport_wait_sum_us`、`methods[].seconds[].service_time_sum_us` | int | 对成功的调用：启动延迟之和、发送前等待（连接和流）之和、从发送到应答的时间之和。三者相加即为它们的延迟 |
| `methods[].seconds[].planned_rps` | float | 计划在该秒给出的速率：计划与发送所覆盖的那部分秒内的平均值，保留 3 位小数；计划已结束处为 `0` |
| `methods[].seconds[].scheduled_sent` | int | 计划在该秒且已发出的调用；从未发出的不计入 |
| `methods[].seconds[].scheduled_failed` | int | 其中失败的调用，即既不在 `succeeded` 也不在 `aborted` 中结束。按计划的秒计数，不同于上面按结束的秒计数的类别字段；运行结束时仍在途的调用不计入，因此是下界 |

### 窗口：`methods[].windows[]`

窗口把运行的测量部分（从预热结束算起）切成每段 `max(1 秒, 测量部分 / 60)`（向上取整）的片段。
调用属于其计划时间所在的窗口，无论它何时结束。仅用于显示：总数、阈值和结论都不读取它们，
窗口的 p50 和 p99 只有两位有效数字，因此不与整体值按最后一位比较。打印的 `sent/s` 是向下截断的速率，从不向上取整：一行不会声称发出过没有出去的调用。

| 字段 | 类型 | 含义 |
|---|---|---|
| `methods[].windows[].start_us` | int | 窗口起点，距预热结束的微秒数。 |
| `methods[].windows[].width_us` | int | 窗口覆盖的运行时长：计划宽度，提前停止的运行的最后一个窗口则更短。 |
| `methods[].windows[].sent` | int | 计划在该窗口内且已发出的调用，定义与方法的 `sent` 相同。 |
| `methods[].windows[].failed` | int | 其中失败的调用，定义与方法的 `failed` 相同。 |
| `methods[].windows[].p50_us`、`methods[].windows[].p99_us` | int? | 窗口延迟的百分位，单位微秒；没有观测的窗口为 `null`。 |
| `methods[].windows[].p99_bound` | bool | 窗口的 p99 是下界：有未完成的调用达到了它。 |

### 场景：`scenarios[]`

每个场景一个对象。计数单位是迭代：一次调用和它之后的步骤，由计划的一个节拍发出（[场景](#场景调用之后的步骤)）。步骤的方法作为普通方法出现在 `methods[]` 中，所以 `leettest compare` 以同样的方式比较它们。

| 字段 | 类型 | 含义 |
|---|---|---|
| `scenarios[].name` | string | `load.calls[].scenario` 中的名称，原样 |
| `scenarios[].iterations` | int | 有多少次迭代结束；不是调用数 |
| `scenarios[].categories` | object | 每次迭代在 11 个类别之一中的结果（[类别](../en/report.md#reading-the-report)，英文）；所有键始终存在，总和等于 `iterations` |
| `scenarios[].categories.success`、`scenarios[].categories.request_error`、`scenarios[].categories.overload`、`scenarios[].categories.failure`、`scenarios[].categories.timed_out`、`scenarios[].categories.cut_off`、`scenarios[].categories.unreachable`、`scenarios[].categories.client_error`、`scenarios[].categories.bad_response`、`scenarios[].categories.aborted`、`scenarios[].categories.unclassified` | int | 以该结果结束的迭代数 |
| `scenarios[].latency` | object | 迭代的延迟：从计划的节拍到最后一步结束 |
| `scenarios[].latency.p50`、`scenarios[].latency.p99` | percentile? | 基于 `observations` 的百分位；`lower_bound` 同 `methods[].latency`：被超时或停止中断的迭代，至少持续了这么久。后续步骤没有发出的迭代，是到该步骤放弃那一刻为止的下界；没有发出的第一个步骤不计时。目标早早发来的 `DEADLINE_EXCEEDED` 是它自己的应答，按已测量计，同 `methods[].latency`。观测少于 100 时 `p99` 为 `null` |
| `scenarios[].observations` | int | 有延迟的迭代数 |
| `scenarios[].censored` | int | 其中只知道下界的 |
| `scenarios[].steps` | []object | 按顺序的步骤，第一个是调用本身 |
| `scenarios[].steps[].method` | string | 步骤的方法，写法同 `methods[].method` |
| `scenarios[].steps[].reached` | int | 到达该步骤的迭代数 |
| `scenarios[].steps[].failed_here` | int | 其中在该步骤失败的 |
| `scenarios[].steps[].aborted_here` | int | 其中在该步骤被中止的 |
| `scenarios[].steps[].not_sent_here` | int | 其中在该步骤未发出的 |
| `scenarios[].steps[].not_reached` | int | 未到达该步骤的迭代数：`reached` + `not_reached` = `iterations`，下一步骤的 `reached` = `reached` 减去前面三个计数 |
| `scenarios[].profile` | object | 完整迭代的可选阶段配置；没有配置时省略此字段（未发布） |
| `scenarios[].profile.call_index` | int | 原调用编号，从 1 开始（未发布） |
| `scenarios[].profile.stages` | []object | 字段与方法阶段相同，速率及数量按迭代计；`sent` 为已启动迭代，`failed` 为已启动但既未成功也未中止的迭代（未发布） |
| `scenarios[].profile.stages[].iterations` | int | 本阶段所有已测量的迭代结果，包括首步未发送（未发布） |

### 崩溃点搜索：`mode: "breakpoint"`

搜索输出的是另一种对象：`schema_version`、`leettest_version`、`target`、`started_at` 与上面的运行相同，
普通运行的其他字段不在顶层。每次运行连同它自己的完整报告都在 `breakpoint.runs` 中（[搜索](../en/report.md#breaking-point-search)）。

| 字段 | 类型 | 含义 |
|---|---|---|
| `method` | string | 搜索所施压的方法 |
| `breakpoint` | object | 搜索结果 |
| `breakpoint.outcome` | string | 封闭列表：`broke`、`broke_at_first`、`held_all`、`run_limit`、`stopped`、`invalid` |
| `breakpoint.held_rps` | int? | 目标撑住的最高速率；`null` — 没有撑住的 |
| `breakpoint.broke_rps` | int? | 目标崩溃或运行上限使搜索停下的最低速率；`null` — 未崩溃 |
| `breakpoint.errors_limit` | string | 搜索使用的错误上限，百分数：默认 `"1%"`。某一级超过它即崩溃；`100%` — 错误不会使某一级崩溃 |
| `breakpoint.why` | string? | 结束搜索的那次运行的原因，来自封闭列表：`errors`、`p99_limit`、`p99_vs_base`、`connection`、`no_recovery`、`generator`、`in_flight_cap`、`stream_limit`、`stream_wait`、`client_errors`、`clock_step`、`request_errors`；`null` — 没有原因。`client_errors`：上限只被客户端一侧的错误突破，目标自己的错误在上限之内；结果为 `run_limit` |
| `breakpoint.stop_reason` | string? | 谁结束了搜索：`dataset_exhausted`（`dataset_reuse: false` 的文件用完了）、`seq_overflow`（`{{seq}}` 放不进字段；仅在比最近一次发布更新的构建中）、`requested`（用户停止）；`null`——搜索自行结束 |
| `breakpoint.scenario` | string? | 被搜索的场景名称；`null` — 搜索针对单个调用 |
| `breakpoint.rate_unit` | string | 搜索的速率所计的单位：`iterations` — 场景每秒迭代数，`calls` — 每秒调用数 |
| `breakpoint.broke_step` | object? | 结束搜索的那次运行中最先崩溃的步骤；`null` — 调用，或未指明步骤。`why` 给出整个搜索的原因，`broke_step` 给出最先撞上自己的拐点或错误的步骤，因此两者可能点名不同的步骤：`why: "errors"` 且 `broke_step.step: 1` 时，第 1 步可能是因拐点崩溃（p99 涨了 3.4 倍，没有错误），而 7% 的错误在第 3 步 |
| `breakpoint.broke_step.step` | int | 步骤在场景中的位置，从 1 起：头部为 1 |
| `breakpoint.broke_step.method` | string | 该步骤所在行的方法，与该次运行报告的 `methods[].method` 一致 |
| `breakpoint.notes` | []string | 搜索的说明，面向人的 ASCII 文本；不要解析 |
| `breakpoint.runs` | []object | 按顺序列出所有运行 |
| `breakpoint.runs[].kind` | string | `step`、`repeat` 或 `probe` |
| `breakpoint.runs[].planned_rps` | int | 该次运行的计划速率 |
| `breakpoint.runs[].sent_rps` | int | 调用实际发出的速率：只有实际发出的才算撑住 |
| `breakpoint.runs[].broken` | bool | `true` — 该次运行使目标崩溃 |
| `breakpoint.runs[].recovered` | bool? | 对 `probe`：目标回到基线 p99 的 1.5 倍以内；`step` 和 `repeat` 为 `null` |
| `breakpoint.runs[].why` | string? | 该次运行的原因，与 `breakpoint.why` 相同的封闭列表；`null` — 没有原因 |
| `breakpoint.runs[].broke_step` | object? | 该次运行中最先崩溃的步骤；`null` — 调用，或未指明步骤 |
| `breakpoint.runs[].broke_step.step` | int | 步骤在场景中的位置，从 1 起：头部为 1 |
| `breakpoint.runs[].broke_step.method` | string | 该步骤所在行的方法 |
| `breakpoint.runs[].report` | object | 这次运行的完整报告，与普通运行的 JSON 是同一种对象（字段见上） |

## Markdown 摘要：`leettest summary`（未发布）

### 显示方法名称

要在发给服务开发者的摘要中显示 RPC 名称，请运行：

```sh
leettest summary -method-names report.json
```

只有在摘要的所有读者都有权查看这些名称时才使用这个选项。名称缺失或无效时显示短横线。阈值仍然引用行号。

### 不显示方法名称（默认）

`leettest summary report.json` 读取一份 `-json-file` 报告，把它的 Markdown 摘要打印到 stdout——供构建
任务自己的页面使用，那里读构建日志很不方便。文件是唯一的参数；其他参数个数都是退出码 `1`，文件不会被读取。

| 退出码 | 发生了什么 |
|---|---|
| `0` | 摘要已写出，无论报告里是什么：没达到的限值或无效的这次运行在这里只是页面上的文字，不是错误 |
| `1` | 文件读不出来，或者它不是这个 LeetTest 能生成摘要的 UTF-8 JSON（`schema_version` 不对、`mode` 不是 `run` 也不是 `breakpoint`、某个字段类型不对） |

输出是确定的：同一份文件永远给出同样的字节。里面只有报告本来就有的东西——方法名、目标地址、备注以及任何
自由文本都不会被打印，所以除了数字之外关于这次运行的内容不会上页面。摘要不认识的起因代码印成
`unrecognized`；摘要从不编造起因。出错信息既不点名文件也不点名其内容。

## 比较报告：`leettest compare`

`leettest compare [参数] before.json after.json` 读取两份同类的 `-json-file` 报告——两次搜索或两次
运行——并输出发生了什么变化。选项可以放在两个文件名之前、之间或之后。如果文件名以连字符开头，请在它前面加上 `--`。

| 参数 | 作用 |
|---|---|
| `-max-capacity-drop` | 两次搜索：容量（`held_rps`）下降的限值，按“之前”容量的百分比，例如 `10%`。不给时输出容量，但不判定 |
| `-max-p99-rise` | 两次运行：每个方法 p99 增长的限值，按“之前”p99 的百分比，例如 `20%` |
| `-max-errors-rise` | 两次运行：失败调用占比增长的限值，以百分点计，例如 `1%` |
| `-output` | stdout 中报告的格式：`text`（省略时）或 `json`，供脚本和 CI 使用。其他任何值——退出码 1，不读取文件 |

两种格式的退出码相同：`0` — 在限值内或没有限值，`1` — 报告无法读取或参数不匹配，`2` — 报告不可比较
或限值无法判定，`4` — 限值被突破（即使旁边还有一项无法判定的检查）。

p99 的增长按打印的 `ns` 计算和判定——即直方图桶的上沿，与运行报告一致；固定限值（`pass`、
`p99_limit`）比较所用的桶最小值，在这里不代入。真实的 p99 差落在 [之后最小值 − 之前上沿，
之后上沿 − 之前最小值] 内，其中最小值和上沿是每个 p99 所在桶的边缘。

报告中的 `scenarios` 块 `compare` 不读取：步骤的方法按普通方法比较。

## 对比 JSON

`leettest compare -output json` 向 stdout 写出一个对象和一个换行，别无其他；退出码为 1 时 stdout 为空。
退出码和 stderr 与文本相同。对象中是报告自己的数字和结论；其中没有变化的百分比——脚本根据数值自己
计算。`unknown` 的原因是 `checks[].reason` 中封闭列表里的一个值，而 `why` 是文本打印的同样的话。

方法名有两种写法。在 `differences` 和文本中，方法没有开头的 `/`（`pkg.Svc/Do`）。在 `checks[].method`
中，名称与报告中一致：运行带开头的 `/`（`/pkg.Svc/Do`），搜索不带。

按检查的类型不存在的字段是 `null`：`capacity` 的 `*_p99` 和 `*_errors` 为空，`p99` 的其余字段为空。
只有检查有限值时才有结论。

| 字段 | 类型 | 含义 |
|---|---|---|
| `schema_version` | int | 模式版本，现为 `1` |
| `mode` | string | 始终为 `"compare"` |
| `compared_mode` | string | 被比较报告的类型：`"run"` 或 `"breakpoint"` |
| `leettest_version` | string | 执行比较的 LeetTest 版本（不是报告的版本） |
| `base`、`new` | object | “之前”的报告和“之后”的报告 |
| `base.path`、`new.path` | string | 文件路径，与命令行中给出的一致 |
| `base.name`、`new.name` | string | 报告名称；空的保持 `""` |
| `base.started_at`、`new.started_at` | string | 开始时间，与报告中一致 |
| `base.leettest_version`、`new.leettest_version` | string | 写下该报告的 LeetTest 版本 |
| `base.labels`、`new.labels` | map | 护照的标签；没有护照或没有标签时为 `{}` |
| `comparable` | bool | `true` — 两份报告没有任何使其不可比较的差异，并且运行有共同的方法 |
| `differences` | []object | 使报告不可比较的差异，按比较顺序；没有则为 `[]` |
| `differences[].field` | string | 字段名，与 `differs:` 行中一致（`target`、`method`、`leettest_version`、`passport.config_sha256`、`schedule`、`methods`、`dataset <方法>`）。没有护照——`passport` |
| `differences[].base` | string | “之前”的值；`none` — 没有 `dataset`、护照或报告中没有 `schedule` |
| `differences[].new` | string | “之后”的值；对 `passport` — 有护照的一侧为 `present` |
| `verdict` | string? | 有限值的检查中最差的结论：`fail`，否则 `unknown`，否则 `pass`；`null` — 没有设限值 |
| `checks` | []object | 检查，按文本顺序：搜索一项（`capacity`），运行对每个共同方法按“之前”的顺序先 `p99` 后 `errors`；没有可比较的则为 `[]` |
| `checks[].method` | string | 检查的方法，名称见上 |
| `checks[].key` | string | `capacity`、`p99` 或 `errors` |
| `checks[].base_capacity`、`checks[].new_capacity` | object? | 搜索的容量；`null` — 未测量或是另一类检查 |
| `checks[].base_capacity.rps`、`checks[].new_capacity.rps` | int | 容量，rps |
| `checks[].base_capacity.bound`、`checks[].new_capacity.bound` | string | `exact` — 搜索崩溃了，`rps` 是撑住的最高速率；`lower` — 在崩溃前就结束了，容量不小于 `rps`；`upper` — 在第一级就崩溃了，容量小于 `rps` |
| `checks[].base_outcome`、`checks[].new_outcome` | string? | 搜索的 `breakpoint.outcome`；仅 `capacity` 有 |
| `checks[].base_p99`、`checks[].new_p99` | object? | 方法的 p99——与运行报告的 `latency.p99` 是同一种对象；`null` — 测量太少或是另一类检查 |
| `checks[].base_p99.us`、`checks[].new_p99.us` | int | p99，整数微秒 |
| `checks[].base_p99.ns`、`checks[].new_p99.ns` | int | p99，整数纳秒；增长按它计算。报告没有 `ns` 时——`us` × 1000 |
| `checks[].base_p99.lower_bound`、`checks[].new_p99.lower_bound` | bool | `true` — 尾部撞上了超时，真实的 p99 更大 |
| `checks[].base_errors`、`checks[].new_errors` | object? | 方法失败调用占比的各部分；`null` — 是另一类检查 |
| `checks[].base_errors.bad`、`checks[].new_errors.bad` | int | 所有失败的调用，以及被连接丢失的调用 |
| `checks[].base_errors.bad_client`、`checks[].new_errors.bad_client` | int | `bad` 中说明不了目标的部分：被拒绝的请求、客户端错误、我们自己的 `bad_response` |
| `checks[].base_errors.total`、`checks[].new_errors.total` | int | 已发出的调用和被连接丢失的调用；`0` 仍为 `0` |
| `checks[].limit_percent` | string? | 检查的限值，与参数中写的一致（`"20%"`）；`null` — 没有设限值 |
| `checks[].verdict` | string? | `pass`、`fail` 或 `unknown`；`null` — 没有限值 |
| `checks[].reason` | string? | 仅 `unknown` 有，取自下面的列表；否则为 `null` |
| `checks[].why` | string? | 仅 `unknown` 有：文本在 `unknown, ` 之后打印的同样的话；不要解析 |

`unknown` 的原因是封闭列表；前六项中第一个适用的胜出：

- `not_comparable` — 报告不可比较，数字不做对照；
- `method_invalid` — 一侧的方法无效；
- `invalid` — 一侧的运行无效；
- `incomplete` — 一侧的运行没有跑完；
- `generator` — 一侧被压测机自身拖住；
- `stream` — 一侧被 stream 上限拖住；
- `few_observations` — 测量太少，不足以得出 p99；
- `base_zero` — 基准为零（p99 为 0 µs 或容量为 0 rps），没有占比可言；
- `censored` — p99 撞上了超时，决定不了限值；
- `nothing_sent` — 一侧什么也没发出；
- `client_errors` — 起决定作用的是客户端自己的错误；
- `not_measured` — 一侧的容量未测量；
- `broke_at_first` — 搜索在第一级就崩溃了，看不到下降；
- `lower_bound` — 搜索在崩溃前就结束了，容量是下界。

## 比较连接数：`leettest compare-connections`（未发布）

比较同一实验的多次独立运行所保存的报告：

```sh
leettest compare-connections -min-p99-improvement 5% -output json one.yaml one.json two.yaml two.json four.yaml four.json
```

参数放在文件之前。每对文件依次为原始配置和自身保存的 `-json-file` 报告。必须显式指定大于 0%、小于 100% 的阈值，最多三位小数。默认输出文本。该命令完全离线：不连接目标、不发起负载、不读取配置引用的数据文件，也不改变普通的 `leettest compare`。

各配置的原始字节必须与其报告中的 `passport.config_sha256` 对应；解析后的配置除 `app.connections` 外必须相同。首版只支持通过 reflection 解析、固定速率的单个 unary 方法（可有 ramp 和 warmup），不支持 profiles、scenarios、flows、搜索、recovery、数据集、模板、DNS 或元数据刷新、外部描述符/证书文件及元数据替换。配置文件最多 1 MiB，报告最多 64 MiB。连接数必须不同，运行必须独立，配置连接数与打开的连接数一致，且不存在重连。目标、版本、机器 passport 特征和 in-flight 上限相同。只接受完整、有效、调度精确的运行：计划中的请求全部成功发送，并有足够的未删失的精确 p99 观测。按报告中的开始时间，运行区间不得重叠（包括 duration_us 截断带来的最多 999 纳秒不确定性）。持续时间须覆盖最后一个计划节拍，精确的 ramp 和 warmup 截止时间之后，必须有足够的测量节拍能在运行可能结束前达到 p50 与 p99 直方图桶的下界。这是分位秩可达的必要条件，并非重建每次请求的延迟。保存的 p50 须一致，时钟步长不得超过现有规则的四分之一 p50。任何缺失、有歧义、不支持或无效的证据都使整个观察结果为未知，不会悄悄丢弃该点。

按连接数对各点排序。从 a 到 b 的改善率为 (p99(a) − p99(b)) / p99(a)，达到阈值算作改善。只有一个连接数及至少两个更大的实测连接数的 p99 两两在两个方向上均严格小于阈值时，才报告观察到平台期。明显变差并非平台期。判断使用整数纳秒和精确分数，显示的百分比四舍五入为三位小数。两个可用连接数足以比较一对点，但不能确定平台期。

JSON 输出一个对象：`schema_version: 1`、`mode: compare_connections`、`outcome`（`observed_plateau`、`no_plateau_observed` 或 `unknown`）、`min_p99_improvement`、可为 null 的 `plateau_connections`、`points`（输入对编号、连接数、纳秒 p99、观测数、不可用原因）、相邻 `pairs`（起始与终止连接数、p99 改善百分比、观察结果）、未知原因和注意事项。退出码 0 表示已作出平台期观察判断（也包括未观察到平台期），2 表示未知，1 表示用法或写入错误。

这只是已测试负载和连接数下的客户端观察。负载均衡器或 DNS 可能把不同连接分配到不同后端。应重复运行以检查波动；平台期不能证明服务器瓶颈或容量上限，也不代表推荐的最佳连接数。

## 查看 schema：`leettest inspect`（未发布）

`leettest inspect [参数]` 读取 schema 并打印它的方法，或一个方法及其类型。该命令不调用任何东西：既不调用
服务方法，也不调用负载生成器；不写配置。schema 来源恰好一个：可重复的 `-proto`（配合可选的可重复
`-import-path`），或一个 `-protoset`，或一个用于 reflection 的 `-target`。来源不能混用，也没有隐式的
`-target`。

| 参数 | 作用 |
|---|---|
| `-proto` | 一个 `.proto` 文件；多个就重复该参数。导入在 `-import-path` 中查找，被导入文件的服务也会出现在列表里（未发布） |
| `-import-path` | 查找导入的目录；多个就重复该参数。`google/protobuf/…` 不需要路径（未发布） |
| `-protoset` | 描述符集合，即 `protoc --include_imports --descriptor_set_out` 写出的那种（未发布） |
| `-target` | 用于 reflection 的 gRPC 服务地址；只发 reflection RPC，不调用服务方法（未发布） |
| `-tls` | 为 `-target` 启用 TLS，最低版本 1.2；不带 `-tls` 时连接不加密。只能与 `-target` 一起用（未发布） |
| `-method` | 一个方法 `package.Service/Method`：打印签名和可达的类型定义，而不是列表（未发布） |

不带 `-method` 时，每个方法按全名的字典序各占一行：
`package.Service/Method 输入 -> 输出 类型`，其中类型为 `unary`、`server-streaming`、`client-streaming`
或 `bidirectional`。空 schema 打印 `no methods found`。reflection 服务
（`grpc.reflection.v1.ServerReflection`、`grpc.reflection.v1alpha.ServerReflection`）不出现在列表中。

带 `-method` 时，打印签名和所有可达类型的定义：类型按全名排序，字段按编号排序（编号、proto 名、JSON 名、
类型、重复性、必填性、显式 presence、真实 oneof 成员身份）。map 打印为 `map<键, 值>`，不带合成的 entry
条目；enum 按声明顺序打印，包括别名。每个类型只定义一次；循环和共享类型以引用形式出现。
`google.protobuf.Any` 不展开。注释、默认值和 custom options 不打印。

退出码：`0` — 结果完整，`1` — 出错（未知方法、名字不合法、缺少导入、reflection 关闭、超时、写入失败）；
出错时 stdout 为空，诊断信息在 stderr。reflection 查找限时 3 秒，与 `init` 相同。

## 负载峰值后的恢复（尚未发布）

只观测一个本地、一元且具有负载阶段的调用，不推断服务端内部状态。启用可选配置块时，四个字段均为必填：

    load:
      recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}

原始调用与选定调用的显式阶段索引均从 1 开始。峰值前一阶段与后一阶段保持相同的正恒定速率，峰值阶段保持更高的恒定速率。窗口是整微秒的正时长；容差为 0% 至 999999.999% 的字符串，最多三位小数。峰值后最多 60 个完整窗口；确认需要三个完整基线窗口与两个后续窗口，每个至少 1000 个成功且精确的观测。数据不足不会增加负载。不可与 ramp、warmup、breakpoint、flows、场景、real、-fake、-dry-run 或大于 1 的 -repeat 一同使用。原有 pass 和退出码不变。

所有配置的方法（不仅是被观测的调用）均须通过本地 `.proto` 文件、protoset 或服务端反射确认为一元方法。方法无法解析或属于流式调用时，运行会被拒绝，而非仅给出警告。没有本地描述文件时，`check` 仍只进行部分离线检查。

离线检查：`leettest check -c examples/recovery.yaml`。启动自己的本地参考服务，再运行 `leettest -c examples/recovery.yaml -output json`。示例从每秒 200 请求升到 500，再回到 200；不改变服务端延迟，也不保证服务减速。勿将这些速率用于未获授权的目标。

### 相同速率下的两种请求大小（未发布）

分别运行两次，而不是在同一个 dataset 中混用不同大小的请求。启动本地参考测试服务后，从仓库根目录执行以下命令，每次运行均发送每秒 100 个请求。测试服务的 `Transfer` 方法总是返回相同的响应，因此增大请求不会同时增大响应。

```sh
dir=$(mktemp -d)
cp examples/wallet.protoset "$dir/"
cat > "$dir/small.yaml" <<'YAML'
app:
  target: {ip: 127.0.0.1, port: 50051}
  tls: false
  protoset: wallet.protoset
load:
  calls:
    - method: wallet.v1.WalletService/Transfer
      rps: 100
      duration: 10s
      timeout: 1s
      data: {from: aaa}
YAML
sed 's/from: aaa/from: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/' "$dir/small.yaml" > "$dir/large.yaml"
leettest -plain -c "$dir/small.yaml" -json-file "$dir/small.json" &&
  leettest -plain -c "$dir/large.yaml" -json-file "$dir/large.json" &&
  leettest compare-payloads "$dir/small.yaml" "$dir/small.json" "$dir/large.yaml" "$dir/large.json"
```

只有最后一条 LeetTest 命令以离线方式运行。它输出各自的**配置所对应的未压缩 protobuf 请求体大小**（此处为 5 B 和 34 B）、实际测得的精确 p99，以及失败数和发送数。不输出文件名、凭据或请求体字段值。延迟差异是观测结果，并不能证明它是由请求大小造成的。

保留两份原始 YAML 文件、两份 JSON 报告及未改动的本地 protoset。每份报告都必须与其对应 YAML 文件的 SHA-256 一致；报告本身并未证明运行当时使用的是哪份 protoset。使用 gzip 时，观测到的平均未压缩请求体大小还必须与各自配置计算出的大小一致。不使用 gzip 时，大小是根据配置和 schema 重建的，并非线上测量值。

此命令支持以恒定速率运行一个一元调用，并且只给请求消息中一个顶层非 `repeated`、非 `map` 的 `string` 或 `bytes` 字段赋值（使用无歧义的 proto 字段名）。不支持 `google.protobuf.*` 的众所周知输入消息类型。使用当前 LeetTest JSON 格式的完整报告；不接受拼写或大小写不同的 JSON 键、缺少必需字段或相互矛盾的计数。仅支持上面的键及可选的 `app.compression: gzip`；TLS 和 timeout 可以省略。两个配置除了该字段的值之外必须相同。protoset 必须是配置文件旁的常规 `.protoset` 文件。大小限制：每份配置 1 MiB、每份 protoset 8 MiB、每份报告 32 MiB。缺少精度信息、记录的设置或机器“护照”不同、调用计数不完整、运行无效或时间区间重叠、调度不精确、样本量不足，这些情况都会报错，不给出比较结果。目前精确调度仅支持 Linux；护照一致并不能证明物理主机或目标服务的条件相同。普通的 `leettest compare` 仍会拒绝不同配置哈希的报告。
