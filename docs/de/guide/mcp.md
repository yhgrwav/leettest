# Einen KI-Assistenten mit `leettest mcp` verbinden

[← Zur Dokumentation](../README.md)

> Übersetzt aus [docs/en/guide/mcp.md](../../en/guide/mcp.md) bei 96cb2c8, 2027-01-02. Bei Abweichungen gilt die englische Fassung.

*(Noch nicht veröffentlicht.)*

`leettest mcp` stellt auf Ihrem Rechner einen Server für das [Model Context Protocol](https://modelcontextprotocol.io) bereit.
Ihr KI-Werkzeug (zum Beispiel Claude Code, Cursor oder VS Code) startet den Befehl selbst und kommuniziert über
Standardeingabe und Standardausgabe mit ihm. Der Server öffnet keinen Netzwerkport. Ein Konto ist nicht nötig.

Fügen Sie in Claude Code diesen Eintrag zur Datei `.mcp.json` im Repository hinzu:

```json
{ "mcpServers": { "leettest": { "command": "leettest", "args": ["mcp", "-root", "."] } } }
```

## Ohne weitere Optionen gehen keine Anfragen an das Testziel

| Werkzeug | Funktion |
| --- | --- |
| `check_config` | Prüft die Konfiguration und zeigt Ziel, Aufrufe und Anfrageraten an, ohne eine Anfrage zu senden. |
| `read_report` | Fasst einen gespeicherten JSON-Bericht zusammen, wie `leettest summary`, und nennt die Methoden. |
| `compare_reports` | Vergleicht zwei Berichte wie `leettest compare`: zuerst der Referenzbericht, dann der neue Bericht. |

Alle Pfade müssen innerhalb des mit `-root` angegebenen Verzeichnisses liegen (standardmäßig das aktuelle Verzeichnis).
Symbolische Links werden vor der Prüfung aufgelöst. Verweist ein Pfad nach draußen, wird er abgelehnt. Das gilt auch für
Dateipfade in der Konfiguration: `ca`, `cert`, `key`, `protoset`, `proto` und `dataset`. Der MCP-Server akzeptiert
`${file:...}` in `metadata` nicht.

## Lasttests ausdrücklich freigeben

Das Werkzeug `run_test` steht nur zur Verfügung, wenn Sie in den Einstellungen Ihres KI-Werkzeugs alle drei Optionen angeben.
Ersetzen Sie dazu den Eintrag `args` aus dem Beispiel oben:

```json
"args": ["mcp", "-root", ".", "-allow-target", "127.0.0.1:50051", "-max-rps", "100", "-max-duration", "60s"]
```

- `-allow-target host:port` gibt ein Ziel für Lasttests frei. Für weitere Ziele geben Sie die Option mehrfach an.
- `-max-rps` begrenzt die Anfragen pro Sekunde für alle konfigurierten Aufrufe zusammen. Jeder Schritt eines Szenarios zählt als eigene Anfrage.
- `-max-duration` begrenzt die Gesamtdauer vom Start bis zum Ende, einschließlich Anlauf und Aufwärmphase.

Überschreitet die Konfiguration eine Grenze, wird sie als Ganzes abgelehnt. Die Grenzen lassen sich nicht mit Argumenten
von `run_test` anheben. Ebenfalls nicht erlaubt sind `app.mode: real` (erfordert eine persönliche Bestätigung im Terminal),
`breakpoint` (die Suche erhöht die Rate selbst), `export` und `app.histograms_file`. Es kann jeweils nur ein Lauf aktiv sein.
Wird die Standardeingabe geschlossen, beendet der Server einen laufenden Test geordnet. Der Bericht liegt unter `-root`
und heißt `leettest-mcp-<Nummer>.json`.

Der Messprozess prüft den Inhalt der geladenen Konfiguration, die Grenzen und die Pfade erneut. Wurde die Konfiguration
nach der ersten Prüfung ausgetauscht und ihr Inhalt geändert, wird sie nicht ausgeführt. Auch Importe in `.proto`-Dateien
müssen innerhalb von `-root` liegen. Für Datendateien bleibt eine Einschränkung: Zwischen Pfadprüfung und Lesen schützt
der Server nicht vor Änderungen an symbolischen Links.

Die Regeln gelten nur für diesen MCP-Server. Hat der KI-Assistent Zugriff auf ein Terminal, kann er `leettest` direkt starten.
