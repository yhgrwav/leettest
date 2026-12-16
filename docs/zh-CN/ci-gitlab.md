# 在 GitLab CI 中运行 LeetTest

> 译自 [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md)，对应快照 34179767a6d76ab0，
> 2026-12-15。两者不一致时以俄文版为准。

[← 返回文档](README.md)

本页说明服务守不住设定阈值时，GitLab 流水线如何变红。退出码与 JSON 的完整约定见
[CI](ci.md) 页；这里只写 GitLab 不同的部分。

## 镜像

CI 任务从容器镜像取得 LeetTest：镜像由本仓库构建，同时带有 CLI 和参考台架
（见 [Docker](docker.md)）。尚无公开镜像，所以请把你构建的镜像推送到你的 Runner
能访问的镜像仓库，并在 `image` 里写明它：

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

公共的 Docker Hub 镜像还没有；在那之前，上面的仓库归你自己。

## 任务

把 [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) 复制进你项目的
`.gitlab-ci.yml`（或用 `include` 引入），并把负载配置放在旁边。任务和任何 CI 一样
做四件事：安装 LeetTest（镜像）、启动服务、施加负载、保存 JSON 报告。示例里由任务
自己启动参考台架，好让示例自成一体；针对你自己的服务时，删掉台架那行，把
`app.target` 指向它。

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

- `leettest` 的退出码就是结论：非零会让 shell 脚本失败，任务随之失败。每个
  `case` 分支里的 `exit 1` 把一个数字变成一句可读的错误。
- 阈值来自配置里的 `pass`：没有它们的运行无论服务答成什么样都返回 `0`——这不是
  吞吐能力的证明。
- `artifacts.when: always` 会在任务因阈值不达标而失败时照常上传 `report.json`：
  服务的开发者读的就是这份报告。从未启动的运行（退出码 `1`）不会留下文件。

## Runner 的位置为何重要

负载从 Runner 发出，Runner 与服务之间的一切都计入延迟；CPU 不够的 Runner 守不住
发送计划：报告会写 `generator_late`，退出码是 `2`。让任务贴着服务跑（同一网络，
或 service 容器），并参阅[在哪里运行](reference.md#在哪里运行)。
