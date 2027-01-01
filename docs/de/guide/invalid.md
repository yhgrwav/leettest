# Ungültiger Lauf

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/invalid.md](../../en/guide/invalid.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Manchmal druckt LeetTest einen Bericht, warnt aber, dass seinen Zahlen nicht zu trauen ist: Exit-Code
`2`, im JSON `outcome: "invalid"`. Die Ursache wird immer genannt. Richten Sie die Umgebung, nicht die
Grenzen.

Meldet ein `pass`-Grenzwert zu wenige Beobachtungen, verlängern Sie den Lauf bei gleicher Rate. Ein höherer Grenzwert liefert keine zusätzlichen Messwerte.

## Wann ein Lauf ungültig ist

Die Ursachen:

- **Der Generator stieß an `-max-in-flight`.** Die Obergrenze wird vor dem Start so geprüft, dass ein
  hängender Dienst sie nicht erreicht. Wurde sie erreicht, fehlte dem Generator CPU.
- **Alle Anfragen einer Methode sind Anfragefehler, Client-Fehler oder schlechte Antworten.** Über
  die Last hat so eine Methode nichts gemessen. Die Notiz nennt Methode, Ursache und was zu tun ist.
- **Die Uhr des Hosts ist gröber als ein Viertel des p50 einer Methode**, oder der Uhrenschritt wuchs
  während des Laufs auf 1 µs oder mehr. Messen Sie von Linux aus.
- **Das p99-Ende ist die Verspätung des Generators, nicht der Dienst.** Geben Sie dem Generator mehr
  CPU, senken Sie das Tempo oder verteilen Sie es auf mehrere Maschinen. Beurteilt wird eine Methode
  ab 100 Beobachtungen. Ungültig ist ein Lauf auch, wenn der Generator 1 % oder mehr der Anfragen
  einer Methode nicht gesendet hat.
- **Eine `pass`-Grenze lässt sich nicht entscheiden**, siehe [Grenzen](thresholds.md).

## Was der Bericht zeigt

- Exit-Code `2` und die Ursache. Im JSON steht die Liste `invalid_reasons`.
- Eine Zeile über die Uhr, zum Beispiel `clock step 502us on this host: every latency and wait is +/-
  502us`.
- Der Block `Thresholds:` nennt die Grenze und warum sie sich nicht entscheiden lässt.
- Hinkt der Generator dem Zeitplan hinterher, warnt eine Zeile in stderr schon während des Laufs.

Die vollständige Liste der Ursachen und was zu tun ist, steht im
[Bericht](../../en/report.md#when-a-run-is-invalid) (englisch) und in der
[Referenz](../../en/reference.md#where-to-run) (englisch).

## Häufige Fehler

- **Messung von Windows an einem schnellen Dienst.** Der Uhrenschritt von Windows liegt bei etwa
  0,5 ms, Sie bekommen `clock_step`. Für Messungen nehmen Sie Linux neben dem Dienst.
- **Portweiterleitung von Docker Desktop.** Ihre Verzögerung sieht aus wie die Zeit des Dienstes.
  Starten Sie im selben Netz wie der Dienst.
- **Code `2` als Ausfall des Dienstes gelesen.** Es geht um die Messung, nicht um den Dienst. Der
  Bericht sagt, was zu richten ist.
- **Dem Generator fehlt CPU.** Seine Verspätung landet im p99, und der Lauf ist ungültig, selbst wenn
  der Dienst gesund ist.

## Weiter

- [Bericht, wann ein Lauf ungültig ist](../../en/report.md#when-a-run-is-invalid) (englisch) — alle
  Ursachen.
- [Referenz, wo man es ausführt](../../en/reference.md#where-to-run) (englisch) — Ort der Messung und
  Uhr.
- [Stolpersteine](../pitfalls.md) — bekannte Messfehler.
- [CI](ci.md) — warum Code `2` den Build scheitern lässt.
