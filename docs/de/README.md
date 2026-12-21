<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="../../assets/readme/cover-mobile-de.svg">
    <img src="../../assets/readme/cover-de.svg" width="100%" alt="LeetTest — Lasttests für gRPC-Dienste.">
  </picture>
</p>

<div align="center">

[Русский](../ru/) · [English](../en/) · [Deutsch](../de/) · [简体中文](../zh-CN/)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](../../go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](../../LICENSE)
[![Unterstützen](https://img.shields.io/badge/unterstützen-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](../support.md)

</div>

---

> Übersetzt aus [README.md](../../README.md) bei be211be, 2026-12-16. Bei Abweichungen gilt die
> russische Fassung. Dazu ein Verzeichnis der deutschen Dokumentation, das im Original fehlt.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../en/README.md).

LeetTest ist ein Kommandozeilenwerkzeug für Lasttests von gRPC-Diensten.

## Wozu Lasttests?

Gewöhnliche Tests prüfen, ob ein Dienst richtig antwortet. Ein Lasttest prüft, wie er antwortet,
wenn viele Anfragen kommen.

- Sie haben ein Pet-Projekt geschrieben und wissen nicht, wie viele Anfragen es verkraftet und was zuerst bricht. [Der erste Lauf](guide/first-run.md)
- Sie haben den Code optimiert und wollen prüfen, ob er schneller geworden ist. [Läufe vergleichen](guide/compare.md)
- Ein Dienst bei der Arbeit steht vor einer Lastspitze, und Sie müssen seine Reserve kennen. [Suche nach dem Bruchpunkt](guide/search.md)
- Der Dienst hat Vorgaben für Latenz und Fehlerquote, und Sie müssen prüfen, ob er sie einhält. [Grenzen](guide/thresholds.md)
- Der Build soll scheitern, wenn eine neue Version langsamer geworden ist. [CI](guide/ci.md) · [GitLab CI](ci-gitlab.md)
- Sie müssen prüfen, wie der Dienst eine Mischung von Anfragen verkraftet: Lesen und Schreiben gleichzeitig, jede Methode in ihrem eigenen Takt. [Last](guide/load.md)
- Gleiche Anfragen treffen den Cache und liefern zu gute Zahlen, Sie brauchen unterschiedliche Daten. [Daten in Anfragen](guide/data.md)
- Ein Nutzer durchläuft eine Kette von Aufrufen, etwa „Bestellung anlegen → bezahlen“, und die ganze Kette muss geprüft werden. [Referenz: Szenarien](reference.md#szenario-schritte-nach-dem-aufruf)
- Der Dienst steht hinter einem Load Balancer, und die Last muss alle Kopien erreichen. [Mehrere Verbindungen](guide/connections.md)
- Der Dienst verlangt TLS und ein Token, oder Reflection ist ausgeschaltet. [Verbindung](guide/connection.md) · [Schema aus .proto](guide/proto.md)
- Sie wollen Latenz und Fehler während des Laufs sehen, nicht erst am Ende. [Grafana](guide/grafana.md)
- Sie wollen alles in einem Container starten, ohne Installation. [Docker](docker.md)

Eine kostenpflichtige Enterprise-Version von LeetTest für Teams und Organisationen ist geplant.
Die Entwicklung können Sie mit einer [Spende](../support.md) unterstützen.

## Funktionen

- Last mit festem Takt, in Anfragen pro Sekunde, auf mehrere Methoden gleichzeitig;
- die Latenz zählt ab dem geplanten Sendezeitpunkt, nicht ab dem tatsächlichen;
- Perzentile p50–p99.9 und Aufschlüsselung der Fehler nach Kategorien und gRPC-Codes;
- Methodenbeschreibung über Reflection, `.proto`-Dateien oder ein Protoset;
- Anfragekörper aus der Konfiguration, aus einer JSON-Lines-Datei oder mit den Platzhaltern `{{uuid}}` und `{{seq}}`;
- Szenarien: eine Kette von Aufrufen, in der der nächste Schritt Werte aus der vorigen Antwort übernimmt;
- Anlauf, Warm-up und Abbruch bei steigenden Fehlern;
- Grenzen für Latenz und Fehler mit Exit-Code für CI;
- Suche nach der Last, bei der der Dienst seine Grenzen nicht mehr einhält;
- TLS und mTLS, Header aus Umgebungsvariablen und Dateien, mehrere Verbindungen, gzip;
- Bericht im Terminal oder als JSON, Vergleich zweier Berichte, Prometheus-Metriken während des Laufs.

## Grenzen

- Nur unäre Aufrufe werden unterstützt. Streaming-Methoden werden beim Laden abgelehnt. [Details](limitations.md#was-es-noch-nicht-kann)
- Der Inhalt der Antworten wird nicht mit erwarteten Werten verglichen. Status, Größe und Dekodierungsfehler werden bewertet. [Details](limitations.md#was-es-noch-nicht-kann)
- Die Last kommt von einem einzelnen Rechner. Bei einer Messung hielt der Generator 35.550 RPS auf einem Kern und 108.400 RPS auf 12 Kernen. [Messung](limitations.md#wie-viele-rps-die-kerne-des-generators-halten)
- Exakte Zeitplanung gibt es nur unter Linux. Unter Windows kann ein Lauf gegen einen schnellen Dienst ungültig sein. [Details](limitations.md#wo-die-zahlen-nicht-mehr-vom-dienst-handeln)
- Bei einer Zieladresse ohne Schema und zwei oder mehr Verbindungen wird DNS einmal beim Start aufgelöst. Später durch Autoscaling hinzugefügte Pods erhalten keine Last. [Details](limitations.md#was-es-noch-nicht-kann)
- Der Bericht sieht nur die Client-Seite und kann nicht ermitteln, welche Ressource des Dienstes zum Engpass wurde. [Details](limitations.md#wo-die-zahlen-nicht-mehr-vom-dienst-handeln)
- Keepalive-Pings, binäre `-bin`-Header und passwortgeschützte private Schlüssel werden nicht unterstützt. [Details](limitations.md#was-es-noch-nicht-kann)

## Installation

**Linux und macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows mit installiertem Go**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

Die Binärdatei erscheint im aktuellen Ordner. Prüfen: `./leettest -version`.

## Ausprobieren

Das Beispiel läuft ohne Dienst, gegen den eingebauten Stub:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

Unter Windows verwenden Sie `curl.exe` und `./leettest.exe`. Der Lauf dauert 20 Sekunden, danach
wird der Bericht ausgegeben.

## Konfiguration

Ein Beispiel mit den meisten Einstellungen. Pflicht sind nur `app.target` und in jedem Aufruf
`method`, `rps` und `duration`, alles andere kann entfallen.

```yaml
name: wallet-load                 # Name des Laufs im Bericht
labels:                           # Kennzeichnungen, um Berichte zu unterscheiden
  env: staging
  commit: "a1b2c3d"

app:
  target:
    ip: wallet.staging.internal
    port: 443
  tls: true                       # standardmäßig true
  ca: certs/ca.pem                # eigenes Stammzertifikat statt der System-Zertifikate
  cert: certs/client.pem          # Client-Zertifikat für mTLS
  key: certs/client.key
  metadata:                       # Header jedes Aufrufs
    authorization: "Bearer ${WALLET_TOKEN}"   # Wert aus einer Umgebungsvariable
  connections: 4                  # Anzahl der gRPC-Verbindungen, standardmäßig 1
  compression: gzip               # Anfragekörper komprimieren
  max_response_size: 8MiB         # standardmäßig 4MiB
  protoset: wallet.protoset       # Methodenbeschreibung; ohne sie Reflection
  mode: real                      # Dienst mit echten Nutzern: ramp und stop_on_errors nötig

load:
  ramp: 30s                       # Anlauf von 0 auf rps
  warmup: 10s                     # zählt nicht zur Statistik
  stop_on_errors: 5%              # abbrechen, wenn bei einer Methode in 5 s über 5 % der Aufrufe scheiterten
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 500
      duration: 5m                # Zeit im festen Takt, nach dem Anlauf
      timeout: 500ms              # standardmäßig 2s
      dataset: wallets.jsonl      # Anfragekörper: eine Zeile der Datei
      dataset_order: random
      pass:                       # Grenzen; ist eine verletzt, Exit-Code 4
        p99: 150ms
        errors: 1%

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 5m
      timeout: 1s
      templates: true             # schaltet {{uuid}} und {{seq}} ein
      data:
        from: "w-{{seq}}"
        to: "{{uuid}}"
        amount: 100
      pass:
        p99: 300ms
        p999: 800ms
        errors: 0.5%

    - method: wallet.v1.WalletService/GetBalance
      scenario: pay-and-check     # Szenario: dieser Aufruf ist Schritt 1
      rps: 20
      duration: 5m
      templates: true             # nötig, damit Schritte {{extract.…}} lesen können
      data:
        wallet_id: "w-{{seq}}"
      extract:                    # Werte aus der Antwort für die nächsten Schritte
        wallet: wallet_id
      steps:
        - method: wallet.v1.WalletService/Transfer
          timeout: 1s
          templates: true
          data:
            from: "{{extract.wallet}}"
            to: w-77
            amount: 1

export:
  prometheus:
    listen: 127.0.0.1:9464        # /metrics während des Laufs
    linger: 0s                    # wie lange /metrics nach dem Ende bleibt
```

Suche nach dem Bruchpunkt: statt `rps` und `duration` erhöht LeetTest den Takt selbst in Stufen,
bis der Dienst seine Grenzen überschreitet.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100                     # Takt der ersten Stufe
    to: 2000                      # nicht höher gehen
    factor: 1.25                  # jede Stufe ist die vorige × 1.25
    hold: 10s                     # Länge einer Stufe
    settle: 2s                    # der Anfang einer Stufe zählt nicht zu ihrem Urteil
    p99_limit: 200ms
    errors_limit: 1%
```

Lauf ohne interaktive Ansicht, JSON-Bericht auf stdout:

```sh
./leettest -c leettest.yaml -plain -output json
```

Alle Felder, Flags und Exit-Codes stehen in der [Referenz](reference.md), die übrige
Dokumentation im [Verzeichnis](#den-bericht-lesen).

---

## Den Bericht lesen

Am Ende — ein Bericht je Methode: gesendet, fehlgeschlagen, `sent/s`, p50/p90/p95/p99.

- Ein Aufruf zählt ab seinem **geplanten** Zeitpunkt: Hat ihn das Ziel oder der Generator
  verzögert, steckt das in der Latenz.
- `sent/s` sind die gesendeten Aufrufe geteilt durch die Sendezeit: Ein Ziel, das am Ende des Laufs
  hängt, senkt diese Zahl nicht.
- Ein Perzentil, dessen Platz vom Timeout abgeschnittene Aufrufe einnehmen könnten, wird als
  **Untergrenze** ausgegeben: `>2.0s`. Kein Wert, sondern „mindestens".
- Unter der Tabelle bekommt eine Methode einen Block `over time`: der
  gemessene Teil des Laufs ab dem Ende des Warm-ups in höchstens 12 Zeilen; JSON hält bis zu 60
  Fenster. Ein Aufruf gehört zur Zeile seines geplanten Moments, egal wann er endete. Eine Zeile
  zeigt `sent/s`, den Anteil der Fehlschläge, p50 und p99 auf zwei signifikante Stellen, daher kann
  das p50 einer Zeile in der letzten Stelle vom p50 der Tabelle abweichen. Eine Zeile `no calls`
  heißt, dass in diesem Fenster kein Aufruf hinausging. Liegt die Rate unter einem Aufruf pro
  Fenster, ist das der Plan, kein Fehler: mit `plan:` der Methode vergleichen. Bei einem `ramp` sind
  die ersten Zeilen der Hochlauf: ein niedriges `sent/s` dort ist der Plan, kein Fehler; suchen Sie
  die Zeile, in der p99 oder der Fehleranteil steigt, bevor die Rate ihr Plateau erreicht hat.
- Die Zeile `traffic:` im Kopf des Laufs zeigt, wie viele Bit pro Sekunde die Nachrichtenkörper
  bewegt haben: gesendet und empfangen. Das ist eine Untergrenze: ohne
  HTTP/2-Frames, Header und TLS; der Empfang wird nach der Größe vor dem Entpacken gezählt. Unter
  der Methode ist `response: N B per call` die mittlere Antwortgröße der erfolgreichen Aufrufe, und
  bei einem Warm-up sind `warm-up: N calls, p50, p99` dessen eigene Zahlen, getrennt vom Lauf.
- Unter einer Methode mit `dataset` steht eine Zeile `data:`: wie viele
  Anfragen der Datei benutzt wurden und wie oft die am häufigsten benutzte rausging. Das heißt nicht,
  dass das Ziel so viele verschiedene Anfragen gesehen hat.
- Standardmäßig läuft die Last über **eine Verbindung** und landet auf **einem Backend**: hinter
  einem L4-Balancer (Kubernetes ClusterIP, NLB) und wenn DNS mehrere Adressen liefert. „Hält X
  nicht" betrifft dieses Backend, nicht den Dienst, und der Bericht zeigt das nicht. Um mehrere zu
  belasten, setzen Sie `app.connections`: Der Block `Connections:` im Bericht
  zeigt je Verbindung eine Zeile — Adresse, Aufrufe, Fehleranteil und p99 —, sodass ein
  zurückbleibendes Backend sichtbar wird. Ein L7-Balancer, der einzelne Anfragen verteilt (Envoy,
  ein gRPC-Ingress), verteilt auch eine Verbindung. Der Bericht gibt aus, wie oft die Verbindung neu
  aufgebaut wurde und welches Limit gleichzeitiger Streams das Ziel angekündigt hat.

**Kategorien.** Antworten außer einem Erfolg werden in Zeilen aufgeteilt, jede mit eigenen
Perzentilen. Der Status kann von einem Proxy vor dem Ziel stammen statt vom Ziel: nginx ohne
lebendes Backend antwortet `UNAVAILABLE`, und der Client kann das eine nicht vom anderen
unterscheiden.

- `request error`: Der Aufruf würde bei jeder Rate scheitern — eine falsche Anfrage oder eine, die
  das Ziel oder ein Proxy zu groß fand.
- `overload`: Der Status sagt überlastet oder nicht verfügbar, `RESOURCE_EXHAUSTED` oder
  `UNAVAILABLE`. Das sind die Worte des Status, keine Diagnose des Ziels.
- `failure`: Der Status sagt, der Aufruf ist kaputtgegangen: `INTERNAL`, `UNKNOWN`, `DATA_LOSS`,
  `CANCELLED` von der Gegenseite, `ABORTED` (ein Konflikt gleichzeitiger Änderungen, kein
  Kapazitätsmangel).
- `bad response`: Eine Antwort kam, und der Client nahm sie nicht an: größer als
  `app.max_response_size`, mit einer Kodierung komprimiert, die der Client nicht angekündigt hat,
  oder sie verletzt die Einzelantwort-Form: ein OK ohne Nachricht oder eine zusätzliche Nachricht.
- `client error`: Der Client selbst verweigerte das Senden: Die Anfrage ließ sich nicht kodieren,
  oder ein Codec oder Interceptor schlug fehl.

Aufrufe, die das Ziel nie erreicht haben, zählen als Fehler, bleiben aber aus den Perzentilen. Eine
Anfrage, die rausging, aber keinen Status bekam — die Gegenseite hat den Stream zurückgesetzt oder
die Verbindung getrennt —, wird gesondert gezählt, als `cut off`: Das Ziel oder ein Proxy könnte sie
verarbeitet haben, was bei einem Schreibvorgang ein Grund ist, auf Duplikate zu prüfen. Ein Aufruf,
den unser eigenes Anhalten abgeschnitten hat (Ctrl+C, SIGTERM), ist `aborted`, unabhängig vom Code:
keine Ablehnung durch das Ziel.

| Code | Status kam über die Leitung | Code vom Client gesetzt, Anfrage ging raus | Code vom Client gesetzt, Anfrage ging nicht raus |
|---|---|---|---|
| `INVALID_ARGUMENT`, `NOT_FOUND`, `ALREADY_EXISTS`, `PERMISSION_DENIED`, `UNAUTHENTICATED`, `FAILED_PRECONDITION`, `OUT_OF_RANGE`, `UNIMPLEMENTED` | `request error` | `cut off` | `client error` |
| `RESOURCE_EXHAUSTED` | `overload`; „larger than max" von grpc-go ist ein `request error` | `cut off`; eine Antwort über unserem Limit ist eine `bad response` | `client error` |
| `UNAVAILABLE` | `overload` | `cut off`; ein vom Ziel vor der Verarbeitung abgelehnter Stream ist `overload` | `unreachable`; dasselbe |
| `CANCELLED`, `UNKNOWN`, `INTERNAL`, `DATA_LOSS`, `ABORTED` | `failure`; ein OK ohne Antwort, wie grpc-go es sieht, ist eine `bad response` | `cut off`; eine Antwort, die sich nicht entpacken ließ, ist eine `bad response` | `client error` |
| `DEADLINE_EXCEEDED` | Timeout | Timeout | Timeout, nicht gesendet |

Eine zu große Anfrage wird am Fehlertext von grpc-go erkannt. Ein Ziel mit anderer Implementierung
(Envoy, Java) formuliert es anders, und seine Ablehnung landet bei `overload` statt bei
`request error`.

`UNAVAILABLE` bei einem abgelehnten Stream ist die Übersetzung von grpc-go für das RST_STREAM
REFUSED_STREAM des Ziels: Den Code hat der Client gesetzt, die Ablehnung kam aber vom Ziel, deshalb
steht er in der Zeile „sent by the target". Das Ziel hat einen solchen Stream nicht verarbeitet
(RFC 9113 §8.7).

Unter dem Bericht werden fehlgeschlagene Aufrufe nach gRPC-Code auf zwei Zeilen aufgeschlüsselt.
„sent by the target" — der Status kam über die Leitung, vom Ziel oder einem Proxy. „set by the
client" — der Client hat den Code selbst gesetzt: Niemand antwortete, der Stream wurde
zurückgesetzt, unsere Deadline lief ab, oder der Client lehnte die Antwort ab. `DEADLINE_EXCEEDED`
vom Ziel ist meist unsere eigene Deadline: Sie geht im Header `grpc-timeout` ans Ziel. Die Kategorie
sagt, wessen Fehler es ist, der Code, wonach man in den Logs des Ziels suchen soll.

**Wartezeiten auf Client-Seite.** Die Latenz enthält alles, worauf ein Aufruf auf unserer Seite
gewartet hat: einen verspäteten Generator, das Warten auf die Verbindung, das Warten auf einen
freien Stream. Sinkt ohne sie das p99 mindestens einer Methode um 10 % oder mehr, oder sind manche
Aufrufe nie rausgegangen, gibt der Bericht ein Urteil, nennt die im p99-Ende häufigste Ursache und
gibt p99 ohne die Wartezeiten aus — die Zeit, die der Aufruf beim Ziel verbracht hat. Liegt die
Ursache darin, dass die Streams ausgingen, ist die Kapazität des Ziels über „Limit × Verbindungen"
nicht gemessen. Hat ein Aufruf zuerst auf den Resolver gewartet, landen die Interceptoren des
Aufrufers ebenfalls in der Verbindungswartezeit, sodass p99 ohne Wartezeiten etwas zu niedrig
ausfallen kann. Nie rausgegangene Aufrufe werden nach Grund aufgeteilt. Eine Verschiebung unter
10 % ist kein Urteil, sondern ein Hinweis mit der Zahl; ist p99 eine Untergrenze, ist die
Verschiebung unbekannt und es gibt keinen Hinweis.

**Uhr.** Das Werkzeug misst den Uhrenschritt des Hosts vor und nach dem Lauf. Ein merklicher
Schritt gibt eine Zeile aus: `clock step 502us on this host: every latency and wait is +/- 502us`.
Unter Linux beträgt der Schritt einige zehn Nanosekunden, und es gibt keine Zeile.

### Der Pass des Laufs

Über dem Bericht steht ein Pass: auf welcher Maschine und mit welcher Konfiguration der Lauf gemacht
wurde, damit sich zwei Berichte vergleichen lassen, ohne zu raten, worin sie sich unterscheiden. Ihn
haben der Lauf und die Suche nach dem Bruchpunkt.

```text
machine: linux/amd64, 8 CPU, GOMAXPROCS 8, quota 4, go1.27.1; config sha256:3f9a1c0d2b7e
labels: commit=abc123, env=staging
```

- `quota` ist das CPU-Limit des Containers (cgroup), wie gesetzt; ohne Limit fehlt dieser Teil.
- Der Hash ist das SHA-256 der Konfigurationsdatei, wie sie auf der Platte liegt; ihn zeigt auch
  `sha256sum load.yaml`; im Text stehen die ersten 12 Ziffern, im JSON alle. Jede Änderung der Datei,
  auch an einem Kommentar, ändert den Hash. Er wird vor dem Einsetzen von `${ENV}` gebildet:
  Geheimnisse in `metadata` schreiben Sie über `${ENV}`, nicht als Wert in die Datei.
- Labels sind `labels:` in der Konfiguration und `-label key=value` in der
  Kommandozeile (wiederholbar; das Flag überschreibt denselben Schlüssel aus der Konfiguration):

```sh
leettest -c load.yaml -label env=staging -label commit=abc123
```

Ein Schlüssel besteht aus lateinischen Buchstaben, Ziffern und `_.-`, bis zu 64 Zeichen; ein Wert ist
ein String bis zu 256 Bytes, in YAML setzen Sie eine Zahl in Anführungszeichen (`build: "1.10"`). Eine
Verletzung ist Exit-Code `1` vor dem Start. Im JSON ist der Pass das Feld `passport`,
und bei einem `dataset` steht neben `file` ein `sha256`; alle Felder stehen in der
[Referenz](reference.md#json-felder).

## Wann ein Lauf ungültig ist

Es gibt einen Bericht, aber seine Zahlen handeln nicht von der Last auf das Ziel (Exit 2), wenn:

- **die Grenze `-max-in-flight` erreicht wurde.** Timeouts und Grenze werden vor dem Start so
  geprüft, dass ein hängendes Ziel sie nicht erreicht; wird sie erreicht, fehlte dem Generator CPU.
- **jeder gemessene Aufruf einer Methode ein `request error`, `client error` oder eine
  `bad response` ist.** Der Hinweis nennt Methode, Ursache und was zu tun ist.
- **die Uhr des Hosts gröber ist als ein Viertel des p50** einer Methode, oder der Schritt während
  des Laufs auf 1 µs oder mehr wuchs (`clock_step`). Messen Sie von Linux aus.
- **die Verspätung des Generators das p99-Ende bestimmt hat** (`generator_late`): Die Latenzen enthalten die Verspätung dieses Rechners und messen nicht das Ziel.
  Geben Sie dem Generator mehr CPU, senken Sie die Rate oder teilen Sie sie auf mehrere Rechner auf.
  Beurteilt wird eine Methode ab 100 Beobachtungen. Der Bericht nennt die Methoden.
- **sich eine `pass`-Grenze nicht entscheiden lässt** (`thresholds_undecided`): zu wenige
  Beobachtungen, der Generator war zu spät, Aufrufe warteten auf einen freien Stream, am Ende der
  Verteilung stehen Aufrufe ohne Antwort. Der Block `Thresholds:` nennt die Grenze und den Grund.

## Grenzen: ein Lauf als Prüfung

Ohne `pass` gibt ein Lauf, der sein Ende erreicht, `0` zurück, egal wie das Ziel antwortete. Damit
der Lauf selbst „hält / hält nicht" sagt, setzen Sie Grenzen unter den Aufruf:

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
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c pass.yaml
echo $?
```

Am Ende des Berichts steht ein Block: das schlechteste Urteil und eine Zeile je Grenze. Für einen
gesunden Dienst:

```
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

Die Schlüssel: `p50`, `p90`, `p95`, `p99`, `p999` und `errors`; eine Latenzgrenze braucht `errors`
daneben, und `errors: 100%` schaltet die Fehlerprüfung ab — dann sind auch die Latenzgrenzen nichts
wert. Die Grenze der Suche nach dem Bruchpunkt ist `breakpoint.pass.held_rps`. Eine verfehlte Grenze
gibt Code `4`, eine Grenze, die sich nicht entscheiden lässt (zu wenige Beobachtungen, ein
verspäteter Generator, am Ende der Verteilung Aufrufe ohne Antwort), Code `2`. Alle Schlüssel,
Urteile und Gründe stehen in der [Referenz](reference.md#grenzen-pass); ein Beispiel mit allen
Schlüsseln ist [`examples/pass.yaml`](../../examples/pass.yaml).

## Exit-Codes

Ohne `pass` gibt ein Lauf, der sein Ende erreicht, `0` zurück, egal wie das Ziel antwortete:
**`0` heißt nicht „der Dienst ist gesund"**. Mit `pass` heißt `0`, dass jede Grenze geprüft und
eingehalten wurde. Die Codes haben einen Rang: Ein ungültiger Lauf (`2`) steht über einem
unvollständigen (`3`); ein Anhalten, das einen Bericht ausgab, ist immer `3`; ein beendeter Lauf, der
eine Grenze verfehlt hat, ist `4`, und Grenzen machen aus einem ungültigen oder angehaltenen Lauf kein
`4`.

| Code | Was passiert ist |
|---|---|
| `0` | Der Plan lief durch, der Bericht ist vollständig; mit `pass` sind alle Grenzen eingehalten |
| `1` | Der gewünschte Bericht wurde nicht erzeugt: der Lauf fand nicht statt (Flags, Konfiguration, Verbindung) oder der Bericht konnte nicht in `-json-file` geschrieben werden. stderr nennt den Grund |
| `2` | Der Lauf ist ungültig (siehe oben) oder eine `pass`-Grenze lässt sich nicht entscheiden. Es gibt einen Bericht, aber seine Zahlen handeln nicht von der Last oder beantworten die Frage der Grenze nicht |
| `3` | Der Lauf hielt vor seinem Plan an. Es gibt einen Bericht, und er deckt nur ab, was durchging |
| `4` | Ein beendeter Lauf hat eine `pass`-Grenze verfehlt. Es gibt einen Bericht, `outcome` im JSON ist `complete` |
| `130` | Ohne Bericht abgebrochen nach Ctrl+C |
| `143` | Ohne Bericht abgebrochen nach SIGTERM |

Wie das Anhalten funktioniert, steht in der [Referenz](reference.md#anhalten).

## JSON für Skripte und CI

Mit `-output json` bekommt stdout genau ein JSON-Objekt und einen Zeilenumbruch; alles andere geht
nach stderr, sodass stdout direkt in `jq` gehen kann. Das Objekt wird nur für einen Lauf ausgegeben,
der stattfand (Codes `0`, `2`, `3`, `4`); bei `1`, `130` und `143` ist stdout leer. Das Feld
`outcome` (`complete`, `invalid` oder `incomplete`) passt zum Exit-Code `0`, `2`, `3`; Code `4` ist
`complete`, und welche Grenze verfehlt wurde, sagt das Feld `thresholds`. Die
einzige Abweichung: Konnte der Bericht nicht in die Datei geschrieben werden,
ist der Code `1`, und auf stdout steht weiter das Objekt des Laufs.

Den Text im Log und das JSON für den nächsten Schritt aus einem Lauf liefert
`-json-file`:

```sh
leettest -c load.yaml -json-file report.json
```

Auf stdout steht, was `-output` sagt (standardmäßig Text); `report.json` enthält dasselbe Objekt,
das `-output json` ausgibt. Die Datei wird vor dem Start angelegt und nie überschrieben: Existiert
sie oder fehlt ihr Verzeichnis, ist der Code `1` und das Ziel bekommt keinen Aufruf. Ein Lauf ohne
Bericht (etwa `1` bei der Verbindung oder `130`) hinterlässt keine Datei. Schlägt das Schreiben nach
dem Lauf fehl, nennt stderr den Pfad und den Fehler, und der Code ist `1`.

Das Schema ist über `schema_version` versioniert, derzeit `1`, und es ist ein Vertrag; der
Bildschirmtext ist es nicht: Werten Sie das JSON aus, nicht den Bildschirm. Die Regeln:

- ein neues Feld kommt ohne Versionswechsel hinzu; ein Feld umzubenennen, zu entfernen oder seinen
  Typ zu ändern, erhöht `schema_version`;
- die Werte einer Aufzählung (`outcome`, `unchecked[].reason`, die Codes in `failure_codes`) können
  ohne Versionswechsel wachsen;
- ein Verbraucher muss unbekannte Felder überspringen und einen unbekannten Aufzählungswert
  verarbeiten, ohne zu scheitern.

Die Einheit steht im Feldnamen: `_us` sind ganze Mikrosekunden, `_s` ganze Sekunden; die Rate `rps`
ist die einzige gebrochene Zahl. Ein Wert, den der Lauf nicht hervorgebracht hat, ist `null`, nicht
`0`. Ein Perzentil ist ein Objekt `{"us": 1234, "ns": 1234567, "lower_bound": false}`: `ns` ist der
Wert des Histogramms in ganzen Nanosekunden, `us` derselbe Wert auf Mikrosekunden abgeschnitten;
`pass:` urteilt nach dem niedrigsten Wert derselben Histogramm-Klasse (höchstens 0,1 % unter `ns`),
`leettest compare` nach `ns`; bei einem Bericht, der vor diesem Feld geschrieben wurde, nehmen sie
`us` × 1000. Mit `lower_bound: true` ist es eine Untergrenze, kein Wert. Latenzen
sind die Werte des Histogramms auf 3 signifikante Stellen (ein Fehler bis 0,1 %), Zählungen sind
exakt. Zeiten zählen ab `started_at` (RFC 3339, UTC), dem
Beginn des Plans, Aufwärmen eingeschlossen; auch `duration_us` schließt das Aufwärmen ein.
`in_flight` einer Sekunde ist, wie viele Aufrufe an ihrem Ende unterwegs waren. Die Codes in
`failure_codes` sind kanonische Namen (`UNAVAILABLE`). Zum Abgleich: Die Summen des Laufs sind die
Summe der Methoden, und über die Sekunden einer Methode ist `Σ begun` plus `outside_timeline` jeder
Aufruf der Methode, Aufwärmen eingeschlossen.

Entscheidungen sind Felder, kein Text: `invalid_reasons` (`in_flight_cap`, `nothing_measured`,
`clock_step`), `methods[].invalid_reason` (`request_error`, `client_error`, `bad_response`, `mixed`
oder `null`), `tail_wait_cause` (`generator`, `stream`, `connection` oder `null`) und die Zahlen je
Ursache in `client_waits`. `notes` und `unchecked[].error` sind Text für Menschen und werden frei
umformuliert: Werten Sie sie nicht aus.

Das Schweigen des Ziels: `methods[].silent_from_s` ist die Sekunde, ab der das Ziel keinen der
gesendeten Aufrufe beantwortet hat, `methods[].silent_sent_rps`, wie viele Aufrufe in der Sekunde
davor rausgingen, `methods[].silent_planned_rps_low` und `_high` die geplante Rate der Stufen in
dieser Sekunde. Ohne Schweigen sind alle `null`; die geplante Rate ist auch `null`, wenn in dieser
Sekunde keine Stufe lief. `planned_rps_low` und `_high` sind die Rate des ganzen Plans.

Der Textbericht wird nur in ASCII ausgegeben. Zeichen außerhalb von ASCII, in einem Methodennamen
oder im Fehlertext des Ziels, werden als `\uXXXX` ausgegeben (jenseits von U+FFFF als
Surrogatpaar, wie in JSON). `notes` im JSON tragen denselben maskierten Text.

### Suche nach dem Bruchpunkt

Ein Abschnitt `load.breakpoint` statt `rps` und `duration` des Aufrufs:
LeetTest erhöht die Last in Stufen und nennt die Stufe, die das Ziel gehalten hat, und die, bei der
es brach. Genau ein Aufruf, ohne `rps`, `duration` und `load.warmup`.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100         # erste Stufe, rps
    to: 2000          # höher geht es nicht
    factor: 1.25      # nächste Stufe = letzte × factor; oder step: 100 — so viel rps mehr
    settle: 5s        # Beginn einer Stufe, geht nicht ins Urteil ein; unter der Hälfte von hold
    hold: 30s         # Länge einer Stufe
    p99_limit: 200ms  # optional; ohne ihn bricht eine Stufe bei p99 über dem Dreifachen der besten gehaltenen
    errors_limit: 1%  # optional; eine Stufe bricht, wenn mehr als dieser Anteil der Aufrufe fehlschlug
```

Eine Stufe bricht, wenn mehr als `errors_limit` ihrer Aufrufe fehlschlugen (standardmäßig 1 %; genau
so viel wird noch gehalten, `100%` — Fehler brechen nicht) oder ihr p99 die Grenze überschritt. Ein
Aufruf, der wegen der Verbindung nicht gesendet wurde, bricht die Stufe bei jedem `errors_limit`.
Fehler auf der Client-Seite (`request_error`, `client_error`, `bad_response`) beweisen nicht, dass das
Ziel brach: Wird das Limit nur mit ihnen überschritten, hält die Suche als `run_limit` mit der
Ursache `client_errors` an, statt einen Bruchpunkt zu nennen; `held_rps` bleibt. Eine gebrochene Stufe wird nach einer Pause wiederholt und, außer der ersten, nach Proben auf der
ersten Stufe: Das Ziel muss zu seinem früheren p99 zurückkehren. Eine Stufe gilt nur dann als
gehalten, wenn der Generator das Geplante gesendet hat — mindestens 99,9 % der Aufrufe des
Messfensters. Sonst ist es die Grenze des Laufs, nicht des Ziels. Vor der ersten Stufe steht in
stderr eine Zeile `breakpoint: up to N steps, at most T`: wie viele Stufen und wie lange die Suche im
schlimmsten Fall dauert. Eine Verbindung für die ganze Suche; reißt das Ziel sie ab, ist die Stufe
gebrochen, einen Wiederaufbau gibt es nicht.

Die erste Stufe muss genug Aufrufe für ein p99 messen: `from × (hold − settle)`, der Bruchteil wird
abgerundet, mindestens 100. Eine Suche, deren erste Stufe weniger misst, wird vor jeder Last
abgelehnt: `invalid breakpoint: the first step measures 40 calls, a p99 needs 100: raise from, hold
or lower settle` — am p99 der besten gehaltenen Stufe werden die folgenden Stufen und die Proben
gemessen. Eine Stufe, die dennoch ohne p99 endet (zu wenige ihrer Aufrufe haben eine gemessene
Latenz), setzt diese Bezugsgröße nicht; eine Probe ohne Bezugsgröße gilt als erholt, und der Bericht
sagt das in einer Notiz (`no baseline: the first step measured too few calls for a p99, the knee was
not checked`).

Das Ergebnis (`outcome` im JSON) ist eine geschlossene Liste: `broke` (hielt X, brach bei Y),
`broke_at_first` (brach schon bei der ersten Stufe — fangen Sie niedriger an), `held_all` (hielt alles
bis `to`), `run_limit` (der Generator, das Limit einer Verbindung oder `-max-in-flight` war zu Ende:
über das Ziel oberhalb ist nichts bekannt), `stopped` (Ctrl+C), `invalid` (eine Stufe war ein
ungültiger Lauf). Die Ursache (`why`) ist ebenfalls eine geschlossene Liste: `errors`, `p99_limit`,
`p99_vs_base`, `connection`, `no_recovery`, `generator`, `in_flight_cap`, `stream_limit`,
`stream_wait`, `client_errors`, `clock_step`, `request_errors` oder `null`. Das Fehlerlimit steht
als String in `breakpoint.errors_limit`. `held_rps` und `broke_rps` sind
`null`, wo es keinen gibt. Im Suchmodus ist das JSON ein anderes Objekt: `mode: "breakpoint"`, keines der
Felder eines gewöhnlichen Laufs auf der obersten Ebene, jeder Lauf mit seinem vollständigen Bericht
in `breakpoint.runs` (`kind`: `step`, `repeat`, `probe`; `planned_rps` und
`sent_rps`). Ein gewöhnlicher Lauf schreibt `mode: "run"`.

Exit-Codes: `0` für `broke`, `broke_at_first`, `held_all`, `run_limit` — das sind Befunde; `2` für
`invalid`; `3` für das Anhalten mit einem einzelnen Ctrl+C; `4` — die Suche hielt weniger als
`breakpoint.pass.held_rps`.

### Zwei Suchen vergleichen

Zwei Berichte der Suche, mit `-json-file` geschrieben: vor einer Änderung und
danach. `leettest compare` sagt, um wie viel die Kapazität (`held_rps`)
gesunken ist, und urteilt mit `-max-capacity-drop` darüber. Am Referenz-Stand, aus dem Repository-Root:
eine Suche bei einer Kapazität von 270 rps (im Terminal des Stands), dann in einem anderen Terminal
die Suche und der Bericht „vorher":

```sh
go run ./test/stand/cmd/stand -capacity 270 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file before.json
```

Halten Sie den Stand an (Ctrl+C), starten Sie ihn mit einer Kapazität von 200 rps und nehmen Sie den
Bericht „nachher" auf:

```sh
go run ./test/stand/cmd/stand -capacity 200 -delay 20ms
```

```sh
leettest -c examples/breakpoint-step.yaml -json-file after.json
```

Vergleichen (der Stand darf aus sein):

```sh
leettest compare -max-capacity-drop 10% before.json after.json
```

```
base: before.json  Health  2026-10-19T19:25:28.941479Z
new:  after.json  Health  2026-10-19T19:26:46.1806268Z
capacity: 250 rps -> 200 rps, drop 20.0%, limit 10%: FAIL
```

Die Kapazität fiel von 250 auf 200 rps, das sind 20 % bei einer Grenze von 10 %, Exit-Code `4`.
Zeiten und Stand sind bei Ihnen andere, die Zahlen folgen der Kapazität des Stands.

Die Berichte sind nur vergleichbar, wenn Ziel, Methode, LeetTest-Version, Pass des Laufs (außer den
Labels) und Dataset übereinstimmen; sonst nennen die Zeilen `differs:` das Feld, und das Urteil ist
`unknown`. Endete die Suche vor dem Bruch, ist die Kapazität eine Untergrenze (`>= N rps`); brach das
Ziel schon auf der ersten Stufe, eine Obergrenze (`below N rps`). Der Rückgang wird dann als Schranke
ausgegeben (`drop <= 33.4%`), und die Grenze wird nur entschieden, wenn die Schranke sie entscheidet.
Ohne `-max-capacity-drop` wird nichts beurteilt. Exit-Codes: `0` — innerhalb der Grenze oder keine
Grenze, `1` — ein Bericht nicht gelesen, `2` — die Berichte sind nicht vergleichbar oder eine Grenze
lässt sich nicht entscheiden, `4` — die Kapazität fiel über die Grenze.

### Zwei Läufe vergleichen

Dieselben Befehle lesen auch Berichte eines gewöhnlichen Laufs (`-json-file`):
`-max-p99-rise` beurteilt den Anstieg des p99 jeder Methode in Prozent des p99 „vorher",
`-max-errors-rise` den Anstieg des Anteils fehlgeschlagener Aufrufe in Prozentpunkten. Ohne Grenze
wird die Zeile ausgegeben, aber nicht beurteilt. Ein Bericht der Suche und ein Bericht eines Laufs in
einem Befehl — Code `1`. Am Referenz-Stand, aus dem Repository-Root: ein Lauf bei 20 ms Verzögerung,
dann bei 30 ms:

```sh
go run ./test/stand/cmd/stand -delay 20ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file before.json
```

Der Stand beendet sich nach einer Minute selbst; starten Sie ihn mit 30 ms Verzögerung und nehmen Sie
den Bericht „nachher" auf:

```sh
go run ./test/stand/cmd/stand -delay 30ms -life 60s
```

```sh
leettest -c examples/stand.yaml -json-file after.json
```

Vergleichen (der Stand darf aus sein):

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

```
base: before.json  Health  2026-10-20T12:40:09.5222467Z
new:  after.json  Health  2026-10-20T12:40:42.469917Z
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

Der p99 stieg von 21.2 auf 31.3 ms, das sind 47.3 % bei einer Grenze von 20 %, Exit-Code `4`. Zeiten
und Verzögerungen sind bei Ihnen andere.

Eine Prüfung kann `unknown` sein (Code `2`), wenn die Berichte nicht vergleichbar sind (wie oben), ein
Lauf ungültig oder unvollständig ist, zu wenige Messungen vorliegen, der p99 am Timeout hängt (dann
ist er größer als ausgegeben, `>=`) oder die eigenen Fehler des Clients offenlassen, ob der Dienst
schuld ist. Methoden, die nicht in beiden Berichten stehen, werden nicht verglichen. Die Exit-Codes
sind dieselben wie bei den Suchen.

Für ein Skript und CI kommt dasselbe Ergebnis als ein JSON-Objekt: `-output json`
gibt nur es auf stdout aus, Exit-Codes und stderr sind die des Textes; bei Code `1` ist stdout
leer.

```sh
leettest compare -max-p99-rise 20% -output json before.json after.json
```

Im Objekt ist `verdict` das schlechteste Urteil der Prüfungen mit einer Grenze (`null`, wenn es keine
gibt), und `checks` enthält jede Prüfung mit den Zahlen beider Berichte; bei einem `unknown` steht der
Grund in `reason`, ein Wert aus einer geschlossenen Liste:

```json
{"schema_version":1,"mode":"compare","compared_mode":"run","comparable":true,"differences":[],"verdict":"fail","checks":[{"method":"/grpc.health.v1.Health/Check","key":"p99","base_p99":{"us":21381,"ns":21381472,"lower_bound":false},"new_p99":{"us":31358,"ns":31358109,"lower_bound":false},"limit_percent":"20%","verdict":"fail","reason":null,"why":null}]}
```

Nicht alle Felder sind gezeigt: Die bei dieser Prüfung leeren (`base_capacity` und die anderen
`null`) und die Beschreibung der Berichte (`base`, `new`) sind weggelassen. Einen Anstieg in Prozent
gibt es im Objekt nicht — ein Skript rechnet ihn aus `us`. Jedes Feld steht in der
[Referenz, „JSON des Vergleichs"](reference.md#json-des-vergleichs).

## Mehr erfahren

Für das Produkt gibt es einen Plan — **[roadmap](roadmap.md)**. Fehlt Ihnen etwas —
[eröffnen Sie ein Issue](https://github.com/yhgrwav/leettest/issues/new/choose).

**[Referenz →](reference.md)** — jedes Konfigurationsfeld und Flag.

**[Prometheus-Metriken →](reference.md#prometheus-metriken)** — der Lauf
liefert `/metrics` aus, solange die Last läuft, und Prometheus scrapt es neben den eigenen Metriken
des Dienstes. Es gibt keine Standardadresse, und ein `linger` von 15 s verzögert das Ende: Lesen Sie
die Warnungen in diesem Abschnitt.

| Frage | |
|---|---|
| Welche Fragen beantwortet LeetTest? | [Lesen](questions.md) |
| Was tut es nicht, und wo tragen seine Zahlen nicht mehr? | [Lesen](limitations.md) |
| Was ändert sich innerhalb der Version 1.x nicht? | [Lesen](stability.md) |
| Wie starte ich LeetTest in CI und lasse den Build bei einer verfehlten Grenze scheitern? | [Lesen](ci.md) |
| Wie starte ich es in GitLab CI? | [Lesen](ci-gitlab.md) |
| Wie starte ich LeetTest und den Stand in Docker? | [Lesen](docker.md) |
| Welches Problem löst LeetTest? | [Lesen](problem.md) |
| Warum dieses Werkzeug? | [Lesen](why.md) |
| Welche Probleme von Lasttests behebt es? | [Lesen](pitfalls.md) |
| Wie lese ich den Bericht, die Exit-Codes und das JSON, und wie vergleiche ich zwei Läufe? | [Bericht](report.md) |
| Was ist Verkettung von Aufrufen, und wozu? | [Lesen](chaining.md) |
| Wird es eine kostenpflichtige Version geben? | [Lesen](commercial.md) |
| Wo stelle ich Fragen oder gebe Feedback? | [Lesen](feedback.md) |
| Was kommt als Nächstes? | [Lesen](roadmap.md) |
| Wie mache ich den ersten Lauf? | [Der erste Lauf](guide/first-run.md) |
| Wie setze ich Adresse, TLS, Header und Token? | [Verbindung](guide/connection.md) |
| Wie setze ich Methoden, Last und Dauer? | [Last](guide/load.md) |
| Ab welcher Last hält der Dienst nicht mehr mit? | [Suche nach dem Bruchpunkt](guide/search.md) |
| Wie mache ich jede Anfrage anders: Datei, Templates? | [Daten in Anfragen](guide/data.md) |
| Wie belaste ich alle Server hinter einem Balancer? | [Mehrere Verbindungen](guide/connections.md) |
| Was tun, wenn der Dienst keine Reflection liefert? | [Schema aus `.proto`](guide/proto.md) |
| Wie vergleiche ich einen Lauf vor und nach einer Änderung? | [Läufe vergleichen](guide/compare.md) |
| Wie sehe ich einen Lauf in Echtzeit? | [Grafana](guide/grafana.md) |
| Wie mache ich einen Lauf zu einer Prüfung mit Urteil? | [Grenzen](guide/thresholds.md) |
| Wann verweigert der Bericht seine Zahlen, und warum? | [Ungültiger Lauf](guide/invalid.md) |
| Wie lese ich die Exit-Codes und das JSON in CI? | [CI](guide/ci.md) |

**[Vergleich mit ghz auf einem Stand →](compare-ghz.md)** — Tabellen und der Befehl zum Nachstellen.

## Mitwirken

Issues und Diskussionen sind willkommen. Pull Requests werden nach Unterzeichnung des
[CLA](../../CLA.md) angenommen — eine Zeile als Kommentar im PR, automatisch geprüft. Wie man
anfängt — in [CONTRIBUTING.md](../../CONTRIBUTING.md): ein Weg für Menschen und einer mit einem
KI-Agenten, und für den Agenten [AGENTS.md](../../AGENTS.md). Das CLA ist eine Lizenz, keine
Übertragung von Rechten: Das Urheberrecht bleibt bei Ihnen.

## Projekt unterstützen

[Adresse und QR-Code](../support.md).

## Lizenz

Apache 2.0 + Commons Clause 1.0 — siehe [LICENSE](../../LICENSE).

Unternehmen können CLI und Kern intern kostenlos nutzen, auch in der CI und zum Testen kommerzieller Produkte. [LeetTest nutzen](commercial.md).
