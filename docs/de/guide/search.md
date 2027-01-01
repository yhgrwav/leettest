# Suche nach dem Bruchpunkt

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/search.md](../../en/guide/search.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Wie man die Last findet, ab der der Dienst nicht mehr mithält. Der Abschnitt `load.breakpoint` hebt
das Tempo in Stufen und sagt, welche Stufe der Dienst gehalten hat und bei welcher er brach. Die
Konfiguration hat einen Aufruf, ohne `rps`, `duration` und `load.warmup`.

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
      timeout: 500ms
  breakpoint:
    from: 100         # erste Stufe, Anfragen pro Sekunde
    to: 2000          # höher geht es nicht
    factor: 1.25      # nächste Stufe = letzte × factor; oder step: 100 — so viel mehr
    settle: 5s        # Beginn einer Stufe, geht nicht ins Urteil ein; unter der Hälfte von hold
    hold: 30s         # Länge einer Stufe
```

```sh
leettest -c leettest.yaml
```

Vor dem Start zeigt stderr `breakpoint: up to N steps, at most T` — wie viele Stufen und wie lange es
im schlimmsten Fall dauert. Am Ende kommt ein Bericht mit dem Ergebnis.

Eine Stufe ist gebrochen, wenn die Fehler `errors_limit` übersteigen (Standard 1 %) oder p99 über der
Grenze liegt. Ohne `p99_limit` ist die Grenze das Dreifache des besten p99 der gehaltenen Stufen. Eine
gebrochene Stufe wiederholt die Suche nach einer Pause: Der Dienst muss zu seinem früheren p99
zurückkehren. Gehalten ist eine Stufe nur, wenn der Generator mindestens 99,9 % der geplanten
Anfragen gesendet hat. Sonst stieß der Generator an seine Grenze, nicht der Dienst.

## Was im Bericht erscheint

- Das Ergebnis: hielt X, brach bei Y (`broke`); brach schon bei der ersten Stufe (`broke_at_first` —
  fangen Sie niedriger an); hielt alles bis `to` (`held_all`); der Generator selbst war zu Ende
  (`run_limit` — über den Dienst oberhalb dieses Tempos ist nichts bekannt).
- Ein Block `ramp by second` für die erste Stufe: das geplante Tempo, die gesendeten Anfragen und der
  Fehleranteil je Sekunde.
- Im JSON — ein anderes Objekt: `mode: "breakpoint"`, das Ergebnis in `breakpoint.outcome`, die
  Ursache in `breakpoint.why`, die Tempos in `breakpoint.held_rps` und `breakpoint.broke_rps`. Jeder
  Lauf mit seinem vollständigen Bericht liegt in `breakpoint.runs`.
- Exit-Codes: `0` für die Befunde (`broke`, `broke_at_first`, `held_all`, `run_limit`), `2` für einen
  ungültigen Lauf, `3` für das Anhalten, `4` — die Suche hielt weniger als `breakpoint.pass.held_rps`.

Alle Schlüssel, Ergebnisse und Ursachen stehen im
[Bericht](../../en/report.md#breaking-point-search) (englisch) und in der
[Referenz](../../en/reference.md#config) (englisch). Die Grenze der Suche — [Grenzen](thresholds.md).

## Häufige Fehler

- **`rps`, `duration` oder `warmup` neben `breakpoint`.** Ein Konfigurationsfehler: die Suche setzt
  das Tempo selbst.
- **Auf der ersten Stufe weniger als 100 gemessene Anfragen.** Fehler vor dem Start: Am p99 der
  ersten Stufe werden die übrigen gemessen. Erhöhen Sie `from` oder `hold` oder senken Sie `settle`;
  der Fehler schlägt Zahlen vor.
- **`settle` ist nicht unter der Hälfte von `hold`.** Ein Konfigurationsfehler vor dem Start.
- **Die Grenze wird nur durch Client-Fehler überschritten.** Eine falsche Anfrage heißt nicht, dass
  der Dienst brach: Die Suche hält mit `run_limit` an, das gehaltene Tempo bleibt im Bericht.
- **Eine Verbindung hinter einem L4-Balancer.** Eine Verbindung belastet einen Server, Sie brauchen
  [mehrere Verbindungen](connections.md). Die Suche baut keine Verbindung neu auf: Reißt der Dienst
  sie ab, ist die Stufe gebrochen.

## Wann p99 schneller wächst als die Last

Der Textbericht nennt auch das Intervall, in dem p99 erstmals bei zwei aufeinanderfolgenden Erhöhungen schneller als die Last anstieg, sowie die bestätigende Stufe. Dies ist eine Clientbeobachtung und keine Diagnose des Servers. Eine ungültige oder abgebrochene Suche, fehlende oder ungewisse Messdaten oder ein einzelner Sprung belegen kein Intervall. Suchergebnis und Exit-Code bleiben unverändert.

Die Regel benötigt vier aufeinanderfolgende ursprüngliche Stufen mit jeweils mindestens 10.000 erfolgreichen Beobachtungen (100 im obersten Prozent nach Rang). Rampe, Settle, Wiederholungen und Erholungsproben zählen nicht dazu. Verglichen werden die vollständigen p99-Intervallgrenzen einschließlich der Uhrenungenauigkeit mit einem Aufschlag von 10% auf den tatsächlichen Lastanstieg. Das ist eine Beobachtungsregel, keine Garantie statistischer Signifikanz. Bei 30s Hold und 5s Settle beginne ab 400 Anfragen/s, falls dein Testziel diese Last sicher tragen kann. Für Szenarien gelten ganze Iterationen und Iterationen/s. Nichtganzzahlige Raten erscheinen als exakte Brüche.

Ersetze für eine kontrollierte Prüfung über vier Stufen den Breakpoint-Block durch:

```yaml
  breakpoint:
    from: 500
    to: 800
    step: 100
    settle: 5s
    hold: 30s
    p99_limit: 300ms
```

```sh
leettest -c leettest.yaml
```

Auch bei dieser Konfiguration kann das Intervall unbestimmt bleiben; es wird nur ausgegeben, wenn die Messungen die Regel erfüllen.

## Weiter

- [Bericht, Suche nach dem Bruchpunkt](../../en/report.md#breaking-point-search) (englisch) — die
  vollständige Auflösung.
- [Läufe vergleichen](compare.md) — zwei Suchen vor und nach einer Änderung.
- Beispiele: [`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml) (Schritt × `factor`),
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml) (Schritt + `step`).
- [Referenz](../../en/reference.md) (englisch) — jedes Feld und jedes Flag.
