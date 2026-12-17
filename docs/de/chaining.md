# Was ist Call-Verkettung und wozu?

[← Zur Übersicht](README.md)

> Übersetzt aus [docs/ru/chaining.md](../ru/chaining.md) bei 46c2f53, 2026-11-17. Bei Abweichungen gilt die
> russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../en/chaining.md).

Funktioniert ab v0.9: `scenario`, `steps` und `extract`, siehe
[Referenz](reference.md#szenario-schritte-nach-dem-aufruf).

Viele Methoden lassen sich nicht mit statischen Daten aufrufen. `Transfer` etwa braucht `from` und
`to`, und die gibt es nur aus einer Antwort von `CreateWallet`.

Oft lassen sich Daten vorab vorbereiten, dafür gibt es den
[Datensatz](reference.md#bei-jedem-aufruf-eine-andere-anfrage-dataset). Aber nicht immer:
Einmal-Tokens, Sitzungen, Last auf das Erstellen selbst. Und tausend Überweisungen zwischen denselben
zwei Wallets belasten eine Datenbankzeile und ihre Sperre, nicht Überweisungen.

Man könnte ein Skript schreiben, das ein Wallet anlegt und sofort überweist. Dann misst man aber
„Anlegen plus Überweisen“ zusammen und sieht die einzelnen Schritte nicht.

Dafür hat LeetTest Szenarien. Ein Aufruf und die Schritte danach bilden eine Iteration, die Schritte
laufen der Reihe nach, und jeder hat eine eigene Zeile im Bericht. Ein Aufruf oder Schritt holt Felder
aus seiner Antwort (`extract`), und der nächste Schritt setzt sie als `{{extract.<name>}}` ein. Die
Werte leben innerhalb einer Iteration, jede hat ihr eigenes Wallet.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/CreateWallet
      rps: 5
      duration: 1m
      templates: true
      scenario: create-and-pay
      extract:
        wallet: wallet_id
      steps:
        - method: wallet.v1.WalletService/Transfer
          templates: true
          data:
            from: "{{extract.wallet}}"
            to: "{{uuid}}"
            amount: 100
```

Der Feldpfad wird beim Start gegen das Schema geprüft (Reflection, `app.proto` oder `app.protoset`).
Ein fehlendes Feld ist ein Fehler vor dem Lauf. Geprüft wird auch, dass der Wert zum Feld des nächsten
Schritts passt: `int64` nach `int32` geht nicht, stillschweigend abgeschnitten wird nichts.

Fehlt der Wert in der Antwort, sendet LeetTest keinen leeren. So eine Antwort gilt als
`bad response`: Die Iteration endet, spätere Schritte laufen nicht, und der Code bleibt das `OK`, das
der Dienst geschickt hat. Antwortet so jeder Aufruf einer Methode, ist der Lauf ungültig.

Werte gehen nicht von einer Iteration in die nächste über und sammeln sich nicht an. Für gemeinsame
Daten gibt es den Datensatz.

Feldtypen und Regeln der Ersetzung stehen in der
[Referenz](reference.md#extract-ein-wert-aus-einer-früheren-antwort). Ein Beispiel für den
Referenz-Stand ist [`examples/ru/scenario-extract.yaml`](../../examples/ru/scenario-extract.yaml) (die
Kommentare sind russisch; die englische Fassung ist
[`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml)).
