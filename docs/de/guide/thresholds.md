# Grenzen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md) bei ca14bf8, 2026-11-30.
> Bei Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/thresholds.md).

Wie man aus einem Lauf eine Prüfung macht, etwa für CI. Ohne `pass` gibt ein beendeter Lauf `0`
zurück, egal wie der Dienst antwortete. Mit `pass` unter einem Aufruf prüft der Lauf jede Grenze und
fällt ein Urteil.

## Die minimale Konfiguration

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
leettest -c leettest.yaml
```

Der Bericht endet mit einem Block `Thresholds:`: das schlechteste Urteil und eine Zeile je Grenze. Für
einen gesunden Dienst ([Beispiel aus dem Bericht](../../en/report.md#pass-limits-a-run-as-a-check),
englisch):

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

Schlüssel: `p50`, `p90`, `p95`, `p99`, `p999` und `errors`. Eine Latenzgrenze geht nicht ohne
`errors`, sonst würde ein Dienst, der sofort mit einem Fehler antwortet, sie bestehen. `errors: 100%`
schaltet die Fehlerprüfung ab, und dann sind Latenzgrenzen nutzlos. `p999` braucht 1000 gemessene
Anfragen. Eine Latenzgrenze muss unter dem Timeout liegen. Die Suche nach dem Bruchpunkt hat eine
eigene Grenze, `breakpoint.pass.held_rps`: das Mindesttempo, das die Suche halten muss.

## Was der Bericht zeigt

- Ein Urteil je Grenze: `pass`, `fail` oder `unknown`. Oben steht das schlechteste.
- Exit-Code: alles `pass` — `0`, ein `fail` — `4`, `unknown` ohne `fail` — `2`.
- `unknown` gibt es, wenn der Zahl nicht zu trauen ist oder sie fehlt: zu wenige Beobachtungen, der
  Generator war zu spät, Anfragen warteten auf einen freien Stream, am Ende stehen Anfragen ohne
  Antwort. Die Ursache steht im Bericht und im JSON.
- Im JSON hat das Feld `thresholds` ein Objekt je Grenze, mit Urteil, Ursache und Wert.

Alle Schlüssel, Urteile und Ursachen stehen in der
[Referenz](../../en/reference.md#pass-limits) (englisch); ein Beispiel mit allen Schlüsseln ist
[`examples/pass.yaml`](../../../examples/pass.yaml).

## Häufige Fehler

- **Code `0` ohne `pass` als „der Dienst ist gesund“ gelesen.** `0` heißt nur „der Plan lief durch“.
- **Eine Latenzgrenze ohne `errors`.** Ein Konfigurationsfehler.
- **`errors: 100%` zusammen mit Latenzgrenzen.** Fehler werden nicht geprüft, die Latenzgrenzen sind
  nutzlos.
- **`errors` ohne `%`.** Ein Konfigurationsfehler.
- **Ein leeres `pass: {}`.** Ebenfalls ein Konfigurationsfehler.
- **Wegen Code `2` wird die Grenze gelockert.** Das Problem ist nicht die Grenze, sondern die
  Umgebung, siehe [ungültiger Lauf](invalid.md).

## Weiter

- [Bericht, Grenzen](../../en/report.md#pass-limits-a-run-as-a-check) (englisch) — die vollständige
  Auflösung.
- [CI](ci.md) — Exit-Codes und das JSON im Build.
- [Suche nach dem Bruchpunkt](search.md) — die Grenze `breakpoint.pass.held_rps`.
