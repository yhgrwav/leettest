# A one-shot Kubernetes Job

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

Run the wallet example against the reference stand in the **same Pod**. The stand listens only on loopback; there is no Service or Ingress. A startup probe makes a real trial RPC before measurement. The Job runs the existing 50 RPS, 10-second profile and does not retry a failed run. This demonstrates Job wiring, not the throughput of a separate service.

From the repository root, render the resources and validate the request against its local descriptor **without a cluster or any RPC**:

```sh
kubectl kustomize examples
go run ./cmd/leettest check -c examples/protoset.yaml
```

To run it, use a **disposable kind cluster** named `leettest-demo`, Kubernetes 1.33 or later (native sidecars), Docker Buildx and kubectl. Build and load the checkout's image into that cluster; the Job never pulls it from a registry. Use the local image tag below only for this example.

```sh
docker buildx build --build-context repo=. --load -t leettest-recipe:local examples/ &&
kind load docker-image --name leettest-demo leettest-recipe:local
```

Create a fresh namespace; all commands explicitly select the demo cluster. Keep this shell open to retain `ns`:

```sh
ns=$(printf '%s\n' '{"apiVersion":"v1","kind":"Namespace","metadata":{"generateName":"leettest-recipe-"}}' |
  kubectl --context kind-leettest-demo create -f - -o jsonpath='{.metadata.name}') &&
kubectl --context kind-leettest-demo -n "${ns:?}" create -k examples
```

Watch until the Job completes or fails, then press Ctrl+C. Read the report from the **run** container, not the stand. A failed Job is not a pass: inspect the report and the container exit code.

```sh
kubectl --context kind-leettest-demo -n "${ns:?}" get job leettest-recipe -w
kubectl --context kind-leettest-demo -n "${ns:?}" logs job/leettest-recipe -c run
kubectl --context kind-leettest-demo -n "${ns:?}" describe pod -l job-name=leettest-recipe
```

After saving the output, remove only the namespace created above:

```sh
kubectl --context kind-leettest-demo delete namespace "${ns:?}"
```
