# LeetTest in GitLab CI

> Translated from [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md) at 34179767a6d76ab0,
> 2026-12-15. If they differ, the Russian one is right.

[← Back to docs](README.md)

This page shows how a GitLab pipeline goes red when the service stops holding its
pass limits. The full exit-code and JSON contract lives on the [CI](ci.md) page;
here is only what differs in GitLab.

## The image

The CI job takes LeetTest from the container image: it is built from this
repository and carries the CLI together with the reference stand
([Docker](docker.md)). No published image exists yet, so push your build to a
registry your runner can reach and name it in `image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

A shared Docker Hub image is not available yet; until then the registry above is
yours.

## The job

Copy [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) into your project's
`.gitlab-ci.yml` (or pull it in with `include`) and keep the load config next to
it. The job does the same four things as any CI: install LeetTest (the image),
start the service, run the load, save the JSON report. In the example the job
starts the reference stand itself so it is self-contained; against your own
service, drop the stand line and point `app.target` at it.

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

- `leettest`'s exit code is the verdict: a non-zero code fails the shell script,
  and with it the job. The `exit 1` inside each `case` branch turns the code into
  one readable message.
- The limits come from `pass` in the config: a run without them returns `0`
  however the service answered — that is not a capacity proof.
- `artifacts.when: always` uploads `report.json` even when the job went red on a
  missed limit: that report is what the service's developers read. A run that
  never started (exit code `1`) leaves no file.

## Where the runner matters

The load leaves from the runner, so everything between the runner and the service
enters the latency, and a runner short on CPU cannot hold the schedule: the report
says `generator_late` and the exit code is `2`. Run the job next to the service
(the same network, or a service container) and see
[where to run](reference.md#where-to-run).
