# Welche Lasttest-Probleme behebt es?

[← Zur Übersicht](README.md)

> Übersetzt aus [docs/ru/pitfalls.md](../ru/pitfalls.md) bei 6be29b5, 2026-12-15. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../en/pitfalls.md).

Bekannte Messfehler beim Lasttest und was LeetTest dagegen tut. Welche Werkzeuge woran leiden, steht
im [Vergleich](why.md#vergleich-mit-ghz-k6-und-jmeter).

| Problem | Status |
|---|---|
| Coordinated Omission: Stillstände des Dienstes verschwinden aus dem Bericht | fertig |
| Eine Methode pro Lauf: gemischte Last lässt sich nicht ausdrücken | fertig |
| Closed Model senkt die Last genau dann, wenn der Dienst degradiert | fertig |
| Ein Timeout wird als Zahl erfasst und verdeckt das Ende der Verteilung | fertig |
| Eine Verbindungsablehnung in Bruchteilen einer Millisekunde „verbessert" die Latenz | fertig |
| Perzentile werden gemittelt und verlieren ihren Sinn | fertig |
| Metriken bremsen den Generator selbst | fertig |
| `.proto`-Dateien und Codegen nötig | fertig |
| Ein Tippfehler in der Konfiguration ergibt einen leeren grünen Lauf | fertig |
| Kaltstart verzerrt Perzentile | fertig |
| Der Generator stirbt vor dem Ziel an hängenden Anfragen | fertig |
| Der Generator stößt an seine Grenze, und der Bericht beschuldigt den Dienst | fertig |
| Rate-Limits des Ziels zählen als Dienstfehler | fertig |
| Aufrufe lassen sich nicht über Daten verketten | fertig ([Werte aus einer Antwort übernehmen](reference.md#extract-ein-wert-aus-einer-früheren-antwort)) |
| Unklar, was während des Laufs passiert | fertig |

## Coordinated Omission

Ein Stillstand des Dienstes verschwindet aus dem Bericht. Beispiel: 1000 RPS, jede Millisekunde eine
Anfrage. Der Dienst hängt eine Sekunde, in der 1000 Anfragen hätten rausgehen sollen.

Zählt man die Latenz ab dem tatsächlichen Senden, gehen alle nach dem Stillstand raus, dauern je 5 ms,
und der Bericht zeigt `p99 = 5ms`. Die Sekunde Stillstand ist unsichtbar. Eine Messung am Stand steht
im [Vergleich mit ghz](compare-ghz.md).

LeetTest zählt die Latenz ab dem geplanten Zeitpunkt. Eine Anfrage, geplant für `t=0`, ging bei
`t=1000ms` raus, die Antwort kam bei `t=1005ms` — Latenz `1005ms`.

## Eine Methode pro Lauf

Im Betrieb werden viele Methoden gleichzeitig aufgerufen. Ein Dienst, der allein 800 RPS Lesen und
50 RPS Schreiben hält, kann an ihrer Summe scheitern: gemeinsamer Verbindungspool, Sperren, Cache.
Getrennte Läufe zeigen das nicht. In LeetTest ist es ein Lauf mit einer Liste von Methoden, jede mit
eigener RPS.

## Closed Model

Im Schema „N Nutzer, jeder wartet vor der nächsten Anfrage auf die Antwort“ sinkt die Last von selbst,
wenn der Dienst langsamer wird. Es beantwortet „wie viele Nutzer verkraftet der Dienst“, nicht „was
passiert bei dieser RPS“.

LeetTest arbeitet mit dem Open Model: Anfragen gehen nach Plan raus, ohne auf frühere zu warten.

## Timeouts und Verbindungsfehler

Über eine Anfrage, die ein Timeout bei zwei Sekunden abschnitt, weiß man eines: Sie dauerte **länger**
als zwei Sekunden. Genau zwei einzutragen schönt das Ende, sie wegzuwerfen tut so, als hätte es sie
nie gegeben. Deshalb druckt der Bericht eine Untergrenze, `p99 >2.0s`. Um das Ende zu sehen, erhöhen
Sie das Timeout.

Ein abgelehnter Verbindungsaufbau kommt in Bruchteilen einer Millisekunde zurück. Als Messung gezählt,
würde er die Latenz senken: Der Dienst liegt, und der Bericht zeigt eine Beschleunigung. Solche
Anfragen zählen als Fehlschläge und bleiben aus den Perzentilen.

## Perzentile und Metriken

Der Mittelwert zweier p99 ist kein p99. Die Zusammenfassung über Methoden wird aus zusammengeführten
Histogrammen berechnet.

Auch das Erfassen von Metriken kostet Zeit: Ein Mutex um ein gemeinsames Latenz-Array wird bei hoher
RPS selbst zum Engpass. LeetTest schreibt in HDR-Histogramme: ein
Schreibvorgang kostet etwa 7 ns, mit acht schreibenden Goroutinen auf einem Kern — 10–11 ns,
ohne Allokationen (Benchmarks `BenchmarkLatenciesRecord` und `BenchmarkLatenciesRecordParallel`
in `pkg/metrics`; Lauf auf Linux in Docker — [Messungen](../measurements.md)).

## Vorbereitung und Tippfehler

Kein `.proto` und keine Codegenerierung, die Methoden kommen per Reflection vom Dienst.

Die Konfiguration wird streng geprüft. `rsp: 800` statt `rps: 800` ist ein Fehler mit Ortsangabe,
kein stiller Lauf ohne Last mit grünem Bericht. Null bei `rps` ist ebenfalls ein Fehler.

## Aufwärmen

Die ersten Sekunden sind immer langsamer: leere Caches, neue Verbindungen, JIT. `warmup` hält sie aus
den Perzentilen heraus.

## Tod des Generators

Das Open Model hat eine Kehrseite: Steht der Dienst, stauen sich hängende Anfragen, und der Generator
kann vor dem Dienst sterben. Eine Obergrenze gleichzeitiger Anfragen ist nötig. Die Last still zu
senken ist aber nicht erlaubt, sonst wird aus „1000 RPS“ unbemerkt „so viel es eben ging“. Deshalb
wird die Obergrenze vor dem Start geprüft: Sie fasst mit Reserve alles, was ein hängender Dienst bis
zum Timeout anstaut. Ein Lauf gegen einen hängenden Dienst läuft bis zum Ende, und der Bericht
schreibt: `at 100 rps, 150 of 150 calls (100.0%) got no answer within 300ms, and the target answered
nothing at all`. Ist die Obergrenze trotzdem erschöpft, ist der Generator schuld: Der Lauf hält an
und wird als ungültig markiert.

## Der Generator stößt an seine Grenze

Schafft die Maschine die verlangte RPS nicht, gehen Anfragen verspätet raus, die Latenz steigt, und
der Dienst sieht schuldig aus. LeetTest misst die Verspätung des Generators getrennt. Hat sie das
p99-Ende bestimmt, ist der Lauf ungültig (`generator_late`, Code 2), und der Bericht nennt die
Methoden, woran der Generator stieß (GOMAXPROCS, CPU-Quote, die CPU selbst oder der Zeitplan) und was
zu ändern ist. Ungültig ist ein Lauf auch, wenn der Generator 1 % oder mehr der Anfragen einer Methode
nicht gesendet hat. Während des Laufs warnt eine Zeile in stderr vor der Verspätung. Mehr in der
[Referenz](reference.md#wo-man-es-ausführt).

## Fehler nach Kategorien

`RESOURCE_EXHAUSTED` von einem Rate-Limiter ist nicht dasselbe wie ein Timeout oder ein Absturz, und
„Fehler: 12 %“ erklärt nichts. Der Bericht teilt Aufrufe nach Kategorie, Methode und Sekunde auf:
`overload` getrennt von `timed_out` und `failure`, siehe
[Kategorien](../en/report.md#reading-the-report) (englisch).

## Sichtbarkeit

Während des Laufs sehen Sie RPS, Anfragen in der Luft, Fehleranteil und Perzentile. Einen schlechten
Lauf können Sie in der zweiten Minute stoppen, statt auf die zehnte zu warten.
