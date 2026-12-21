# What problem does LeetTest solve?

[← Back to docs](README.md)

> Translated from [docs/ru/problem.md](../ru/problem.md) at f0cea0f, 2026-12-20. If they differ,
> the Russian one is right.

A load test answers the question: **at what load does the service stop coping, and where is the
bottleneck.** That answer goes to the developers.

An honest answer needs two things.

**Load on several methods at once.** In production a service gets different calls at the same time:
many balance requests, fewer transfers, very few sign-ups. Methods share a connection pool, locks
and a cache, so alone they may behave differently than together. One `ghz` run loads one method
([source](why.md#sources)). In LeetTest it is one run: a list of methods, each at its own RPS, one
report.

**Seeing where the numbers lie.** A number with a measurement error looks the same as a correct one.
So the report puts the requested load next to the achieved one and shows client-side waits
separately. More on measurement errors on [a separate page](pitfalls.md).

LeetTest sees the service only from the outside: latency, throughput, errors. It does not see or
guess the service's CPU and memory. Those come from monitoring and are lined up with the load by
time.
