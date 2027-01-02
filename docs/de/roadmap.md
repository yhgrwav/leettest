# Was als Nächstes kommt

[← Zur Übersicht](README.md)

> Mit [docs/ru/roadmap.md](../ru/roadmap.md) abgeglichen (Stand: `0e2e4b5d6da06520c04ffb5cfe9df9150b58bec7`). Bei Abweichungen gilt die englische Fassung.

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
