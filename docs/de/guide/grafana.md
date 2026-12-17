# Ein Lauf in Echtzeit: Grafana

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/grafana.md](../../ru/guide/grafana.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/grafana.md).

Während eines Laufs kann LeetTest Metriken im Prometheus-Format liefern: Prometheus holt sie ab,
Grafana zeichnet sie. Die Adresse setzt der Schlüssel `export.prometheus.listen` oder das Flag
`-metrics-listen`.

## Die minimale Konfiguration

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

export:
  prometheus:
    listen: 127.0.0.1:9464
    linger: 15s
```

```sh
leettest -c leettest.yaml
```

Der Lauf geht wie gewohnt, und unter `127.0.0.1:9464` erscheint `/metrics`. Prüfen aus einem anderen
Terminal:

```sh
curl http://127.0.0.1:9464/metrics
```

Die wichtigsten Serien:

| Serie | Was sie ist |
|---|---|
| `leettest_planned_rps` | Das geplante Tempo der Methode in diesem Moment |
| `leettest_calls_total` | Anfragen nach den Kategorien des Berichts, ohne das Warm-up |
| `leettest_latency_seconds` | Latenzen nur der erfolgreichen Anfragen, vom geplanten Zeitpunkt an |
| `leettest_in_flight` | Anfragen ohne Antwort gerade jetzt, über alle Methoden |
| `leettest_start_lag_seconds` | Wie viel später als der Plan die Anfragen begannen |
| `leettest_not_sent_total` | Anfragen, die den Generator nicht verließen, nach Ursache |

Labels aus `labels:` und `-label` kommen zu jeder Serie hinzu. Alle Serien stehen in der
[Referenz](../../en/reference.md#prometheus-metrics) (englisch).

## Gut zu wissen

Der Bericht ist derselbe wie ohne Export. Zu den Metriken selbst:

- Die Werte werden einmal pro Sekunde aktualisiert. Nach dem Lauf bleiben sie noch `linger` (Standard
  15 s) stehen, damit Prometheus sie abholen kann. Das Programmende verzögert sich um diese Zeit, in
  CI setzen Sie `linger: 0`.
- `127.0.0.1:9464` ist nur von dieser Maschine erreichbar. `:9464` öffnet den Port nach außen ohne
  Passwort, und in den Metriken stehen Methodennamen und Ihre Labels.
- `histogram_quantile` interpoliert innerhalb fester Buckets, das ist ungefähr. Für Schlüsse nehmen
  Sie das p99 aus dem Bericht, Grafana für die Form der Verteilung. Eine Beispielabfrage:

```text
histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))
```

- Bricht die Last ein, während `leettest_start_lag_seconds` steigt, ist der Generator schuld, nicht
  der Dienst.
- Der Export funktioniert nicht mit `load.breakpoint` und `-dry-run`.

## Häufige Fehler

- **`export.prometheus` ohne Adresse.** Weder `listen` noch `-metrics-listen` ist ein
  Konfigurationsfehler.
- **Das Standard-`linger` in CI.** Jeder Lauf wartet 15 s länger; setzen Sie `linger: 0`.
- **Ein Scrape-Intervall länger als `linger`.** Die Endwerte können verloren gehen. `linger` sollte
  mindestens so lang sein wie das Scrape-Intervall.
- **Der Port ist belegt.** Ein Fehler vor dem Start.
- **p99 aus `histogram_quantile` bei einem schnellen Dienst.** Im untersten Bucket kann ein großer Teil
  der Anfragen liegen, und die Zahl stimmt nicht. Nehmen Sie das p99 aus dem Bericht.

## Weiter

- [Referenz, Prometheus-Metriken](../../en/reference.md#prometheus-metrics) (englisch) — alle Serien
  und Regeln.
- Ein Beispiel: [`examples/export.yaml`](../../../examples/export.yaml).
- [Grenzen](thresholds.md) — das Urteil des Laufs für CI.
