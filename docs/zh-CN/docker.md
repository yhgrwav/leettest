# 在 Docker 容器中运行 LeetTest

> 已与俄文原文 [docs/ru/docker.md](../ru/docker.md) 核对（提交 `5ed9a12`）。

[← 返回文档](README.md)

镜像里有 CLI 和测试台架。注册表里还没有现成镜像，请自己构建：

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

在主机上放配置和报告并运行：

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
mkdir -p out
(set -C; docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" \
  leettest:local -c load.yaml -fake -plain -output json > out/report.json)
```

`-fake` 将负载发往内置的模拟目标。去掉它，负载会打向 `app.target`。主机上的服务可通过
`--add-host=host.docker.internal:host-gateway` 访问，另一个容器可通过 `--network container:<名称>` 访问。

主机上的 shell 把 stdout 中的 JSON 写入新文件 `out/report.json`，进度仍输出到 stderr。`set -C` 防止覆盖已有报告；如果运行未能启动，文件可能为空，请检查退出码。

如果改用 `-json-file` 并把目录挂载到 `/work/out`，容器中的 `10001:10001`（UID:GID）必须能写入该目录，仅执行 `mkdir -p out` 不一定够。主机上的权限和所有者取决于 Docker 的用户映射。如果目录不可写，使用上面的主机端重定向即可，无需更改所有者或允许所有人写入。

## 关于镜像

- `--load` 只构建一种架构。同一标签下同时包含 `linux/amd64` 和 `linux/arm64` 的镜像，只能用
  `--push` 推送到你的镜像仓库来构建，命令在 `examples/Dockerfile` 开头。
- 进程不以 root 运行，而是 uid 10001。
- 里面只有两个二进制文件，没有 Go 和源码。
- 入口点是 `leettest`，参数写在镜像名之后。要启动台架（`/usr/local/bin/stand`），请覆盖 entrypoint：

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

退出码不变：0 一切正常，1 没有报告，2 运行无效，3 在计划结束前停止，4 未守住阈值。在 CI 中如何使用见 [CI](ci.md)。

## compose

`examples/docker-compose.yml` 启动台架，施加一段简短负载，并通过绑定挂载把报告写入主机上的 `examples/out`。请先准备好这个专用目录，并确保容器用户可以写入（见上文）：

```sh
docker compose -f examples/docker-compose.yml up --build
```
