# Daten in Anfragen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/data.md](../../en/guide/data.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Standardmäßig gehen alle Anfragen einer Methode mit einem Body `data` raus. Hat die Methode einen
Idempotenzschlüssel, legt nur die erste Anfrage einen Datensatz an, und Sie messen die
Wiederholungen. Unterschiedliche Anfragen geben zwei Schlüssel: `dataset`, eine Datei mit
Anfrage-Bodys, und `templates: true`, die Einsetzungen `{{uuid}}` und `{{seq}}`.

## Die minimale Konfiguration

Eine Datei `wallets.jsonl` neben der Konfiguration, ein JSON je Zeile:

```text
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
{"wallet_id": "w-3", "currency": "USD"}
```

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```sh
leettest -c leettest.yaml
```

Die Zeilen werden der Reihe nach benutzt, nach der letzten kommt wieder die erste. Der Pfad zählt ab
dem Verzeichnis der Konfiguration. Alle Zeilen werden vor dem Start geprüft; ein Fehler nennt die
Zeilennummer, druckt aber nicht ihren Inhalt.

Templates statt einer Datei — eine neue Nummer und eine neue uuid in jeder Anfrage:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # eine Zahl: die Nummer der Anfrage, ab 1
        idempotency_key: "key-{{uuid}}"    # ein String: eine neue uuid in jeder Anfrage
        amount: "{{int:1:500}}"            # eine Zahl: zufällig, von 1 bis 500
        comment: "{{str:12}} {{now}}"      # ein String: 12 zufällige Zeichen und die Zeit
```

Zwei gemeinsam gestartete Generatoren schicken beide die Bestellnummern 1, 2, 3. Geben Sie jedem einen eigenen
Versatz, um sie zu trennen: `"{{seq+1000000}}"` in der zweiten Konfiguration, wenn der erste Generator höchstens eine Million Nummern verwendet. Weitere Platzhalter stehen in der
[Referenz](../reference.md#eine-anfrage-die-sich-ändert-templates).

`data` ist gewöhnliches YAML in Form der Nachricht: Enums beim Namen, `bytes` als base64-String. Das
Schema holt LeetTest per Reflection vom Dienst, ohne Reflection [aus `.proto`](proto.md). Alle Regeln
stehen in der [Referenz](../../en/reference.md#request-body) (englisch).

## Was im Bericht erscheint

- Unter einer Methode mit `dataset` — wie viel der Datei benutzt wurde, zum Beispiel `data: 3 of 3
  requests from wallets.jsonl, each used up to 5 times`. Gezählt werden an den Sender übergebene
  Anfragen, nicht was beim Dienst ankam.
- `dataset_order: random` fügt `, random order, seed 42` hinzu. Derselbe Seed, dieselbe Datei und
  Anzahl ergeben dieselbe Reihenfolge. `dataset_reuse: false` druckt `each at most once`: Jede Zeile
  geht höchstens einmal raus.
- Unter der Zeile einer Methode mit Templates: `data: templated, seq uuid (last seq 7, ramp and
  warm-up counted)`.
- Im JSON — `methods[].dataset` und `methods[].templates`.

## Häufige Fehler

- **Ein Platzhalter ohne Anführungszeichen.** YAML liest `{{` als Beginn eines Mappings. Schreiben
  Sie `"{{seq}}"`.
- **`{{uuid}}` in einem Zahlenfeld.** Für eine UUID ist ein Zeichenkettenfeld nötig. In einem Ganzzahlfeld sind zum Beispiel `"{{seq}}"` oder `"{{int:1:500}}"` möglich, sofern der Wertebereich in das Feld passt.
- **`data` und `dataset` zusammen.** Ein Konfigurationsfehler: ein Body oder eine Datei, nicht beides.
- **Für den Lauf reichen die Zeilen nicht, bei `dataset_reuse: false`.** Fehler vor dem Start, mit
  beiden Zahlen.
- **`{{seq}}` in einem 32-Bit-Feld, und mehr Anfragen, als es fasst.** Fehler vor dem Start. Nehmen
  Sie ein 64-Bit-Feld oder einen String.
- **Ein Body bei Idempotenzschlüssel.** Sie messen Wiederholungen statt des Anlegens. Nötig ist
  `{{uuid}}` oder `dataset`.

## Weiter

- [Referenz: Anfrage-Body](../../en/reference.md#request-body) (englisch),
  [Templates](../../en/reference.md#a-request-that-changes-templates) (englisch),
  [dataset](../../en/reference.md#a-different-request-each-call-a-dataset) (englisch) — alle Regeln.
- [Last](load.md) — Methoden, Tempo, Dauer.
- Eine Beispieldatei: [`examples/wallets.jsonl`](../../../examples/wallets.jsonl).
