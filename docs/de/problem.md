# Welches Problem löst LeetTest?

[← Zur Übersicht](README.md)

> Übersetzt aus [docs/ru/problem.md](../ru/problem.md) bei feb2d1d, 2026-11-10. Bei Abweichungen gilt die
> russische Fassung.
> **Kann hinterherhinken:** Die deutsche Fassung wird vor jedem Release nachgezogen. Aktuell ist
> die [englische](../en/problem.md).

Ein Lasttest beantwortet die Frage: **ab welcher Last hält der Dienst nicht mehr mit, und wo liegt der
Engpass.** Damit geht man zu den Entwicklern.

Für eine ehrliche Antwort braucht es zwei Dinge.

**Last auf mehrere Methoden gleichzeitig.** Im Betrieb bekommt ein Dienst verschiedene Aufrufe
gleichzeitig: viele Saldoabfragen, weniger Überweisungen, ganz wenige Registrierungen. Die Methoden
teilen sich Verbindungspool, Sperren und Cache, deshalb verhalten sie sich einzeln womöglich anders
als zusammen. Ein Lauf von `ghz` belastet eine Methode [(Quelle)](why.md#quellen). In LeetTest ist es
ein Lauf: eine Liste von Methoden, jede mit eigener RPS, ein Bericht.

**Sehen, wo die Zahlen lügen.** Eine Zahl mit Messfehler sieht aus wie eine richtige. Deshalb stellt
der Bericht die angeforderte Last neben die gelieferte und zeigt die Wartezeiten auf Clientseite
getrennt. Mehr zu Messfehlern auf [einer eigenen Seite](pitfalls.md).

LeetTest sieht den Dienst nur von außen: Latenz, Durchsatz, Fehler. CPU und Speicher des Dienstes
sieht es nicht und errät sie nicht. Die kommen aus dem Monitoring und werden zeitlich mit der Last
abgeglichen.
