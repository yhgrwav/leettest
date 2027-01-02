# LeetTest im GitLab CI

> Mit [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md) abgeglichen (Stand: `52d4efc6519287d83b00cb4d6a4d8abe3b1b66b7`). Bei Abweichungen gilt die englische Fassung.

[← Zurück zur Dokumentation](README.md)

Wie man eine Pipeline scheitern lässt, wenn der Dienst seine Grenzen nicht hält. Exit-Codes und JSON
stehen in [CI](ci.md), hier nur das, was in GitLab anders ist.

## Das Image

Der Job holt LeetTest aus einem Image ([Docker](docker.md)). Ein veröffentlichtes Image gibt es noch
nicht: Bauen Sie es, schieben Sie es in eine Registry, die Ihr Runner erreicht, und nennen Sie es bei
`image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

## Der Job

Kopieren Sie [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) in die `.gitlab-ci.yml` (oder
binden Sie es mit `include` ein) und legen Sie die Lastkonfiguration daneben. Im Beispiel startet der
Job den Stand selbst. Für Ihren eigenen Dienst lassen Sie die Stand-Zeile weg und richten
`app.target` auf den Dienst.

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

## Urteil und Bericht

- Ein Exit-Code ungleich null lässt den Job scheitern. `case` druckt eine lesbare Meldung statt eines
  nackten Codes.
- Ohne `pass` gibt ein gültiger, planmäßig abgeschlossener Lauf `0` zurück, unabhängig von den Antworten des Dienstes. Ein ungültiger Lauf endet mit `2`, auch wenn der Plan nicht abgeschlossen wurde. Ein gültiger, vorzeitig gestoppter Lauf mit Bericht endet mit `3`.
- `artifacts.when: always` behält `report.json`, auch wenn der Job an einer Grenze scheitert. Startete
  der Lauf nie (Code `1`), gibt es keine Datei.

## Wo der Runner zählt

Die Last kommt vom Runner, also landet alles zwischen ihm und dem Dienst in der Latenz. Fehlt dem
Runner CPU, meldet der Bericht `generator_late` mit Code `2`. Lassen Sie den Job neben dem Dienst
laufen (dasselbe Netz oder ein Service-Container), siehe [wo ausführen](reference.md#wo-man-es-ausführt).
