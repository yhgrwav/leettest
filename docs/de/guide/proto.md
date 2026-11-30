# Schema aus `.proto`

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/proto.md](../../ru/guide/proto.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/proto.md).

Das Schema der Methoden und Nachrichten holt LeetTest standardmäßig über gRPC Server Reflection vom
Dienst (der Dienst gibt die Liste seiner Methoden und Nachrichten selbst heraus). Ist Reflection
abgeschaltet, startet eine Methode mit dem Body `data` nicht: der Fehler sagt das ausdrücklich. Das
Schema als Datei — zwei Schlüssel: `app.proto` (`.proto`-Dateien) und `app.protoset` (ein Satz von
Methodenbeschreibungen in einer Datei, gebaut mit `protoc`).

## Die minimale Konfiguration

`.proto`-Dateien; die Pfade werden vom Verzeichnis der Konfigurationsdatei an gerechnet, hier stehen
sie als Beispiel — setzen Sie Ihre eigenen:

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

Jede Datei muss innerhalb eines der `import_paths` liegen; dort werden auch ihre Importe gesucht.
Nicht angegeben — das Verzeichnis der Konfigurationsdatei. Die Standardtypen (`google/protobuf/…`)
brauchen keinen Pfad. Die Methoden und Anfrage-Bodys werden vor dem Start gegen das Schema aus den
Dateien geprüft, wie mit Reflection.

Einen Satz von Deskriptoren statt Dateien baut `protoc` (die Pfade als Beispiel, setzen Sie Ihre
eigenen Dateien):

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

Die Datei `wallet.protoset` ist ein Satz von Methodenbeschreibungen mit allen Importen. Eine
Konfiguration damit:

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
- Ohne Reflection und ohne Schema als Datei funktioniert eine Methode ohne `data`: es geht eine leere
  Nachricht raus. Es gibt nichts, womit man sie prüfen könnte, und dazu wird eine Warnung gedruckt —
  in stderr vor dem Lauf und als Zeile im Bericht.

## Häufige Fehler

- **Reflection ist aus, es gibt `data`, kein Schema als Datei.** Ein Fehler vor dem Start. Geben Sie
  `app.proto` oder `app.protoset`, oder entfernen Sie `data`.
- **Eine `.proto`-Datei außerhalb der `import_paths`.** Ein Konfigurationsfehler: jede Datei muss
  innerhalb eines der Pfade liegen.
- **Die Pfade werden vom aktuellen Verzeichnis an gerechnet.** Sie werden vom Verzeichnis der
  Konfigurationsdatei an gerechnet.
- **Der Satz ist ohne `--include_imports` gebaut.** Der Satz muss die Importe der Dateien enthalten;
  das Flag ist Pflicht.

## Weiter

- [Verbindung](connection.md#das-schema-der-methoden-reflection-oder-proto) — Reflection und das
  Schema als Datei.
- Beispiele an einem Testdienst ohne Reflection:
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).
- [Referenz](../../en/reference.md#config) (englisch) — die Schlüssel `app.proto` und `app.protoset`.
