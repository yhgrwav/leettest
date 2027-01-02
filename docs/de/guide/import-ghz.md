# Eine ghz-Konfiguration importieren

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/import-ghz.md](../../en/guide/import-ghz.md) bei 1d04ec54ffe3, 2027-01-02. Bei Abweichungen gilt die englische Fassung.

Aus vorhandenen ghz-Argumenten lässt sich eine einfache Unary-Konfiguration mit konstanter Rate
erzeugen, ohne einen Test zu starten:

```sh
leettest import-ghz -- ghz --call wallet.v1.WalletService/GetBalance --rps 10 --duration 10s --insecure localhost:50051
```

Der vorgeschlagene YAML-Plan erscheint auf stdout, Hinweise auf stderr. Das erste Wort `ghz` ist
optional. Alternativ die vorhandenen ghz-Einstellungen als lokale Datei `ghz.json` im aktuellen
Verzeichnis speichern:

```sh
leettest import-ghz --config ghz.json
```

Vor dem Speichern oder Starten Ziel, Methode, Daten und Einstellungen prüfen. Der Konverter
startet kein Programm, kontaktiert kein Ziel, öffnet keine referenzierten Dateien und schreibt
nichts auf die Festplatte. Relative Proto-, Protoset-, Import- und TLS-Pfade werden bezogen auf
das aktuelle Arbeitsverzeichnis absolut. TLS-Prüfung bleibt standardmäßig aktiv;
`--insecure` steht für Klartext ohne TLS.

Unterstützt werden eine Methode, positive ganzzahlige konstante RPS, positive Dauer, endliches
Timeout (standardmäßig 20s), TLS-Dateipfade, `cname` oder Klartext-`authority` und ein statisches
JSON-Objekt als Anfrage. TOML, Anfrageanzahl- und Maximaldauer-Pläne, variable Raten, explizite
Worker-Zahl, async, Streaming-Optionen, Metadaten, Datendateien/stdin, Binärdaten oder mehrere Nachrichten,
Vorlagen, `skipTLS` und andere ghz-Optionen (auch Ausgabeoptionen) werden abgelehnt. Nicht
unterstützte Optionen werden benannt, nicht verworfen; unbekannte Optionen und Werte werden nicht
ausgegeben. Eingabe: maximal 1 MiB, JSON-Verschachtelung: maximal 64. Fehler ergeben Exit-Code 1
ohne YAML-Ausgabe.

Die Konvertierung **verspricht keine** gleichen Anfragezahlen, Laufzeiten oder Ergebnisse wie ghz.
Planung, Parallelität und Stoppverhalten unterscheiden sich: ghz schließt standardmäßig am
Zeitlimit; LeetTest kann auf laufende Aufrufe warten. Explizites `duration-stop=wait` ist zulässig,
andere explizite Modi nicht.

### Importgrenzen und Überprüfung

Eine JSON-Datei auf lokalem Speicher verwenden. Direkte URL-, UNC- und Gerätepfade sowie
symbolische Links oder Reparse Points im Pfad der ausgewählten Datei und bekannte Windows-
Netzlaufwerke werden abgelehnt. Der Konverter garantiert nicht, dass der Speicher eines lokalen
Pfads tatsächlich lokal ist (beispielsweise bei eingehängten Dateisystemen). Dateiimport ist unter
Linux, macOS und Windows verfügbar; auf anderen Plattformen die Argumente verwenden. Das Schema
wird nicht geprüft: selbst sicherstellen, dass die Methode Unary ist. Nur explizite Streaming-
Optionen können erkannt und abgelehnt werden.

Leerzeichen am Anfang und Ende von Proto-, Protoset- und TLS-Pfadwerten werden wie bei ghz
entfernt; Leerzeichen innerhalb eines Dateinamens bleiben erhalten. Mehrdeutige Rand-Leerzeichen
in einzelnen Importpfaden werden abgelehnt. Zusätzlich zu 1 MiB und Tiefe 64 gilt: höchstens
4096 JSON-Strukturknoten (Schlüssel und Werte), 4096 Importpfade, je 4 MiB für die kumulierten
aufgelösten Importpfade und den kodierten Plan. Zahlenwerte der Quelle bleiben erhalten oder
werden abgelehnt; ghz selbst kann große Ganzzahlen runden (insbesondere über 2^53).
Den tatsächlichen Dateipfad ohne symbolische Links, Rand-Leerzeichen oder `..`-Komponenten angeben.
