# What comes next

[← Back to docs](README.md)

> Translated from [docs/ru/roadmap.md](../ru/roadmap.md) at 9127e4f, 2026-11-29. If they differ, the Russian
> one is right.

Missing something? [Open an issue](https://github.com/yhgrwav/leettest/issues/new/choose) and
describe the task. Questions go to [Discussions](https://github.com/yhgrwav/leettest/discussions).
The order depends on what users ask for; there are no dates.

## Later

- ~~**[Call chaining](chaining.md)**: a field from one method's reply goes into another's request.~~ Done: `extract` in a scenario, see [call chaining](chaining.md).
- **Token refresh** during a long run. `app.metadata_refresh` re-reads `${file:PATH}` header files
  at the configured interval. Fetching a token from an OAuth/IdP endpoint is planned.
- ~~**Metrics export** to Prometheus.~~ Done in v0.6: [Prometheus metrics](reference.md#prometheus-metrics).

## Paid version

A paid Enterprise version for teams will come later, see
[Will there be a paid version?](commercial.md).
