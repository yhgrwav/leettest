# Der Assistent `leettest init`

[← Zurück zur Dokumentation](../README.md)

> Mit [docs/ru/guide/init.md](../../ru/guide/init.md) abgeglichen (Stand: `cb6a78c8ad8b9f206e65d637f7979f657a1e8c81`). Bei Abweichungen gilt die englische Fassung.

Wenn Sie keine Konfiguration von Hand schreiben möchten, starten Sie den Assistenten. Er stellt einige kurze Fragen,
schreibt `leettest.yaml` mit einem Kommentar in jeder Zeile, prüft die Datei und bietet an, sie sofort auszuführen.

```sh
leettest init
```

Die Fragen: Adresse des Dienstes, TLS, die Methode (die Liste kommt über gRPC-Reflection; ist sie
ausgeschaltet oder der Dienst nicht erreichbar, sagt der Assistent warum und fragt nach dem Namen von Hand), das Ziel
(Suche nach dem Bruchpunkt oder eine feste Last), die Grenzwerte (p99 und Fehleranteil) und der Suchbereich.

| Taste | Wirkung |
|---|---|
| Enter | den Vorgabewert in `[Klammern]` übernehmen |
| ↑/↓, eine Zahl | aus einer Liste wählen |
| `?` | ein Satz zum Feld |
| `q` (in einem Textfeld Esc) | beenden, ohne etwas zu schreiben |

Eine vorhandene Datei wird nie überschrieben: Löschen Sie sie oder wählen Sie einen anderen Pfad, `leettest init -o my.yaml`.
Ohne Terminal (Skript, Pipe) liest der Assistent eine Antwort pro Zeile.

Nach einem Lauf aus dem Assistenten beginnt der Bericht mit einem Satz, den Sie an die Entwickler weitergeben können:
„Your service held 487 rps and stopped coping at 610 rps.“ Der Bericht selbst bleibt unverändert.
Derselbe Lauf später:

```sh
leettest -c leettest.yaml
```
