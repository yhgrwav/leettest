# <img src="../../assets/icon.png" width="24" alt="" align="top"> Dokumentation

[Deutsch](../de/) · [English](../en/) · [Русский](../ru/) · [简体中文](../zh-CN/)

[← Zur deutschen Startseite](../../README.de.md)

> Mit [docs/ru/README.md](../ru/README.md) abgeglichen (Stand: `3a6c4ff07a427dd95d014824f4d889b04f8b63d5`). Bei Abweichungen gilt die englische Fassung.

LeetTest zeigt, wie viel Last ein Dienst bewältigt und wie sich Latenz und Fehler auf dem Weg zu dieser Grenze verändern. Im Bericht steht die geplante Last neben der tatsächlich erzeugten. Wartezeiten auf der Clientseite werden getrennt ausgewiesen, damit Sie sie von Verzögerungen am Dienst unterscheiden können. Die nächsten Schritte stehen in der [Roadmap](roadmap.md).

<a name="mehr-erfahren"></a>

| Ihre Frage | Einstieg |
|---|---|
| <a name="installation"></a>Wie installiere ich LeetTest? | [Installation](guide/first-run.md#installation) · [Installationsbeispiel der Startseite](../../README.de.md#installation) |
| <a name="ausprobieren"></a>Wie starte ich den ersten Lauf? | [Der erste Lauf](guide/first-run.md) · [Schnelltest ohne Dienst](../../README.de.md#ausprobieren) |
| Wie erstelle ich eine Konfiguration ohne Handarbeit? | [Der Assistent `init`](guide/init.md) |
| Wie gebe ich Adresse, TLS, Header und Token an? | [Verbindung](guide/connection.md) |
| Wie lege ich Methoden, Last und Dauer fest? | [Last](guide/load.md) |
| <a name="suche-nach-dem-bruchpunkt"></a>Bei welcher Last kommt der Dienst nicht mehr mit? | [Suche nach dem Bruchpunkt](guide/search.md) · [Berichtsbeispiel](report.md#suche-nach-dem-bruchpunkt) |
| Wie ändere ich die Daten von Anfrage zu Anfrage? | [Datendateien und Templates](guide/data.md) |
| Wie erreiche ich mehrere Server hinter einem Load Balancer? | [Mehrere Verbindungen](guide/connections.md) |
| Was tun, wenn der Dienst keine Reflection anbietet? | [Schema aus `.proto`](guide/proto.md) |
| <a name="zwei-läufe-vergleichen"></a>Wie vergleiche ich die Ergebnisse vor und nach einer Änderung? | [Läufe vergleichen](guide/compare.md) · [Berichtsbeispiel](report.md#zwei-läufe-vergleichen) |
| Wie beobachte ich einen laufenden Test? | [Grafana](guide/grafana.md) |
| <a name="grenzen-ein-lauf-als-prüfung"></a>Wie setze ich Grenzen, an denen ein Lauf bestehen oder scheitern kann? | [Grenzen](guide/thresholds.md) |
| <a name="wann-ein-lauf-ungültig-ist"></a>Wann sind die Messwerte ungültig und warum? | [Ungültiger Lauf](guide/invalid.md) |
| <a name="exit-codes"></a>Wie werte ich Exit-Codes und JSON in CI aus? | [CI: Exit-Codes und JSON](guide/ci.md) |
| <a name="den-bericht-lesen"></a>Wie lese ich den Bericht und vergleiche zwei Läufe? | [Bericht, Exit-Codes, JSON und Vergleich](report.md) |
| <a name="konfiguration"></a>Was bedeuten die Konfigurationsfelder und Flags? | [Referenz](reference.md) · [Konfigurationsbeispiel](../../README.de.md#konfiguration) |
| <a name="funktionen"></a>Welche Fragen beantwortet LeetTest? | [Fragen und Auswertungen](questions.md) · [Funktionsübersicht](../../README.de.md#funktionen) |
| <a name="wozu-lasttests"></a>Welches Problem löst LeetTest? | [Das Messproblem](problem.md) · [Typische Einsatzfälle](../../README.de.md#wozu-lasttests) |
| Worin unterscheidet es sich von ghz, k6 und JMeter? | [Vergleich der Werkzeuge](why.md) |
| Welche typischen Messfehler berücksichtigt es? | [Stolpersteine](pitfalls.md) |
| Was kann LeetTest nicht und wo sind seine Zahlen nicht mehr aussagekräftig? | [Grenzen der Messung](limitations.md) |
| Was bleibt in Version 1.x kompatibel? | [Stabilitätszusagen](stability.md) |
| Wie lasse ich einen Build an einer verletzten Grenze scheitern? | [LeetTest in CI](ci.md) |
| Wie mache ich das in GitLab CI? | [GitLab CI](ci-gitlab.md) |
| Wie starte ich LeetTest und den Testdienst in Docker? | [Docker](docker.md) |
| Wie lassen sich Aufrufe miteinander verketten und wozu? | [Verkettung](chaining.md) |
| Gibt es eine kostenpflichtige Version? | [Nutzungsbedingungen und Enterprise](commercial.md) |
| Wo kann ich Fragen stellen oder Feedback geben? | [Feedback](feedback.md) |
| Was kommt als Nächstes? | [Roadmap](roadmap.md) |

Frühere Abschnitte dieser Übersicht stehen jetzt auf der Berichtsseite:

- <a name="der-pass-des-laufs"></a>[Der Laufpass](report.md#der-laufpass)
- <a name="json-für-skripte-und-ci"></a>[JSON für Skripte und CI](report.md#json-für-skripte-und-ci)
- <a name="zwei-suchen-vergleichen"></a>[Zwei Suchen vergleichen](report.md#zwei-suchen-vergleichen)

Die [Messreihe mit ghz](compare-ghz.md) enthält Tabellen, Versuchsbedingungen und Befehle zum Nachstellen.

## Mitwirken

Issues und Diskussionen sind willkommen. Für einen Pull Request unterschreiben Sie das [CLA](../../CLA.md) mit einem einzeiligen Kommentar im PR; der Bot prüft ihn. Das CLA ist eine Lizenz, keine Übertragung von Rechten. Ihr Urheberrecht bleibt bei Ihnen. Hinweise zum Einstieg stehen in [CONTRIBUTING.md](../../CONTRIBUTING.md), für KI-Agenten in [AGENTS.md](../../AGENTS.md).

## Projekt unterstützen

[Adresse und QR-Code](../support.md).

## Lizenz

Apache 2.0 + Commons Clause 1.0; siehe [LICENSE](../../LICENSE). Unternehmen können die CLI und den Kern intern kostenlos nutzen, auch in CI und zum Testen kommerzieller Produkte. Details stehen in den [Nutzungsbedingungen](commercial.md).
