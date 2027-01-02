# Eine ghz-Konfiguration importieren

[← Zur Dokumentation](../README.md)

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
Worker-Zahl, async, Streaming, Metadaten, Datendateien/stdin, Binärdaten oder mehrere Nachrichten,
Vorlagen, `skipTLS` und andere ghz-Optionen (auch Ausgabeoptionen) werden abgelehnt. Nicht
unterstützte Optionen werden benannt, nicht verworfen; unbekannte Optionen und Werte werden nicht
ausgegeben. Eingabe: maximal 1 MiB, JSON-Verschachtelung: maximal 64. Fehler ergeben Exit-Code 1
ohne YAML-Ausgabe.

Die Konvertierung **verspricht keine** gleichen Anfragezahlen, Laufzeiten oder Ergebnisse wie ghz.
Planung, Parallelität und Stoppverhalten unterscheiden sich: ghz schließt standardmäßig am
Zeitlimit; LeetTest kann auf laufende Aufrufe warten. Explizites `duration-stop=wait` ist zulässig,
andere explizite Modi nicht.
