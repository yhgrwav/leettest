# Verbindung

[← Zur Dokumentation](../README.md)

> Mit [docs/ru/guide/connection.md](../../ru/guide/connection.md) abgeglichen (Stand: `52d4efc6519287d83b00cb4d6a4d8abe3b1b66b7`). Bei Abweichungen gilt die englische Fassung.

Adresse des Dienstes, Verschlüsselung, Header mit Token und das Schema der Methoden. All das wird vor
dem Start geprüft: Bei einem Fehler ist der Exit-Code 1; es werden keine Lastanfragen gesendet. Zur Schemaprüfung kann LeetTest den Dienst per gRPC-Reflection kontaktieren.

## Die minimale Konfiguration

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # Pfade — relativ zur Konfigurationsdatei
  cert: certs/client.pem
  key: certs/client.key
  server_name: payments.internal
  metadata:
    authorization: Bearer ${PAYMENTS_TOKEN}
    x-api-key: ${PAYMENTS_KEY}

load:
  calls:
    - method: payments.v1.PaymentService/GetPayment
      rps: 100
      duration: 1m
```

- `target` — die Adresse des Dienstes: `ip` (Name oder IP) und `port`.
- `tls` — nicht angegeben: Verschlüsselung ist an. `tls: false` — Verbindung ohne Verschlüsselung.
- `ca` — eine PEM-Datei mit den Zertifikaten, gegen die der Dienst statt der Systemzertifikate
  geprüft wird.
- `cert` und `key` — Client-Zertifikat und Schlüssel im PEM-Format, für mTLS. Nur zusammen.
- `server_name` — der Name für die Prüfung des Zertifikats, wenn es die Adresse aus `target` nicht
  enthält.
- `metadata` — Header jeder Anfrage: `authorization`, `x-api-key` und andere.

Jedes Feld steht in der [Referenz](../reference.md#konfiguration).

## Token und Geheimnisse

`${NAME}` wird aus einer Umgebungsvariablen eingesetzt, auch innerhalb eines Wertes: `Bearer ${TOKEN}`.

```sh
# PAYMENTS_TOKEN und PAYMENTS_KEY sind bereits gesetzt, etwa über den Secret Store der CI.
leettest -c leettest.yaml
```

- Ist die Variable nicht gesetzt oder leer, kommt vor dem Start ein Fehler mit ihrem Namen. Sonst
  ginge ein leeres `Bearer ` raus, und Sie bekämen 100 % Fehlschläge.
- Die Ersetzung funktioniert nur in `metadata`. Ein Flag für Header gibt es nicht. LeetTest erwartet das
  Token nicht als Kommandozeilenargument. Echte Tokens nicht in einen interaktiven `export`-Befehl schreiben: Die Shell kann ihn im Verlauf speichern.
- Der normale Bericht enthält keine Header-Werte. Bei `-dry-run` zeigt die Zeile `metadata:` gewöhnliche Header so, wie sie im YAML stehen: `${PAYMENTS_TOKEN}` bleibt ein Verweis, aber ein direkt eingetragenes Token ist sichtbar. Werte von `-bin`-Headern werden maskiert.
- Um `${` wörtlich zu schreiben, verdoppeln Sie das Dollarzeichen: `$${`.
- Die Namen der Header werden in Kleinbuchstaben umgesetzt. Ein Konfigurationsfehler sind: ein
  Schlüssel mit `grpc-`, Pseudo-Header wie `:path`, `content-type`, `te`,
  `connection`, `keep-alive`, `proxy-connection`, `transfer-encoding`, `upgrade`, ein Wert außerhalb
  des druckbaren ASCII.
- Ein Schlüssel auf `-bin` nimmt Base64, und das Ziel empfängt die Bytes, siehe
  [Referenz](../reference.md).

## Gut zu wissen

- Die Prüfung des Zertifikats des Dienstes lässt sich nicht abschalten. `ca` ersetzt die
  Systemwurzeln, statt sie zu ergänzen. Ein passwortgeschützter Schlüssel wird nicht unterstützt,
  entschlüsseln Sie ihn vorher.
- Sind Header gesetzt und antwortet der Dienst bei der Prüfung mit `Unauthenticated`, startet der Lauf
  nicht („target rejected credentials“). `PermissionDenied` stoppt den Lauf nicht: Das Token ist
  angenommen, aber die Methoden werden als ungeprüft markiert. `Unauthenticated` ohne Header stoppt
  ebenfalls nicht, im Bericht steht dann „target requires credentials; app.metadata is not set“.
- Eine Verbindung landet auf einem Server. Hinter einem L4-Balancer brauchen Sie
  [mehrere Verbindungen](connections.md), mehr in der
  [Referenz](../reference.md#zugang-zum-dienst).

## Das Schema der Methoden: Reflection oder .proto

Standardmäßig holt LeetTest das Schema per gRPC Server Reflection vom Dienst (der Dienst liefert
seine Methoden und Nachrichten selbst), ein `.proto` ist nicht nötig. Ist Reflection aus, startet eine
Methode mit `data` nicht. Möglichkeiten:

- `data` entfernen: Es geht eine leere Nachricht raus, die Methode wird nicht geprüft, es gibt eine
  Warnung;
- das Schema als Datei geben: `app.proto` (Dateien und `import_paths`, wo Importe gesucht werden)
  oder `app.protoset` (ein Satz von Deskriptoren, gebaut mit
  `protoc --include_imports`) — [`examples/proto.yaml`](../../../examples/proto.yaml),
  [`examples/protoset.yaml`](../../../examples/protoset.yaml).

## Häufige Fehler

- **TLS ist an, der Dienst aber ohne Verschlüsselung** (oder umgekehrt): Fehler vor dem Start. Setzen
  oder entfernen Sie `tls: false`.
- **Das Zertifikat des Dienstes nennt die Adresse nicht.** Der Fehler weist auf `server_name` hin.
- **Der Dienst hat die Verbindung gleich nach dem Handshake geschlossen.** Er hat das
  Client-Zertifikat abgelehnt; prüfen Sie `cert` und `key`.
- **Das Zertifikat fehlt, ist kein PEM, passt nicht zum Schlüssel oder ist abgelaufen.** Ein Fehler
  vor der ersten Anfrage.
- **Die Adresse ist `localhost`, der Dienst hört aber nur auf `127.0.0.1`.** Der Name kann zu `::1`
  aufgelöst werden; geben Sie die IP an.
- **Das Token steht direkt in der Konfiguration.** So landet es im Repository. Schreiben Sie
  `${NAME}`.
