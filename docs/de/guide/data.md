# Daten in Anfragen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/data.md](../../ru/guide/data.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/data.md).

Alle Anfragen einer Methode gehen mit demselben Body `data` raus. Bei einem Schreibvorgang mit
Idempotenzschlüssel heißt das: Nur die erste Anfrage legt den Datensatz an, die übrigen gehen den Weg
der Wiederholung — und gemessen wird er. Eine andere Anfrage bei jedem Aufruf geben zwei Schlüssel:
`dataset` — eine Datei mit den Anfrage-Bodys, und `templates: true` — die Einsetzungen `{{uuid}}` und
`{{seq}}` in `data`.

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

Die erste Anfrage geht mit der ersten Zeile raus, die zweite mit der zweiten, nach der letzten —
wieder mit der ersten. Der Pfad zur Datei wird vom Verzeichnis der Konfigurationsdatei an gerechnet.
Jede Zeile wird vor dem Start gegen die Nachricht der Methode geprüft; ein Fehler nennt die
Zeilennummer und druckt ihren Inhalt nicht.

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
```

Das Schema der Nachricht holt LeetTest über gRPC Server Reflection vom Dienst (der Dienst gibt die
Liste seiner Methoden und Nachrichten selbst heraus); ohne Reflection —
[Schema aus `.proto`](proto.md). Der Body `data` ist gewöhnliches YAML in Form der Nachricht: ein
Enum beim Namen, `bytes` als String in base64. Die Regeln der Werte stehen in der
[Referenz](../../en/reference.md#request-body) (englisch).

## Was im Bericht erscheint

- Unter der Zeile einer Methode mit `dataset` — wie viel der Datei benutzt wurde, zum Beispiel:
  `data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`. Das ist, wie oft eine Anfrage
  dem Sender übergeben wurde, nicht was der Dienst gesehen hat; die Zahlen folgen dem Lauf.
- `dataset_order: random` fügt `, random order, seed 42` hinzu; derselbe Seed, dieselbe Datei und
  Anzahl Anfragen ergeben dieselbe Reihenfolge. `dataset_reuse: false` druckt `each at most once`:
  jeder Datensatz geht höchstens einmal raus.
- Unter der Zeile einer Methode mit Templates: `data: templated, seq uuid (last seq 7, ramp and
  warm-up counted)`.
- Im JSON — `methods[].dataset` und `methods[].templates`.

## Häufige Fehler

- **Ein Platzhalter ohne Anführungszeichen.** YAML liest `{{` als Beginn eines Mappings: ein
  Parse-Fehler. Schreiben Sie `"{{seq}}"`.
- **`{{uuid}}` in einem Zahlenfeld.** Eine Zahl nimmt nur die ganze `"{{seq}}"` in Anführungszeichen;
  eine uuid ist ein Konfigurationsfehler.
- **`data` und `dataset` zusammen.** Ein Konfigurationsfehler: ein Body oder eine Datei, nicht beides.
- **Ein Lauf länger als die Datei bei `dataset_reuse: false`.** Wird vor dem Senden abgelehnt, mit
  beiden Zahlen.
- **`{{seq}}` in einem 32-Bit-Feld, und mehr Anfragen, als es fasst.** Der Plan wird vor der ersten
  Anfrage abgelehnt; legen Sie die Nummer in eine 64-Bit-Zahl oder einen String.
- **Derselbe Body bei einem Schreibvorgang mit Idempotenzschlüssel.** Gemessen wird der Weg der
  Wiederholung, nicht das Anlegen des Datensatzes: Sie brauchen `{{uuid}}` oder `dataset`.

## Weiter

- [Referenz: Anfrage-Body](../../en/reference.md#request-body) (englisch),
  [Templates](../../en/reference.md#a-request-that-changes-templates) (englisch),
  [dataset](../../en/reference.md#a-different-request-each-call-a-dataset) (englisch) — alle Regeln.
- [Last](load.md) — Methoden, Tempo, Dauer.
- Eine Beispieldatei: [`examples/wallets.jsonl`](../../../examples/wallets.jsonl).
