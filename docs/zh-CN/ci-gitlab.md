# 在 GitLab CI 中运行 LeetTest

> 已与俄文原文 [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md) 核对（提交 `52d4efc`）。

[← 返回文档](README.md)

服务守不住设定阈值时，如何让流水线变红。退出码与 JSON 见 [CI](ci.md)，这里只写 GitLab 不同的部分。

## 镜像

任务从镜像（[Docker](docker.md)）取得 LeetTest。目前没有现成镜像：自己构建，推送到 Runner 能访问的镜像仓库，并写进 `image`：

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

## 任务

把 [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) 复制进 `.gitlab-ci.yml`（或用 `include` 引入），并把负载配置放在旁边。示例里任务自己启动台架。针对你自己的服务时，删掉台架那行，把服务写进 `app.target`。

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

## 结论与报告

- `leettest` 的非零退出码会让任务失败。`case` 打印一句可读的消息，而不是光秃秃的数字。
- 配置里没有 `pass` 时，有效且完整的运行返回 `0`；这不代表服务健康。无效的运行返回 `2`，即使它同时也提前中止。有效但提前中止且生成了报告的运行返回 `3`。
- `artifacts.when: always` 会保存 `report.json`，即使任务因阈值不达标而失败。运行没有启动（退出码 `1`）时，没有这个文件。

## Runner 的位置为何重要

负载从 Runner 发出，所以 Runner 与服务之间的一切都计入延迟。Runner 的 CPU 不够时，报告会写 `generator_late`，退出码 `2`。让任务贴着服务跑（同一网络，或 service 容器），见[在哪里运行](reference.md#在哪里运行)。
