# Mehrere Verbindungen

[← Zur Dokumentation](../README.md)

> Mit [docs/ru/guide/connections.md](../../ru/guide/connections.md) abgeglichen (Stand: `5ed9a1247ce4ba2a351a084aa676c3e84e9ff57f`). Bei Abweichungen gilt die englische Fassung.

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

`connections` liegt zwischen 1 und 256, Standard 1. Die Anfragen werden reihum auf die Verbindungen verteilt. Bei zwei oder mehr Verbindungen und einem Zielnamen in der Form `host:port` ohne Schema löst LeetTest den Namen vor dem Start auf und verteilt die Verbindungen reihum auf die Adressen: drei Verbindungen auf zwei Adressen ergeben zwei und eine. Standardmäßig bleiben die Adressen fest; mit `app.dns_refresh_interval` können sie während des Laufs aktualisiert werden. Bei einer einzigen Verbindung übernimmt grpc-go die Namensauflösung.

Ein L7-Balancer (Envoy, ein gRPC-Ingress) braucht das nicht: Er verteilt Anfragen, nicht Verbindungen.

## Was im Bericht erscheint

- Ein Block `Connections:` — eine Zeile je Verbindung: Adresse, Anfragen, Fehleranteil und p99. Ein
  zurückbleibender Server fällt sofort auf, statt im Durchschnitt zu verschwinden.
- Wie oft die Verbindung neu aufgebaut wurde und wie viele gleichzeitige Anfragen der Dienst auf
  einer Verbindung erlaubt.
- Im JSON — `connections.per_connection` und `connections.resolved`.

Warteten Anfragen auf einen freien Stream in einer Verbindung, nennt der Bericht das als mögliche Ursache hoher Latenzen am oberen Ende der Verteilung. Die Kapazität über „Limit × Verbindungen" ist dann nicht gemessen. Mehr im
[Bericht](../report.md#den-bericht-lesen).

## Häufige Fehler

- **Eine Verbindung hinter einem L4-Balancer.** Der Bericht handelt von einem Server, der Schluss wird
  aber über den ganzen Dienst gezogen. Setzen Sie `app.connections`.
- **`localhost` statt einer IP.** Der Name kann zu `::1` aufgelöst werden, der Server hört aber nur auf
  `127.0.0.1`. Der Lauf startet nicht, der Fehler nennt die Adresse. Geben Sie die IP an.
- **Mehr Verbindungen als DNS-Adressen.** Manche Adressen bekommen mehrere Verbindungen; der Block
  `Connections:` zeigt es.

## Weiter

- [Verbindung](connection.md) — Adresse, TLS, Header und Token.
- [Referenz, Zugang zum Dienst](../reference.md#zugang-zum-dienst) —
  Verbindungen und ihr Leerlauf.
- [Bericht](../report.md#den-bericht-lesen) — wie man den Block `Connections:`
  liest.
