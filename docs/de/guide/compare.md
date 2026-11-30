# Läufe vergleichen

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/compare.md](../../ru/guide/compare.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/compare.md).

Was sich nach einer Änderung am Dienst getan hat: zwei Berichte derselben Art — zwei Läufe oder zwei
[Suchen nach dem Bruchpunkt](search.md), vorher und nachher aufgenommen. `leettest compare` druckt,
was sich geändert hat, und urteilt mit einem Grenzen-Flag darüber. Eine eigene Konfiguration hat der
Vergleich nicht: er liest zwei JSON-Berichte.

## Die minimalen Befehle

Ein Lauf vor der Änderung und danach — mit dem Bericht in eine Datei geschrieben:

```sh
leettest -c leettest.yaml -json-file before.json
```

```sh
leettest -c leettest.yaml -json-file after.json
```

Auf stdout — der gewöhnliche Bericht, in der Datei — derselbe Bericht als JSON. Der Vergleich:

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

Er druckt eine Zeile je gemeinsame Methode: p99 und Fehleranteil „vorher" und „nachher", den Anstieg
und das Urteil. Ein Beispiel aus dem [Bericht](../../en/report.md#compare-two-runs) (englisch), am
Testdienst; Ihre Zahlen werden andere sein:

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

Der p99 stieg um 47.3 % bei einer Grenze von 20 % — Exit-Code `4`. Die Grenzen-Flags:

- `-max-p99-rise` — der Anstieg des p99 einer Methode in Prozent des p99 „vorher";
- `-max-errors-rise` — der Anstieg des Anteils fehlgeschlagener Anfragen in Prozentpunkten;
- `-max-capacity-drop` — für zwei Suchen: der Rückgang der Kapazität (`held_rps`) in Prozent der
  Kapazität „vorher".

Ohne Grenze wird die Zeile gedruckt, aber nicht beurteilt.

## Was im Bericht erscheint

- Ein Urteil je Prüfung: `pass`, `fail` oder `unknown`. `unknown` — der Zahl ist nicht zu trauen: die
  Berichte sind nicht vergleichbar, der Lauf ist ungültig oder unvollständig, es gibt zu wenige
  Messungen, der p99 hing am Timeout.
- Die Berichte sind nur vergleichbar, wenn Dienst, Methode, LeetTest-Version, der Pass des Laufs
  (außer den Labels) und das Dataset übereinstimmen; sonst nennen die Zeilen `differs:` das Feld.
- Bei Suchen kann die Kapazität eine Schranke sein: die Suche endete vor dem Bruch — `>= N rps`, brach
  bei der ersten Stufe — `below N rps`. Die Grenze wird nur entschieden, wenn die Schranke sie
  entscheidet.
- Für ein Skript: `-output json` druckt ein Objekt mit `verdict` und `checks`; einen Anstieg in Prozent
  gibt es darin nicht, das Skript rechnet ihn aus den Werten.
- Exit-Codes: `0` — innerhalb der Grenze oder keine Grenze, `1` — ein Bericht nicht gelesen, `2` — die
  Berichte sind nicht vergleichbar oder die Grenze lässt sich nicht entscheiden, `4` — die Grenze ist
  verfehlt.

## Häufige Fehler

- **Ein Suchbericht und ein Laufbericht in einem Befehl.** Code `1`: verglichen werden zwei Berichte
  derselben Art.
- **Die Konfiguration änderte sich zwischen den Läufen.** Der Hash der Konfigurationsdatei geht in den
  Pass des Laufs ein; jede Änderung, auch an einem Kommentar, ändert ihn, und das Urteil ist
  `unknown`.
- **Kein Grenzen-Flag.** Der Vergleich wird gedruckt, aber nicht beurteilt: Code `0` heißt nichts.
- **Der p99 hing am Timeout.** Der gedruckte Wert ist eine Untergrenze; der Anstieg ist daraus nicht
  zu entscheiden, das Urteil ist `unknown`.

## Weiter

- [Bericht: zwei Läufe vergleichen](../../en/report.md#compare-two-runs) (englisch) und
  [zwei Suchen](../../en/report.md#compare-two-searches) (englisch) — vollständige Beispiele am
  Testdienst.
- [Referenz, JSON des Vergleichs](../../en/reference.md#compare-json) (englisch) — jedes Feld.
- [Suche nach dem Bruchpunkt](search.md) — wie man die Kapazität des Dienstes bekommt.
