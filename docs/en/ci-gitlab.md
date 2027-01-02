# LeetTest in GitLab CI

> Translated from [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md) at 52d4efc6519287d83b00cb4d6a4d8abe3b1b66b7, 2027-01-02. If they differ, the Russian one is right.

[← Back to docs](README.md)

How to fail a pipeline when the service does not hold its limits. Exit codes and the JSON are in
[CI](ci.md); this page covers only what differs in GitLab.

## The image

The job takes LeetTest from an image ([Docker](docker.md)). There is no published image yet: build
it, push it to a registry your runner can reach and name it in `image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

## The job

Copy [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) into `.gitlab-ci.yml` (or pull it in
with `include`) and put the load config next to it. In the example the job starts the stand itself.
For your own service, drop the stand line and point `app.target` at the service.

```yaml
leettest:
  stage: test
  script:
    - stand -delay 20ms &
    - sleep 1
    - rc=0
    - leettest -c examples/ci.yaml -plain -json-file report.json || rc=$?
    - |
      case "$rc" in
        0) echo "load test passed" ;;
        2) echo "invalid run: the numbers are not about the service's load"; exit 1 ;;
        3) echo "the run stopped before its plan"; exit 1 ;;
        4) echo "a pass limit was missed"; exit 1 ;;
        *) echo "leettest exited with $rc and no report"; exit 1 ;;
      esac
  artifacts:
    when: always
    paths:
      - report.json
```

## Verdict and report

- A non-zero `leettest` code fails the job. `case` prints a readable message instead of a bare code.
- Without `pass`, a valid run that completes its plan returns `0` regardless of the service responses.
  An invalid run returns `2` even if it did not finish its plan. A valid run stopped before the end
  of its plan that produced a report returns `3`.
- `artifacts.when: always` keeps `report.json` even when the job fails on a limit. If the run never
  started (code `1`), there is no file.

## Where the runner matters

The load comes from the runner, so everything between it and the service ends up in the latency.
If the runner is short on CPU, the report says `generator_late` with code `2`. Run the job next to
the service (the same network or a service container), see [where to run](reference.md#where-to-run).
