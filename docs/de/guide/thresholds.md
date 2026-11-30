# Grenzen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/thresholds.md](../../ru/guide/thresholds.md) bei ca14bf8, 2026-11-30.
> Bei Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/thresholds.md).

Die Kriterien, wann ein Lauf besteht, auch für CI. Ohne `pass`-Grenzen gibt ein Lauf, der sein Ende
erreicht, `0` zurück, wie der Dienst auch antwortete. `pass` unter dem Aufruf setzt Grenzen, und der
Lauf gibt selbst ein Urteil: ob jede Grenze gehalten wurde oder nicht.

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

Am Ende des Berichts erscheint ein Block `Thresholds:` — das schlechteste der Urteile und eine Zeile
je Grenze. Für einen gesunden Dienst (ein Beispiel aus dem
[Bericht](../../en/report.md#pass-limits-a-run-as-a-check) (englisch)):

```text
Thresholds: passed
  wallet.v1.WalletService/GetBalance  p99     <= 200ms  pass  21.2ms
  wallet.v1.WalletService/GetBalance  errors  <= 1%     pass  0.0% (0 of 44000)
```

Die Schlüssel: `p50`, `p90`, `p95`, `p99`, `p999` und `errors`. Eine Latenzgrenze braucht `errors`
daneben: ein Dienst, der sofort mit einem Fehlschlag antwortet, würde sonst die Latenzgrenze bestehen.
`errors: 100%` hebt die Fehlerprüfung auf — dann sind auch die Latenzgrenzen nichts wert. `p999`
braucht 1000 gemessene Anfragen. Eine Latenzgrenze ist kürzer als das Timeout des Aufrufs. Die Grenze
der Suche nach dem Bruchpunkt ist `breakpoint.pass.held_rps`: die Suche muss mindestens dieses Tempo
halten.

## Was im Bericht erscheint

- Ein Urteil je Grenze: `pass`, `fail` oder `unknown`; das schlechteste wird gedruckt.
- Exit-Code: alle Grenzen `pass` — `0`; ein beendeter Lauf verfehlte eine Grenze — `4`; eine Grenze
  lässt sich nicht entscheiden — `2`. Ein Verfehlen steht über einer unentschiedenen Grenze: bei
  `fail` und `unknown` zusammen ist der Code `4`.
- Eine Grenze lässt sich nicht entscheiden, wenn der Zahl nicht zu trauen ist oder sie fehlt: zu
  wenige Beobachtungen, der Generator war zu spät, Anfragen warteten auf einen freien Stream, am Ende
  Anfragen ohne Antwort. Die Ursache kommt aus einer geschlossenen Liste, im Bericht und im JSON.
- Im JSON — das Feld `thresholds`: ein Objekt je Grenze, mit Urteil, Ursache und gemessenem Wert.

Alle Schlüssel, Urteile und Ursachen stehen in der
[Referenz](../../en/reference.md#pass-limits) (englisch); ein Beispiel mit allen Schlüsseln ist
[`examples/pass.yaml`](../../../examples/pass.yaml).

## Häufige Fehler

- **`0` ohne `pass` für „der Dienst ist gesund" gehalten.** Code `0` heißt „der Plan lief durch"; die
  Gesundheit prüfen die Grenzen.
- **Eine Latenzgrenze ohne `errors`.** Ein Konfigurationsfehler vor dem Start.
- **`errors: 100%` neben Latenzgrenzen.** Die Fehlerprüfung ist aufgehoben, die Latenzgrenzen sind
  nichts wert.
- **Eine Zahl ohne `%` in `errors`.** Wird nicht geraten: ein Konfigurationsfehler.
- **Ein leeres `pass: {}`.** Ebenfalls ein Fehler vor dem Start, kein Lauf ohne Prüfung.
- **Code `2` wird durch Lockern der Grenze behandelt.** Die Zahlen in so einem Bericht handeln nicht
  von der Last auf den Dienst; zu richten ist die Umgebung — [ungültiger Lauf](invalid.md).

## Weiter

- [Bericht, Grenzen](../../en/report.md#pass-limits-a-run-as-a-check) (englisch) — die vollständige
  Auflösung.
- [CI](ci.md) — Exit-Codes und das JSON im Build.
- [Suche nach dem Bruchpunkt](search.md) — die Grenze `breakpoint.pass.held_rps`.
