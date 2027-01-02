# Schema aus `.proto`

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/proto.md](../../en/guide/proto.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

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

## Schema prüfen: `leettest inspect` (nicht veröffentlicht)

`leettest inspect` liest das Schema, ohne eine Konfiguration zu schreiben oder Anwendungsmethoden aufzurufen.
Wählen Sie eine Quelle: Mit `-proto` oder `-protoset` liest der Befehl lokale Dateien; mit `-target` fragt er
den Server über gRPC-Reflection ab.

Methodenliste aus Dateien (lexikalische Reihenfolge, RPC-Art bei jeder Methode):

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto
```

```text
wallet.v1.WalletService/GetBalance wallet.v1.GetBalanceRequest -> wallet.v1.Balance unary
wallet.v1.WalletService/Transfer wallet.v1.TransferRequest -> wallet.v1.TransferReply unary
```

Dieselbe Liste aus einem Deskriptor-Set oder per Reflection von einem laufenden Dienst:

```sh
leettest inspect -protoset wallet.protoset
leettest inspect -target localhost:50051
```

Verlangt der Dienst Zugangsdaten, nutzen Sie Ihre eigene vertrauenswürdige Szenariodatei. Für den lokalen mTLS-Testdienst aus `examples/tour-tls.yaml`:

```sh
leettest inspect -c examples/tour-tls.yaml
```

Der Befehl listet Methoden per Reflection mit der Adresse, den TLS-Einstellungen und den Headern des Szenarios auf. Er erzeugt keine Last und ruft keine Anwendungsmethode auf. Mit `tls: false` werden die Header unverschlüsselt übertragen.

Eine Methode mit Signatur und Typdefinitionen (Felder nach Nummer, Maps als `map<Schlüssel, Wert>`,
Enums in Deklarationsreihenfolge; jeder Typ einmal, Zyklen als Verweise, `google.protobuf.Any` wird
nicht aufgelöst):

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto \
  -method wallet.v1.WalletService/GetBalance
```

Exit-Codes: `0` — vollständiges Ergebnis, `1` — Fehler mit leerem stdout und Diagnose in stderr.
Details — [Referenz](../reference.md#schema-prüfen-leettest-inspect-nicht-veröffentlicht).

## Weiter

- [Verbindung](connection.md#das-schema-der-methoden-reflection-oder-proto) — Reflection und das
  Schema als Datei.
- Beispiele an einem Testdienst ohne Reflection:
  [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).
- [Referenz](../../en/reference.md#config) (englisch) — die Schlüssel `app.proto` und `app.protoset`.
