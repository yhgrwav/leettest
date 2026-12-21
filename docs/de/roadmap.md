# Was als Nächstes kommt

[← Zur Übersicht](README.md)

> Übersetzt aus [docs/en/roadmap.md](../en/roadmap.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Fehlt Ihnen etwas? [Eröffnen Sie ein Issue](https://github.com/yhgrwav/leettest/issues/new/choose) und
beschreiben Sie die Aufgabe. Fragen gehören in die [Discussions](https://github.com/yhgrwav/leettest/discussions).
Die Reihenfolge richtet sich danach, was Nutzer brauchen, Termine gibt es nicht.

## Später

- ~~**[Verkettung von Aufrufen](chaining.md)**: ein Feld aus der Antwort einer Methode in die Anfrage
  einer anderen.~~ Fertig: `extract` in einem Szenario, siehe [Verkettung von Aufrufen](chaining.md).
- **Token-Erneuerung** während eines langen Laufs. `app.metadata_refresh` liest Header-Dateien mit
  `${file:PATH}` im konfigurierten Intervall erneut ein. Das Abrufen eines Tokens von einem OAuth-/IdP-Endpunkt ist geplant.
- ~~**Metrik-Export** nach Prometheus.~~ Fertig in v0.6: [Prometheus-Metriken](reference.md#prometheus-metriken).

## Kostenpflichtige Version

Später kommt eine kostenpflichtige Enterprise-Version für Teams, siehe
[Wird es eine kostenpflichtige Version geben?](commercial.md).
