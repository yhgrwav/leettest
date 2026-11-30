# Ungültiger Lauf

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/ru/guide/invalid.md](../../ru/guide/invalid.md) bei ca14bf8, 2026-11-30. Bei
> Abweichungen gilt die russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../../en/guide/invalid.md).

Wann der Bericht seine Zahlen verweigert, und warum. Es gibt einen Bericht, aber seine Zahlen handeln
nicht von der Last auf den Dienst: Exit-Code `2`, im JSON `outcome: "invalid"`. Der Bericht nennt die
Ursache; zu richten ist die Umgebung der Messung, nicht die Grenzen zu lockern.

## Wann ein Lauf ungültig ist

Jede Konfiguration aus dem [ersten Lauf](first-run.md) passt: jeder Lauf kann sich als ungültig
erweisen. Die Ursachen:

- **Der Generator stieß an die Obergrenze der Anfragen ohne Antwort (`-max-in-flight`).** Timeouts und
  Obergrenze werden vor dem Start so geprüft, dass ein hängender Dienst sie nicht erreicht; das
  Erreichen heißt, dass dem Generator die CPU fehlte.
- **Alle gemessenen Anfragen einer Methode sind Anfragefehler, Client-Fehler oder schlechte
  Antworten.** So eine Methode hat nichts über die Last gemessen; die Notiz nennt Methode, Ursache und
  was zu tun ist.
- **Die Uhr des Hosts ist gröber als ein Viertel des p50 einer Methode**, oder der Schritt wuchs
  während des Laufs auf 1 µs und mehr. Zahlen kleiner als der Uhrenschritt bedeuten nichts. Messen Sie
  von Linux aus.
- **Das p99-Ende entschied die Verspätung des Generators.** Die Latenzen enthalten die Verspätung
  dieser Maschine und messen nicht den Dienst. Geben Sie dem Generator mehr CPU, senken Sie das Tempo
  oder teilen Sie es auf mehrere Maschinen auf. Beurteilt wird eine Methode ab 100 Beobachtungen.
  Ungültig ist ein Lauf auch dann, wenn der Generator 1 % und mehr der Anfragen einer Methode nicht
  gesendet hat.
- **Eine `pass`-Grenze lässt sich nicht entscheiden.** Zu wenige Beobachtungen, der Generator war zu
  spät, Anfragen warteten auf einen freien Stream, am Ende Anfragen ohne Antwort —
  [Grenzen](thresholds.md).

## Was im Bericht erscheint

- Exit-Code `2`; der Bericht druckt die Ursache, im JSON — die Liste `invalid_reasons`.
- Eine Zeile über die Uhr, zum Beispiel: `clock step 502us on this host: every latency and wait is +/-
  502us` — jede Latenz und jedes Warten plus/minus dieser Schritt.
- Der Block `Thresholds:` nennt die Grenze und den Grund, warum sie sich nicht entscheiden lässt.
- Die Verspätung des Generators ist auch sichtbar, solange der Lauf geht: eine Zeile in stderr warnt,
  dass der Generator dem Zeitplan hinterherhinkt.

Die vollständige Liste der Ursachen und was zu tun ist, steht im
[Bericht](../../en/report.md#when-a-run-is-invalid) (englisch) und in der
[Referenz](../../en/reference.md#where-to-run) (englisch).

## Häufige Fehler

- **Messung von Windows gegen einen schnellen Dienst.** Die Windows-Uhr geht in Schritten von etwa
  0,5 ms; der Lauf wird für ungültig erklärt (`clock_step`). Nehmen Sie für Messungen Linux neben dem
  Dienst.
- **Start über die Portweiterleitung von Docker Desktop.** Die Latenzen enthalten diesen Weg und
  sehen aus wie die Zeit des Dienstes; starten Sie im selben Netz wie der Dienst.
- **Code `2` für einen Fehlschlag des Dienstes gehalten.** Es ist eine Verweigerung der Zahlen: die
  Zahlen handeln nicht von der Last. Der Bericht nennt, was an der Umgebung zu ändern ist.
- **Der Generator auf einer Maschine ohne CPU.** Die Verspätung des Generators entscheidet das
  p99-Ende — der Lauf ist ungültig, selbst wenn der Dienst gesund ist.

## Weiter

- [Bericht, wann ein Lauf ungültig ist](../../en/report.md#when-a-run-is-invalid) (englisch) — alle
  Ursachen.
- [Referenz, wo man es ausführt](../../en/reference.md#where-to-run) (englisch) — Ort der Messung und
  Uhr.
- [Stolpersteine](../pitfalls.md) — bekannte Messfehler.
- [CI](ci.md) — warum Code `2` den Build scheitern lässt.
