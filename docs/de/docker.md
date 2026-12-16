# LeetTest im Docker-Container

> Übersetzt aus [docs/ru/docker.md](../ru/docker.md) bei 71c4a44,
> 2026-12-15. Bei Unterschieden gilt die russische Fassung.

[← Zurück zur Dokumentation](README.md)

Das Image enthält die CLI und den Referenz-Stand. Es wird aus diesem Repository
gebaut; ein veröffentlichtes Image gibt es noch nicht, also einmal bauen:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

Lasttest mit der Konfiguration vom Host und Bericht auf dem Host:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` belastet den eingebauten Fake-Target, sonst läuft nichts mit; ohne ihn
geht der Lauf gegen `app.target`. Ein Dienst auf dem Host ist über
`--add-host=host.docker.internal:host-gateway` erreichbar, oder der Container
tritt dem Netz eines anderen bei: `--network container:<name>`.

Auf stdout erscheint der normale Bericht, auf stderr der Fortschritt;
`out/report.json` liegt auf dem Host und gehört Ihrem Benutzer, nicht root.

## Was der Build liefert

- Das Image wird aus einem Klon des Repositorys gebaut; ein veröffentlichtes Image gibt es
  nicht. `--load` legt eine Architektur in das lokale Docker; `linux/amd64` und `linux/arm64`
  unter einem Tag brauchen `--push` in Ihre Registry (der Befehl steht oben in
  `examples/Dockerfile`).
- Nicht als root: der Prozess läuft unter uid 10001, `/work/out` bleibt für ein
  eingebundenes Hostverzeichnis beschreibbar.
- Nur zwei Programme: die letzte Schicht enthält weder die Go-Toolchain noch
  Quellen.
- Einstiegspunkt ist `leettest`; jedes Flag folgt dem Image-Namen. Der Stand
  liegt unter `/usr/local/bin/stand` — für ihn den Entrypoint überschreiben:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Die Exit-Codes sind derselbe Vertrag wie bei jedem Lauf: 0 in Ordnung, 1 kein
Bericht (der Lauf fand nicht statt oder der Bericht wurde nicht geschrieben),
2 ungültiger Lauf, 3 vor dem Plan gestoppt, 4 eine Grenzwertverfehlung. Im CI ist dieser Code
das Urteil — siehe [CI](ci.md).

## compose

`examples/docker-compose.yml` startet den Referenz-Stand und fährt einen kurzen
Lasttest gegen ihn; der Bericht kommt nach `./out`:

```sh
docker compose -f examples/docker-compose.yml up --build
```
