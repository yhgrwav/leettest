# Suche nach dem Bruchpunkt

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/search.md](../../ru/guide/search.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/search.md).

Ab welcher Last der Dienst nicht mehr mithält. Statt eines festen Tempos hebt der Abschnitt
`load.breakpoint` die Last in Stufen und nennt die Stufe, die der Dienst gehalten hat, und die, bei
der er brach. Genau ein Aufruf in der Konfiguration, ohne `rps`, `duration` und `load.warmup`.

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

Vor der ersten Stufe steht in stderr die Zeile `breakpoint: up to N steps, at most T`: wie viele
Stufen und wie lange die Suche im schlimmsten Fall dauert. Am Ende — ein Bericht mit dem Ergebnis der
Suche.

Eine Stufe bricht, wenn mehr als `errors_limit` ihrer Anfragen fehlschlugen (Standard 1 %) oder ihr
p99 die Grenze überschritt. p99 ist die Latenz, die 1 Anfrage von 100 überschritten hat. Ohne
`p99_limit` bricht eine Stufe bei einem p99 von mehr als dem Dreifachen des besten p99 der gehaltenen
Stufen. Eine gebrochene Stufe wird nach einer Pause wiederholt: Der Dienst muss zu seinem früheren
p99 zurückkehren. Eine Stufe gilt nur dann als gehalten, wenn der Generator mindestens 99,9 % der
geplanten Anfragen des Messfensters gesendet hat: sonst ist es die Grenze des Laufs, nicht des
Dienstes.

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
- **Die erste Stufe misst weniger als 100 Anfragen.** Die Suche wird vor der Last abgelehnt: das p99
  der ersten Stufe ist die Bezugsgröße für die folgenden. Erhöhen Sie `from` oder `hold`, senken Sie
  `settle`; der Fehler nennt die Zahlen.
- **`settle` ist nicht unter der Hälfte von `hold`.** Ein Konfigurationsfehler vor dem Start.
- **Die Grenze wird nur durch Client-Fehler überschritten.** Eine falsche Anfrage oder ein
  Kodierungsfehler beweisen nicht, dass der Dienst brach: die Suche hält als `run_limit` an, das
  gehaltene Tempo bleibt im Bericht.
- **Eine Verbindung hinter einem L4-Balancer.** Standardmäßig geht die Suche über eine Verbindung und
  belastet einen Server; mehrere Verbindungen setzt `app.connections` —
  [mehrere Verbindungen](connections.md). Einen Wiederaufbau gibt es in der Suche nicht: der Dienst
  hat die Verbindung abgerissen — die Stufe ist gebrochen.

## Weiter

- [Bericht, Suche nach dem Bruchpunkt](../../en/report.md#breaking-point-search) (englisch) — die
  vollständige Auflösung.
- [Läufe vergleichen](compare.md) — zwei Suchen vor und nach einer Änderung.
- Beispiele: [`examples/breakpoint.yaml`](../../../examples/breakpoint.yaml) (Schritt × `factor`),
  [`examples/breakpoint-step.yaml`](../../../examples/breakpoint-step.yaml) (Schritt + `step`).
- [Referenz](../../en/reference.md) (englisch) — jedes Feld und jedes Flag.
