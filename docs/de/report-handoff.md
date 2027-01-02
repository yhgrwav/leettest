# Was ins Ticket gehört, wenn der Lastgenerator hinterherhinkt

> Übersetzt aus [docs/en/report-handoff.md](../en/report-handoff.md) bei 18226b6.

`Health/Check` meldete keinen Fehler, aber das 99. Perzentil lag bei 23,232 ms. Sollte das Team den Dienst untersuchen oder zuerst den Lastgenerator prüfen?

Die [gespeicherte JSON-Datei](../../test/compare-perf/testdata/leettest-report.json) stammt aus einem echten Testlauf in einem Container: 1.000 Anfragen/s über 5 s. Der [Parser-Test](../../test/compare-perf/tools_test.go) dokumentiert die Herkunft und prüft die Zahl der gesendeten Aufrufe sowie p50 und p99. Hier geht es um diesen archivierten Bericht, nicht um eine neue Messung.

**Zahlen nachprüfen.** Im Stammverzeichnis des Repositorys mit `jq` ausführen. Der Befehl liest nur die Datei und kontaktiert keinen Dienst:

```sh
jq '. as $run | .methods[] | select(.method == "/grpc.health.v1.Health/Check") |
  {method, sent, failed, not_sent, p99_us: .latency.p99.us,
   p99_without_client_waits_us: .p99_without_client_waits.us,
   start_lag_p99_us: $run.start_lag.p99.us, tail_wait_cause: $run.tail_wait_cause,
   client_waits: $run.client_waits}' test/compare-perf/testdata/leettest-report.json
```

**Ergebnis lesen.** Alle 5.000 Aufrufe wurden gesendet, keiner schlug fehl. Das gemessene p99 lag bei 23.232 µs, ohne clientseitige Wartezeiten bei 19.218 µs. Bei 702 Aufrufen war der Generator hinter dem Zeitplan; das p99 der Startverspätung lag bei 7.118 µs. Kein Aufruf wartete auf einen freien Stream oder eine Verbindung. Der Bericht nennt `tail_wait_cause: "generator"`: Bei den langsamsten Aufrufen ist also auch Wartezeit auf dem Client enthalten. Die Differenz der beiden Perzentile ist nicht die Wartezeit eines bestimmten Aufrufs. Die 19.218 µs enthalten weiterhin Netzwerklaufzeit und sind daher nicht die Ausführungszeit des Handlers.

**Vorschlag für das Ticket:**

> Bei 1.000 Anfragen/s über 5 s wurden alle 5.000 Health/Check-Aufrufe fehlerfrei abgeschlossen. Das gemessene p99 betrug 23,232 ms, aber bei 702 Aufrufen war der Generator verspätet. Eine Kapazitätsgrenze des Dienstes ist damit nicht belegt. Zuerst dasselbe Profil mit unverändertem Ziel und unveränderter Konfiguration auf einem sonst unbelasteten Generatorrechner wiederholen. Die Startverspätung und beide p99-Werte vergleichen. Falls die clientseitigen Wartezeiten verschwinden und p99 hoch bleibt, die Traces des Dienstes für denselben Zeitraum heranziehen.

Für das Ticket reichen die Felder oben. Wer einen eigenen vollständigen Bericht weitergibt, sollte vorher prüfen, ob Zieladresse oder Labels interne Infrastruktur verraten.
