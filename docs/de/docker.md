# LeetTest im Docker-Container

> Mit [docs/ru/docker.md](../ru/docker.md) abgeglichen (Stand: `5ed9a1247ce4ba2a351a084aa676c3e84e9ff57f`). Bei Abweichungen gilt die englische Fassung.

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
(set -C; docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" \
  leettest:local -c load.yaml -fake -plain -output json > out/report.json)
```

`-fake` belastet die eingebaute Attrappe. Ohne ihn geht die Last auf `app.target`. Einen Dienst auf
dem Host erreichen Sie über `--add-host=host.docker.internal:host-gateway`, einen anderen Container
über `--network container:<name>`.

Die Shell auf dem Host schreibt die JSON-Ausgabe in die neue Datei `out/report.json`. Der Fortschritt geht an stderr. `set -C` verhindert, dass die Shell einen vorhandenen Bericht überschreibt. Startet der Lauf nicht, kann die Datei leer bleiben. Prüfen Sie den Exit-Code.

Wenn Sie stattdessen ein Verzeichnis unter `/work/out` einbinden und `-json-file` verwenden, muss der Containerprozess mit UID:GID `10001:10001` dort schreiben dürfen. `mkdir -p out` allein reicht nicht aus. Eigentümer und Berechtigungen auf dem Host hängen davon ab, wie Docker die Benutzer zuordnet. Fehlt das Schreibrecht, nutzen Sie die Umleitung oben. Dafür müssen Sie weder den Eigentümer ändern noch allen Schreibrechte geben.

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

`examples/docker-compose.yml` startet den Testdienst, erzeugt kurz Last und schreibt den Bericht über einen Bind-Mount nach `examples/out` auf dem Host. Bereiten Sie dafür ein eigenes Verzeichnis `examples/out` mit den oben beschriebenen Schreibrechten vor:

```sh
docker compose -f examples/docker-compose.yml up --build
```
