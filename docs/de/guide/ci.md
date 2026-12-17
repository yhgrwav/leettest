# CI: Exit-Codes und JSON

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/ci.md](../../ru/guide/ci.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/ci.md).

In CI entscheidet der Exit-Code über den Build, und Skripte lesen das JSON. Mit `pass`-Grenzen gibt
ein Lauf nur dann `0` zurück, wenn alle Grenzen gehalten wurden. Ein fertiger Workflow für GitHub
Actions steht in [LeetTest in CI](../ci.md), hier geht es um Codes und JSON.

## Die minimale Konfiguration

Mit [Grenzen](thresholds.md):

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

Auf stdout kommt der Textbericht, in `report.json` derselbe als JSON. Eine vorhandene Datei wird nicht
überschrieben: Gibt es sie schon oder fehlt das Verzeichnis, ist der Code `1` vor dem Start.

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

Treffen mehrere Codes zu, gewinnt `2` vor `3`. Grenzen machen aus einem ungültigen oder angehaltenen
Lauf kein `4`. In 1.x ändern sich die Codes nicht, siehe
[was sich nicht ändert](../stability.md#exit-codes).

## Was das JSON enthält

- `-output json` druckt ein JSON-Objekt auf stdout und alles andere nach stderr, also kann stdout
  direkt in `jq`. Das Objekt gibt es bei den Codes `0`, `2`, `3`, `4`; bei `1`, `130` und `143` ist
  stdout leer. Ausnahme: Ließ sich `-json-file` nicht schreiben, ist der Code `1`, das Objekt steht aber
  trotzdem auf stdout.
- `outcome` ist `complete`, `invalid` oder `incomplete`, passend zu den Codes `0`, `2`, `3`. Code `4`
  ergibt `complete`, die verfehlte Grenze steht in `thresholds`.
- `schema_version` ist derzeit `1`. Neue Felder kommen ohne Versionswechsel hinzu, Umbenennen,
  Entfernen oder ein Typwechsel erhöhen sie. Skripte müssen unbekannte Felder und Werte überspringen.
- Die Einheit steht im Feldnamen: `_us` — Mikrosekunden, `_s` — Sekunden, jeweils ganz. Ein fehlender
  Wert ist `null`, nicht `0`.
- Der Textbericht kann sich ändern, für Skripte ist nur das JSON da.

Jedes Feld steht in der [Referenz](../../en/reference.md#json-fields) (englisch); die Regeln des
Vertrags stehen im [Bericht](../../en/report.md#json-for-scripts-and-ci) (englisch).

## Häufige Fehler

- **Code `0` ohne `pass` als „der Dienst ist gesund“ gelesen.** Ohne Grenzen sagt er nichts über den
  Dienst.
- **`report.json` vom vorigen Start übrig.** Die Datei wird nicht überschrieben, Sie bekommen Code `1`.
  Nehmen Sie für jeden Start ein leeres Verzeichnis.
- **`jq` liest stdout ohne `-output json`.** Standardmäßig steht dort Text. Setzen Sie `-output json`
  oder lesen Sie `-json-file`.
- **Code `2` als Bestehen gewertet.** Den Zahlen ist nicht zu trauen, siehe
  [ungültiger Lauf](invalid.md).
- **Den Textbericht mit Regexen auswerten.** Der Text ändert sich, stabil sind nur das JSON und die
  Exit-Codes.

## Weiter

- [LeetTest in CI](../ci.md) — der ganze GitHub-Actions-Workflow, auf jedem PR geprüft.
- [Bericht, Exit-Codes](../../en/report.md#exit-codes) (englisch) und
  [JSON](../../en/report.md#json-for-scripts-and-ci) (englisch).
- [Grenzen](thresholds.md) — die `pass`-Grenzen.
