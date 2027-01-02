# CLI-Fehler vor und nach einem Lauf

> Übersetzt aus [docs/en/guide/errors.md](../../en/guide/errors.md) bei aa532cb.

## Vor dem Lauf: Die CLI lehnt die Konfiguration ab

Prüfen Sie die Konfiguration vor dem Lasttest mit `leettest check -c leettest.yaml`. Der Befehl liest lokale Dateien und kontaktiert den Zieldienst nicht. Suchen Sie unten den Meldungstext aus stderr, korrigieren Sie die Datei und führen Sie denselben Befehl erneut aus.

| Meldung (Auszug) | Ursache | Abhilfe |
|---|---|---|
| `config is empty: nothing to run` | Die mit `-c` angegebene Datei enthält keine Konfiguration. Kommentare allein genügen nicht. | Prüfen Sie den Pfad. Die Datei muss Ziel und Aufrufe enthalten, wie im [Wallet-Beispiel](../../../examples/protoset.yaml). |
| `unknown field "rsp"` | Der YAML-Schlüssel für die Aufrufrate ist falsch geschrieben. | Ersetzen Sie im angegebenen Aufruf `rsp: 50` durch `rps: 50`. |
| `rps must be positive: 0` | Für diesen Aufruf ist eine feste Rate von null konfiguriert. | Geben Sie unter `rps` die gewünschte positive Rate an oder entfernen Sie den Aufruf, wenn er nicht stattfinden soll. |
| `method not found on the target` | Bei **check** fehlt die Methode im **lokalen** Schema. Die Meldung stammt nicht vom Server. | Gleichen Sie Paket, Dienst und Methode mit dem Deskriptor ab, etwa `wallet.v1.WalletService/GetBalance`. Hat sich der Dienst geändert, aktualisieren Sie auch das Schema. |
| `request data does not fit the method` | Die Daten passen nicht zur Eingabenachricht des RPC. Im Rest der Zeile stehen Methode und Fehlerursache. | Beispiel: Bei `unknown field "wallet_typo"` im Wallet-Aufruf muss der Schlüssel unter `data` hier `wallet_id` heißen. Prüfen Sie den Anfragetyp, nicht den Antworttyp. |

**Woran erkenne ich die Korrektur?** Im Stammverzeichnis des Repositorys liefert `leettest check -c examples/protoset.yaml` die Meldung `config OK: only local inputs were checked`. **Ohne lokales Schema** lautet sie `config OK: no local schema; methods and request fields were not checked`: Exitcode 0 bestätigt dann weder den RPC noch die Anfragedaten. Geben Sie ein [lokales Schema](proto.md) an, um beides offline zu prüfen. Keine der Erfolgsmeldungen bestätigt die Erreichbarkeit des Zieldienstes.

## Nach dem Lauf: Der Bericht meldet eine ungültige Messung

| Meldung (Auszug) | Ursache | Nächster Schritt |
|---|---|---|
| `ungültiger Lauf: Der Generator fiel hinter seinen Zeitplan zurück` | Der Generator kam mit der geplanten Rate nicht mit. Seine eigene Verzögerung beeinflusste die höchsten Latenzen, oder er ließ zu viele Aufrufe aus. | Beurteilen Sie den Dienst nicht anhand dieses p99. Entlasten Sie den Generator oder senken Sie die Rate und wiederholen Sie den Lauf. Berücksichtigen Sie eine geänderte Rate beim Vergleich. |
| `Ungültiger Lauf: Der Uhrenschritt änderte sich` | Die Auflösung der Systemuhr ist während des Laufs gesunken. Die Schwelle für die Erfassung von Wartezeiten basiert auf der früheren Auflösung. | Ziehen Sie keine Schlüsse aus der Aufschlüsselung der Wartezeiten nach Ursache. Wiederholen Sie den Lauf mit derselben Konfiguration auf einem Rechner mit stabiler, hochauflösender Uhr. |

Dies sind zwei Beispiele aus dem deutschen Textbericht. Weitere Ursachen für Exitcode 2 finden Sie unter [Ungültiger Lauf](invalid.md).
