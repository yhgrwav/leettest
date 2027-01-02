# 导入 ghz 配置

[← 返回文档](../README.md)

> 译自 [docs/ru/guide/import-ghz.md](../../ru/guide/import-ghz.md)，版本 1d04ec54ffe3，2027-01-02。如有差异，以俄文版为准。

从现有 ghz 参数生成固定速率的单个 unary 方法配置，无需执行测试。例如：

```sh
leettest import-ghz -- ghz --call wallet.v1.WalletService/GetBalance --rps 10 --duration 10s --insecure localhost:50051
```

建议的 YAML 配置输出到 stdout，诊断信息输出到 stderr。开头的 `ghz` 可省略。
也可以将现有 ghz 设置保存为当前目录下的本地 JSON 文件 `ghz.json`：

```sh
leettest import-ghz --config ghz.json
```

保存或运行转换结果前，请检查目标、方法、数据和设置。转换器不会执行程序、
连接目标、打开配置所引用的文件或写入磁盘。相对的 proto、protoset、导入和 TLS
文件路径基于当前工作目录转换为绝对路径。默认启用 TLS 验证；`--insecure`
表示不使用 TLS 的明文连接。

支持单个方法、固定的正整数 RPS、正的持续时间、有限的超时（默认 20s）、
TLS 文件路径、`cname` 或明文 `authority`，以及单个静态 JSON 请求对象。
不支持 TOML、按请求数或最长时间执行的方案、变化的速率、显式 worker 数量、
async、流式选项、元数据、数据文件/stdin、二进制或多条消息、模板、
`skipTLS` 以及其他 ghz 选项（包括输出选项）。不支持的已知选项会明确提示，
不会直接丢弃；未知的任意选项名称和值不会被打印。输入最大 1 MiB，
JSON 嵌套深度最大为 64。错误时退出码为 1，不输出 YAML。

转换结果**不保证**与 ghz 的请求数、延迟或结果相同。调度、并发和持续时间停止行为
存在差异：ghz 默认在到达持续时间时关闭调用，而 LeetTest 可以等待执行中的调用。
支持显式的 `duration-stop=wait`，其他显式停止模式会被拒绝。

### 导入限制与检查

请选择位于本地存储的 JSON 文件。拒绝直接 URL、UNC 和设备路径、所选文件路径中的
符号链接或重解析点，以及已识别的 Windows 网络驱动器。转换器不能认证本地路径背后
的文件系统是否实际为本地存储（例如挂载文件系统）。文件导入支持 Linux、macOS
和 Windows；其他平台请使用参数。转换器不会检查模式，请自行确认方法为 unary；
只有显式的流式选项才能被识别和拒绝。

proto、protoset 和 TLS 路径值两端的空白按 ghz 的行为删除；文件名内部的空格保留。
单独导入路径两端的歧义空白会被拒绝。除 1 MiB 输入和嵌套深度 64 外，JSON
的结构节点（键和值）最多 4096 个，导入路径最多 4096 项，展开后导入路径的累计
大小和编码后的方案大小各最多 4 MiB。转换器保留源数值或拒绝转换；
ghz 本身可能对大整数取整（尤其是大于 2^53 的数）。
请指定不含符号链接、两端空白和 `..` 组件的真实文件路径。
