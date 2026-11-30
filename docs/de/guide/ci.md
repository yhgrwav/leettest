# CI: Exit-Codes und JSON

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/ci.md](../../ru/guide/ci.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/ci.md).

In CI ist der Exit-Code das Urteil des Builds, und das JSON ist der Bericht für Skripte. Mit
`pass`-Grenzen gibt ein Lauf, der sein Ende erreicht, nur dann `0` zurück, wenn jede Grenze gehalten
wurde. Ein fertiger GitHub-Actions-Workflow — [LeetTest in CI](../ci.md); hier — die Exit-Codes und
das JSON, auf denen er steht.

## Die minimale Konfiguration

Die Grenzen machen den Exit-Code zum Urteil — [Grenzen](thresholds.md):

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 100
      duration: 10s
      pass:
        p99: 200ms
        errors: 1%
```

```sh
leettest -c leettest.yaml -json-file report.json
```

Auf stdout — der Textbericht, in `report.json` — derselbe Bericht als JSON. Die Datei wird vor dem
Start angelegt und nicht überschrieben: gibt es sie schon oder fehlt das Verzeichnis, ist der Code `1`
und keine einzige Anfrage an den Dienst.

## Exit-Codes

| Code | Was passiert ist |
|---|---|
| `0` | Der Plan lief durch, der Bericht ist vollständig; mit `pass` — alle Grenzen gehalten |
| `1` | Der Bericht wurde nicht erzeugt: der Lauf fand nicht statt (Flags, Konfiguration, Verbindung) oder wurde nicht in die Datei geschrieben; die Ursache steht in stderr |
| `2` | Der Lauf ist ungültig oder eine `pass`-Grenze lässt sich nicht entscheiden; die Zahlen handeln nicht von der Last |
| `3` | Der Lauf hielt vor seinem Plan an; der Bericht handelt nur von dem, was durchging |
| `4` | Ein beendeter Lauf verfehlte eine `pass`-Grenze; welche — in `thresholds` im JSON |
| `130` | Ohne Bericht abgebrochen nach Ctrl+C |
| `143` | Ohne Bericht abgebrochen nach SIGTERM |

Die Codes haben einen Rang: ein ungültiger Lauf (`2`) steht über einem unvollständigen (`3`). Die
Grenzen machen aus einem ungültigen oder angehaltenen Lauf kein `4`. Die Codes ändern sich innerhalb
der Version 1.x nicht — [was sich nicht ändert](../stability.md#exit-codes).

## Was im JSON erscheint

- `-output json` druckt auf stdout genau ein JSON-Objekt und einen Zeilenumbruch; alles andere geht
  nach stderr, sodass stdout direkt in `jq` gehen kann. Das Objekt wird für die Codes `0`, `2`, `3`,
  `4` gedruckt; bei `1`, `130` und `143` ist stdout leer. Die einzige Ausnahme: der Bericht ließ sich
  nicht in `-json-file` schreiben — Code `1`, und das Objekt des Laufs bleibt auf stdout.
- `outcome` — `complete`, `invalid` oder `incomplete` — passt zu den Codes `0`, `2`, `3`; Code `4` ist
  `complete`, und die verfehlte Grenze steht in `thresholds`.
- Das Schema ist über das Feld `schema_version` versioniert, derzeit `1`. Ein neues Feld kommt ohne
  Versionswechsel hinzu; Umbenennen, Entfernen oder ein Typwechsel erhöhen sie. Ein Verbraucher muss
  unbekannte Felder überspringen und an einem neuen Enum-Wert nicht scheitern.
- Die Einheit steht im Feldnamen: `_us` — ganze Mikrosekunden, `_s` — ganze Sekunden. Ein Wert, den
  der Lauf nicht hervorgebracht hat, ist `null`, nicht `0`.
- Der Textbericht wird nur in ASCII gedruckt und ist kein Vertrag: werten Sie das JSON aus, nicht den
  Bildschirm.

Jedes Feld steht in der [Referenz](../../en/reference.md#json-fields) (englisch); die Regeln des
Vertrags stehen im [Bericht](../../en/report.md#json-for-scripts-and-ci) (englisch).

## Häufige Fehler

- **`0` ohne `pass` für „der Dienst ist gesund" gehalten.** Es sagt nichts über ihn: es gab keine
  Grenzen.
- **`report.json` vom vorigen Start übrig.** Die Datei wird nicht überschrieben: Code `1` vor dem
  Start. Sie brauchen ein leeres Verzeichnis für jeden Start.
- **`jq` liest stdout ohne `-output json`.** Standardmäßig steht auf stdout Text; für ein Skript setzen
  Sie `-output json` oder lesen die Datei `-json-file`.
- **Code `2` als Bestehen gewertet.** Die Zahlen in so einem Bericht handeln nicht von der Last auf den
  Dienst; richten Sie die Umgebung — [ungültiger Lauf](invalid.md).
- **Den Text des Berichts mit Regexen auswerten.** Der Text ändert sich frei; der Vertrag sind das
  JSON und die Exit-Codes.

## Weiter

- [LeetTest in CI](../ci.md) — der ganze GitHub-Actions-Workflow, auf jedem PR geprüft.
- [Bericht, Exit-Codes](../../en/report.md#exit-codes) (englisch) und
  [JSON](../../en/report.md#json-for-scripts-and-ci) (englisch).
- [Grenzen](thresholds.md) — die `pass`-Grenzen.
