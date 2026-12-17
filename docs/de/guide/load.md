# Last

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/load.md](../../ru/guide/load.md) bei a5d9a47, 2026-12-01. Bei Abweichungen gilt die
> russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/load.md).

Welche Methoden mit welchem Tempo wie lange belastet werden. Das Tempo wird in Anfragen pro Sekunde
angegeben. Anfragen gehen nach Plan raus und warten nicht auf frühere Antworten; die Latenz zählt ab
dem Zeitpunkt, für den eine Anfrage geplant war.

## Die minimale Konfiguration

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  ramp: 30s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      timeout: 500ms
      data:
        wallet_id: "w-123"

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

```sh
leettest -c leettest.yaml
```

- `method` — vollständiger Name: `paket.Dienst/Methode`. Dieselbe Methode kann mehrmals mit
  unterschiedlichem Tempo stehen. Im Bericht heißt die erste `Methode`, die folgenden
  `Methode (call 2)`, `Methode (call 3)`.
- `rps` — eine ganze Zahl von Anfragen pro Sekunde. `10.5` wird nicht gerundet, sondern ist ein Fehler.
- `duration` — wie lange die Methode belastet wird: `30s`, `5m`, `1h`.
- `timeout` — wie lange auf die Antwort gewartet wird. Nicht angegeben — `2s`. Null schaltet das
  Timeout nicht ab, sondern ergibt einen Fehler.
- `warmup` — das Warm-up: Anfragen erreichen den Dienst, zählen aber nicht in die Statistik, damit
  kalte Caches sie nicht verderben. Es ist Teil von `duration` und muss kürzer sein als jeder Aufruf.
  Im Bericht steht es als `warm-up N sent`.
- `ramp` — der Anlauf: Die Methode steigt linear von null auf ihr `rps`, danach beginnt `duration`.
  Der ganze Lauf dauert `ramp` + `duration`. Der Anlauf zählt nicht in die Statistik, `pass`-Grenzen
  und Fehleranteil werden ohne ihn gerechnet. Beispiel: [`examples/ramp.yaml`](../../../examples/ramp.yaml).
- `data` — der Body der Anfrage als gewöhnliches YAML in Form der Nachricht. Ohne `data` geht eine
  leere Nachricht raus.

Alle Anfragen einer Methode gehen mit demselben Body raus. Hat die Methode einen
Idempotenzschlüssel, legt nur die erste Anfrage einen Eintrag an, und Sie messen die Wiederholungen.
Für unterschiedliche Anfragen gibt es die Datei `dataset` (ein JSON je Zeile) und `templates: true`
mit `{{uuid}}` und `{{seq}}`, siehe [Referenz](../../en/reference.md#request-body) (englisch).

## Was im Bericht erscheint

- Eine Zeile je Methode: `sent`, `failed`, `sent/s` und Perzentile. Darunter `plan:` — Tempo und
  Dauer, die Sie gesetzt haben.
- `sent/s` — gesendete Anfragen, geteilt durch die Sendezeit. Hängt der Dienst am Ende, sinkt die
  Zahl nicht.
- Gingen weniger Anfragen raus als in `plan:`, sagt eine Zeile `not sent`, wie viele und warum.
- Der Block `over time` zeigt Tempo, Fehleranteil, p50 und p99 je Zeitfenster. Mit `ramp` sind die
  ersten Zeilen der Anlauf, ein niedriges `sent/s` ist dort normal. Suchen Sie das Fenster, in dem
  p99 oder Fehler steigen, bevor das Tempo das Plateau erreicht.
- Hing der Dienst, nennt eine Zeile unter der Tabelle die Sekunde, nach der keine Antworten mehr kamen.

Wie man jeden Teil liest — [Den Bericht lesen](../../en/report.md#reading-the-report) (englisch).

## Vor dem Start

Die Konfiguration wird vor der ersten Anfrage geprüft. Ein unbekanntes Feld, ein falscher Wert, eine
Methode, die der Dienst nicht hat, ein Fehler im Body — Exit-Code 1, es wird nichts gesendet.

Geprüft wird auch die Obergrenze der Anfragen ohne Antwort (in-flight). Ein hängender Dienst sammelt
`rps × timeout` davon an, und die Summe über die Methoden muss in `-max-in-flight` passen (Standard
5000). Passt sie nicht, schlägt der Fehler ein passendes Timeout und die nötige Obergrenze vor.

## Häufige Fehler

- **`warmup` ist länger als `duration` oder gleich lang.** Vom Aufruf bliebe keine einzige gemessene
  Anfrage: Konfigurationsfehler.
- **Gewünscht ist ein allmählicher Anstieg, gesetzt ist aber gleich `rps`.** Ohne `ramp` startet die
  Methode mit vollem Tempo. Wo der Dienst bricht, findet die
  [Suche nach dem Bruchpunkt](../../en/report.md#breaking-point-search) (englisch).
- **Das Timeout ist zu groß für die Obergrenze.** Fehler vor dem Start, siehe oben.
- **Das Timeout ist zu kurz.** Langsame Antworten werden abgebrochen und sehen wie Fehlschläge des
  Dienstes aus. Ihr Perzentil wird als `>500ms` gedruckt, also „mindestens 500 ms“.
- **Alle Anfragen sind gleich, gebraucht werden verschiedene.** Siehe oben zu `dataset` und
  `templates`.
- **Start über ssh ohne Terminal.** Fügen Sie `-plain` hinzu: eine Fortschrittszeile pro Sekunde
  statt des Live-Bildschirms.

## Weiter

- [Verbindung](connection.md) — TLS, Header, Token.
- [Referenz](../../en/reference.md) (englisch) — jedes Feld und jedes Flag.
