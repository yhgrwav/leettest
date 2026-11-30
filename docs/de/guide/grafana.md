# Ein Lauf in Echtzeit: Grafana

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/grafana.md](../../ru/guide/grafana.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/grafana.md).

Solange die Last läuft, liefert der Lauf Metriken im Prometheus-Format an einer angegebenen Adresse:
Prometheus scrapt sie, Grafana zeichnet sie. Eine Standardadresse gibt es nicht — sie kommt vom
Schlüssel `export.prometheus.listen` oder vom Flag `-metrics-listen`.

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

Der Lauf geht wie gewohnt; an `127.0.0.1:9464` öffnet sich der Punkt `/metrics`. Aus einem anderen
Terminal, solange die Last läuft:

```sh
curl http://127.0.0.1:9464/metrics
```

In der Antwort — Textzeilen der Metriken: das geplante Tempo, Anfragen nach Kategorien, die Latenzen
der erfolgreichen Anfragen. Die wichtigsten Serien:

| Serie | Was sie ist |
|---|---|
| `leettest_planned_rps` | Das geplante Tempo der Methode in diesem Moment |
| `leettest_calls_total` | Anfragen nach den Kategorien des Berichts, ohne das Warm-up |
| `leettest_latency_seconds` | Latenzen nur der erfolgreichen Anfragen, vom geplanten Zeitpunkt an |
| `leettest_in_flight` | Anfragen ohne Antwort gerade jetzt, über alle Methoden |
| `leettest_start_lag_seconds` | Wie viel später als der Plan die Anfragen begannen |
| `leettest_not_sent_total` | Anfragen, die den Generator nicht verließen, nach Ursache |

Die Labels aus `labels:` der Konfiguration und `-label` kommen zu jeder Serie hinzu. Alle Serien
stehen in der [Referenz](../../en/reference.md#prometheus-metrics) (englisch).

## Was im Bericht erscheint

Der Bericht ist derselbe wie ohne den Export. Was man über den Punkt selbst wissen muss:

- Die Werte werden höchstens einmal pro Sekunde neu berechnet. Nach dem Ende des Laufs hält der Punkt
  die Endwerte noch `linger` (Standard 15 s), damit der letzte Scrape sie sieht. Das verzögert das Ende
  jedes Laufs; in CI setzen Sie `linger: 0`.
- `127.0.0.1:9464` hört nur diese Maschine. `:9464` öffnet den Port auf allen Schnittstellen ohne
  Passwort, und im Body stehen die Methodennamen und Ihre Labels.
- Die Buckets des Histogramms sind fest, `histogram_quantile` interpoliert innerhalb eines Buckets.
  Die Zahl für eine Aussage nehmen Sie aus dem p99 des Berichts: er ist aus einem Histogramm hoher
  Genauigkeit berechnet und hängt nicht von den Buckets ab. Grafana zeigt die Form der Verteilung.
  Eine Beispielabfrage:

```text
histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))
```

- Ein Einbruch der Last zusammen mit einem Anstieg von `leettest_start_lag_seconds` ist die Schuld des
  Generators, nicht des Dienstes.
- Der Export funktioniert nicht zusammen mit `load.breakpoint` und `-dry-run`.

## Häufige Fehler

- **`export.prometheus` ohne Adresse.** Weder `listen` noch `-metrics-listen` — ein
  Konfigurationsfehler.
- **Das Standard-`linger` in CI.** Jeder Lauf wartet weitere 15 s; setzen Sie `linger: 0`.
- **Ein Scrape-Intervall von Prometheus länger als `linger`.** Der letzte Scrape kann das Fenster
  verfehlen; setzen Sie `linger` auf mindestens das Scrape-Intervall.
- **Ein belegter Port.** Die Adresse wird vor der Anfrage an den Dienst belegt: ein Fehler vor dem
  Start.
- **Eine Aussage aus dem p99 von `histogram_quantile` bei einem schnellen Dienst.** Der unterste
  Bucket kann einen merklichen Anteil der Anfragen halten; die Zahl für eine Aussage ist das p99 des
  Berichts.

## Weiter

- [Referenz, Prometheus-Metriken](../../en/reference.md#prometheus-metrics) (englisch) — alle Serien
  und Regeln.
- Ein Beispiel: [`examples/export.yaml`](../../../examples/export.yaml).
- [Grenzen](thresholds.md) — das Urteil des Laufs für CI.
