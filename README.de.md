<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-de.svg">
    <img src="assets/readme/cover-de.svg" width="100%" alt="LeetTest — Lasttests für gRPC-Dienste.">
  </picture>
</p>

<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Unterstützen](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

### Zwei Sekunden ohne Antwort

Der Testdienst antwortete nicht mehr. LeetTest schickte weiterhin 200 Anfragen pro Sekunde.
Am Ende der zweisekündigen Pause warteten **rund 400 Anfragen** auf eine Antwort.

Alle 6.000 Anfragen liefen ohne Fehler durch. Trotzdem war der Test fehlgeschlagen: Bei einem
Grenzwert von p99 ≤ 100 ms stieg die Antwortzeit für 99 % der Anfragen in diesem Beispiel von
**10,6 ms** auf **1,71 s**.

<details>
<summary>Wie der Vergleich zustande kommt</summary>

Ein Generator, der auf jede Antwort wartet, bevor er die nächste Anfrage sendet, reduziert während
einer Pause auch die Last. [So vergleichen Sie die Ergebnisse](docs/de/compare-ghz.md).

</details>

<details>
<summary>Ein Lauf im Terminal</summary>

<img src="assets/demo.gif" width="100%" alt="LeetTest im Terminal: Lastanzeige, der Dienst antwortet nicht mehr, der Bericht zeigt unbeantwortete Anfragen und ein hohes p99">

</details>

### Schnellstart

Laden Sie [LeetTest herunter](https://github.com/yhgrwav/leettest/releases/latest) und entpacken Sie
das Archiv. In Versionen nach v0.9.0 liegen die Beispielkonfigurationen im Ordner
`examples` neben dem Programm. Öffnen Sie den entpackten Ordner im Terminal. LeetTest simuliert die Antworten selbst:

```sh
./leettest -c examples/stand.yaml -fake
```

In PowerShell starten Sie `./leettest.exe`. Der Bericht erscheint nach dem Lauf.

Für v0.9.0 starten Sie `make demo` in einem Klon des Repositorys.

### Eigenes Szenario

Geben Sie die Adresse des Dienstes und die gRPC-Methode an. Legen Sie außerdem die Anfragen pro
Sekunde und die zulässigen Antwortzeiten fest. Für genaue Messungen starten Sie LeetTest unter Linux
neben dem Dienst.

<details>
<summary>Beispiel mit zwei Methoden: Kontostand prüfen und Geld überweisen</summary>

Die Konfiguration startet mit 180 Kontostandsprüfungen und 20 Testüberweisungen pro Sekunde. Nach
einem Lastanstieg von fünf Sekunden läuft die Last 20 Sekunden lang. Die ersten zwei Sekunden dienen
dem Aufwärmen.

```yaml
name: wallet # Name des Tests
labels: # Zusätzliche Angaben zum Lauf
  env: local # Umgebung

app: # Einstellungen für die Verbindung zum Dienst
  target: # Adresse des Dienstes
    ip: 127.0.0.1 # IP-Adresse
    port: 50051 # Port
  tls: false # TLS verwenden
  connections: 2 # Anzahl paralleler Verbindungen
  metadata: # Zusätzliche gRPC-Metadaten
    x-request-source: leettest # Metadatenfeld und Wert
  max_response_size: 1MiB # Maximale Größe einer Antwort

load: # Einstellungen für die Last
  ramp: 5s # Dauer des Lastanstiegs
  warmup: 2s # Aufwärmzeit
  calls: # Zu sendende Methoden
    - method: wallet.v1.WalletService/GetBalance # gRPC-Methode
      data: # Anfrageparameter
        wallet_id: w-42 # Wallet-ID
      rps: 180 # Anfragen pro Sekunde
      duration: 20s # Dauer der Last
      timeout: 500ms # Maximale Wartezeit auf eine Antwort
      pass: # Grenzwerte für einen erfolgreichen Test
        p95: 80ms # Höchstens 95 % der Antworten innerhalb dieser Zeit
        p99: 150ms # Höchstens 99 % der Antworten innerhalb dieser Zeit
        errors: 1% # Höchstens dieser Anteil an Fehlern

    - method: wallet.v1.WalletService/Transfer # gRPC-Methode
      data: # Anfrageparameter
        from: w-42 # Absender-Wallet
        to: w-77 # Empfänger-Wallet
        amount: 100 # Überweisungsbetrag
      rps: 20 # Anfragen pro Sekunde
      duration: 20s # Dauer der Last
      timeout: 1s # Maximale Wartezeit auf eine Antwort
      pass: # Grenzwerte für einen erfolgreichen Test
        p99: 250ms # Höchstens 99 % der Antworten innerhalb dieser Zeit
        errors: 0.5% # Höchstens dieser Anteil an Fehlern
```

Starten Sie die Beispielkonfiguration mit dem eingebauten Testdienst:

```sh
./leettest -c examples/wallet.yaml -fake
```

Der Bericht zeigt im Abschnitt `Thresholds`, ob jede Methode die Antwortzeit- und Fehlergrenzen
eingehalten hat. Für den Aufruf eines echten gRPC-Dienstes lesen Sie den [Leitfaden zu
Verbindungen](docs/de/guide/connection.md).

</details>

### Weitere Möglichkeiten

- [Ersten Lauf einrichten](docs/de/guide/first-run.md)
- [Bericht lesen](docs/de/report.md)
- [Alle Parameter](docs/de/reference.md)
- [Lastgrenze finden](docs/de/guide/search.md)
- [Grenzen und Voraussetzungen](docs/de/limitations.md)
- [Dokumentation](docs/de/)

Für einen Lauf ohne Live-Anzeige:

```sh
./leettest -c examples/wallet.yaml -fake -plain
```

Der Fortschritt erscheint auf stderr, der Bericht auf stdout. Mit `-output json` erhalten Sie JSON. `-yes` überspringt die Bestätigung vor einem echten Lauf. Details stehen im
[CI-Leitfaden](docs/de/guide/ci.md).
