# LeetTest im GitLab CI

> Übersetzt aus [docs/ru/ci-gitlab.md](../ru/ci-gitlab.md) bei 34179767a6d76ab0,
> 2026-12-15. Bei Unterschieden gilt die russische Fassung.

[← Zurück zur Dokumentation](README.md)

Diese Seite zeigt, wie eine GitLab-Pipeline rot wird, sobald der Dienst seine
Grenzwerte nicht mehr hält. Der vollständige Vertrag über Exit-Codes und JSON steht
auf der Seite [CI](ci.md); hier nur das, was in GitLab anders ist.

## Das Image

Der CI-Job holt LeetTest aus dem Container-Image: Es wird aus diesem Repository
gebaut und enthält die CLI zusammen mit dem Referenz-Stand
([Docker](docker.md)). Ein veröffentlichtes Image gibt es noch nicht, also schieben
Sie Ihren Build in eine Registry, die Ihr Runner erreicht, und nennen Sie ihn bei
`image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

Ein gemeinsames Docker-Hub-Image fehlt noch; bis dahin gehört die obige Registry Ihnen.

## Der Job

Kopieren Sie [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) in die
`.gitlab-ci.yml` Ihres Projekts (oder binden Sie es mit `include` ein) und legen Sie
die Lastkonfiguration daneben. Der Job tut dieselben vier Dinge wie jeder CI:
LeetTest installieren (das Image), den Dienst starten, die Last fahren, den
JSON-Bericht sichern. Im Beispiel startet der Job den Referenz-Stand selbst, damit
das Beispiel für sich steht; gegen Ihren eigenen Dienst lassen Sie die Stand-Zeile
weg und richten `app.target` auf ihn aus.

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

- Der Exit-Code von `leettest` ist das Urteil: ein ungerader Code lässt das
  Shell-Skript fallen, und mit ihm den Job. Das `exit 1` in jedem `case`-Zweig macht
  aus dem Code eine lesbare Meldung.
- Die Grenzen setzt `pass` in der Konfiguration: ein Lauf ohne sie gibt `0` zurück,
  wie der Dienst auch antwortet — das ist kein Kapazitätsnachweis.
- `artifacts.when: always` lädt `report.json` hoch, auch wenn der Job wegen einer
  verfehlten Grenze rot war; diesen Bericht lesen die Entwickler des Dienstes. Ein
  Lauf, der nie startete (Exit-Code `1`), hinterlässt keine Datei.

## Wo der Runner zählt

Die Last geht vom Runner weg, alles zwischen Runner und Dienst steckt in der Latenz,
und ein Runner ohne CPU-Reserve hält den Zeitplan nicht: Der Bericht meldet
`generator_late`, der Exit-Code ist `2`. Lassen Sie den Job neben dem Dienst laufen
(dasselbe Netz oder ein Service-Container) und siehe
[wo ausführen](reference.md#wo-man-es-ausführt).
