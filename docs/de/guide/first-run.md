# Der erste Lauf

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/first-run.md](../../en/guide/first-run.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Wir installieren LeetTest, beschreiben Last auf zwei Methoden, starten und lesen den Bericht. Ein
eigener Dienst ist nicht nötig, ein Testdienst gehört zu LeetTest. Wenn Sie mit einem KI-Agenten
arbeiten, geben Sie ihm [docs/agent.md](../../agent.md), dann macht er diese Schritte selbst.

## Wo man startet

Unter Linux oder macOS, neben dem Dienst: im selben Netz, Cluster oder auf dem CI-Runner. Alles
zwischen LeetTest und dem Dienst landet in der Latenz. Die Portweiterleitung von Docker Desktop zum
Beispiel erhöht sie spürbar ([Messungen](../../measurements.md)).

Windows taugt zum Ausprobieren, nicht zum Messen: Der Uhrenschritt liegt dort bei etwa 0,5 ms, und ein
Lauf gegen einen schnellen Dienst kann ungültig enden (`clock_step`, Code 2). Mehr in der
[Referenz](../../en/reference.md#where-to-run) (englisch).

## Installation

**Linux und macOS:**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | sh
```

Das Skript lädt das neueste Release, prüft die Prüfsumme und legt `leettest` nach `~/.local/bin`. Für
ein anderes Verzeichnis setzen Sie `LEETTEST_INSTALL_DIR=~/bin` vor `sh`.

**Windows:** Laden Sie das `.zip` von der [Release-Seite](https://github.com/yhgrwav/leettest/releases/latest)
und legen Sie `leettest.exe` in ein Verzeichnis aus dem `PATH`.

**Mit Go 1.26+:**

```sh
go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

Prüfung: `leettest -version`.

<details>
<summary>Ohne Skript installieren</summary>

Dieselben Schritte wie `install.sh`, ohne heruntergeladenen Code auszuführen. Nötig sind `curl`, `tar`
und `sha256sum` (unter macOS `shasum`). Für eine bestimmte Version setzen Sie `v=v0.8.0` in die erste
Zeile.

```sh
v=$(curl -fsSLI https://github.com/yhgrwav/leettest/releases/latest | tr -d '\r' | sed -n 's#.*/tag/##p')
f="leettest_${v#v}_$(uname -s | grep -qi darwin && echo darwin || echo linux)_$(uname -m)"
case $f in *_x86_64*) f=${f%_x86_64}_amd64 ;; *_aarch64*) f=${f%_aarch64}_arm64 ;; esac
f="$f.tar.gz"; d=${TMPDIR:-/tmp}/leettest-install; rm -rf "$d"; mkdir -p "$d"
for n in "$f" checksums.txt; do curl -fsSL -o "$d/$n" "https://github.com/yhgrwav/leettest/releases/download/$v/$n"; done
want=$(awk -v f="$f" '$2 == f || $2 == "*" f { print $1 }' "$d/checksums.txt")
got=$( (cd "$d" && sha256sum "$f" 2>/dev/null) || (cd "$d" && shasum -a 256 "$f") ); got=${got%% *}
[ -n "$want" ] && [ "$got" = "$want" ] || { echo "checksum mismatch for $f"; exit 1; }
mkdir -p "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}" && tar -xzf "$d/$f" -C "$d" leettest
mv "$d/leettest" "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest" && chmod 755 "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest"
rm -rf "$d"
export PATH="$PATH:${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}"
```

</details>

### Die Signatur prüfen

`install.sh` prüft die Prüfsumme, aber nicht die Signatur. Releases nach v0.7.0 haben eine signierte
`checksums.txt` und SBOMs. Laden Sie das Archiv, `checksums.txt` und `checksums.txt.sigstore.json` von
der [Release-Seite](https://github.com/yhgrwav/leettest/releases/latest) in einen Ordner und führen Sie
dort aus ([cosign](https://docs.sigstore.dev/cosign/installation/)):

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/yhgrwav/leettest/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

Unter macOS lautet der zweite Befehl `shasum -a 256 -c --ignore-missing checksums.txt`.

## Der Start

Speichern Sie in `leettest.yaml`, mit Adresse und Methoden Ihres Dienstes:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

- `tls: false` — ein Dienst ohne Verschlüsselung. Ohne diese Zeile ist TLS an.
- `method` — der volle Name: `paket.Dienst/Methode`. Ein `.proto` ist nicht nötig, das Schema holt
  LeetTest per gRPC Server Reflection vom Dienst. Ist Reflection aus, siehe [Verbindung](connection.md).
- `rps` — Anfragen pro Sekunde für diese Methode, `duration` — wie lange sie belastet wird.
- `warmup` — das Warm-up, es zählt nicht in die Statistik.

Die Konfiguration ohne Last prüfen (eine Anfrage je Methode, zeigt Anfrage und Antwort):

```sh
leettest -c leettest.yaml -dry-run
```

Der Start:

```sh
leettest -c leettest.yaml
```

Vor dem Start prüft LeetTest die Methoden und Anfrage-Bodys. Stimmt etwas nicht, ist der Exit-Code 1,
und es wird nichts gesendet. Mehr zum Zugang in [Verbindung](connection.md#gut-zu-wissen).

Im Terminal läuft ein Live-Bildschirm: RPS, Anfragen ohne Antwort, Fehler und Perzentile je Sekunde,
ein Reiter je Methode, `?` für die Hilfe. Das erste `q` (oder Strg+C) stoppt neue Anfragen, das zweite
bricht die laufenden ab, einen Bericht gibt es trotzdem. Das dritte beendet ohne Bericht. Ohne
Terminal (CI, ssh, Ausgabe in eine Datei) kommt einmal pro Sekunde eine Fortschrittszeile auf stderr,
im Terminal schaltet `-plain` sie ein:

```text
32.0s  sent 25600  rps 800  in-flight 47  failed 51  not-sent 0  p99 43ms
```

`in-flight` — gesendet, noch keine Antwort. `not-sent` — laut Plan fällig, aber nicht gesendet, etwa
weil sie auf eine freie Verbindung warteten.

Der Bericht geht nach stdout, Fortschritt und Fehler nach stderr. Beim ersten Start im Terminal fragt
LeetTest nach dem Farbschema.

### Editor-Hinweise (nicht veröffentlicht)

Für Feldvorschläge und YAML-Prüfung speichern Sie das [JSON-Schema der Konfiguration](../../../config.schema.json)
Ihrer LeetTest-Version neben der Konfigurationsdatei. Fügen Sie im Editor mit YAML Language Server
(z. B. VS Code mit der YAML-Erweiterung) diese erste Zeile in die Konfiguration ein:

```yaml
# yaml-language-server: $schema=./config.schema.json
```

Das Schema prüft die dokumentierte YAML-Struktur, nicht alle Parserregeln. JSON Schema betrachtet etwa
`10.0` als Ganzzahl, LeetTest verlangt jedoch bei RPS eine ganzzahlige Schreibweise. Dateien, Vorlagen,
Protobuf-Felder und Beziehungen zwischen Einstellungen prüft weiterhin LeetTest. Das Schema ist für den Lauf
nicht erforderlich.

## Was im Bericht steht

Am Ende steht eine Zeile je Methode: gesendet, Fehlschläge, `sent/s`, p50, p90, p95, p99. Das
Wichtigste:

- Die Latenz zählt ab dem **geplanten** Zeitpunkt. Hat der Dienst oder LeetTest selbst eine Anfrage
  verzögert, gehört das zur Latenz.
- `>2.0s` heißt „mindestens 2 Sekunden“: Ein Teil der Anfragen brach per Timeout ab, ihre echte
  Latenz ist höher.
- Fehler sind nach Kategorien aufgeteilt (`overload`, `failure`, `timed out` und andere). Die
  gRPC-Codes unter dem Bericht stehen in zwei Zeilen: „sent by the target“ — der Dienst oder ein Proxy
  hat den Status geschickt, „set by the client“ — es kam keine Antwort, den Status setzte LeetTest.
- Code `0` heißt „der Plan lief durch“, nicht „der Dienst ist gesund“. Für ein Urteil setzen Sie
  [Grenzen](../../en/report.md#pass-limits-a-run-as-a-check) (englisch).

Ausführlich in [Den Bericht lesen](../../en/report.md#reading-the-report) (englisch).

Die Sprache des Berichts wählen Sie im Terminal-Menü oder mit `--lang`:

```sh
bin/leettest -c examples/leettest.yaml -fake -plain --lang de
```

Verfügbar sind `en`, `ru`, `de` und `zh-CN`. Das Flag hat Vorrang vor der gespeicherten Einstellung.

## Ein Probelauf gegen den Testdienst

Im Repository liegt ein Test-gRPC-Dienst, den Sie steuern können. Er antwortet auf
`grpc.health.v1.Health/Check` und `wallet.v1.WalletService` und liefert Reflection. Sie wissen, was er
getan hat, und können den Bericht damit abgleichen. Nötig sind `git` und Go 1.26+.

```sh
git clone --depth 1 https://github.com/yhgrwav/leettest && cd leettest
go build -o bin/ ./cmd/leettest ./test/stand/cmd/stand
bin/stand -delay 20ms -hang-from 25s -life 3m > stand.log 2>&1 &
sleep 1
```

Der Dienst läuft im Hintergrund und hält nach 3 Minuten von selbst an (`-life 3m`). Er antwortet in
20 ms und verstummt 25 Sekunden nach der ersten Anfrage, wie ein Dienst, der unter Last umgefallen ist.

Die Konfiguration [`examples/tour.yaml`](../../../examples/tour.yaml) nutzt alle Felder, die sich lokal
prüfen lassen:

```yaml
name: tour

app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  metadata:
    authorization: Bearer ${LEETTEST_TOKEN}
    x-request-source: leettest-tour
  max_response_size: 1MiB
  connections: 1

load:
  warmup: 3s
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 300
      duration: 40s
      timeout: 500ms
      data:
        service: wallet.v1.WalletService
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 40s
      timeout: 500ms
      dataset: wallets.jsonl
      dataset_order: random
      dataset_seed: 42
```

- `name` — der Name des Laufs im Kopf des Berichts und im JSON.
- `metadata` — Header der Anfragen. `${LEETTEST_TOKEN}` kommt aus der Umgebung, das Token steht also
  weder in der Konfiguration noch in der Shell-Historie noch im Bericht. Eine nicht gesetzte Variable
  ist ein Fehler vor dem Start.
- `max_response_size` — eine Antwort über dem Limit gilt als `bad response`.
- `timeout` — wie lange auf eine Antwort gewartet wird, Standard 2 s.
- `data` — der Body der Anfrage in YAML.
- `dataset` — eine Datei mit Anfrage-Bodys statt `data`, ein JSON je Zeile
  ([`examples/wallets.jsonl`](../../../examples/wallets.jsonl)). `dataset_order: random` mischt die
  Zeilen, `dataset_seed` legt die Reihenfolge fest.
- `connections` — wie viele Verbindungen geöffnet werden, Standard 1. Ab zwei erscheint im Bericht der
  Block `Connections:`.

```sh
export LEETTEST_TOKEN=demo
bin/leettest -c examples/tour.yaml
```

Der Lauf endet so:

```text
run finished: 127.0.0.1:50051 in 40.5s
name: tour
settings: warm-up 3s, max in flight 5000, connections 1
sent 12950, failed 5248

method                                           sent   failed    sent/s       p50       p90       p95       p99
grpc.health.v1.Health/Check                     11100     4499       300    20.5ms    >500ms    >500ms    >500ms
  plan: 300 rps for 40s
wallet.v1.WalletService/GetBalance               1850      749        50    20.5ms    >500ms    >500ms    >500ms
  plan: 50 rps for 40s
  data: 4 of 4 requests from wallets.jsonl, each used up to 500 times, random order, seed 42

warm-up 1050 sent, excluded from stats

grpc.health.v1.Health/Check: at 300 rps, 4499 of 11100 calls (40.5%) got no answer within 500ms,
and nothing after the call sent at 25.0s of the run got one.
...
failed calls by gRPC code:
grpc.health.v1.Health/Check codes sent by the target: DeadlineExceeded 2
grpc.health.v1.Health/Check codes set by the client: DeadlineExceeded 4497
...
start lag, how late calls began against their schedule: p99 109us, max 225us.
...
5248 requests were abandoned before answering. A percentile shown as "> value"
is a lower bound: the real tail lies above it. Raise the timeout to see it.
```

(Linux, Docker, 9a08876.) Worauf man achtet:

- **`name:`, `settings:`, `plan:`** — womit der Lauf gestartet wurde. Ein Bericht aus einem Ticket lässt
  sich mit einem anderen vergleichen.
- **„at 300 rps … nothing after the call sent at 25.0s“** — der Dienst verstummte in der 25. Sekunde,
  wie vorgesehen. Gezählt wird nach dem Sendezeitpunkt, deshalb gilt die Verspätung von LeetTest nicht
  als Schweigen des Dienstes.
- **`>500ms`** — „mindestens 500 ms“: Ein Teil der Anfragen bekam keine Antwort.
- **`start lag`** — wie weit LeetTest hinter seinem Plan lag. Ist er groß, ist die Maschine mit
  LeetTest der Engpass. Der Bericht sagt es, wenn das den Schwanz der Latenz erklärt.
- **`clock step`** — die Genauigkeit der Uhr. Unter Linux fehlt die Zeile. Unter Windows (bei uns etwa
  0,5 ms) erscheint sie, und ist der Schritt gröber als ein Viertel von p50, ist der Lauf ungültig.

Weiter geht es mit derselben Konfiguration gegen andere Modi des Dienstes. Jeder Block hält den
vorigen Dienst an (`kill %%`) und startet einen neuen.

Der Dienst friert bei einem Timeout von 500 ms für 2 Sekunden ein:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -freeze-at 10s -freeze-for 2s -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

p50 und p90 bleiben bei etwa 21 ms, Anfragen in der Pause bekamen keine Antwort: etwa 4 %
`got no answer within 500ms`, p99 ist `>500ms`. Ein kurzes Einfrieren zeigt sich im Schwanz, statt im
Durchschnitt zu verschwinden.

Jede zehnte Antwort ist ein Fehler `RESOURCE_EXHAUSTED`:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -fail-every 10 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

Die Kategorie `overload`, der Code in der Zeile „sent by the target“.

Der Dienst erlaubt einen Stream je Verbindung, und jede Antwort dauert 150 ms:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 150ms -max-streams 1 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour.yaml
```

Über eine Verbindung beantwortet der Dienst höchstens 6–7 Anfragen pro Sekunde. Der Bericht zeigt
`connections: 1; target stream limit 1` und `not sent N: waited for a stream N`: Die Anfragen
warteten auf einen freien Stream und gingen nie raus. Das ist die Grenze der Verbindung, kein langsamer
Dienst.

Mit mTLS: Der Dienst mit `-mtls` schreibt Zertifikate nach `test/stand/certs` und verlangt ein
Client-Zertifikat, [`examples/tour-tls.yaml`](../../../examples/tour-tls.yaml) verweist darauf.

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -mtls -delay 20ms -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/tour-tls.yaml
```

Ganz ohne Dienst: `-fake` belastet eine eingebaute Attrappe, `target` aus der Konfiguration wird nicht
benutzt. Der Bericht ist mit `fake target` markiert.

```sh
bin/leettest -c examples/leettest.yaml -fake -fake-delay 30ms -fake-jitter 10ms
```

## Häufige Fehler

- **Code `0` als „der Dienst ist gesund“ gelesen.** `0` heißt „der Plan lief durch“. Die Gesundheit
  prüfen `pass`-Grenzen und der Bericht selbst.
- **Ein Dienst ohne TLS, aber kein `tls: false`.** TLS ist standardmäßig an, also gibt es einen Fehler
  mit Code 1.
- **Ein unvollständiger Methodenname.** Nötig ist `paket.Dienst/Methode`, ein Tippfehler fällt vor dem
  Start auf.
- **Reflection ist aus.** Eine Methode mit `data` startet nicht; geben Sie das Schema als Datei, siehe
  [Verbindung](connection.md).
- **Code 2 und „clock step“ unter Windows.** Starten Sie von Linux aus, neben dem Dienst.
- **Portweiterleitung von Docker Desktop.** Ihre Verzögerung landet in der Messung.

## Weiter

- [Verbindung](connection.md) — TLS, Header, Token.
- [Last](load.md) — Methoden, Tempo, Anlauf, Body der Anfrage.
- [Referenz](../../en/reference.md) (englisch) — jedes Feld und jedes Flag.
- [Stolpersteine](../pitfalls.md) — was Messungen verdirbt.
