# Ein einmaliger Kubernetes-Job

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

Führen Sie das Wallet-Beispiel gegen den Referenz-Testserver **im selben Pod** aus. Der Testserver lauscht ausschließlich auf der Loopback-Adresse; es gibt weder einen Service noch einen Ingress. Eine Startprüfung (Startup Probe) führt vor der Messung einen echten Test-RPC aus. Der Job verwendet das vorhandene Lastprofil mit 50 Anfragen pro Sekunde und einer Dauer von 10 Sekunden. Ein fehlgeschlagener Testlauf wird nicht wiederholt. Das Beispiel zeigt die Einrichtung eines Jobs und dient nicht dazu, den Durchsatz eines separaten Dienstes zu messen.

Erzeugen Sie im Stammverzeichnis des Repositorys die Manifeste und prüfen Sie die Anfrage anhand ihres lokalen Deskriptors, **ohne Cluster und ohne RPC**:

```sh
kubectl kustomize examples
go run ./cmd/leettest check -c examples/protoset.yaml
```

Für die Ausführung benötigen Sie einen **separaten kind-Testcluster** namens `leettest-demo` mit Kubernetes 1.33 oder neuer (native Sidecars), Docker Buildx und kubectl. Erstellen Sie das Image aus dem aktuellen Repository-Stand und laden Sie es in diesen Cluster. Der Job ruft das Image nicht aus einer Registry ab. Verwenden Sie das folgende lokale Image-Tag ausschließlich für dieses Beispiel.

```sh
docker buildx build --build-context repo=. --load -t leettest-recipe:local examples/ &&
kind load docker-image --name leettest-demo leettest-recipe:local
```

Erstellen Sie einen neuen Namespace. Alle Befehle wählen ausdrücklich den Testcluster aus. Lassen Sie diese Shell geöffnet, damit die Variable `ns` erhalten bleibt:

```sh
ns=$(printf '%s\n' '{"apiVersion":"v1","kind":"Namespace","metadata":{"generateName":"leettest-recipe-"}}' |
  kubectl --context kind-leettest-demo create -f - -o jsonpath='{.metadata.name}') &&
kubectl --context kind-leettest-demo -n "${ns:?}" create -k examples
```

Warten Sie, bis der Job abgeschlossen oder fehlgeschlagen ist, und drücken Sie dann Strg+C. Lesen Sie den Bericht aus dem Container **run**, nicht aus dem Testserver. Ein fehlgeschlagener Job ist kein bestandener Test: Prüfen Sie den Bericht und den Exitcode des Containers.

```sh
kubectl --context kind-leettest-demo -n "${ns:?}" get job leettest-recipe -w
kubectl --context kind-leettest-demo -n "${ns:?}" logs job/leettest-recipe -c run
kubectl --context kind-leettest-demo -n "${ns:?}" describe pod -l job-name=leettest-recipe
```

Nachdem Sie die Ausgabe gespeichert haben, löschen Sie ausschließlich den zuvor erstellten Namespace:

```sh
kubectl --context kind-leettest-demo delete namespace "${ns:?}"
```
