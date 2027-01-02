# 如何处理压测前后的 CLI 错误

> 译自 [docs/en/guide/errors.md](../../en/guide/errors.md)，对应 aa532cb。

## 压测前：CLI 提示配置有误

开始压测前，先执行 `leettest check -c leettest.yaml`。该命令只读取本地文件，不连接目标服务。根据标准错误输出（stderr）中的提示找到对应条目，修正文件后再执行同一条命令。

| 提示片段 | 原因 | 处理方法 |
|---|---|---|
| `config is empty: nothing to run` | `-c` 指定的文件没有配置内容。只有注释也算空配置。 | 检查文件路径。配置中应有目标和要调用的方法，可参考[钱包服务示例](../../../examples/protoset.yaml)。 |
| `unknown field "rsp"` | YAML 中表示调用速率的键名拼错了。 | 在提示指向的调用配置中，将 `rsp: 50` 改为 `rps: 50`。 |
| `rps must be positive: 0` | 这项调用的固定速率被设为零。 | 将 `rps` 设为所需的正数；如果不需要这项调用，就从配置中移除。 |
| `method not found on the target` | 执行 **check** 时，工具没有在**本地**描述文件中找到该方法。这不是服务端返回的错误。 | 按描述文件核对包名、服务名及方法名，例如 `wallet.v1.WalletService/GetBalance`。如果服务定义已变更，也要更新本地描述文件。 |
| `request data does not fit the method` | 请求数据与 RPC 的输入消息不匹配。提示后半部分给出方法名和具体原因。 | 例如，在钱包服务的请求中看到 `unknown field "wallet_typo"`，应把 `data` 下的该键改为 `wallet_id`。请核对请求消息，而不是响应消息。 |

**怎样确认已经修好？** 在仓库根目录执行 `leettest check -c examples/protoset.yaml`，应输出 `config OK: only local inputs were checked`。如果**没有本地描述文件**，输出会是 `config OK: no local schema; methods and request fields were not checked`。此时退出码为 0 并不代表方法名或请求数据正确。要离线检查这两项，请指定[本地描述文件](proto.md)。两种成功提示都不能证明目标服务可达。

## 压测结束后：报告提示测量无效

| 提示片段 | 原因 | 处理方法 |
|---|---|---|
| `运行无效：生成器落后于调度` | 压测机没能按计划发送请求。它自身的延迟影响了尾延迟，或者未发出的请求过多，导致结果无效。 | 不要用这次的 p99 评价服务。释放压测机资源，或降低请求速率后重测。比较结果时要考虑速率是否变了。 |
| `运行无效：时钟步长从` | 压测过程中系统时钟的分辨率降低了，而统计等待时间时用的阈值取自原先的时钟步长。 | 不要用这次按原因分类的等待时间做判断。请在高分辨率时钟稳定的机器上，用同一份配置重测。 |

以上是中文文本报告中的两个例子。退出码 2 的其他原因请参阅[运行无效](invalid.md)。
