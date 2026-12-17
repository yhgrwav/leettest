# Mehrere Verbindungen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/connections.md](../../ru/guide/connections.md) bei ca14bf8, 2026-11-30.
> Bei Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/connections.md).

Standardmäßig öffnet LeetTest eine Verbindung, und sie landet auf einem Server. Hinter einem
L4-Balancer (Kubernetes ClusterIP, NLB) oder wenn DNS mehrere Adressen liefert, wird nur dieser
Server belastet, und „hält X nicht" betrifft ihn, nicht den ganzen Dienst. `app.connections` öffnet
mehrere Verbindungen.

## Die minimale Konfiguration

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  connections: 4

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
```

```sh
leettest -c leettest.yaml
```

`connections` liegt zwischen 1 und 256, Standard 1. Die Anfragen gehen der Reihe nach über die
Verbindungen. Ein DNS-Name wird einmal vor dem Start aufgelöst, und die Verbindungen verteilen sich der
Reihe nach auf die Adressen: drei Verbindungen auf zwei Adressen ergeben zwei und eine.

Ein L7-Balancer (Envoy, ein gRPC-Ingress) braucht das nicht: Er verteilt Anfragen, nicht Verbindungen.

## Was im Bericht erscheint

- Ein Block `Connections:` — eine Zeile je Verbindung: Adresse, Anfragen, Fehleranteil und p99. Ein
  zurückbleibender Server fällt sofort auf, statt im Durchschnitt zu verschwinden.
- Wie oft die Verbindung neu aufgebaut wurde und wie viele gleichzeitige Anfragen der Dienst auf
  einer Verbindung erlaubt.
- Im JSON — `connections.per_connection` und `connections.resolved`.

Warteten Anfragen auf einen freien Stream in einer Verbindung, nennt der Bericht das als Ursache des
Latenz-Endes. Die Kapazität über „Limit × Verbindungen" ist dann nicht gemessen. Mehr im
[Bericht](../../en/report.md#reading-the-report) (englisch).

## Häufige Fehler

- **Eine Verbindung hinter einem L4-Balancer.** Der Bericht handelt von einem Server, der Schluss wird
  aber über den ganzen Dienst gezogen. Setzen Sie `app.connections`.
- **`localhost` statt einer IP.** Der Name kann zu `::1` aufgelöst werden, der Server hört aber nur auf
  `127.0.0.1`. Der Lauf startet nicht, der Fehler nennt die Adresse. Geben Sie die IP an.
- **Mehr Verbindungen als DNS-Adressen.** Manche Adressen bekommen mehrere Verbindungen; der Block
  `Connections:` zeigt es.

## Weiter

- [Verbindung](connection.md) — Adresse, TLS, Header und Token.
- [Referenz, Zugang zum Dienst](../../en/reference.md#access-to-the-service) (englisch) —
  Verbindungen und ihr Leerlauf.
- [Bericht](../../en/report.md#reading-the-report) (englisch) — wie man den Block `Connections:`
  liest.
