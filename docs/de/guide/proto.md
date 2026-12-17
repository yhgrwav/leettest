# Schema aus `.proto`

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/proto.md](../../ru/guide/proto.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/proto.md).

Standardmäßig holt LeetTest das Schema per gRPC Server Reflection vom Dienst. Ist Reflection aus,
startet eine Methode mit `data` nicht. Dann können Sie das Schema als Datei geben: `app.proto`
(`.proto`-Dateien) oder `app.protoset` (ein mit `protoc` gebauter Deskriptor-Satz).

## Die minimale Konfiguration

Mit `.proto`-Dateien (Pfade ab dem Verzeichnis der Konfiguration, setzen Sie Ihre eigenen ein):

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  proto:
    files:
      - proto/wallet/v1/wallet.proto
    import_paths:
      - proto

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

```sh
leettest -c leettest.yaml
```

Jede Datei muss innerhalb eines der `import_paths` liegen, dort werden auch ihre Importe gesucht.
Standard ist das Verzeichnis der Konfiguration. `google/protobuf/…` braucht keinen Pfad. Methoden und
Anfrage-Bodys werden vor dem Start geprüft, genau wie mit Reflection.

Einen Deskriptor-Satz baut `protoc`:

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

Eine Konfiguration damit:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  protoset: wallet.protoset

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

`app.proto` und `app.protoset` zusammen — ein Konfigurationsfehler.

## Was im Bericht erscheint

- Im JSON nennt `methods_source`, woher die Methoden stammen: `reflection`, `proto` oder `protoset`.
- Ohne Reflection und ohne Schema funktioniert eine Methode ohne `data` trotzdem: Es geht eine leere
  Nachricht raus. Prüfen lässt sie sich nicht, deshalb gibt es eine Warnung in stderr und eine Zeile
  im Bericht.

## Häufige Fehler

- **Reflection ist aus, es gibt `data`, kein Schema als Datei.** Ein Fehler vor dem Start. Geben Sie
  `app.proto` oder `app.protoset`, oder entfernen Sie `data`.
- **Eine `.proto`-Datei außerhalb der `import_paths`.** Ein Konfigurationsfehler.
- **Pfade ab dem aktuellen Verzeichnis.** Die Pfade zählen ab dem Verzeichnis der Konfiguration.
- **Der Satz ist ohne `--include_imports` gebaut.** Ohne Importe taugt der Satz nicht, das Flag ist
  Pflicht.

## Weiter

- [Verbindung](connection.md#das-schema-der-methoden-reflection-oder-proto) — Reflection und das
  Schema als Datei.
- Beispiele an einem Testdienst ohne Reflection:
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).
- [Referenz](../../en/reference.md#config) (englisch) — die Schlüssel `app.proto` und `app.protoset`.
