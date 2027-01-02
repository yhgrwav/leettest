<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-de.svg">
    <img src="assets/readme/cover-de.svg" width="100%" alt="LeetTest — Lasttests für gRPC-Dienste.">
  </picture>
</p>

<div align="center">

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](LICENSE)
[![LeetTest Enterprise](https://img.shields.io/badge/LeetTest-Enterprise-7C3AED)](https://leettest.pages.dev/)
[![Unterstützen](https://img.shields.io/badge/unterstützen-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

> Übersetzt aus [README.md](README.md) bei c449b78, 2026-12-21. Bei Abweichungen gilt die englische Fassung.

## Kennen Sie Ihre Grenzen, bevor es Ihre Nutzer tun

LeetTest ist ein Kommandozeilenwerkzeug für Lasttests von gRPC-Diensten.

## Wozu Lasttests?

Gewöhnliche Tests prüfen, ob ein Dienst richtig antwortet. Ein Lasttest prüft, wie er antwortet,
wenn viele Anfragen kommen.

- Sie haben ein Pet-Projekt geschrieben und wissen nicht, wie viele Anfragen es verkraftet und was zuerst bricht. [Der erste Lauf](docs/de/guide/first-run.md)
- Sie haben den Code optimiert und wollen prüfen, ob er schneller geworden ist. [Läufe vergleichen](docs/de/guide/compare.md)
- Ein Dienst bei der Arbeit steht vor einer Lastspitze, und Sie müssen seine Reserve kennen. [Suche nach dem Bruchpunkt](docs/de/guide/search.md)
- Der Dienst hat Vorgaben für Latenz und Fehlerquote, und Sie müssen prüfen, ob er sie einhält. [Grenzen](docs/de/guide/thresholds.md)
- Der Build soll scheitern, wenn eine neue Version langsamer geworden ist. [CI](docs/de/guide/ci.md) · [GitLab CI](docs/de/ci-gitlab.md)
- Sie müssen prüfen, wie der Dienst eine Mischung von Anfragen verkraftet: Lesen und Schreiben gleichzeitig, jede Methode in ihrem eigenen Takt. [Last](docs/de/guide/load.md)
- Gleiche Anfragen treffen den Cache und liefern zu gute Zahlen, Sie brauchen unterschiedliche Daten. [Daten in Anfragen](docs/de/guide/data.md)
- Ein Nutzer durchläuft eine Kette von Aufrufen, etwa „Bestellung anlegen → bezahlen“, und die ganze Kette muss geprüft werden. [Referenz: Szenarien](docs/de/reference.md#szenario-schritte-nach-dem-aufruf)
- Der Dienst steht hinter einem Load Balancer, und die Last muss alle Kopien erreichen. [Mehrere Verbindungen](docs/de/guide/connections.md)
- Der Dienst verlangt TLS und ein Token, oder Reflection ist ausgeschaltet. [Verbindung](docs/de/guide/connection.md) · [Schema aus .proto](docs/de/guide/proto.md)
- Sie wollen Latenz und Fehler während des Laufs sehen, nicht erst am Ende. [Grafana](docs/de/guide/grafana.md)
- Sie wollen alles in einem Container starten, ohne Installation. [Docker](docs/de/docker.md)

## LeetTest Enterprise

Wir entwickeln eine kostenpflichtige Version für Teams und Organisationen. Schreiben Sie uns, um zum Betastart benachrichtigt zu werden.

[**Entwurf in Gmail öffnen**](https://mail.google.com/mail/?view=cm&fs=1&to=leettest.enterprise%40gmail.com&su=LeetTest%20Enterprise%20beta&body=Bitte%20informieren%20Sie%20mich%2C%20wenn%20die%20Beta%20von%20LeetTest%20Enterprise%20startet.%0D%0A%0D%0AOptional%0D%0ATeamgr%C3%B6%C3%9Fe%3A%20%0D%0AAktuelles%20Werkzeug%3A%20%0D%0AGr%C3%B6%C3%9Fte%20Herausforderung%3A%20%0D%0AMonatlich%20oder%20j%C3%A4hrlich%3A%20)

Bei einem anderen Anbieter schreiben Sie an `leettest.enterprise@gmail.com` mit dem Betreff `LeetTest Enterprise beta`.

Die Entwicklung können Sie mit einer [Spende](docs/support.md) unterstützen.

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

- Nur unäre Aufrufe werden unterstützt. Streaming-Methoden werden beim Laden abgelehnt. [Details](docs/de/limitations.md#was-es-noch-nicht-kann)
- Der Inhalt der Antworten wird nicht mit erwarteten Werten verglichen. Status, Größe und Dekodierungsfehler werden bewertet. [Details](docs/de/limitations.md#was-es-noch-nicht-kann)
- Die Last kommt von einem einzelnen Rechner. Bei einer Messung hielt der Generator 35.550 RPS auf einem Kern und 108.400 RPS auf 12 Kernen. [Messung](docs/de/limitations.md#wie-viele-rps-die-kerne-des-generators-halten)
- Exakte Zeitplanung gibt es nur unter Linux. Unter Windows kann ein Lauf gegen einen schnellen Dienst ungültig sein. [Details](docs/de/limitations.md#wo-die-zahlen-nicht-mehr-vom-dienst-handeln)
- Bei einem DNS-Namen ohne Schema und mindestens zwei Verbindungen werden die Adressen standardmäßig beim Start ermittelt. Mit `app.dns_refresh_interval` wird der Name während des Laufs erneut aufgelöst. [Details](docs/de/limitations.md#was-es-noch-nicht-kann)
- Der Bericht sieht nur die Client-Seite und kann nicht ermitteln, welche Ressource des Dienstes zum Engpass wurde. [Details](docs/de/limitations.md#wo-die-zahlen-nicht-mehr-vom-dienst-handeln)
- Keepalive-Pings lassen sich mit `app.keepalive` aktivieren. Werte binärer `-bin`-Header werden in Base64 angegeben. Passwortgeschützte private Schlüssel werden nicht unterstützt. [Details](docs/de/limitations.md#was-es-noch-nicht-kann)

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

![Ein LeetTest-Lauf: die Live-Ansicht und der Bericht](assets/demo.gif)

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

Alle Felder, Flags und Exit-Codes stehen in der [Referenz](docs/de/reference.md), die übrige
Dokumentation im [Verzeichnis](docs/de/README.md).

## Lizenz

Apache 2.0 + Commons Clause 1.0, siehe [LICENSE](LICENSE). Projekt unterstützen: [docs/support.md](docs/support.md).

Unternehmen können CLI und Kern intern kostenlos nutzen, auch in der CI und zum Testen kommerzieller Produkte. [LeetTest nutzen](docs/de/commercial.md).
