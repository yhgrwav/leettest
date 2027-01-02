# Läufe vergleichen

[← Zur Dokumentation](../README.md)

> Mit [docs/ru/guide/compare.md](../../ru/guide/compare.md) abgeglichen (Stand: `f0cea0f6a58a847d89f4370a869aba7704c6e26c`). Bei Abweichungen gilt die englische Fassung.

Wie man sieht, was sich nach einer Änderung am Dienst getan hat. Nehmen Sie zwei Berichte auf, vorher
und nachher: zwei Läufe oder zwei [Suchen nach dem Bruchpunkt](search.md). `leettest compare` zeigt
den Unterschied und fällt mit einer Grenze ein Urteil. Eine Konfiguration braucht es nicht, es liest
zwei JSON-Berichte.

## Die minimalen Befehle

Ein Lauf vor der Änderung und danach, mit dem Bericht in einer Datei:

```sh
leettest -c leettest.yaml -json-file before.json
```

```sh
leettest -c leettest.yaml -json-file after.json
```

Auf stdout kommt der gewöhnliche Bericht, in die Datei derselbe als JSON. Der Vergleich:

```sh
leettest compare -max-p99-rise 20% before.json after.json
```

Eine Zeile je gemeinsamer Methode: p99 und Fehleranteil vorher und nachher, Anstieg und Urteil. Ein
Beispiel am Testdienst aus dem [Bericht](../report.md#zwei-läufe-vergleichen):

```text
grpc.health.v1.Health/Check: p99 21.2ms -> 31.3ms, rise 47.3%, limit 20%: FAIL
grpc.health.v1.Health/Check: errors 0.0% -> 0.0%, no change
```

Der p99 stieg um 47.3 % bei einer Grenze von 20 %, daher Exit-Code `4`. Die Grenzen:

- `-max-p99-rise` — der Anstieg des p99 einer Methode in Prozent des p99 „vorher";
- `-max-errors-rise` — der Anstieg des Anteils fehlgeschlagener Anfragen in Prozentpunkten;
- `-max-capacity-drop` — für zwei Suchen: der Rückgang der Kapazität (`held_rps`) in Prozent der
  Kapazität „vorher".

Ohne Grenze wird der Unterschied gedruckt, aber es gibt kein Urteil.

## Was die Ausgabe zeigt

- Ein Urteil je Prüfung: `pass`, `fail` oder `unknown`. `unknown` heißt, der Zahl ist nicht zu
  trauen: Die Berichte sind nicht vergleichbar, ein Lauf ist ungültig oder unvollständig, es gibt zu
  wenige Messungen, oder p99 hing am Timeout.
- Vergleichbar sind Berichte, wenn Dienst, Methode, LeetTest-Version, Pass des Laufs (außer Labels)
  und Dataset übereinstimmen. Sonst nennen Zeilen `differs:`, was abweicht.
- Die Kapazität einer Suche kann eine Schranke sein: `>= N rps`, wenn die Suche ohne Bruch bis zum Ende
  kam, `below N rps`, wenn die erste Stufe brach. Eine Grenze wird nur entschieden, wenn diese Schranke
  reicht.
- Für Skripte druckt `-output json` ein Objekt mit `verdict` und `checks`. Einen Anstieg in Prozent
  gibt es darin nicht, er wird aus den Werten gerechnet.
- Exit-Codes: `0` — innerhalb der Grenze oder keine Grenze, `1` — ein Bericht ließ sich nicht lesen,
  `2` — die Berichte sind nicht vergleichbar oder die Grenze lässt sich nicht entscheiden, `4` — die
  Grenze ist verfehlt.

## Häufige Fehler

- **Ein Suchbericht gegen einen Laufbericht.** Code `1`: Vergleichen lassen sich nur Berichte
  derselben Art.
- **Die Konfiguration änderte sich zwischen den Läufen.** Der Hash der Konfiguration gehört zum Pass,
  und jede Änderung, auch an einem Kommentar, ergibt `unknown`.
- **Keine Grenze.** Der Unterschied wird gedruckt, aber Code `0` heißt nichts.
- **Der p99 hing am Timeout.** Das ist nur eine Untergrenze, der Anstieg lässt sich nicht rechnen:
  `unknown`.

## Weiter

- [Bericht: zwei Läufe vergleichen](../report.md#zwei-läufe-vergleichen) und
  [zwei Suchen](../report.md#zwei-suchen-vergleichen) — vollständige Beispiele am
  Testdienst.
- [Referenz, JSON des Vergleichs](../reference.md#json-des-vergleichs) — jedes Feld.
- [Suche nach dem Bruchpunkt](search.md) — wie man die Kapazität des Dienstes bekommt.
