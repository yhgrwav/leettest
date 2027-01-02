# 一次性 Kubernetes Job

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

在**同一个 Pod** 中，针对参考测试服务运行钱包示例。参考测试服务仅监听环回地址，不创建 Service 或 Ingress。启动探针（startup probe）会在测量前执行一次真实的试探 RPC。Job 使用现有的负载配置：每秒 50 个请求，持续 10 秒。测试失败时不会重试。本示例演示如何配置 Job，而不是测量独立服务的吞吐量。

从仓库根目录生成资源清单，并使用本地描述符验证请求，**无需集群，也不会发送 RPC**：

```sh
kubectl kustomize examples
go run ./cmd/leettest check -c examples/protoset.yaml
```

实际运行需要名为 `leettest-demo` 的**独立 kind 测试集群**（Kubernetes 1.33 或更高版本，支持原生边车容器）、Docker Buildx 和 kubectl。根据当前检出的代码构建镜像并将其加载到该集群；Job 不会从镜像仓库拉取镜像。请仅在本示例中使用下面的本地镜像标签。

```sh
docker buildx build --build-context repo=. --load -t leettest-recipe:local examples/ &&
kind load docker-image --name leettest-demo leettest-recipe:local
```

创建新的命名空间。所有命令均显式指定测试集群。请保持当前 shell 会话开启，以保留变量 `ns`：

```sh
ns=$(printf '%s\n' '{"apiVersion":"v1","kind":"Namespace","metadata":{"generateName":"leettest-recipe-"}}' |
  kubectl --context kind-leettest-demo create -f - -o jsonpath='{.metadata.name}') &&
kubectl --context kind-leettest-demo -n "${ns:?}" create -k examples
```

观察 Job，直至其成功完成或失败，然后按 Ctrl+C。请从 **run** 容器读取报告，而不要从参考测试服务读取。Job 失败不代表测试通过：请检查报告和容器的退出码。

```sh
kubectl --context kind-leettest-demo -n "${ns:?}" get job leettest-recipe -w
kubectl --context kind-leettest-demo -n "${ns:?}" logs job/leettest-recipe -c run
kubectl --context kind-leettest-demo -n "${ns:?}" describe pod -l job-name=leettest-recipe
```

保存输出后，只删除上面创建的命名空间：

```sh
kubectl --context kind-leettest-demo delete namespace "${ns:?}"
```
