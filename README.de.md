<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Unterstützen](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-de.svg">
    <img src="assets/readme/cover-de.svg" width="100%" alt="LeetTest — Lasttests für gRPC-Dienste.">
  </picture>
</p>

LeetTest ist ein Werkzeug für Lasttests von gRPC-Diensten.

## Installation

**Linux und macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows mit installiertem Go**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@v0.9.0
```

Die Binärdatei erscheint im aktuellen Ordner. Prüfen Sie die Installation mit `./leettest -version`.

## Ausprobieren

Laden Sie die Beispielkonfiguration herunter und starten Sie den Test mit dem integrierten Stub.

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

Unter Windows verwenden Sie `curl.exe` und `./leettest.exe`. Nach 20 Sekunden gibt LeetTest
einen Bericht zu Latenzen und Fehlern aus.

<img src="assets/demo.gif" width="100%" alt="LeetTest während eines Laufs im Terminal und der Ergebnisbericht.">

## Test konfigurieren

Diese Konfiguration prüft den Kontostand und führt gleichzeitig Überweisungen aus. Speichern Sie
sie als `leettest.yaml`. Geben Sie die Adresse des Testdienstes, seine Methoden und Anfragefelder an.

```yaml
name: wallet-load                                # Name des Laufs im Bericht
labels:                                          # Kennzeichnungen zum Vergleichen von Berichten
  env: staging                                   # Umgebung

app:                                             # Verbindung
  target:                                        # Adresse des gRPC-Dienstes
    ip: 127.0.0.1                                # Hostname oder IP-Adresse
    port: 50051                                  # Port
  tls: false                                     # Kein TLS auf dem lokalen Stand
  connections: 2                                 # Anzahl der gRPC-Verbindungen
  metadata:                                      # Header für jeden Aufruf
    x-request-source: leettest                   # Kennzeichnung des Testverkehrs

load:                                            # Lastplan
  ramp: 10s                                      # Hochfahren bis zur vorgegebenen Rate
  warmup: 5s                                     # Die ersten 5 s bei der vorgegebenen Rate werden nicht gemessen
  stop_on_errors: 5%                             # Stoppen, wenn eine Methode in 5 s mehr als 5 % Fehler hat
  calls:                                         # Beide Methoden laufen gleichzeitig
    - method: wallet.v1.WalletService/GetBalance # Kontostand prüfen
      data: {wallet_id: w-42}                    # Wallet für die Kontostandsabfrage
      rps: 180                                   # Anfragen pro Sekunde
      duration: 1m                               # Zeit bei der vorgegebenen Rate, einschließlich Aufwärmphase
      timeout: 500ms                             # Wartezeit auf die Antwort
      pass:                                      # Bestehenskriterien
        p99: 150ms                               # Latenzgrenze für 99 % der Anfragen
        errors: 1%                               # Zulässiger Fehleranteil

    - method: wallet.v1.WalletService/Transfer   # Überweisung
      data:                                      # Anfrageinhalt
        from: w-42                               # Absender-Wallet
        to: w-77                                 # Empfänger-Wallet
        amount: 100                              # Überweisungsbetrag
      rps: 20                                    # Anfragen pro Sekunde
      duration: 1m                               # Zeit bei der vorgegebenen Rate, einschließlich Aufwärmphase
      timeout: 1s                                # Wartezeit auf die Antwort
      pass:                                      # Bestehenskriterien
        p99: 300ms                               # Latenzgrenze für 99 % der Anfragen
        errors: 0.5%                             # Zulässiger Fehleranteil

export:                                          # Metriken exportieren
  prometheus:                                    # Metriken während des Laufs
    listen: 127.0.0.1:9464                       # Adresse, unter der /metrics erreichbar ist
    linger: 0s                                   # /metrics direkt nach dem Lauf schließen
```

Start ohne interaktive Anzeige. Der JSON-Bericht wird auf stdout ausgegeben.

```sh
./leettest -c leettest.yaml -plain -output json
```

TLS, Anfragedatensätze, mehrstufige Szenarien und die Suche nach der Belastungsgrenze werden in der
[Referenz](docs/de/reference.md#konfiguration) beschrieben.
