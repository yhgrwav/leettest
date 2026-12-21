# 接下来会有什么

[← 返回文档](README.md)

> 译自 [docs/en/roadmap.md](../en/roadmap.md)，对应 1da8ba0，2026-12-20。如有出入，以英文版为准。

缺少某项功能？[提交 issue](https://github.com/yhgrwav/leettest/issues/new/choose)，描述你要解决的问题。疑问请发到 [Discussions](https://github.com/yhgrwav/leettest/discussions)。顺序取决于用户的需求，没有日期。

## 之后

- ~~**[调用串联](chaining.md)**：把一个方法响应中的字段填进另一个方法的请求。~~ 已完成：场景中的 `extract`，见[调用串联](chaining.md)。
- **长时间运行中刷新 token。** `app.metadata_refresh` 按配置的间隔重新读取 `${file:PATH}` 请求头文件。从 OAuth/IdP 端点获取 token 的功能尚在计划中。
- ~~**导出指标**到 Prometheus。~~ 已在 v0.6 完成：[Prometheus 指标](reference.md#prometheus-指标)。

## 付费版本

之后会推出面向团队的付费 Enterprise 版，详见[会有付费版本吗？](commercial.md)。
