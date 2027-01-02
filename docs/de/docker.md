# LeetTest im Docker-Container

> Mit [docs/ru/docker.md](../ru/docker.md) abgeglichen (Stand: `8f3bbf472b40b4c0ce55782b983eb13611201578`). Bei Abweichungen gilt die englische Fassung.

[← Zurück zur Dokumentation](README.md)

Im Image stecken die CLI und der Teststand. Ein veröffentlichtes Image gibt es noch nicht, bauen Sie
es selbst:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

Ein Lauf mit Konfiguration und Bericht auf dem Host:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` belastet die eingebaute Attrappe. Ohne ihn geht die Last auf `app.target`. Einen Dienst auf
dem Host erreichen Sie über `--add-host=host.docker.internal:host-gateway`, einen anderen Container
über `--network container:<name>`.

Der Bericht geht nach stdout, der Fortschritt nach stderr. `out/report.json` erscheint auf dem Host
und gehört Ihnen, nicht root.

## Zum Image

- `--load` baut eine Architektur. Ein Image für `linux/amd64` und `linux/arm64` unter einem Tag
  braucht `--push` in Ihre Registry, der Befehl steht oben in `examples/Dockerfile`.
- Der Prozess läuft unter uid 10001, nicht als root.
- Drin sind nur die zwei Programme, ohne Go und ohne Quellen.
- Einstiegspunkt ist `leettest`, Flags folgen dem Image-Namen. Um den Stand
  (`/usr/local/bin/stand`) zu starten, überschreiben Sie den Entrypoint:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Die Exit-Codes sind dieselben: 0 — alles in Ordnung, 1 — kein Bericht, 2 — ungültiger Lauf, 3 — vor
dem Plan gestoppt, 4 — eine Grenze verfehlt. Wie man sie in CI nutzt, steht in [CI](ci.md).

## compose

`examples/docker-compose.yml` startet den Stand, fährt eine kurze Last und legt den Bericht nach
`./out`:

```sh
docker compose -f examples/docker-compose.yml up --build
```
