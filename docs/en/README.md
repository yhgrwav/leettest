# <img src="../../assets/icon.png" width="24" alt="" align="top"> Documentation

[English](../en/) · [Русский](../ru/) · [Deutsch](../de/) · [简体中文](../zh-CN/)

[← Back to home](../../README.md)

> Translated from [docs/ru/README.md](../ru/README.md) at 5877ab3, 2027-01-02. If they differ, the
> Russian one is right.

LeetTest shows at what load the service stops coping and how latency and errors behave on the way there. The report puts
the requested load next to the achieved one and shows client-side waits separately, so you can see
which latency is the service's and which is the generator's. What comes next is in the
[roadmap](roadmap.md).

| Question | |
|---|---|
| How do I install LeetTest? | [Install](guide/first-run.md#install) |
| How do I make a first run? | [First run](guide/first-run.md) |
| How do I create a config without hand-editing? | [The init wizard](guide/init.md) |
| How do I set the address, TLS, headers and a token? | [Connection](guide/connection.md) |
| How do I set the methods, the load and the duration? | [Load](guide/load.md) |
| At what load does the service stop coping? | [Breaking-point search](guide/search.md) |
| How do I make every request different: a file, templates? | [Data in requests](guide/data.md) |
| How do I load all the servers behind a balancer? | [Several connections](guide/connections.md) |
| What if the service does not serve reflection? | [Schema from `.proto`](guide/proto.md) |
| How do I compare a run before and after a change? | [Comparing runs](guide/compare.md) |
| How do I watch a run in real time? | [Grafana](guide/grafana.md) |
| How do I make a run a check with a verdict? | [Thresholds](guide/thresholds.md) |
| When does the report refuse its numbers, and why? | [Invalid run](guide/invalid.md) |
| The CLI rejected my config or reported an invalid run. What do I fix? | [CLI error messages](guide/errors.md) |
| How do I hand a developer a report with verifiable numbers? | [A saved run walkthrough](report-handoff.md) |
| How do I read the exit codes and the JSON in CI? | [CI](guide/ci.md) |
| How do I read the report, the exit codes and the JSON, and compare two runs? | [Report](report.md) |
| What does every config field and flag mean? | [Reference](reference.md) |
| What questions does LeetTest answer? | [Read](questions.md) |
| What problem does LeetTest solve? | [Read](problem.md) |
| How does it differ from ghz, k6 and JMeter? | [Read](why.md) |
| Which load-testing problems does it fix? | [Read](pitfalls.md) |
| What does it not do, and where do its numbers stop holding? | [Read](limitations.md) |
| What will not change within version 1.x? | [Read](stability.md) |
| How do I run LeetTest in CI and fail the build on a missed limit? | [Read](ci.md) |
| How do I run it in GitLab CI? | [Read](ci-gitlab.md) |
| How do I run LeetTest and the stand in Docker? | [Read](docker.md) |
| What is call chaining and why does it matter? | [Read](chaining.md) |
| Will there be a paid version? | [Read](commercial.md) |
| Where do I ask a question or leave feedback? | [Read](feedback.md) |
| What comes next? | [Read](roadmap.md) |

## Contributing

Issues and discussions are open. We accept pull requests after you sign the [CLA](../../CLA.md):
one line as a PR comment, and a bot checks it. The CLA is a license, not a transfer of rights; you
keep the copyright. Where to start is in [CONTRIBUTING.md](../../CONTRIBUTING.md), for AI agents in
[AGENTS.md](../../AGENTS.md).

## Support the project

[Address and QR code](../support.md).

## License

Apache 2.0 + Commons Clause 1.0 — see [LICENSE](../../LICENSE).

Companies can use the CLI and core internally for free, including in CI and to test commercial products. [Using LeetTest](commercial.md).
