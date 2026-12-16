# 在 Docker 容器中运行 LeetTest

> 译自 [docs/ru/docker.md](../ru/docker.md)，对应快照 71c4a44，
> 2026-12-15。两者不一致时以俄文版为准。

[← 返回文档](README.md)

镜像里带有 CLI 和参考台架。它从本仓库构建；尚未发布公共镜像，所以先构建一次：

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

用主机上的配置压测，并把报告留在主机上：

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` 加载内置的假目标，不需要别的进程；去掉它就打向配置里的 `app.target`。
主机上的服务通过 `--add-host=host.docker.internal:host-gateway` 访问，或者加入
另一个容器的网络：`--network container:<名称>`。

标准输出是常规报告，错误输出是进度；`out/report.json` 落在主机上，属于你这个人，
而不是 root。

## 构建得到什么

- 镜像从仓库的克隆构建，没有发布好的镜像。`--load` 只把一种架构放进本地 Docker；
  要在同一标签下同时得到 `linux/amd64` 和 `linux/arm64`，需要 `--push` 到你的镜像仓库
  （命令见 `examples/Dockerfile` 开头）。
- 不用 root：进程以 uid 10001 运行，挂载进来的主机目录 `/work/out` 仍可写。
- 只有两个程序：最后一层没有 Go 工具链，也没有源码。
- 入口点是 `leettest`；任何参数都写在镜像名之后。台架位于
  `/usr/local/bin/stand` —— 启动它要覆盖 entrypoint：

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

退出码与任何一次运行相同：0 正常，1 没有报告（运行未进行或报告未写出），2 运行无效，
3 计划未完成即停止，4 未守住阈值。
在 CI 里这个代码就是结论 —— 见 [CI](ci.md)。

## compose

`examples/docker-compose.yml` 启动参考台架并对它跑一段简短负载，报告写入 `./out`：

```sh
docker compose -f examples/docker-compose.yml up --build
```
