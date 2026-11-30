# Mehrere Verbindungen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/connections.md](../../ru/guide/connections.md) bei ca14bf8, 2026-11-30.
> Bei Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/connections.md).

Standardmäßig geht die Last über eine Verbindung, und sie trifft einen Server. Hinter einem
L4-Balancer (Kubernetes ClusterIP, NLB — verteilt Verbindungen, nicht Anfragen) und wenn DNS mehrere
Adressen liefert, wird nur dieser Server belastet. Die Aussage „hält X nicht" betrifft ihn, nicht den
ganzen Dienst, und der Bericht zeigt das nicht. `app.connections` öffnet mehrere Verbindungen.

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

`connections` ist eine ganze Zahl von 1 bis 256, Standard 1. Die Anfragen gehen der Reihe nach über
die Verbindungen. Ein Name, den DNS in mehrere Adressen auflöst, wird einmal vor dem Start aufgelöst,
und Verbindung i geht auf Adresse i mod M: drei Verbindungen auf zwei Adressen — zwei und eine.

Ein L7-Balancer, der einzelne Anfragen verteilt (Envoy, ein gRPC-Ingress), verteilt auch eine
Verbindung: mehrere Verbindungen sind für ihn nicht nötig.

## Was im Bericht erscheint

- Ein Block `Connections:` — eine Zeile je Verbindung: Adresse, Anfragen, Fehleranteil und p99. Ein
  zurückbleibender Server ist sichtbar, nicht mit den übrigen gemittelt.
- Wie oft die Verbindung neu aufgebaut wurde und wie viele gleichzeitige Anfragen der Dienst auf
  einer Verbindung erlaubt.
- Im JSON — `connections.per_connection` und `connections.resolved`.

Warteten Anfragen auf einen freien Stream innerhalb einer Verbindung, ist die Kapazität des Dienstes
über „Limit × Verbindungen" nicht gemessen: der Bericht nennt das Warten auf den Stream als Ursache
des Latenz-Endes. Einzelheiten — im [Bericht](../../en/report.md#reading-the-report) (englisch).

## Häufige Fehler

- **Eine Verbindung hinter einem L4-Balancer.** Der Bericht handelt von einem Server, die Aussage
  wird aber über den ganzen Dienst gemacht. Setzen Sie `app.connections`, um mehrere zu belasten.
- **Eine Adresse, die der Dienst nicht bedient.** `localhost` kann zu `::1` aufgelöst werden, der
  Server hört aber nur auf `127.0.0.1`: der Start hält an, der Fehler nennt die Adresse. Geben Sie
  die IP an.
- **Mehr Verbindungen als Adressen im DNS.** Auf eine Adresse kommen mehrere Verbindungen; das ist im
  Block `Connections:` sichtbar.

## Weiter

- [Verbindung](connection.md) — Adresse, TLS, Header und Token.
- [Referenz, Zugang zum Dienst](../../en/reference.md#access-to-the-service) (englisch) —
  Verbindungen und ihr Leerlauf.
- [Bericht](../../en/report.md#reading-the-report) (englisch) — wie man den Block `Connections:`
  liest.
