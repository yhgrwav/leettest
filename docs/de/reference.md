# <img src="../../assets/icon.png" width="24" alt="" align="top"> Referenz

[English](../en/reference.md) · [Русский](../ru/reference.md) · [Deutsch](reference.md) · [简体中文](../zh-CN/reference.md)
[← Startseite](README.md)

> Übersetzt aus [docs/en/reference.md](../en/reference.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Jedes Konfigurationsfeld, jedes Flag und was das Werkzeug vor dem Start prüft. Wie man den Bericht
liest, steht unter [Den Bericht lesen](../en/report.md#reading-the-report) (englisch).

## Konfiguration

```yaml
name: wallet                     # optional
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  warmup: 5s
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      timeout: 2s
```

Die Konfiguration, ein Dataset, ein Bericht für `compare` und die Einstellungsdatei sind UTF-8; eine Byte-Order-Marke am Dateianfang, wie sie der Windows-Editor schreibt, ist erlaubt. Eine UTF-16-Datei wird abgelehnt: `file is UTF-16; save it as UTF-8`.

| Feld | Was es tut |
|---|---|
| `name` | Optional. Wie der Lauf in der Kopfzeile heißt. Weggelassen — der Dienstname, wenn alle Methoden zu einem Dienst gehören, sonst der Name der Konfigurationsdatei |
| `labels` | Optional. Paare `key: "value"`, die der Pass des Berichts druckt, um Läufe zu unterscheiden (`env: staging`, `commit: abc123`). Ein Schlüssel hat 1 bis 64 Zeichen aus `A-Za-z0-9_.-`; ein Wert ist ein YAML-String von bis zu 256 Bytes, eine Zahl also in Anführungszeichen (`"1.10"`). `-label` fügt ein Paar hinzu oder ersetzt das der Konfiguration |
| `app.target` | Die Adresse des Dienstes, beide Schlüssel sind Pflicht: `app.target.ip` und `app.target.port` |
| `app.target.ip` | Die Adresse des Dienstes: eine IP oder ein Name (`127.0.0.1`, `localhost`). Leer oder fehlend — `got empty IP`, Exit 1. Der Name wird beim Verbinden aufgelöst |
| `app.target.port` | Der Port des Dienstes, eine ganze Zahl von 1 bis 65535. Fehlend oder außerhalb — `got invalid port: 0` (oder der gezeigte Wert), Exit 1 |
| `app.tls` | TLS. Weggelassen — an. `false` — eine unverschlüsselte Verbindung |
| `app.ca` | Eine PEM-Datei mit Zertifikaten, mit denen der Dienst statt mit den System-Zertifikaten geprüft wird. Braucht TLS |
| `app.cert`, `app.key` | Ein Client-Zertifikat und sein Schlüssel in PEM, für einen Dienst mit mTLS. Nur zusammen, braucht TLS |
| `app.server_name` | Der Name, gegen den das Zertifikat des Dienstes geprüft wird, wenn es die Adresse aus `target` nicht nennt. Braucht TLS |
| `app.authority` | Das HTTP/2-`:authority` jedes Aufrufs, für einen Ingress, der nach einem Hostnamen routet, den die Adresse nicht enthält: `orders.example.test` oder `orders.example.test:8443`. Ein DNS-Name, eine IPv4- oder eine IPv6-Adresse in eckigen Klammern, optional mit Port; ohne Schema und Pfad. Nicht gesetzt — die Adresse aus `target`. Mit TLS ist `app.server_name` nötig (nicht veröffentlicht) |
| `app.metadata` | Header jedes Aufrufs: `authorization`, `x-api-key` usw. `${NAME}` kommt aus einer Umgebungsvariable, `${file:PATH}` aus einer Datei |
| `app.request_id` | (noch nicht veröffentlicht) `true` sendet eine zufällige 32-stellige hexadezimale `x-request-id` je logischem unären Lastaufruf; transparente Wiederholungsversuche behalten dieselbe ID. Der Dienst muss den Header selbst protokollieren. Ohne Einstellung oder bei false bleibt die normale Metadatenverarbeitung unverändert. Bei aktivierter Option diesen Header nicht in `app.metadata` setzen. Ohne das ausdrückliche Flag `-slowest-calls` enthält der Bericht keine erzeugten IDs. Ein Dry-Run maskiert ihre exakten Echos in Antworten, Fehlermeldungen und späteren Anfragevorschauen. Der Fake-Sender sendet nichts über das Netz. |
| `app.metadata_refresh` | Wie oft die Dateien aus `${file:PATH}` während des Laufs erneut gelesen werden: `5m`, `30s`, mindestens `1s`. Weggelassen — jede Datei wird einmal gelesen, beim Start. Braucht einen Header, der eine Datei liest. Der Bericht druckt eine Zeile `metadata refresh:` unter `settings:` |
| `app.max_response_size` | Die größte Antwort, die ein Aufruf annimmt: `16MiB`, `512KB`. Die Einheit ist Pflicht (`MB` = 10⁶ Bytes, `MiB` = 2²⁰), unter 2 GiB. Weggelassen — 4 MiB, wie in gRPC. Eine größere Antwort ist eine `bad response`. Ein laufender Aufruf kann bis zum Doppelten des Limits puffern: standardmäßig bis zu 8 MiB je Aufruf |
| `app.connections` | Wie viele Verbindungen zum Ziel geöffnet werden, eine ganze Zahl von 1 bis 256. Weggelassen — 1. Die Aufrufe nehmen die Verbindungen reihum, der Bericht druckt einen Block `Connections:`, eine Zeile je Verbindung |
| `app.compression` | Anfragekörper komprimieren: `gzip`. Weggelassen — keine. Der Bericht druckt unter der Methode `bytes: <raw> -> <wire> per call` |
| `app.idle_timeout` | Nach wie viel Zeit ohne einen einzigen Aufruf auf einer Verbindung der Client sie schließt: `50s`, `1m30s`, mindestens `1s` und mindestens `-connect-timeout`. Weggelassen — 30 Minuten, der Standard von grpc-go. Der nächste Aufruf öffnet die Verbindung erneut. Setzen Sie ihn unter das Leerlauf-Limit des Proxys oder Balancers vor dem Ziel. Der Wert wird in der Zeile `settings:` gedruckt. Mehr unter „Leerlauf einer Verbindung" unten |
| `app.dns_refresh_interval` | Wie oft während des Laufs der Name des Ziels erneut aufgelöst und die Verbindungen auf die Adressen umgesetzt werden, für die er jetzt steht: `5m`, `30s`, größer als null. Weggelassen oder `0s` — die Adressen bleiben fest, wie bisher. Nur bei `app.connections` von 2 oder mehr und einem nackten `host:port`: ein IP-Literal, ein Ziel mit Schema oder eine Verbindung ist ein Fehler vor jedem Dial. Ein Slot wird nach dem anderen ersetzt: eine bereite Ersatzverbindung übernimmt die neuen Aufrufe, die bereits laufenden enden auf der alten Verbindung unter ihren eigenen Deadlines, und erst dann wird sie geschlossen. Eine fehlgeschlagene Auflösung behält den letzten Pool. Die Berichtzeilen bleiben eine je Verbindungs-Slot, mit der Adresse, die er jetzt hält; die Zahlen einer Zeile summieren alle Adressen, die der Slot hielt. `notes` sagt, was die Aktualisierung getan hat, und warnt nach einem Fehler; ein eigenes JSON-Feld gibt es nicht (nicht veröffentlicht) |
| `app.keepalive` | HTTP/2-Keepalive-Pings auf den Lastverbindungen, siehe „Keepalive“ unten. Weggelassen — keine Pings (nicht veröffentlicht) |
| `app.keepalive.time` | Nach wie viel Zeit ohne gelesene Daten auf einer Verbindung ein Ping gesendet wird; im Block Pflicht, mindestens `10s` und mindestens `server_min_time` (nicht veröffentlicht) |
| `app.keepalive.timeout` | Wie lange auf die Bestätigung des Pings gewartet wird, bevor die Verbindung geschlossen wird; Standard `20s` (nicht veröffentlicht) |
| `app.keepalive.permit_without_stream` | `true` pingt auch eine Verbindung ohne Aufruf; Standard `false` (nicht veröffentlicht) |
| `app.keepalive.server_min_time` | Das kürzeste Ping-Intervall, das die Gegenseite nach Ihrem Wissen erlaubt; Standard `5m`. Dient nur der Prüfung von `time` beim Start (nicht veröffentlicht) |
| `app.histograms_file` | Dasselbe wie `-histograms-file`, der Pfad relativ zur Konfigurationsdatei; das Flag gewinnt. Der Schlüssel ohne Wert ist Exit 1 |
| `app.mode` | `local` oder `real`, genau so geschrieben (`Real` ist ein Fehler, ebenso ein Schlüssel ohne Wert). Weggelassen — `local`. `real` kennzeichnet einen Lauf gegen ein System, das Menschen nutzen, und verlangt vor dem ersten Aufruf `load.ramp` (einen Anlauf von 0 auf `rps`), sonst Exit 1; mit `load.breakpoint` ist der Anlauf ebenso nötig: Er geht vor dem ersten Schritt der Suche von 0 auf `breakpoint.from`, und ohne ihn startet die Suche nicht (Exit 1). Der Bericht druckt den Modus unter `name`, auch bei `local`. Ein Flag dafür gibt es nicht, aber ein Lauf `real` fragt vor dem ersten Aufruf (siehe `-yes`). Verlangt auch `load.stop_on_errors`, außer bei einer Suche. |
| `app.proto.files` | `.proto`-Dateien, aus denen die Dienste genommen werden, für einen Dienst ohne Reflection. Pfade gelten ab dem Verzeichnis der Konfigurationsdatei. Jede Datei muss in einem der `import_paths` liegen |
| `app.proto.import_paths` | Wo die Dateien und ihre Imports gesucht werden, wie bei `protoc -I`. Pfade gelten ab dem Verzeichnis der Konfigurationsdatei. Weggelassen — dieses Verzeichnis. Für Standardtypen (`google/protobuf/…`) braucht es keinen Pfad |
| `app.protoset` | Eine Deskriptorsatz-Datei statt `.proto`-Dateien, gebaut mit `protoc --include_imports --descriptor_set_out=FILE`. Der Pfad gilt ab dem Verzeichnis der Konfigurationsdatei. Nicht zusammen mit `app.proto`; ist keines von beiden gesetzt, werden die Methoden über Reflection geholt |
| `load.warmup` | Die ersten N Sekunden bleiben aus den Perzentilen und aus `sent`: kalte Caches verderben sie. Aufwärm-Aufrufe erreichen das Ziel durchaus; der Bericht gibt sie auf einer Zeile `warm-up N sent (M failed), excluded from stats` aus — `sent` plus diese Zeile ist jeder Aufruf, den der Generator versucht hat. Das Ziel bekam sie alle bis auf die als unreachable oder client error gezählten; `cut off` und abgelaufene haben es vielleicht nicht vollständig erreicht: Ein Ziel, das sein HTTP/2-Fenster nicht öffnet (Flusskontrolle), bekommt nur die Header, und seine Zähler sehen den Aufruf womöglich nicht. Zählt zu `duration`, kürzer als jeder Aufruf |
| `load.ramp` | Jeden Aufruf in dieser Zeit linear von 0 auf sein `rps` anheben, bevor sein `duration` beginnt: der Lauf dauert `ramp` + `duration`, und `duration` bedeutet dasselbe wie vorher (die Zeit auf `rps`). Fehlt der Schlüssel oder `0s` — kein Anlauf. Die Aufrufe des Anlaufs bleiben aus Perzentilen und `sent`, wie die des Aufwärmens, das erst danach beginnt, wenn der Anlauf endet; der Bericht gibt beide in einer Zeile aus, `ramp and warm-up N sent, excluded from stats`. Die `pass`-Grenzen und der Fehleranteil zählen nur die Haltephase: Ein Ziel, das im Anlauf fiel und sich erholte, besteht, und das ist nur an dieser Zeile zu sehen. Der Anlauf beginnt mit einem Aufruf im Moment 0. Mit `load.breakpoint` geht der Anlauf einmal von 0 auf `breakpoint.from`, vor dem ersten Schritt, und gehört mit `settle` zu dessen ausgeschlossenem Fenster; spätere Schritte und die Wiederholung des ersten Schritts gehen sofort auf ihre Rate, ohne Anlauf. |
| `load.recovery` | Optionale Beobachtung nach einer lokalen unären Lastspitze (noch nicht veröffentlicht). Alle vier folgenden Felder sind gemeinsam erforderlich; ohne den Block bleibt sie deaktiviert. Kein Laufurteil; siehe Erholung nach einer Lastspitze unten |
| `load.recovery.call_index` | Index des ursprünglichen Aufrufs mit expliziten Stufen, ab eins, ganze Zahl ohne Anführungszeichen (nicht veröffentlicht) |
| `load.recovery.spike_stage` | Index ab eins der konstanten Stufe mit erhöhter Rate; die angrenzenden Basis- und Erholungsstufen haben dieselbe positive Rate (nicht veröffentlicht) |
| `load.recovery.window` | Positive Dauer in ganzen Mikrosekunden, z. B. `10s`; höchstens 60 volle Fenster nach der Spitze (nicht veröffentlicht) |
| `load.recovery.tolerance_percent` | Erlaubter p99-Anstieg als Prozentzeichenfolge, z. B. `25%`; `0%` bis `999999.999%`, höchstens drei Nachkommastellen (nicht veröffentlicht) |
| `load.stop_on_errors` | Ein Prozentwert wie `5%` oder `0.5%`, bis zu drei Stellen nach dem Punkt, höchstens `100%`, aber über null (`0%` ist ein Fehler). Der Lauf stoppt, wenn der Anteil fehlgeschlagener Aufrufe einer Methode in den letzten 5 ganzen Sekunden strikt über der Grenze liegt und mindestens zwei Aufrufe fehlschlugen; jede Methode wird für sich beurteilt, die Stopp-Zeile nennt sie. Fehlgeschlagen ist jede Kategorie außer `success` und `aborted`; Aufrufe, die nicht hinausgingen, zählen nicht. Das Fenster richtet sich nach der Sekunde, in der ein Aufruf endete, und wird einmal pro Sekunde geprüft; die laufende Sekunde gehört nicht dazu, Anlauf und Aufwärmen schon. Ein hängendes Ziel fällt frühestens beim ersten Aufruf auf, der mit Timeout endete, etwa nach `timeout` plus dem 5-s-Fenster. Der Stopp ist weich wie Strg-C: Exit 3, `incomplete`; er geht vor `pass`, das dann `unknown/incomplete` lautet, während `pass` und `stop_on_errors` voneinander unabhängig sind. `100%` bedeutet aus: Der Bericht druckt `stop_on_errors: off (100%)`, der Schlüssel besteht die Prüfung und stoppt nichts. Fehlt der Schlüssel, wird nichts beobachtet. Für `app.mode: real` Pflicht (außer bei einer Suche); zusammen mit `load.breakpoint` ein Fehler, die Suche hat ihr eigenes `breakpoint.errors_limit`. |
| `load.calls[].method` | Der volle Methodenname: `package.Service/Method` |
| `load.calls[].rps` | Anfragen pro Sekunde für diese Methode |
| `load.calls[].duration` | Wie lange sie belastet wird: `30s`, `5m`, `1h` |
| `load.calls[].stages` | Ein Lastprofil statt `rps` und `duration`: eine Liste von `{duration, from, to}`, alle drei Pflicht. Siehe „Lastprofil: Stufen“; nicht veröffentlicht |
| `load.calls[].stages[].duration` | Wie lange die Stufe dauert; Pflicht, über 0; nicht veröffentlicht |
| `load.calls[].stages[].from` | Geplante Rate am Anfang der Stufe, ganze Zahl ab 0; Pflicht; nicht veröffentlicht |
| `load.calls[].stages[].to` | Geplante Rate am Ende, ganze Zahl ab 0; `from` und `to` nicht beide 0; Pflicht; nicht veröffentlicht |
| `load.calls[].timeout` | Wie lange auf eine Antwort gewartet wird. Weggelassen — `2s`. Null schaltet es nicht ab, es ist ein Fehler. Unter einer Stunde: `59m59s` wird angenommen, `1h` ist ein Fehler, weil das Histogramm keine Latenz ab einer Stunde speichert |
| `load.calls[].data` | Der Anfrage-Body, siehe [unten](#anfrage-body). Weggelassen — eine leere Nachricht |
| `load.calls[].dataset` | Eine Datei mit Anfrage-Bodies statt `data`, siehe [unten](#bei-jedem-aufruf-eine-andere-anfrage-dataset). Zusammen mit `data` nicht erlaubt |
| `load.calls[].dataset_format` | Dateiformat: `jsonl` (Standard) oder `csv`. Benötigt `dataset`; die Dateiendung bestimmt das Format nicht. (nicht veröffentlicht) |
| `load.calls[].dataset_order` | `file` (weggelassen) oder `random`: die Reihenfolge der Anfragen aus der Datei; die Reihenfolgen, die pro Anfrage einen Datensatz ziehen, stehen weiter unten. Braucht `dataset` |
| `load.calls[].dataset_weights` | Eine Liste ganzer Zahlen von 0 bis 9007199254740991, eine pro Datensatz der Datei in ihrer Reihenfolge — wie `[3, 0, 1]`. Datensatz `i` geht `weight[i]`-mal so oft raus wie einer mit Gewicht 1; `0` lässt ihn ungenutzt. Die Summe liegt zwischen 1 und 9007199254740991. Braucht `dataset_order: weighted`; nicht veröffentlicht |
| `load.calls[].dataset_seed` | Eine ganze Zahl von 0 bis 9007199254740991, legt eine zufällige Reihenfolge fest. Braucht `dataset_order`: `random`, `weighted` oder `zipf`. Weggelassen — wird selbst gewählt und im Bericht ausgegeben |
| `load.calls[].dataset_reuse` | `true` (weggelassen) oder `false`: bei `false` geht kein Datensatz im ganzen Prozess zweimal raus. Braucht `dataset` |
| `load.calls[].templates` | `true` oder `false` (weggelassen — `false`; ein Schlüssel ohne Wert ist ein Fehler): schaltet die Platzhalter `{{uuid}}` und `{{seq}}` in `data` ein, siehe [unten](#eine-anfrage-die-sich-ändert-templates). Braucht mindestens einen Platzhalter — in ihrem `data` oder im `data` eines Schritts mit `templates: true`; nicht zusammen mit `dataset`. |
| `load.calls[].scenario` | Der Name eines Szenarios: der Aufruf selbst wird Schritt 1, danach kommen die `steps`. Braucht `steps` und umgekehrt. Der Name ist nicht leer, der Bericht gibt ihn unverändert aus; er darf nicht mit einer Methode übereinstimmen. Siehe [unten](#szenario-schritte-nach-dem-aufruf) |
| `load.calls[].iteration_pass` | Optionale Grenzwerte für eine ganze Szenario-Iteration, vom geplanten Start bis zum Ende des letzten erreichten Schritts. Nur mit `scenario`, nicht bei der Grenzlastsuche. (nicht veröffentlicht) |
| `load.calls[].iteration_pass.p50`, `load.calls[].iteration_pass.p99` | Maximalwert des jeweiligen Latenzperzentils der gesamten Iteration: eine positive Dauer in ganzen Mikrosekunden unter 1h. (nicht veröffentlicht) |
| `load.calls[].iteration_pass.errors` | Bei Iterationsgrenzwerten erforderlich; maximaler Anteil fehlgeschlagener gemessener Iterationen in Prozent. Ohne Aufwärmphase. (nicht veröffentlicht) |
| `load.calls[].steps` | Eine nicht leere Liste von Schritten nach dem Aufruf. Jeder Schlüssel eines Schritts außer den unten aufgeführten wird noch nicht unterstützt — ein Fehler |
| `load.calls[].expect` | Prüfungen für Felder der unären Antwort dieses Aufrufs; alle müssen bestehen. (noch nicht veröffentlicht) |
| `load.calls[].extract` | Ein Wörterbuch `name: pfad`: Werte aus der Antwort dieses Aufrufs, die die Schritte danach als `{{extract.<name>}}` lesen, siehe [unten](#extract-ein-wert-aus-einer-früheren-antwort). Nur bei einem Aufruf mit `steps`; der Name ist `[A-Za-z_][A-Za-z0-9_]*`, im Szenario eindeutig und von irgendeinem folgenden Schritt gelesen. Nicht null und nicht leer |
| `load.calls[].steps[].method` | Die Methode des Schritts, voller Name; Pflicht. Wird vor der Last geprüft, wie die Methode des Aufrufs |
| `load.calls[].steps[].timeout` | Wie lange auf die Antwort des Schritts gewartet wird, wie `load.calls[].timeout`; weggelassen — `2s`, nicht der Timeout des Aufrufs |
| `load.calls[].steps[].data` | Der Anfrage-Body des Schritts, geschrieben wie `load.calls[].data` (siehe [unten](#anfrage-body)) und vor der Last gegen die eigene Methode des Schritts geprüft; ein falsches Feld ist ein Konfigurationsfehler, wie beim Aufruf. Weggelassen — eine leere Nachricht. `{{…}}` darin ist nur Text bei `templates: false` oder bei einem Aufruf ohne `templates: true`; siehe die nächste Zeile. Braucht Reflection oder `app.proto` / `app.protoset`, wie `data` des Aufrufs |
| `load.calls[].steps[].templates` | `true` oder `false` (ein Schlüssel ohne Wert und alles außer `true`/`false` ist ein Fehler): `true` schaltet `{{uuid}}` und `{{seq}}` im `data` des Schritts ein, siehe [unten](#templates-im-schritt). Braucht `templates: true` am Aufruf und einen eigenen Platzhalter im `data` des Schritts. Weggelassen: der Body ist gewöhnlich, und Klammern im `data` eines Aufrufs mit `templates: true` sind ein Fehler: schreiben Sie `templates: true` am Schritt oder `templates: false`, damit die Klammern als Text rausgehen |
| `load.calls[].steps[].dataset` | Eine Datei mit Anfrage-Bodies für den Schritt statt seines `data`, siehe [unten](#dataset-im-schritt). Wird gelesen und geprüft wie beim Aufruf, gegen die eigene Methode des Schritts. Zusammen mit `data` des Schritts und mit `templates: true` nicht erlaubt |
| `load.calls[].steps[].dataset_format` | Dateiformat: `jsonl` (Standard) oder `csv`. Benötigt `dataset`; die Dateiendung bestimmt das Format nicht. (nicht veröffentlicht) |
| `load.calls[].steps[].dataset_order` | Reihenfolge oder Verteilung zur Auswahl der Datensätze, siehe Dataset im Schritt. Braucht dataset des Schritts. |
| `load.calls[].steps[].dataset_weights` | Liste der Gewichte nach denselben Regeln wie beim Aufruf. Nur für einen Schritt mit `dataset_order: weighted`; nicht veröffentlicht |
| `load.calls[].steps[].dataset_seed` | Seed der zufälligen Auswahl (0 bis 9007199254740991), wie beim Aufruf. |
| `load.calls[].steps[].expect` | Dieselben Prüfungen für die Antwort dieses Schritts. (noch nicht veröffentlicht) |
| `load.calls[].steps[].extract` | Wie `load.calls[].extract`, für die Antwort des Schritts selbst: Der nächste Schritt liest die Namen als `{{extract.<name>}}`, siehe [unten](#extract-ein-wert-aus-einer-früheren-antwort). Ein Name wird im Szenario einmal vergeben: vom Aufruf oder von einem Schritt |
| `load.calls[].steps[].pass` | Die Grenzen der eigenen Zeile des Schritts, mit den Schlüsseln von `load.calls[].pass` (siehe [unten](#grenzen-pass)); das `pass` des Aufrufs selbst beurteilt den ersten Schritt und wird nicht vererbt. Eine Latenzgrenze liegt unter dem Timeout des Schritts, `p999` nimmt `rps` und `duration` des Aufrufs |
| `load.flows` | Eine Liste von Flows: Teile mit eigenem `rps`, die Werte über Pools aneinander weitergeben, siehe [unten](#flows-teile-mit-eigenen-raten). Nicht gesetzt — keine Flows. Nicht zusammen mit `load.breakpoint` (nicht veröffentlicht) |
| `load.flows[].name` | Name des Flows, im Bericht gedruckt; Pflicht, nicht leer, eindeutig unter den Flows (nicht veröffentlicht) |
| `load.flows[].pools` | Ein Dictionary `Poolname: {max_records, consume}`. `max_records` — wie viele Einträge der Pool hält (nicht gesetzt — `10000`, höchstens `1000000`; ein voller Pool ersetzt den ältesten Eintrag). `consume: true` gibt jeden Eintrag nur einmal aus, nicht gesetzt — `false`, Einträge werden wiederverwendet. Ein Pool, in den niemand schreibt oder aus dem niemand liest, ist ein Fehler (nicht veröffentlicht) |
| `load.flows[].parts` | Eine nicht leere Liste von Teilen. Ein Teil ist ein gewöhnlicher Aufruf mit eigener Rate und eine eigene Zeile im Bericht (nicht veröffentlicht) |
| `load.flows[].parts[].method` | Die Methode des Teils, der volle Name; Pflicht. Wird vor der Last geprüft wie die Methode eines Aufrufs (nicht veröffentlicht) |
| `load.flows[].parts[].rps` | Die Rate des Teils, Aufrufe pro Sekunde, wie `load.calls[].rps` (nicht veröffentlicht) |
| `load.flows[].parts[].duration` | Wie lange der Teil läuft, wie `load.calls[].duration` (nicht veröffentlicht) |
| `load.flows[].parts[].start_after` | Verzögerung ab Beginn des Laufs (z. B. `250ms`, Standard `0s`). Sie verschiebt diesen Teil samt Anlauf, ohne seine Dauer zu verkürzen. Vor dem Start gibt es keine Ticks. Das Aufwärmen zählt weiter ab Laufbeginn. Erhöht die Verzögerung den vorab reservierten Speicher für die sekundengenauen Zähler aller Methoden um mehr als 64 MiB, wird die Konfiguration abgelehnt. (nicht veröffentlicht) |
| `load.flows[].parts[].timeout` | Wie lange auf die Antwort gewartet wird, wie `load.calls[].timeout` (nicht veröffentlicht) |
| `load.flows[].parts[].templates` | `true` schaltet die Platzhalter in `data` ein; Pflicht für einen Teil mit `take` (nicht veröffentlicht) |
| `load.flows[].parts[].data` | Der Request-Body des Teils, geschrieben wie `load.calls[].data`; ein Teil mit `take` liest darin `{{take.<Alias>.<Feld>}}` (nicht veröffentlicht) |
| `load.flows[].parts[].put` | Ein Dictionary `Pool: {Feld: Pfad}`: nach einer erfolgreichen Antwort legt der Teil diese Felder der Antwort (Pfad wie bei `extract`) als einen Eintrag in den Pool. Ein Wert über 256 Bytes ist ein Fehler des Aufrufs, der Eintrag wird nicht gespeichert. Alle Teile, die in einen Pool schreiben, nennen dieselben Felder (nicht veröffentlicht) |
| `load.flows[].parts[].take` | Ein Dictionary `Alias: Pool`: vor jedem Aufruf nimmt der Teil pro Alias einen Eintrag aus dem Pool (zwei Aliase eines Pools bekommen verschiedene Einträge) und liest dessen Felder als `{{take.<Alias>.<Feld>}}`. Ein Tick, der zu wenige Einträge findet, sendet nichts und wird im Bericht gezählt (nicht veröffentlicht) |
| `load.calls[].pass` | Die Grenzen, die ein Lauf einhalten muss, um zu bestehen: `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, siehe [unten](#grenzen-pass). Weggelassen — keine Grenzen |
| `load.breakpoint.from` | Die Rate der ersten Stufe der Bruchpunkt-Suche, Aufrufe pro Sekunde. Eine ganze Zahl ab 1; eine Dezimalzahl ist ein Konfigurationsfehler (`rps must be a whole number of requests: 100.5`). Pflicht: fehlend oder unter 1 — `invalid breakpoint: breakpoint.from: breaking-point plan: from 0, want at least 1 rps`, Exit 1. Die erste Stufe muss mindestens 100 Aufrufe messen, `from` × (`hold` − `settle`), sonst vor der Last der Fehler `invalid breakpoint: the first step measures 8 calls, a p99 needs 100: raise from, hold or lower settle`. Mit `app.mode: real` geht ein Anlauf von 0 auf `from` |
| `load.breakpoint.to` | Über dieser Rate gibt es keine Stufen. Eine ganze Zahl, nicht unter `from` (gleich `from` — eine Stufe). Pflicht: fehlend oder unter `from` — `invalid breakpoint: breakpoint.to: breaking-point plan: to 50 is below from 100`, Exit 1. Erreicht die Suche die letzte Stufe und hält sie, lautet das Ergebnis `held_all` |
| `load.breakpoint.factor` | Jede folgende Stufe ist die vorige × `factor`, auf eine ganze Zahl gerundet und mindestens vorige + 1. Eine Zahl über 1 (`1.25`). Fehlen `factor` und `step` — `1.25`. Nicht zusammen mit `step`. Fehler: `factor 1, want over 1` und `factor and step both set; set one`, Exit 1 |
| `load.breakpoint.step` | Jede folgende Stufe ist die vorige + `step` Aufrufe pro Sekunde, statt `factor`. Eine ganze Zahl über 0 (`0` — wie nicht gesetzt). Fehlt er, wachsen die Stufen nach `factor`. Nicht zusammen mit `factor`. Unter 0 — `step -5, want over 0`, Exit 1 |
| `load.breakpoint.settle` | Der Anfang jeder Stufe dieser Länge geht nicht in ihr Urteil ein, wie das Aufwärmen. Eine Dauer mit Einheit (`2s`): eine Zahl ohne Einheit ist ein Konfigurationsfehler. Strikt unter der Hälfte von `hold`: sonst `settle 5s, want under half the hold 10s`, Exit 1. Weggelassen — `0s`, die Stufe wird ab der ersten Sekunde gemessen |
| `load.breakpoint.hold` | Die Länge einer Stufe. Eine Dauer mit Einheit (`10s`), über null. Pflicht: ohne sie `no hold`, Exit 1. Wie viele Stufen es sind und wie lange die Suche im schlimmsten Fall dauert, druckt stderr vor der ersten Stufe: `breakpoint: up to N steps, at most T` |
| `load.breakpoint.p99_limit` | Eine Stufe bricht, wenn ihr p99 nachweislich über dieser Grenze liegt. Eine Dauer mit Einheit (`200ms`), über null; unter null — `invalid breakpoint: breakpoint.p99_limit -1s, want positive or left out`, Exit 1. Weggelassen (oder `0s`) — die Stufe bricht am Knick: ein p99 mehr als dreimal so hoch wie das beste p99 der gehaltenen Stufen |
| `load.breakpoint.errors_limit` | Ein Prozentwert wie `1%` oder `0.5%`, bis zu drei Stellen nach dem Punkt, höchstens `100%`. Eine Stufe der Suche bricht, wenn mehr als dieser Anteil der Aufrufe fehlschlug; genau so viel wird gehalten. Weggelassen — `1%` |
| `load.breakpoint.pass` | Die Grenze einer Bruchpunkt-Suche: `held_rps`, siehe [unten](#grenzen-pass). Weggelassen — keine Grenze |
| `export.prometheus.listen` | Das `host:port`, auf dem der Lauf `/metrics` ausliefert, solange die Last läuft, siehe [unten](#prometheus-metriken); Port `0` nimmt einen freien, die gewählte Adresse steht auf stderr. Kein Standard: Die Adresse kommt von diesem Schlüssel oder von `-metrics-listen`, und `export.prometheus` ohne beides ist ein Fehler. Ein Beispiel ist `127.0.0.1:9464`. **`:9464` öffnet den Port auf allen Interfaces ohne Passwort**, und der Body enthält Methodennamen und Ihre `labels`. Ein Schlüssel ohne Wert ist ein Fehler. Nicht zusammen mit `load.breakpoint` und `-dry-run`. |
| `export.prometheus.linger` | Wie lange der Endpunkt nach dem Ende des Laufs die Endwerte weiter ausliefert, damit der letzte Scrape sie sieht. Weggelassen — `15s`; `0` — nicht halten. **`15s` verzögert das Ende jedes Laufs, setzen Sie in CI `0`.** Ein Schlüssel ohne Wert ist ein Fehler. Nur zusammen mit `export.prometheus.listen` oder `-metrics-listen`. |

Die Konfiguration wird streng gelesen: Ein Tippfehler in einem Feldnamen ist ein Fehler mit der
Zeilennummer, ein falscher Wert ein Fehler mit Nummer und Methode des Aufrufs, kein Lauf mit leerer
Last. `rps` ist eine ganze Zahl: `10.5` wird abgelehnt, nicht still auf zehn gerundet. `warmup` muss
kürzer sein als jeder Aufruf, sonst bliebe von diesem Aufruf keine einzige gemessene Anfrage übrig.

**Timeout und die In-Flight-Grenze.** Hängt der Dienst, hält jede Methode `rps × timeout` Anfragen
in Flug, bis das Timeout greift, plus Reserve: eine Anfrage am Rand des Fensters und `rps × 100 ms`
dafür, dass der Generator einen Platz etwas nach der Deadline freigibt. Die Summe über die Methoden
darf `-max-in-flight` (standardmäßig 5000) nicht überschreiten. Das wird vor dem Start geprüft, und
der Fehler nennt beide Auswege: welches Timeout passen würde und welche Grenze nötig ist. So erreicht
ein hängender Dienst die Grenze nicht: Der Lauf erreicht sein Ende, und der Bericht sagt, wie viele
Aufrufe innerhalb des Timeouts keine Antwort bekamen und nach welchem gesendeten Aufruf das Ziel nicht
mehr antwortete. Ist die Grenze doch erschöpft, wurden Plätze mehr als 100 ms über ihre Deadline
gehalten — das ist der Generator (zu wenig CPU) oder der Sender, und der Bericht erklärt den Lauf für
ungültig. Daneben gibt der Bericht aus, wie viele Plätze in diesem Moment über ihre Deadline gehalten
wurden.

## Grenzen: pass

`pass` unter einem Aufruf sagt, bei welchen Werten der Lauf als bestanden gilt:

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      pass:
        p99: 200ms
        errors: 1%
```

Alle Schlüssel stehen in [`examples/pass.yaml`](../../examples/pass.yaml), die Grenze einer Suche in
[`examples/breakpoint.yaml`](../../examples/breakpoint.yaml).

| Schlüssel | Grenze |
|---|---|
| `p50`, `p90`, `p95`, `p99`, `p999` | Die Latenz ist höchstens die Grenze: eine Dauer mit Einheit (`200ms`), ganze Mikrosekunden, über null, unter dem `timeout` des Aufrufs und unter einer Stunde. Braucht `errors` daneben: Ein Ziel, das Aufrufe sofort ablehnt, bestünde sonst eine Latenzgrenze. `p999` braucht 1000 gemessene Aufrufe: `rps` × (`duration` − `warmup`) |
| `errors` | Der Anteil fehlgeschlagener Aufrufe ist höchstens die Grenze: ein Prozentwert mit `%` (`1%`, `0.5%`), bis zu drei Stellen nach dem Punkt, höchstens `100%`. Eine Zahl ohne `%` wird nicht erraten. `errors: 100%` schaltet die Fehlerprüfung ab, und dann sind die Latenzgrenzen nichts wert |
| `breakpoint.pass.held_rps` | Die Suche muss mindestens so viele Aufrufe pro Sekunde halten. Eine ganze Zahl, eine der Stufen des Plans der Suche. Ein `pass` unter einem Aufruf zusammen mit `load.breakpoint` wird abgelehnt |

Eine Konfiguration mit falschem `pass` ist ein Fehler vor dem Start (Exit-Code 1), kein Lauf ohne
die Prüfung. Auch ein leeres `pass: {}` ist ein Fehler.

In einem Szenario steht `pass` auch unter einem Schritt, und das des
Aufrufs selbst beurteilt den Kopf: die Regeln stehen im Abschnitt
[Szenario](#szenario-schritte-nach-dem-aufruf) (`pass` in einem Szenario).

**Jede Grenze bekommt ein Urteil**: `pass`, `fail` oder `unknown`. Der Bericht gibt einen Block
`Thresholds:` mit dem schlechtesten Urteil und eine Zeile je Grenze aus; das JSON hat das Feld
`thresholds`.

| Ergebnis | Exit-Code |
|---|---|
| Jede Grenze ist `pass` | `0` |
| Ein beendeter Lauf hat eine Grenze verfehlt (`fail`) | `4`, `outcome` bleibt `complete` |
| Kein `fail`, aber eine Grenze lässt sich nicht entscheiden (`unknown`) | `2`, `invalid_reasons` enthält `thresholds_undecided` |
| Der Lauf ist ungültig oder angehalten | `2` oder `3`, wie ohne Grenzen: Grenzen ändern daran nichts |

Eine Verfehlung geht vor einer unentschiedenen Grenze: Bei `fail` und `unknown` zusammen ist der
Code `4`.

Eine Grenze ist `unknown`, wenn man der Zahl nicht trauen kann oder sie fehlt; der Grund stammt aus
einer geschlossenen Liste: `incomplete` (der Lauf wurde angehalten), `invalid` (der Lauf ist
ungültig), `few_observations` (das Perzentil wurde nicht gemessen), `run_limit` (die Suche stieß an
die eigene Grenze des Laufs), `generator` (der Generator war zu spät), `stream` (Aufrufe warteten auf
einen freien Stream), `client_errors` (die eigenen Fehler des Clients entscheiden, nicht die des
Ziels), `nothing_sent` (kein einziger Aufruf wurde gesendet), `censored` (am Ende der Verteilung
stehen Aufrufe ohne Antwort innerhalb des Timeouts: Der Wert ist nur eine Untergrenze, nicht über
der Grenze).

- Die Latenz wird in Nanosekunden verglichen, und zwar am kleinsten Wert des Histogramm-Buckets, in
  den das Perzentil fällt: Bericht und JSON (`value.ns`) tragen die Obergrenze des Buckets, höchstens
  0,1 % darüber. Eine Grenze wird nur verletzt, wenn dieser kleinste Wert darüber liegt; Aufrufe
  genau an der Grenze bestehen also, obwohl der gedruckte Wert etwas darüber liegen kann
  (100,008 ms gegen `p99: 100ms`: `pass`). Ein Skript, das `value.ns` selbst mit der Grenze
  vergleicht, kann an dieser Kante vom Urteil abweichen. `value.us` (auf Mikrosekunden abgeschnitten)
  kann neben einem `fail` gleich `limit_us` sein. Eine Untergrenze über der Grenze ist ein `fail`:
  Der wahre Wert ist noch größer. Beide Grenzen werden vom Test
  `TestPercentileOnEveryBucketEdgeIsWithinATenthOfAPercent` in `pkg/metrics` innerhalb von 0,1 %
  gehalten: Bucket-Kanten bis zu einer Stunde, schlechtester Fehler 0,0977 % — [Messungen](../measurements.md).
- Der Anteil zählt jeden fehlgeschlagenen Aufruf und jeden Aufruf, der mangels Verbindung nicht
  gesendet wurde, an allen gezählten. Für ein `fail` zählen nur die Fehler, die das Ziel
  entschieden hat: Vom Client abgelehnte Anfragen, Client-Fehler und fehlerhafte Antworten sagen
  nichts über das Ziel.
- Die Zeile einer Grenze widerspricht nie ihrem Urteil: Läge der auf drei signifikante Stellen
  gerundete Wert auf der falschen Seite der ausgegebenen Grenze, wird der genaue Wert ausgegeben.
  Neben einem FAIL ist es der erste der drei, der über der Grenze liegt: drei signifikante Stellen,
  der Wert in ganzen Mikrosekunden (zum nächsten; eine Untergrenze nach unten), der Wert auf die
  Nanosekunde (`100.4us` bei einer Grenze von `100us`). Der Anteil neben einem FAIL wird zum
  nächsten gerundet, nicht nach oben: Genommen wird die erste von 1, 2, 3 Stellen nach dem Punkt, bei
  der die Zahl über der Grenze liegt (`1.004%` bei einer Grenze von `1%`); reichen auch drei nicht,
  wird `> ` und die Grenze, wie sie geschrieben steht, ausgegeben (`> 1%`).

## Zugang zum Dienst

```yaml
app:
  target:
    ip: 10.0.3.17
    port: 443
  ca: certs/ca.pem            # Pfade sind relativ zur Konfigurationsdatei
  cert: certs/client.pem
  key: certs/client.key
  server_name: payments.internal
  metadata:
    authorization: Bearer ${PAYMENTS_TOKEN}
    x-api-key: ${PAYMENTS_KEY}
```

**Geheimnisse.** `${NAME}` wird aus einer Umgebungsvariable gefüllt, auch innerhalb eines Werts:
`Bearer ${TOKEN}`. Eine nicht gesetzte oder leer gesetzte Variable ist ein Fehler vor dem Start, der
sie nennt. Sonst ginge `Bearer ` ohne Token raus, und der Lauf zeigte 100 % Fehler als Schuld des
Ziels. Um `${` wörtlich zu schreiben, verdoppeln Sie das Dollarzeichen: `$${`. Ein einzelnes `$`
bleibt, wie es ist. Die Ersetzung wirkt nur in `app.metadata`: In `data`, `target` und jedem anderen
Feld geht `${NAME}` so raus, wie es geschrieben ist. Es gibt kein Flag für Header, sodass der Token
nie in `ps` oder der Shell-Historie landet. Das Werkzeug gibt Header-Werte nirgends aus: nicht im
Bericht, nicht während des Laufs, nicht in Fehlern.

**Ein Token aus einer Datei.** `${file:PATH}` wird durch den Inhalt einer Datei ersetzt, auch
innerhalb eines Werts: `Bearer ${file:token.txt}`. PATH ist alles bis zur ersten `}`, so wie
geschrieben, ohne `${NAME}` und ohne `~`; ein relativer Pfad gilt ab dem Verzeichnis der
Konfigurationsdatei. Genau ein Zeilenumbruch am Ende der Datei wird abgeschnitten, Leerzeichen
bleiben. Eine leere Datei, ein Zeilenumbruch darin, ein Byte außerhalb von druckbarem ASCII, eine
Datei über 64 KiB, ein Verzeichnis und eine Datei, die sich nicht lesen lässt, sind Fehler; die
Meldung nennt den Header und die Datei, nie den Wert. `user-agent` kann nicht aus einer Datei kommen.
Die Rechte der Datei werden nicht geprüft. `-fake` liest keine Dateien, und ein Dry Run druckt
`${file:PATH}`, wo der Wert stand.

Mit `app.metadata_refresh` werden die Dateien während des Laufs in diesem Intervall erneut gelesen,
und ein neuer Wert geht mit den Aufrufen raus, die nach dem Lesen gemacht werden; ein Aufruf im Flug
und ein davor geöffneter Stream behalten den alten. Ein fehlgeschlagenes Lesen wird nicht angewandt:
der letzte gute Wert bleibt in Gebrauch, der Lauf geht weiter, und der Exit-Code ändert sich nicht.
stderr bekommt eine Zeile beim ersten fehlgeschlagenen Lesen; der Bericht zählt sie alle:
`metadata refresh: every 5m0s, 12 reads, 3 changed, 0 failed`, und bei Fehlschlägen
`…; the last good value stayed in use; last error: …`. Die Zähler laufen ab der Verbindung,
Reflection eingeschlossen. Ein Token, das veraltet ist, zeigt sich als `Unauthenticated` vom Ziel:
setzen Sie für einen langen Lauf `load.stop_on_errors`. Schreiben Sie das Token atomar (rename), wie
Kubernetes und gcloud: eine Datei, die an Ort und Stelle überschrieben wird, kann halb geschrieben
gelesen werden, ein halbes Token ist noch druckbares ASCII, und das Ziel antwortet `Unauthenticated`,
was der Bericht zeigt.

**Header.** Namen werden kleingeschrieben, wie HTTP/2 sie ohnehin trägt. Ein Konfigurationsfehler
vor dem Start: ein Schlüssel, der mit `grpc-` beginnt (von gRPC reserviert), Pseudo-Header wie
`:path`, `content-type` und `te` (die schreibt der Transport
selbst), `connection`, `keep-alive`, `proxy-connection`, `transfer-encoding`, `upgrade` (in HTTP/2
gibt es sie nicht), ein Wert außerhalb von druckbarem ASCII. `user-agent` ist erlaubt: Das Ziel sieht
einen Header, Ihren Wert und danach ` grpc-go/<Version>`. Dieselben Header und dasselbe Zertifikat gehen in die Methodenprüfung
vor dem Start. Hat das Ziel sie bei gesetzten Headern mit `Unauthenticated` beantwortet, startet der
Lauf nicht: „target rejected credentials". `PermissionDenied` hält den Lauf nicht an: Der Token wurde
angenommen und kann für Aufrufe gelten, ohne in die Reflection zu lassen; die Methoden werden als
ungeprüft markiert. `Unauthenticated` ohne Header hält ihn auch nicht an, und ein Hinweis sagt:
„target requires credentials; app.metadata is not set".

**Binäre Header** (nicht veröffentlicht). Ein Schlüssel, der auf `-bin` endet (Groß- und Kleinschreibung
egal), nimmt seinen Wert als Base64: Standardalphabet mit Padding, ohne Leerzeichen und Zeilenumbrüche; das
Ziel empfängt die dekodierten Bytes. Eine leere Zeichenkette ist ein Header mit null Bytes.

```yaml
app:
  metadata:
    X-Trace-Bin: "AP+A"
    x-context-bin: "${TRACE_CONTEXT}"
```

Zuerst wird der ganze Wert zusammengesetzt (Text, `${NAME}`, `${file:PATH}`) und dann einmal dekodiert.
Alles andere, etwa `AQ` ohne Padding, `_w==` oder ein Leerzeichen, ist vor dem Verbindungsaufbau ein
Konfigurationsfehler, der den Schlüssel nennt; bei `metadata_refresh` ist es ein fehlgeschlagenes Lesen, und
die letzten guten Header bleiben in Gebrauch. Die Regeln für Dateien gelten weiter: Eine leere Datei ist ein
Fehler. Bei `-dry-run` zeigt die Metadatenzeile `x-trace-bin: <binary>`, und in einer Antwort oder Meldung, die
den Wert zurückspiegelt (dekodiert oder in Base64), steht an seiner Stelle `<binary>` oder `${NAME}`.

**Zertifikate.** `ca` ersetzt die System-Wurzeln, statt sie zu ergänzen. Die Prüfung des
Ziel-Zertifikats lässt sich durch nichts abschalten. `server_name` ändert nur den Namen, gegen den
das Zertifikat geprüft wird und der in SNI geht; `:authority` bleibt die Adresse aus `target`. Ein
passwortgeschützter Schlüssel wird nicht unterstützt: Entschlüsseln Sie ihn vorher.

**Virtueller Host.** `authority` setzt das `:authority` jedes Aufrufs, auch der Reflection, auf jeder
Verbindung. Der Name wird nie aufgelöst und nie angewählt: die Verbindung geht weiter an `target`. Mit TLS ist
`server_name` Pflicht, und das Zertifikat wird nur dagegen geprüft. Ein Ingress hört auf `127.0.0.1:50051` und
routet `orders.example.test` (nicht veröffentlicht):

```yaml
app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  authority: orders.example.test
```

**Verbindungen.** Standardmäßig hält der Generator eine Verbindung zu einer Adresse. Liefert DNS
mehrere Adressen oder steht das Ziel hinter einem L4-Balancer, wird nur ein Backend belastet, und der
Bericht zeigt das nicht. `app.connections: N` öffnet N Verbindungen. Ein Name,
den DNS zu M Adressen auflöst, wird einmal vor dem Start aufgelöst, und Verbindung i geht an Adresse
i mod M: drei Verbindungen auf zwei Adressen sind zwei und eine. Eine Adresse, die das Ziel nicht
bedient (`localhost` zu `::1`, während der Server nur auf `127.0.0.1` lauscht), stoppt den Start und
steht im Fehler: nehmen Sie ihre IP. Der Block im Bericht zeigt je Verbindung Adresse, Aufrufe,
Fehleranteil und p99, damit ein totes oder langsames Backend hinter einem Namen nicht im Mittel
untergeht. Aufrufe werden nicht wiederholt.
Die Service Config des Dienstes wird ignoriert: Wiederholungen und Balancing-Strategie daraus werden
nicht angewandt. Ein produktiver Client, der sie anwendet, sieht andere Kategorien und ein anderes
p99.

**Leerlauf einer Verbindung.** `app.idle_timeout` ist, wie lange eine
Verbindung keinen einzigen Aufruf auf sich haben darf, bevor der Client sie schließt; der nächste
Aufruf öffnet die Verbindung erneut und wartet auf sie. Weggelassen — 30 Minuten, der Standard von
grpc-go. Der Schlüssel ist eine Dauer (`50s`, `1m30s`), mindestens `1s`: `0s` und eine negative sind
Fehler (ein Aus gibt es nicht, lassen Sie den Schlüssel weg), und eine nackte Zahl ist auch ein
Fehler. Er kann nicht kürzer sein als `-connect-timeout` (standardmäßig 10s): der Leerlauf-Timer
würde die erste Verbindung kappen; das ist ein Fehler vor dem Start, auch in `-dry-run`. Mit `-fake`
wird der Schlüssel angenommen und tut nichts. Setzen Sie ihn unter das Leerlauf-Limit des Proxys
oder Balancers vor dem Ziel: ALB, nginx und envoy haben jeweils ein eigenes, prüfen Sie die
Einstellung. Sonst schließt der Proxy die Verbindung still, und der Client erfährt es erst beim
nächsten Aufruf. Bei `connections: N` hat jede Verbindung einen eigenen Timer, und die Aufrufe gehen
reihum, sodass eine Verbindung 1/N der Aufrufe bekommt und ihre Pausen N-mal länger sind. Bei
`connections: 1` und einem Namen aus DNS löst das Verlassen des Leerlaufs den Namen erneut auf und
kann auf einer anderen Adresse landen. Der Wert wird in der Zeile `settings:` gedruckt
(`idle_timeout 50s`) und liegt im JSON als `settings.idle_timeout_us`.

Der Bericht sagt in zwei Zeilen von `notes`, wie die Verbindungen geschlossen wurden:
`closed with no call on it:` für die ohne einen einzigen Aufruf darauf geschlossenen, aufgeteilt in
die von unserem `app.idle_timeout` geschlossenen und die von der Gegenseite oder dem Netz
geschlossenen, und `closed while calls were on it:` für die mit Aufrufen darauf geschlossenen. Ein
Teil mit einer Null wird nicht gedruckt, und wenn nichts geschlossen wurde, gibt es keine Zeile. Ist
der Schlüssel weggelassen, heißen unsere Schließungen `by the default idle timeout 30m0s`. Eine
Verbindung, die die Gegenseite geschlossen hat, bevor sie ein einziges Byte geschickt hat (eine
abgelehnte Verbindung, ein fehlgeschlagener Handshake), ist in keinem Zähler, und eine, der man das
Beenden aufgetragen hat (ein GOAWAY), während ein Aufruf auf ihr lief, zählt als mit Aufrufen darauf
geschlossen, in welcher Reihenfolge das Schließen und das Ende des Aufrufs auch kamen. Für die
Schließungen durch die Gegenseite nennt die Zeile die kürzeste Leerlaufzeit, nach der es geschah, und
rät zu einem Wert darunter: `set app.idle_timeout below 59s`. Der Rat wird nur gegeben, wenn ein Wert
darunter angenommen würde: die gerundete Leerlaufzeit ist über `1s` und über `-connect-timeout`, und
unser eigenes `app.idle_timeout` steht nicht schon darunter; sonst gibt es keinen Rat. Die Zahl wird
abgerundet, damit der Rat das Limit nie zu hoch ansetzt. Dieselben Zähler liegen im JSON:
`connections.closed_*` bei einem Lauf, das oberste `closes` bei einer Suche (eine Zählung für die
ganze Suche, keine in ihren `breakpoint.runs`).

**Keepalive** (nicht veröffentlicht). Ein Aufruf kann minutenlang keine Daten erhalten; Pings lassen den Client in dieser Stille eine tote Verbindung bemerken. Pings erzeugen zusätzlichen Verkehr, und die Gegenseite kann eine Verbindung schließen, die zu oft pingt.

```yaml
app:
  keepalive:
    time: 6m
    timeout: 20s
    permit_without_stream: false
    server_min_time: 5m
```

Ohne den Block ändert sich nichts. `time` ist im Block Pflicht; Dauern haben eine Einheit und sind positiv; `time` unter `10s` oder unter `server_min_time` ist ein Fehler vor dem Start, auch bei `-dry-run`, und die Meldung nennt das angewandte Minimum. `server_min_time` ist Ihre Angabe über die Richtlinie des Dienstes oder Proxys: Er wird nie gesendet und lässt sich nicht überprüfen. Der Standard `5m` ist der Standard eines grpc-go-Servers.

Standardmäßig wird eine Verbindung ohne Aufruf nicht angepingt. Bevor Sie `permit_without_stream: true` setzen, stellen Sie sicher, dass die Gegenseite Pings ohne Aufrufe erlaubt: Ein grpc-go-Server tut das standardmäßig nicht. `app.idle_timeout` gilt weiterhin und kann eine Verbindung vor dem ersten Ping schließen. `app.keepalive` gilt für jede Verbindung, die Last trägt; Reflection-Anfragen über eine solche Verbindung teilen sie.

Antwortet die Gegenseite mit GOAWAY `ENHANCE_YOUR_CALM` und `too_many_pings`, sagt der Textbericht einmal, dass sie die Ping-Richtlinie abgelehnt hat (im JSON der Suche auch in `notes`), selbst wenn der Client neu verbunden hat. Nach einer solchen Ablehnung verdoppelt grpc-go das Ping-Intervall für die folgenden Verbindungen, der Lauf hält also nicht das geschriebene `time` ein. Erhöhen Sie `time`, schalten Sie `permit_without_stream` aus oder entfernen Sie den Block. Andere Schließungsgründe und ein Ping-Timeout erzeugen diese Zeile nicht.

**Fehler vor dem Start.** Alles, was sich vor dem Lauf wissen lässt, heißt Exit-Code 1 und kein
einziger Aufruf ans Ziel: eine Datei nicht gefunden oder kein PEM, ein Zertifikat, das nicht zu
seinem Schlüssel passt, das Zertifikat des Ziels abgelaufen oder ohne die Adresse (Hinweis:
`server_name`), das Ziel, das die Verbindung gleich nach dem Handshake schließt (es hat das
Client-Zertifikat nicht angenommen), TLS an, während das Ziel keines hat, oder umgekehrt.

## Anfrage-Body

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
        currency: USD                         # Enum — per Name
        filter:
          since: "2026-01-01T00:00:00Z"       # google.protobuf.Timestamp
```

`data` ist einfaches YAML in der Form der Nachricht. Das Werkzeug holt das Schema über Server
Reflection vom Dienst; kein `.proto` nötig. Der Body wird einmal vor dem Start gebaut, und jeder
Fehler darin — ein unbekanntes Feld, ein falscher Typ, eine Methode, die es nicht gibt — zeigt sich
sofort, mit Methoden- und Feldnamen, vor der ersten Anfrage. Kein `data` — es geht eine leere
Nachricht raus, und eine solche Methode braucht keine Reflection.

**Ein Body je Methode.** Jeder Aufruf einer Methode geht mit demselben `data` raus. Bei einem
Schreibvorgang mit Idempotenzschlüssel heißt das: Der erste Aufruf legt den Datensatz an, und jeder
spätere nimmt den Weg der Wiederholung: Das Ziel gibt die bereits gespeicherte Antwort zurück.
Gemessen wird dieser Weg, nicht das Anlegen des Datensatzes. Ein neuer Schlüssel in jeder Anfrage
ist `templates: true` mit `{{uuid}}` (siehe [unten](#eine-anfrage-die-sich-ändert-templates)); jedes
Mal ein anderer Satz Felder ist ein [dataset](#bei-jedem-aufruf-eine-andere-anfrage-dataset).

Die Regeln für Werte sind die Standard-JSON-Regeln für Protobuf (`protojson`):

- ein Feldname wie im `.proto` (`wallet_id`) oder in seiner JSON-Form (`walletId`);
- ein Enum per Name; `Timestamp`, `Duration` als String in ihrem Format;
- `int64` und `uint64` kommen exakt an, auch über 2^53 (Snowflake-IDs, Beträge in kleinen
  Einheiten): Die Zahl geht nie durch eine Gleitkommazahl;
- eine Zahl mit führender Null (`0123`, `007`) ist ein Konfigurationsfehler: YAML würde sie oktal
  lesen. Brauchen Sie die Null — schreiben Sie einen String, `"0123"`;
- **`bytes` als Base64-String.** `signature: abcd` sind nicht die vier Bytes `abcd`, sondern drei
  andere Bytes: `abcd` ist selbst gültiges Base64, und es gibt keinen Fehler. Die vier Bytes `abcd`
  schreibt man als `signature: YWJjZA==`.

**Methodenprüfung.** Jede Methode der Konfiguration wird vor dem Start gegen den Dienst geprüft: Ein
Tippfehler im Namen oder eine Methode, die der Dienst nicht hat, ist ein Fehler vor der ersten
Anfrage, kein Lauf, in dem jeder Aufruf mit `Unimplemented` scheitert. Ist Reflection beim Dienst
aus, startet eine Methode mit `data` nicht — der Fehler sagt das deutlich. Eine Methode ohne `data`
funktioniert auch ohne Reflection: Es gibt nichts, womit man sie prüfen könnte, und eine Warnung
sagt das — vor dem Lauf auf stderr und noch einmal als Zeile im Bericht. Die Warnung sagt, warum die
Prüfung nicht möglich war: Reflection ist aus, sie hat abgelehnt oder gar nicht geantwortet.

## Eine Anfrage, die sich ändert: Templates

```yaml
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # ein int64-Feld: die Nummer der Anfrage
        idempotency_key: "key-{{uuid}}"    # ein String: in jeder Anfrage eine neue uuid
        comment: "load-{{seq}}"
```

`templates: true` schaltet in `data` zwei Platzhalter ein: `{{uuid}}` ist eine zufällige uuid der
Version 4, Kleinbuchstaben, 36 Zeichen; `{{seq}}` ist die Nummer der Anfrage dieses Aufrufs, ab 1.
Jedes andere `{{...}}` (`{{nope}}`, `{{ uuid }}` mit Leerzeichen) ist ein Konfigurationsfehler mit
dem Pfad des Feldes. Ohne `templates: true` gehen die Klammern als Text raus. `templates: true`
ganz ohne Platzhalter ist ebenfalls ein Fehler. Der Body wird für jede Anfrage gebaut, nach ihrem
Zeitpunkt im Plan; die Bauzeit zählt als Startverzug.

Weitere Platzhalter, genau so geschrieben (ohne Leerzeichen; ein falsch geschriebener, etwa `{{int:5:1}}`, ist ein Konfigurationsfehler):

| Platzhalter | Was die Anfrage bekommt | Wo |
|---|---|---|
| `{{seq+1000000}}` | `seq` plus der Versatz (1 bis 2^62): Generatoren mit verschiedenen Versätzen wiederholen keine Nummer | wie `{{seq}}` |
| `{{int:1:100}}` | eine zufällige ganze Zahl von 1 bis 100, beide Enden eingeschlossen; eine Zahl von -2^63 bis 2^63-1 | ein String oder ein Zahlenfeld, in das der ganze Bereich passt |
| `{{str:16}}` | 16 zufällige Zeichen `a-z`, `A-Z`, `0-9`; die Länge ist 1 bis 1024 | ein String |
| `{{now}}` | die Zeit der Anfrage in UTC, `2026-01-31T12:00:00Z` | ein String |
| `{{now:unix}}`, `{{now:unixms}}` | die Zeit in ganzen Sekunden oder Millisekunden seit 1970 | ein String oder ein 64-Bit-Zahlenfeld |

Zufallswerte sind nicht geheim: Nehmen Sie sie nicht als Schlüssel oder Passwörter. In einem 32-Bit-Feld nimmt der Versatz
Platz weg: `{{seq+1000}}` in einem `int32` fasst höchstens 2147483647 − 1000 Anfragen, und ein Versatz so groß wie das Feld ist ein Fehler.

- **Den Platzhalter in Anführungszeichen schreiben.** `'{{seq}}'` ist ein String; ohne
  Anführungszeichen liest YAML `{{` als Beginn einer Map, und das ist ein YAML-Parsefehler.
- **Ein String** nimmt Platzhalter an beliebiger Stelle des Textes und in jeder Tiefe (verschachtelte
  Nachricht, `repeated`, Wert einer `map`). Zwei `{{uuid}}` in einem Body sind zwei verschiedene
  Werte; `{{seq}}` ist in einer Anfrage überall dasselbe. Ein nur aus `"{{seq}}"` bestehender Wert in
  einem String-Feld ist Text.
- **Eine Zahl** nimmt nur ein ganzes `"{{seq}}"`, `"{{seq+N}}"` oder `"{{int:MIN:MAX}}"` in Anführungszeichen (und `"{{now:unix}}"` in einem 64-Bit-Feld); `int64` kommt exakt an.
  `{{uuid}}`, `{{str:N}}` und Text um einen Platzhalter in einer Zahl sind ein Fehler.
- **Alles andere ist ein Fehler** mit Methode und Pfad `data.<Feld>`: `bool`, Enum, `bytes`,
  `float`/`double`, ein Nachrichtenfeld, die Well-known-Typen (`google.protobuf.*`), ein `map`-Schlüssel.
- **`seq` beginnt in jedem Lauf bei 1** und in `-dry-run` (er sendet Anfrage Nummer 1). Er zählt die
  an den Sender übergebenen Anfragen, Anlauf und Aufwärmen eingeschlossen; in einer Suche läuft die
  Zählung durch alle Schritte. Für einen Schlüssel, der über Läufe hinweg eindeutig ist, nimm
  `{{uuid}}`, nicht `{{seq}}`.
- **Ein 32-Bit-Feld** (`int32`, `sint32`, `sfixed32` bis 2147483647; `uint32`, `fixed32` bis
  4294967295) läuft nie stumm über: Ein Plan, der mehr Anfragen vergibt, als das Feld fasst, wird vor
  der ersten Anfrage abgelehnt (Exit 1; die Meldung nennt Methode, Grenze und Zahl der Anfragen).
  Erreicht die Nummer die Grenze doch (ein Suchschritt), wird die Anfrage nicht gebaut und der Lauf
  endet sanft wie bei Ctrl-C (Exit 3, `stop_reason: seq_overflow`); der Bericht wird gedruckt.
  `{{seq}}` gehört in eine 64-Bit-Zahl oder einen String.
- **`-fake`** zählt die Nummern und baut keinen Body (leere Nachricht, kein Fehler); die Syntax der
  Platzhalter wird auch dort geprüft.

Unter der Methodenzeile schreibt der Bericht `data: templated, seq uuid (last seq 7, ramp and warm-up counted)`.
In JSON ist das `methods[].templates`, ein **Objekt** `{"placeholders": ["seq", "uuid"], "last_seq": 7}`
und keine Liste; `null` — der Aufruf hat keine Templates.

### Templates im Schritt

Ein Szenario-Schritt schaltet die Platzhalter mit seinem eigenen
`templates: true` ein; auch der Aufruf braucht `templates: true`, weil der Zähler am Aufruf hängt.

```yaml
    - method: orders.v1.OrderService/Create
      rps: 100
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"
      scenario: create-and-pay
      steps:
        - method: orders.v1.OrderService/Pay
          templates: true
          data:
            order_id: "{{seq}}"
            payment_key: "{{uuid}}"
```

- **Ein `{{seq}}` für die ganze Iteration.** Der Aufruf und jeder Schritt einer Iteration tragen
  dieselbe Zahl: „Bestellung 5 angelegt, Bestellung 5 bezahlt“. Der Zähler rückt einmal pro gesendeter
  Iteration vor, nicht pro Schritt. `{{uuid}}` ist bei jedem Bau des Body neu, zwei Schritte teilen
  sich also keinen.
- **Dieselben Regeln wie beim Aufruf:** ein unbekanntes `{{…}}` oder Klammern in einem Schlüssel sind
  ein Fehler mit dem Pfad `load.calls[i].steps[k].data…`; ein Feld, in das ein Platzhalter nicht passt,
  ist ein Fehler vor dem Start mit der Methode des Schritts und seiner Stelle; `templates: true` an
  einem Schritt ohne eigenen Platzhalter ist ein Fehler.
- **Ein Aufruf kann um seiner Schritte willen ein Template-Aufruf sein:** `templates: true` am Aufruf
  zählt die Platzhalter seiner Schritte, ein Aufruf ohne eigene ist dann zulässig.
- **Klammern in einem Schritt ohne den Schlüssel `templates`** an einem Aufruf mit `templates: true`
  sind ein Fehler: höchstwahrscheinlich waren sie als Template gedacht. `templates: false` sendet sie
  als Text. Bei einem Aufruf ohne `templates: true` sind Klammern in einem Schritt Text.
- **Ein 32-Bit-Feld in einem Schritt** bleibt genauso in seiner Grenze. Die Grenze des Aufrufs ist
  die engste über sein `data` und seine Schritte; die Ablehnung vor dem Start und die Zeile über einen
  von der Grenze gestoppten Lauf nennen den Schritt mit dem engsten Feld (`steps[k]`). Im JSON ist
  `seq_overflow.method` weiterhin die Methode des Aufrufs.
- **Der Body des Schritts wird im Worker gebaut**, nachdem der vorige Schritt zu Ende ist; die Bauzeit
  geht in den Startverzug des Schritts. `-dry-run` sendet eine Iteration eines Szenarios: den Aufruf,
  dann seine Schritte der Reihe nach (siehe „Prüfen vor der Last").

### Inhalt unärer Antworten prüfen (noch nicht veröffentlicht)

Auch eine gRPC-Antwort mit `OK` kann fachlich falsch sein. Mit `expect` geben Sie im Aufruf oder Szenarioschritt Pfade zu Protobuf-Feldern an. Ein Skalar prüft auf typgleiche Werte; Zeichenketten werden nicht in Zahlen umgewandelt. Für Enums sind der exakte Name oder eine deklarierte Zahl zulässig. `not_empty: true` prüft Zeichenketten, Bytes, Listen und Maps auf Inhalt. `regex` sucht in einer Zeichenkette nach einem Go-Regulärausdruck ohne Unicode-Normalisierung; für die ganze Zeichenkette `^` und `$` verwenden.

Fehlt ein optionales Feld oder eine übergeordnete Nachricht, schlägt die Prüfung fehl. Für proto3-Skalare ohne Präsenzinformation gilt der Standardwert. Bei Transportfehlern oder Antworten über `app.max_response_size` wird nichts geprüft. Bei einem Schritt mit `extract` muss zuerst die Extraktion gelingen. Eine fehlgeschlagene Prüfung beendet die Iteration; der nächste Schritt entfällt. Die Prüfung zählt nicht zur RPC-Latenz.

Starten Sie `make stand` in einem zweiten Terminal. Das [Beispiel](../../examples/expect.yaml) erwartet einen Kontostand von 1000. Setzen Sie den erwarteten Betrag auf 999: Unter der Zeile für ungültige Antworten steht dann `expect amount equal`. Auch mehrere Regelverstöße derselben Antwort zählen als eine ungültige Antwort.

```sh
leettest -c examples/expect.yaml
```

So prüfen Sie die Feldpfade vor dem Start des Testservers offline mit dem mitgelieferten Deskriptor:

```sh
leettest check -c examples/expect.yaml
```

### Extract: ein Wert aus einer früheren Antwort

Ein Schritt kann senden, was eine frühere Antwort seiner eigenen Iteration
enthielt: „ein Wallet anlegen, dann davon überweisen“. Ein Aufruf oder Schritt benennt Felder seiner
Antwort mit dem Schlüssel `extract`, und der nächste Schritt schreibt sie in `data` als
`{{extract.<name>}}`.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      templates: true
      data:
        wallet_id: "wallet-{{seq}}"
      extract:
        wallet: wallet_id
        funds: amount
      scenario: pay
      steps:
        - method: wallet.v1.WalletService/Transfer
          templates: true
          data:
            from: "{{extract.wallet}}"
            amount: "{{extract.funds}}"
```

Ein lauffähiges Beispiel am Referenz-Stand ist
[`examples/ru/scenario-extract.yaml`](../../examples/ru/scenario-extract.yaml) (die Kommentare sind
russisch; die englische Fassung ist [`examples/scenario-extract.yaml`](../../examples/scenario-extract.yaml)).

- **Der Pfad** — Feldnamen, durch Punkte getrennt, entlang der Antwort der Methode (`balance.amount` —
  ein Feld einer Nachricht), jeder Name zuerst nach dem JSON-Namen, dann nach dem proto-Namen, so wie
  die Schlüssel von `data` gesucht werden. Er wird vor der Last gegen das Schema der Methode geprüft,
  ein Tippfehler ist also ein Konfigurationsfehler mit dem Pfad und keine schlechte Antwort mitten in
  der Last. Braucht Reflection oder `app.proto` / `app.protoset`.
- **Wohin der Pfad führen darf:** ein String, bool, jede Ganzzahl, `float`, `double` oder enum. Nicht
  erlaubt: ein wiederholtes Feld, map, eine Nachricht (nennen Sie eines ihrer Felder) und `bytes`,
  ebenso ein Pfad durch ein wiederholtes Feld oder eine map. Durch eine Nachricht darf der Pfad gehen.
- **Der Wert ist Text:** ein String unverändert, eine Ganzzahl dezimal, bool als `true`/`false`, enum
  nach dem Namen des Werts (eine Zahl, die es im Schema nicht gibt, dezimal), `float` und `double` mit
  der kleinsten Stellenzahl, die sich wieder zur selben Zahl lesen lässt.
- **Wohin er eingesetzt wird.** Ein String-Feld nimmt `{{extract.<name>}}` zwischen anderem Text und
  Platzhaltern. Ein Zahlenfeld nimmt nur das ganze `"{{extract.<name>}}"`, und nur aus einer
  Ganzzahl, die immer hineinpasst: dasselbe Vorzeichen und nicht breiter (`uint32` passt in `int64`;
  `int64` in `int32`, `uint64` in `int64`, vorzeichenbehaftet in vorzeichenlos und jedes float nicht).
  So wird ein Wert nie abgeschnitten oder umgebrochen, und eine Kombination, bei der das möglich ist,
  wird vor der Last abgelehnt. Ein Feld bool, enum, float oder bytes nimmt wie bisher keinen
  Platzhalter.
- **Der Schritt braucht `templates: true`** (und der Aufruf auch), wie für `{{seq}}`;
  `{{extract.<name>}}` in einem Schritt ohne ihn ist Text, und ein Name, den niemand liest, ist ein
  Fehler, was genau diesen Fehler abfängt. Ein Schritt liest nur Namen, die ein früherer Schritt (oder
  der Aufruf) extrahiert hat: der eigene Name, ein späterer und ein unbekannter sind ein Fehler.
- **Die Werte leben in einer Iteration.** Zwischen Iterationen werden sie nicht geteilt, und die
  Antwort nutzt die Iteration, die sie bekam. Bei einem Aufruf ohne `steps` gibt es niemanden, der sein
  extract liest.
- **Eine Antwort ohne den Wert.** Fehlt das Feld des Pfads in der Antwort oder lässt sich die Antwort
  nicht parsen, ist der Schritt `bad response`: Die Antwort kam, aber der Client kann sie nicht
  verwenden. Die Iteration endet damit: Der Schritt „scheiterte hier“ im Szenarioblock, die folgenden
  Schritte sind nicht erreicht. Der Code bleibt das `OK`, das das Ziel geschickt hat (in der Zeile der
  Codes — „sent by the target“, im JSON — `from_target: true`), der Fehlertext ist
  `extract <name>: <path> not in the response`. Es gilt die proto3-Regel: Ein Feld, das null hält,
  geht nicht über die Leitung und gilt als fehlend, außer einem gesetzten Feld `proto3 optional`
  (dann ist `0` ein Wert). Kommt ein Feld zweimal an, gilt das letzte. Hat jeder Aufruf einer Methode
  so geantwortet, ist der Lauf ungültig, und der Bericht sagt, dass extract nichts gefunden hat.
- **Kosten.** Ein Schritt mit extract hält seine Antwort und parst sie im Worker; ein Aufruf ohne
  `extract` zahlt nichts. Das Parsen und der Bau des nächsten Body gehen in den Startverzug dieses
  Schritts, wie bei jedem Template.
- `methods[].templates.placeholders` bleibt `seq` und `uuid`: Die Namen von extract werden nicht
  aufgezählt, und ein Aufruf, der nur ihretwegen ein Template-Aufruf ist, zeigt eine leere Liste.

### Dataset im Schritt

Ein Schritt nimmt seinen Body aus einer Datei, wie der Aufruf.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 1m
      scenario: pay-and-check
      steps:
        - method: wallet.v1.WalletService/Transfer
          dataset: transfers.jsonl
          dataset_order: random
          dataset_seed: 42
```

- **Dieselben Dateiregeln wie beim Aufruf:** standardmäßig ein JSON je Zeile, ein relativer Pfad gilt ab dem
  Verzeichnis der Konfigurationsdatei, jede Zeile wird vor der Last gegen die eigene Methode des
  Schritts geprüft; ein Fehler nennt `load.calls[i].steps[k].dataset: transfers.jsonl:3` und gibt die
  Zeile nicht aus.
- **Der Schritt hat seine eigene Position in der Datei**, getrennt von der des Aufrufs. Sie rückt
  einmal pro gesendeter Iteration vor, nicht pro erreichtem Schritt: Iteration 5 nimmt den fünften
  Datensatz, auch wenn Iteration 4 vor dem Schritt scheiterte.
- **Zusammen mit `data` des Schritts oder `templates: true` an ihm nicht erlaubt.** Die Datensätze
  der Datei werden nicht ersetzt: Bei einem Aufruf mit `templates: true` ist ein Datensatz mit `{{`
  ein Fehler mit der Zeilennummer; schreiben Sie `templates: false` am Schritt, damit die Klammern
  als Text rausgehen.
- **`dataset_reuse: false` im Schritt wird noch nicht unterstützt**, ebenso wenig wie `rps` und
  `duration`.
- **Im Bericht** enthält die Methodenzeile des Schritts dataset und `methods[].dataset`. Im JSON zählt `used` verschiedene zugeordnete Datensätze, `used_max` die meisten Zuordnungen eines Datensatzes. Das ist nicht die Zahl erreichter Schritte.

Weighted und Zipf in einem Schritt (nicht veröffentlicht) folgen den Regeln für Aufrufe unten: Jede ausgegebene Iteration zieht einen Datensatz mit Zurücklegen, auch wenn sie den Schritt nicht erreicht. Jeder Schritt hat seinen eigenen Seed und seine eigene Ziehfolge. Für diese Ordnungen zählt die Textausgabe Iterationen mit zugeordnetem Datensatz; im JSON zählt `used` verschiedene zugeordnete Datensätze, `used_max` die größte Zahl von Zuordnungen zu einem Datensatz. Beides zählt nicht die gesendeten Anfragen des Schritts.

## Bei jedem Aufruf eine andere Anfrage: dataset

Das CSV-Format wird am Aufruf oder Schritt angegeben, zu dem die Datei gehört:

```yaml
      dataset: wallets.csv
      dataset_format: csv
```

```csv
wallet_id,currency
w-1,USD
w-2,EUR
```

Der erste CSV-Datensatz enthält die Namen der obersten Protobuf-Felder (Proto- oder JSON-Schreibweise). Ein Spaltenname muss eindeutig ein Feld bezeichnen. Jeder weitere Datensatz ergibt eine Anfrage. Felder mit Komma, Anführungszeichen oder Zeilenumbruch in Anführungszeichen setzen; innere Anführungszeichen verdoppeln. Das Schema bestimmt den Typ: `001` bleibt in einem Zeichenkettenfeld Text, ganze Dezimalzahlen werden nicht gerundet, boolesche Werte sind `true` oder `false`, Enums werden per Namen und Bytes als Base64 angegeben. Für verschachtelte Felder, Listen, Maps und Anfragetypen mit spezieller Protobuf-JSON-Darstellung (z. B. Wrapper, Timestamp oder Any) JSONL verwenden. Ein Fehler nennt die physische Anfangszeile des Datensatzes oder der Kopfzeile. Die Dateiendung ändert den Standard JSONL nicht.

```yaml
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
```

`dataset` ist eine Datei mit Anfrage-Bodies, standardmäßig ein JSON je Zeile, in derselben Form wie bei `data`. Ein
relativer Pfad gilt ab dem Verzeichnis der Konfigurationsdatei. Die erste Anfrage geht mit der ersten
Zeile raus, die zweite mit der zweiten, nach der letzten Zeile fängt es von vorn an. Leere Zeilen
werden übersprungen. Die Datei wird gelesen, und jede Zeile wird vor dem Start gegen die Nachricht
der Methode geprüft — nach den Regeln von `data` und über Reflection; ein Fehler nennt die Zeile,
`wallets.jsonl:3`, und gibt nie aus, was in ihr steht. Eine Datei ohne Anfragen ist ein Fehler.

Unter der Methodenzeile sagt der Bericht, wie viel der Datei benutzt wurde:
`data: 3 of 3 requests from wallets.jsonl, each used up to 5 times`. Das ist, wie oft eine Anfrage
dem Sender übergeben wurde, nicht, was das Ziel gesehen hat: Eine Anfrage, die zweimal in der Datei
steht, geht zweimal raus, und ein Aufruf, der das Ziel nie erreicht hat, wird auch gezählt. In einer
Suche nach dem Bruchpunkt macht jeder Schritt dort weiter, wo der vorige endete, und die Zeile zählt
die ganze Suche.

`dataset_order: random` gibt die Anfragen in zufälliger Reihenfolge aus: Jeder Durchgang durch die
Datei ist eine neue Permutation, in der jede Anfrage einmal rausgeht, deshalb bleiben die Zahlen
oben dieselben. Die Zeile endet dann auf `, random order, seed 42`. Um den Lauf zu wiederholen,
tragen Sie diese Zahl in `dataset_seed` ein (eine ganze Zahl von 0 bis 9007199254740991): Derselbe
Seed, dieselbe Datei und dieselbe Anzahl Anfragen ergeben dieselbe Reihenfolge. Weggelassen — der
Seed wird beim Start gewählt, je Aufruf ein eigener.

`dataset_reuse: false` sendet jeden Datensatz höchstens einmal, je Aufruf und im ganzen Prozess:
Warm-up, jeder Schritt der Suche und jede Verbindung nehmen die Datensätze aus einem Zähler (zwei
Aufrufe mit derselben Datei — zwei Zähler). Die Zeile lautet dann:
`data: 3 of 3 requests from wallets.jsonl, each at most once`. Ein Lauf, den die Datei nicht abdeckt, wird vor dem Senden
abgelehnt, mit beiden Zahlen. Eine Suche, die einen Datensatz braucht, während die Datei keinen mehr
hat, hält an wie bei Ctrl+C (Exit-Code 3): Der laufende Lauf wird nicht beurteilt, der Bericht nennt
die Datei und die Rate. Nur ein Prozess: Die Datensätze werden nicht zwischen Maschinen geteilt, und
ein Anhalten lässt Datensätze ungesendet.

### Ein Datensatz nach Gewicht (nicht veröffentlicht)

`dataset_order: weighted` und `dataset_order: zipf` ziehen für jede Anfrage einen Datensatz, statt die Datei
durchzugehen: Einer kann vielfach rausgehen, ein anderer nie. Beide brauchen ein weggelassenes oder auf `true`
gelassenes `dataset_reuse`: Bei `false` geht jeder Datensatz höchstens einmal raus, was dem Ziehen widerspricht.
Für einen Szenario-Schritt wird der Datensatz pro Iteration statt pro gesendeter Anfrage gezogen.

`dataset_weights` ist die Gewichtsliste für `weighted`, eine ganze Zahl pro Datensatz, in der Reihenfolge der
Datei. Ein Datensatz geht so oft raus, wie sein Anteil an der Summe aller Gewichte sagt: `[3, 0, 1]` über drei
Datensätzen sendet den ersten in 3 von 4 Anfragen, den zweiten nie, den dritten in 1 von 4. Gleiche Gewichte
ergeben die gleichmäßige Reihenfolge mit Zurücklegen — anders als `random`, das pro Durchgang jeden Datensatz
genau einmal ausgibt.

`zipf` braucht keine Gewichte: Rang 1 ist die erste Zeile der Datei, und der Anteil sinkt mit dem Rang (der
Exponent steht auf 1). Über drei Datensätze sind die Anteile 6/11, 3/11 und 2/11. Die Datei wird nach nichts
anderem sortiert als nach ihren Zeilen.

Beide Reihenfolgen nutzen die Seed-Regeln von `random`: `dataset_seed` legt die Züge fest (eine ganze Zahl von
0 bis 9007199254740991), weggelassen — der Seed wird beim Start gewählt und ausgegeben. Dieselbe Version, Datei,
Reihenfolge, Gewichte und Seed ergeben an derselben Stelle der Folge denselben Datensatz, unabhängig von der
Anzahl der Verbindungen; ein Aufruf behält eine Folge über Warm-up und die Schritte der Suche, zwei Aufrufe je
ihre eigene. Die Zeile nennt die Anfragen, die
einen Datensatz gezogen haben (Warm-up mitgezählt), die Größe der Datei, den Modus und den Seed:
`Daten: 1200 Anfragen mit Zurücklegen gezogen aus wallets.jsonl (Einträge in der Datei: 4), Reihenfolge weighted, Seed 42`.
Sie sagt nicht, wie viel der Datei rausging und was das Ziel empfangen hat; in JSON werden `methods[].dataset.used`
und `used_max` Datensatz für Datensatz gezählt. In JSON ist `methods[].dataset.order` dann `weighted` oder `zipf` und `seed` der Seed der Züge.

Ein Gewicht, das keine ganze Zahl ist, eine Liste anderer Länge als die Datei, eine Liste nur aus Nullen, Gewichte
ohne `dataset_order: weighted` oder eine Reihenfolge ohne Gewichte halten den Lauf vor dem Start auf, mit dem Namen
des Aufrufs und dem Index des Gewichts — niemals dem Body eines Datensatzes.

## Lastprofil: Stufen (nicht veröffentlicht)

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      stages:
        - {duration: 2s, from: 10, to: 10}
        - {duration: 1s, from: 50, to: 50}
        - {duration: 2s, from: 50, to: 10}
        - {duration: 2s, from: 10, to: 10}
```

Gleiche `from` und `to` halten die Rate, ungleiche ändern sie linear. Eine Stufe mit anderer Startrate springt sofort dorthin. Das Beispiel plant 150 Anfragen in 7 s. Jeder Aufruf hat eigene Stufen; alle Aufrufe starten zusammen. Eine Stufe plant `duration × (from + to) / 2` Anfragen (Dauer in Sekunden), aufgerundet, und startet mit einem Takt. Kurze Stufen können daher mehr Anfragen planen, als die angegebenen Raten vermuten lassen. Lesen Sie `planned`.

Abgelehnt mit Exit 1 vor der ersten Sendung: leere Liste, fehlende oder unbekannte Schlüssel, `from` und `to` beide 0, negative oder gebrochene Rate, nichtpositive Dauer, mehr als 100 Stufen im Lauf, `rps` oder `duration` neben `stages`, von null verschiedenes `load.ramp`, `load.breakpoint`, `app.mode: real`. `load.warmup` muss kürzer als die Gesamtdauer jedes Aufrufs sein: Es ist Teil der Stufen, keine zusätzliche Zeit. `pass` bewertet nur die gemessenen Aufrufe aller Stufen.

Ein Szenario kann Stufen am ersten Aufruf haben. Die Rate bedeutet **Durchläufe pro Sekunde**; Zuordnung zur Stufe und Aufwärmphase aller Schritte richtet sich nach dem geplanten Anfangstakt der Iteration. Ein vollständiges Beispiel offline prüfen, ohne etwas zu senden:

```sh
leettest check -c examples/scenario-stages.yaml
```

Der Bericht enthält eine Zeile je Stufe. `planned` ist der ganze Plan; mit Aufwärmphase zählt `measured_planned` nur Takte ab deren Ende (einschließlich genau an der Grenze). `sent`, `failed`, `samples` und p95 schließen die Aufwärmphase aus. Bei Aufwärmphase zeigt `measured_planned - sent`, sonst `planned - sent`, geplante, aber nicht gesendete Messtakte. Ein Aufruf gehört zum ursprünglichen geplanten Takt, selbst wenn er später gesendet oder beantwortet wird. `complete` heißt, das Intervall verging, `partial` Stopp darin, `pending` Stopp davor; das sagt nichts über Zustellung oder Zielkapazität. `sent/s` einer Methode ist ein Mittel der gemessenen Laufzeit, keine gehaltene Rate. `*` kennzeichnet p95 aus weniger als 20 Messungen, `-` keine, `>` eine Untergrenze. Abgelehnte Aufrufe und ungesendete erste Schritte liefern keine Latenzprobe; zensierte Beobachtungen behalten ihre Untergrenze.

Bei einem Szenario zählt `started` (`sent` in JSON) Iterationen, deren erster Schritt nicht als ungesendet markiert ist, `failed` die gestarteten ohne Erfolg oder Abbruch, und `iteration results` alle gemessenen Iterationsergebnisse einschließlich eines ungesendeten ersten Schritts. p95 bezieht sich auf den ganzen Durchlauf, nicht auf den Mittelwert von Schrittperzentilen. RPC-Zeilen bleiben getrennt.

JSON (nicht veröffentlicht): `methods[].profile` für einen einfachen Aufruf, `scenarios[].profile` für ganze Durchläufe, siehe „JSON-Felder“.

## Szenario: Schritte nach dem Aufruf

```yaml
load:
  calls:
    - method: pay.v1.Wallet/Check
      rps: 40
      duration: 1m
      scenario: pay
      steps:
        - method: pay.v1.Wallet/Transfer
          timeout: 500ms
          data: {from: wallet-1, to: wallet-2, amount: 100}
        - method: pay.v1.Wallet/History
```

Die Einheit des Zeitplans ist die Iteration, nicht der Aufruf: `rps` sind Iterationen pro Sekunde.
Eine Iteration sendet den Aufruf (Schritt 1), dann die Schritte der Reihe nach; ein Schritt beginnt,
wenn der vorige zu Ende ist. Scheitert ein Schritt, geht nicht raus oder wird abgebrochen, gibt es in
dieser Iteration keine weiteren Schritte. Die Nachricht eines Schritts ist sein `data`, in jeder
Iteration dasselbe, und ohne `data` die leere Nachricht seiner Methode: Ein Ziel, das Felder braucht,
antwortet mit `request_error`, und der Lauf wird nach der Regel zu `request_error` ungültig. Die
Methoden der Schritte werden vor der Last geprüft, wie die Methoden der Aufrufe, und das `data` eines
Schritts gegen seine eigene Methode: ein Tippfehler in der Methode oder im Feld eines Schritts ist ein
Konfigurationsfehler.

Die Erwartung für Anfragen im Flug rechnet mit der Summe der Timeouts der Schritte (`rps` × Σ der
Timeouts der Schritte); liegt sie über `-max-in-flight`, startet der Lauf nicht, und es gibt einen
einzigen Rat: `-max-in-flight <N>`.

**`pass` in einem Szenario** ist eine Grenze je Zeile, nicht je
Iteration. Das `pass` des Aufrufs beurteilt den Kopf, Schritt 1, und die Schritte erben es nicht;
`steps[].pass` beurteilt die Zeile seines Schritts. Die Schlüssel und Prüfungen sind die des Aufrufs
(siehe [Grenzen: pass](#grenzen-pass)), mit zwei Ersetzungen für einen Schritt: eine Latenzgrenze
liegt unter dem eigenen `timeout` des Schritts, und `p999` nimmt `rps` und `duration` des Aufrufs.
Die Grenzen werden in der Reihenfolge der Konfiguration geprüft: der Kopf, seine Schritte, der
nächste Aufruf; die `method` einer Grenze im Bericht und im JSON ist der Schlüssel der Zeile, die sie
beurteilt hat (siehe unten). Der `errors`-Anteil eines Schritts wird über die Aufrufe gezählt, die den
Schritt erreicht haben: Iterationen, die früher scheiterten, liegen im Szenarioblock, nicht im Anteil
des Schritts. Ein Schritt, den kein Aufruf erreicht hat, hat nichts zu beurteilen: `unknown`,
`nothing_sent`, Exit-Code `2`. Grenzen für den ganzen Durchlauf stehen unter `iteration_pass` neben `scenario`, nicht unter `steps`. Zulässig sind `p50`, `p99` und das obligatorische `errors`. Die Latenz wird aus der gemessenen Verteilung der Durchläufe gelesen (Tick bis Ende des letzten Schritts), nicht aus der Summe der Schrittperzentile. Grenzen sind positive ganze Mikrosekunden unter 1h. Jeder gemessene Durchlauf zählt einmal, auch bei einem Schrittfehler oder Verbindungsverlust; die Aufwärmphase zählt nicht. Clientfehler belegen keine Zielverletzung; Abbrüche oder nicht eindeutig zuordenbare Generator-/Streamverluste lassen die Grenzen unentschieden. Die Grenzen ganzer Durchläufe folgen auf die RPC-Zeilen. Bei einer Bruchpunktsuche sind sie nicht zulässig.

Die Suche nach dem Bruchpunkt kann ein Szenario nehmen (`load.breakpoint` mit dem Aufruf des
Szenarios, siehe [die Suche](../en/report.md#breaking-point-search)); dann werden
`breakpoint.p99_limit` und `pass` unter dem Aufruf oder seinen Schritten abgelehnt, die Grenze der
Suche ist `breakpoint.pass.held_rps`. Der Live-Bildschirm und die Prometheus-Metriken zeigen das
Szenario nicht, man sieht es nur im Bericht.

Eine Methode, die im Lauf mehr als einmal vorkommt (in mehreren Schritten oder in einem Schritt und
einem einfachen Aufruf), bekommt Zeilen mit dem Schlüssel `<Methode> (<Szenario>, Schritt <n>)`, `n`
ab 1, der Kopf ist Schritt 1. Ein einfacher Aufruf kann sich ebenfalls wiederholen: der erste bleibt
die nackte Methode, die folgenden erhalten den Schlüssel `<Methode> (call <k>)`, `k` gezählt ab 1
unter den einfachen Aufrufen der Methode. Das Vertauschen zweier einfacher Aufrufe ändert, welcher
von ihnen nackt ist: ein Vergleich mit einem früheren Lauf paart die Zeilen anders. Der Schlüssel
steht in der Methodentabelle, im Szenarioblock, in `methods[].method`, `scenarios[].steps[].method`,
`stop.method` und im `method`-Label der Prometheus-Metriken; der Pfad der gRPC-Methode liegt in
`methods[].grpc_method`. Bekannte Grenze: ein langer Schlüssel verschiebt die Spalten der Tabelle;
die Spaltenbreite ändert sich dafür nicht.

Im Textbericht folgt auf die Methodentabelle der Szenarioblock: die Iterationen und ihre Ergebnisse,
die Latenz der Iteration (vom Takt des Zeitplans bis zum Ende des letzten Schritts; das p99 wird
nicht gedruckt, solange es weniger Beobachtungen als das Minimum gibt) und eine Zeile je Schritt: wie
viele Iterationen den Schritt erreichten, wie viele daran scheiterten, abgebrochen wurden, nicht
rausgingen und nicht ankamen. Die Latenz eines Schritts zählt ab dem Ende des vorigen Schritts. Die
Methoden der Schritte bleiben gewöhnliche Zeilen der Methodentabelle, aber ohne eigenen Plan. In den
Summen zählt `sent` die Aufrufe der Schritte und `scheduled` die Iterationen; „at N rps scheduled“ in
der Warnung zum Rückstand ist ebenfalls die Rate der Iterationen, das Fenster dagegen zählt die
Aufrufe der Schritte.

## Flows: Teile mit eigenen Raten

```yaml
load:
  flows:
    - name: wallets
      pools:
        wallets: {max_records: 1000}
      parts:
        - method: wallet.v1.WalletService/GetBalance
          rps: 40
          duration: 1m
          templates: true
          data: {wallet_id: "wallet-{{seq}}"}
          put:
            wallets: {id: wallet_id, funds: amount}
        - method: wallet.v1.WalletService/Transfer
          rps: 20
          duration: 1m
          templates: true
          take: {from: wallets, to: wallets}
          data:
            from: "{{take.from.id}}"
            to: "{{take.to.id}}"
            amount: "{{take.from.funds}}"
```

Ein laufendes Beispiel auf dem Referenz-Stand — [`examples/flows.yaml`](../../examples/flows.yaml). Alte Konfigurationen ohne
`flows` ändern sich nicht.

Ein Teil ist ein Aufruf mit eigenem `rps`. Anders als ein Szenario (eine Rate für die ganze Kette, Werte leben innerhalb einer
Iteration) laufen Teile unabhängig und tauschen Werte über einen **Pool** aus: ein Teil mit `put` fügt ihm nach jeder
erfolgreichen Antwort einen Eintrag hinzu, ein Teil mit `take` liest Einträge daraus. Jeder Teil ist eine eigene Zeile im Bericht.

- **Speicher.** Ein Pool hält höchstens `max_records` Einträge (Standard 10000, höchstens 1000000); ein voller Pool ersetzt den
  ältesten Eintrag. Ein Wert hat höchstens 256 Bytes. Alle Pools zusammen dürfen im schlimmsten Fall höchstens 256 MiB halten,
  sonst wird die Konfiguration vor der Last abgelehnt.
- **Einträge.** Standardmäßig kann ein Eintrag immer wieder genommen werden; mit `consume: true` einmal. Zwei Aliase eines Teils
  bekommen verschiedene Einträge.
- **Ein fehlgeschlagener Aufruf eines `put`-Teils** legt nichts ab (ein Fehler, eine Antwort ohne das Feld oder ein Wert über
  256 Bytes: die letzten beiden zählen als `bad_response`).
- **Leerer Pool.** Ein Tick eines `take`-Teils, der zu wenige Einträge findet, wird übersprungen, nicht abgewartet, und in der
  Pool-Zeile des Berichts (`ticks skipped (no record)`) und im JSON-Feld `empty` gezählt. Bekam ein Pool nie einen Eintrag
  oder fand ein Teil bei keinem Tick genug Einträge und sendete nichts, ist der Lauf ungültig (Exit-Code 2, `flow_starved` in
  `invalid_reasons`).
- **Nicht unterstützt:** Grenzlastsuche mit Flows (`load.breakpoint` zusammen mit `flows` ist ein Fehler).
- `-dry-run` prüft Methoden und Bodies der Teile gegen das Schema und sendet keinen davon. `-fake` führt Flows ohne Pools aus.
- **Geheimnisse.** Werte aus Antworten stehen weder im Bericht noch in den Logs noch im JSON; der Bericht hat nur Zähler.

Der Bericht druckt einen Block pro Flow: `pool wallets: 40 put, 76 taken, 0 replaced, 2 ticks skipped (no record), most held 40 of 100`.

## Flags

`leettest -h` listet Befehle und Laufoptionen auf. `leettest help compare` zeigt die Hilfe zu einem Befehl, ohne ihn auszuführen. `leettest version` entspricht `leettest -version`. Bei einem ähnlichen unbekannten Befehl erscheint ein Vorschlag, aber keine automatische Ausführung.

Ein Vorschlag für einen falsch geschriebenen Konfigurationsschlüssel kommt nur aus einem bekannten geschlossenen Konfigurationsobjekt. Bei einem Schreibfehler einer Methode im lokalen Schema oder einem bereits per Reflection aufgelösten Dienst kann ein bekannter Methodenname vorgeschlagen werden. Dafür gibt es keine zusätzlichen Erkennungsanfragen.

Aktivieren Sie die Shell-Vervollständigung für die aktuelle Terminalsitzung (das Skript liest keine Konfiguration und sendet keine RPCs):

Bash:

```bash
source <(leettest completion bash)
```

Zsh:

```zsh
autoload -Uz compinit
compinit
source <(leettest completion zsh)
```

Fish:

```fish
leettest completion fish | source
```

| Flag | Was es tut |
|---|---|
| `-c` | Pfad zur Konfiguration |
| `-output` | Berichtsformat auf stdout: `text` (Standard) oder `json` für Skripte und CI |
| `-repeat` | Wie oft derselbe Plan nacheinander läuft: eine ganze Zahl von 1 (Standard) bis 100, siehe [unten](#einen-lauf-wiederholen-nicht-veröffentlicht) (nicht veröffentlicht) |
| `-json-file` | Pfad einer neuen Datei: der JSON-Bericht (dasselbe Objekt wie bei `-output json`) wird hineingeschrieben, stdout bleibt, wie `-output` es sagt. Eine vorhandene Datei oder ein fehlendes Verzeichnis ist Exit 1 vor dem Start. Ein Lauf ohne Bericht hinterlässt keine Datei. Ein fehlgeschlagenes Schreiben ist Exit 1 |
| `-histograms-file` | Pfad einer neuen Datei: nach dem Lauf werden die Latenz-Histogramme jeder Zeile und der Iterationen jedes Szenarios ohne Aufwärmen hineingeschrieben — das, woraus die Perzentile des Berichts berechnet sind. Überschreibt `app.histograms_file`. Eine vorhandene Datei oder ein fehlendes Verzeichnis ist Exit 1 vor dem Start; ein mit Strg+C gestoppter Lauf (Exit 3) schreibt sie auch; ein Lauf ohne Bericht hinterlässt keine Datei. Mit einer Bruchpunkt-Suche oder `-dry-run` ist es Exit 1. Format und Zusammenführen: [Bericht](report.md#histogramme-speichern-und-zusammenführen) |
| `-label` | Ein Label `key=value` für den Pass des Berichts; mehrfach angebbar. Es gewinnt gegen denselben Schlüssel in `labels` der Konfiguration. Ein doppelt angegebener Schlüssel oder einer, der die Regeln für Schlüssel und Wert verletzt, ist Exit 1 vor dem Start |
| `-metrics-listen` | `host:port`: `/metrics` auf dieser Adresse ausliefern, solange die Last läuft; gewinnt gegen `export.prometheus.listen` und schaltet den Export von selbst ein, Details [unten](#prometheus-metriken). Port `0` nimmt einen freien. **`:9464` öffnet den Port auf allen Interfaces ohne Passwort**; ein sicheres Beispiel ist `127.0.0.1:9464`. Nicht zusammen mit `-dry-run` und `load.breakpoint`. |
| `-connect-timeout` | Wie lange auf einen Dienst gewartet wird, der die Verbindung angenommen hat, aber schweigt. Standard `10s`. Auf eine abgelehnte Verbindung und eine falsche Adresse wird nicht gewartet |
| `-max-in-flight` | Grenze für Anfragen, die auf eine Antwort warten. Standard `5000` |
| `-plain` | Ohne Live-Bildschirm: eine Fortschrittszeile pro Sekunde auf stderr, wie ohne Terminal, und ohne den Dialog beim ersten Start. Der Bericht und die Exit-Codes sind dieselben |
| `-lang` | Die Sprache des Textberichts für diesen Lauf: `en`, `ru`, `de`, `zh-CN`. Ohne das Flag die Sprache aus den Einstellungen des Live-Bildschirms, sonst `en`. `en` wird in ASCII ausgegeben, die anderen in UTF-8. JSON, Exit-Codes und stderr-Zeilen werden nicht übersetzt; diese Referenz nennt Berichtszeilen auf Englisch. Jeder andere Wert endet mit Exit-Code 1 |
| `-error-samples` | Ergänzt den Bericht um maskierte Fehlerbeispiele: je Zeile und Fehlerkategorie die ersten 3 verschiedenen Paare aus Status und Meldung. Unverändert bleiben nur die Meldungen `quota exceeded` und `invalid argument`, wenn sie exakt und vollständig übereinstimmen; jede andere, auch eine leere, wird zu `[masked]`. Die Maskierung lässt sich nicht abschalten. Beispiele sagen nichts über Häufigkeiten: dafür gelten die Zähler. Ausgabe im abschließenden Textbericht und im JSON, nicht auf dem Live-Bildschirm oder in Logs. Standardmäßig aus; nicht mit `-dry-run` (nicht veröffentlicht) |
| `-slowest-calls` | Erfordert `app.request_id: true`. Fügt dem finalen Text- und JSON-Bericht pro Methodenzeile bis zu 10 langsamste beobachtete, abgeschlossene unäre Aufrufe hinzu: Sendezeit am Generator (UTC), exakte Latenz ab geplantem Tick, Kategorie und erzeugte ID. Warm-up, nicht gesendete und abgebrochene Aufrufe, eigene Deadlines sowie fehlende echte Sende- oder Abschlussereignisse sind ausgeschlossen. Bei einer Grenzsuche gilt die Liste je Lauf. Nicht mit `-fake`, `-dry-run` oder `-repeat` größer 1. Standardmäßig aus (nicht veröffentlicht) |
| `-dry-run` | Die Konfiguration ohne Last prüfen: verbinden, die Methoden prüfen, pro Aufruf eine Anfrage senden und die Anfrage, den Status und die Antwort ausgeben. Keine Statistik, kein Bericht. Einzelheiten im Abschnitt „Prüfen vor der Last“ unten. Nicht zusammen mit `-fake`, `-output`, `-json-file`, `-label`, `-plain` (Exit-Code 1). |
| `-yes` | Startet einen Lauf mit `app.mode: real` ohne die Frage. Ein solcher Lauf gibt seinen Plan auf stderr aus (Ziel, geplante Spitze, geplante Dauer mit dem Anlauf darin; bei einer Suche der Anlauf und der Bereich) und fragt auf einem Terminal (stdin und stderr beide) vor dem ersten Aufruf, die Verbindung eingeschlossen, `Start? [y/N]`: nur `y` oder `yes` startet; alles andere und das Ende der Eingabe ist Exit 1 ohne gesendete Anfrage, ebenso Strg+C bei der Frage. Ohne Terminal braucht ein `real`-Lauf `-yes` (ohne es Exit 1). `-dry-run` fragt nie; `-fake` fragt wie ein echtes Ziel. Mit `-yes` wird die Planzeile trotzdem ausgegeben. Mit `app.mode: local` ändert es nichts, er fragt nie. |
| `-fake` | Statt des Dienstes aus der Konfiguration einen eingebauten Platzhalter belasten — um das Werkzeug ohne Dienst anzusehen. Der Bericht ist als `fake target` markiert |
| `-fake-delay`, `-fake-jitter`, `-fake-fail-ratio` | Das Verhalten des Platzhalters. Nur zusammen mit `-fake` |
| `-version` | Version ausgeben und beenden. Ein Build aus dem Quellcode gibt den Commit aus |
| `-report-html` | Die offline HTML-Seite eines gespeicherten JSON-Berichts nach stdout ausgeben und beenden. Liest keine Konfiguration, sendet keine Anfrage; mit keinem anderen Flag kombinierbar (Code 1). Details — [im Bericht](report.md#html-seite) (nicht veröffentlicht) |

## Einen Lauf wiederholen (nicht veröffentlicht)

Wie weit p99 und ges./s zwischen Läufen desselben Plans auf diesem Rechner auseinanderliegen:

```sh
leettest -c leettest.yaml -repeat 5
```

Jeder Lauf gibt seinen gewöhnlichen Bericht unter `Lauf 1/5`, `Lauf 2/5` usw. aus; danach folgen je Methode der kleinste und der größte Wert von p99 und ges./s über die Läufe. Fehlt ein Wert in einem Lauf (zu wenige Aufrufe für ein p99, p99 nur als Untergrenze bekannt, Methode fehlt), ist diese Zeile nicht verfügbar und nennt den Lauf.

Die Spanne zeigt, was diese Läufe ergeben haben, und ist keine Grenze für den nächsten: mehr Läufe können sie nur erweitern. Die Läufe teilen die zu Beginn gelesene Konfiguration, das Schema und die Reihenfolge des Datasets; das Ziel wird dazwischen nicht zurückgesetzt.

Die Serie endet beim ersten unvollständigen oder ungültigen Lauf, mit dessen Exit-Code und ohne Spanne; ein Abbruch zwischen zwei Läufen ergibt Code 3. Eine verfehlte Grenze in `pass:` beendet sie nicht, der Exit-Code ist dann 4.

Bei `-repeat` über 1 gibt es keinen Live-Bildschirm, nur Fortschrittszeilen. Nicht zusammen mit `-json-file`, `-histograms-file` oder `app.histograms_file`, `-dry-run`, dem Metrik-Export, `load.breakpoint`, `app.mode: real` oder Eingaben von stdin: Code 1 vor dem ersten Aufruf.

Für Skripte: `leettest -c leettest.yaml -repeat 5 -output json`. Stdout enthält ein JSON-Objekt mit `schema_version: 1`, `mode: "repeat"`, `leettest_version`, `requested_runs`, `completed_runs`, `outcome` und `run_exit_codes` (je ein Code für einen Lauf mit Bericht). Bei Exitcode 0 oder 4 enthält `spread` die Methoden in der Reihenfolge ihres ersten Auftretens, mit denselben Methodenschlüsseln wie im normalen JSON-Bericht. Jede Zeile hat `p99_ns` (ganze Nanosekunden) und `sent_per_second` (Zahl), jeweils ein Objekt mit `min` und `max`. Nicht verfügbare Bereiche sind `null`; `p99_unavailable` oder `sent_per_second_unavailable` nennt die erste fehlende Messung mit `run` (ab 1) und `reason` (`too_few_observations`, `lower_bound`, `no_method`, `no_measured_window`, `nonfinite`). Bei verfügbarem Bereich ist das Grundobjekt null. Bei Exitcode 2 oder 3 enthält das Objekt abgeschlossene Läufe und Codes, aber `spread` ist null; bei Code 1 entsteht kein Bericht. Die Spannweite ist beobachtet, keine Grenze für den nächsten Lauf. Keine einzelnen Berichte oder Historie werden gespeichert; Fortschritt auf stderr. Bei `-repeat 1` bleibt der normale JSON-Bericht.

## Prometheus-Metriken

Ein Lauf mit `export.prometheus.listen` oder `-metrics-listen` liefert
`/metrics` (Textformat 0.0.4) auf dieser Adresse aus, solange die Last läuft; andere Pfade gibt es
nicht. Die Adresse wird belegt, bevor der Dienst angesprochen wird, ein belegter Port ist also ein
Fehler vor dem Start. Die Werte werden höchstens einmal pro Sekunde neu berechnet; nach dem Ende
des Laufs werden sie noch einmal berechnet, die Endwerte, und der Endpunkt hält sie für `linger`.
Ein Beispiel ist [`examples/ru/export.yaml`](../../examples/ru/export.yaml) (die Kommentare sind
russisch; die englische Fassung ist [`examples/export.yaml`](../../examples/export.yaml)).

| Serie | Typ | Labels | Was es ist |
|---|---|---|---|
| `leettest_planned_rps` | gauge | `method` | Die geplante Rate der Methode in diesem Moment, Aufrufe pro Sekunde; `0` nach dem Ende des Plans |
| `leettest_calls_total` | counter | `method`, `category` | Gemessene Aufrufe in allen 11 Kategorien des Berichts. Das Aufwärmen ist nicht enthalten. Ein Aufruf zählt, wenn er abgeschlossen ist |
| `leettest_latency_seconds` | histogram | `method`, `le` | Latenz nur der erfolgreichen Aufrufe, ab dem geplanten Moment. Das Aufwärmen ist nicht enthalten |
| `leettest_censored_total` | counter | `method`, `category` | `timed_out` und `aborted`: keine Antwort, die Latenz ist nur eine untere Schranke, im Histogramm sind sie nicht. Dieselben Aufrufe stehen auch in `leettest_calls_total` |
| `leettest_excluded_total` | counter | `method`, `category` | `unreachable`, `cut_off`, `client_error`, `unclassified`: keine brauchbare Latenz, im Histogramm sind sie nicht. Dieselben Aufrufe stehen auch in `leettest_calls_total` |
| `leettest_not_sent_total` | counter | `method`, `cause` | Aufrufe, die den Generator nie verlassen haben, nach der Ursache auf der Client-Seite: `generator`, `connection`, `stream` |
| `leettest_in_flight` | gauge | — | Aufrufe, die jetzt unterwegs sind, alle Methoden |
| `leettest_start_lag_seconds` | histogram | `le` | Wie spät Aufrufe gegenüber ihrem Plan begannen, alle Methoden zusammen. Das Warm-up zählt nicht mit, Aufrufe, die nie hinausgingen, schon. Ein Aufruf zählt, wenn er abgeschlossen ist |
| `leettest_warmup_sent_total` | counter | `method` | Während des Aufwärmens gesendet. In keinem anderen Zähler sind diese Aufrufe |
| `leettest_warmup` | gauge | — | `1`, solange der Lauf im Aufwärmen ist, sonst `0` |

Die `labels` der Konfiguration und `-label` kommen an jede Serie. Ein Label-Name muss ein
Prometheus-Label-Name sein: `[a-zA-Z_][a-zA-Z0-9_]*`, nicht mit `__` beginnen und nicht `method`,
`category`, `cause` oder `le` sein; sonst ist es ein Fehler vor dem Start. Der Bericht nimmt auch
Schlüssel mit `.` und `-` an, der Export nicht.

**Was man im Kopf behalten sollte.**

- Es gibt keine Standardadresse. `127.0.0.1:9464` hört nur dieser Rechner; `:9464` hören alle
  Interfaces, und ohne Passwort: Der Body enthält Methodennamen und Ihre Labels.
- `linger` ist standardmäßig `15s` und verzögert das Ende jedes Laufs. Setzen Sie in CI `linger: 0`.
- Ist das `scrape_interval` von Prometheus länger als `linger`, kann der letzte Scrape das Fenster
  verpassen. Setzen Sie `linger` nicht kleiner als das Scrape-Intervall.
- Strg-C oder SIGTERM während `linger` beendet es. Der Exit-Code bleibt der des Laufs.
- Die Histogramm-Buckets sind fest: 1, 2,5 und 5 pro Dekade, von 100 µs bis 60 s, plus `+Inf`.
  `histogram_quantile` interpoliert innerhalb eines Buckets und unterscheidet unter 100 µs nichts:
  Auf einem Stand ohne Verzögerung (Windows, Loopback) fielen 5,3 % der erfolgreichen Aufrufe in
  den untersten Bucket; unter Linux wird die Zahl eine andere sein, aber bei einem schnellen Ziel
  kann ein spürbarer Anteil dort landen. Nehmen Sie die Zahlen für eine Schlussfolgerung aus dem
  p99 des Berichts, er ist aus HDR berechnet und hängt nicht von den Buckets ab; Grafana zeigt die
  Form der Verteilung. Eine Beispielabfrage:
  `histogram_quantile(0.99, sum by (le, method) (rate(leettest_latency_seconds_bucket[30s])))`.
- `leettest_start_lag_seconds` zeigt auf derselben Achse wie `leettest_planned_rps`, wann der
  Generator zu spät war: Ein Einbruch der Last zusammen mit einem Anstieg dieser Serie geht auf den
  Generator, nicht auf das Ziel. Es ist eine Serie pro Lauf, ohne Label `method`, alle Methoden
  stecken darin. Sie hält dieselben Aufrufe wie das p99 der Startverspätung im Bericht
  (`start_lag.p99`): ohne Warm-up, mit den Aufrufen, die nie hinausgingen. Ein Aufruf geht in die
  Serie, wenn er abgeschlossen ist (ein ungesendeter an seiner eigenen Deadline), die Spitze ist
  also um die Dauer des Aufrufs verschoben. Nehmen Sie die Zahl für eine Schlussfolgerung aus dem
  p99 des Berichts: `histogram_quantile` ist eine Schätzung innerhalb eines Buckets.

## Prüfen vor der Last

`leettest -c x.yaml -dry-run` verbindet sich und prüft die Methoden wie ein
Lauf, sendet dann pro Eintrag von `load.calls` eine Anfrage, nacheinander in der Reihenfolge der
Konfiguration, und gibt für jeden die Anfrage so, wie sie hinausging, den Status und die Antwort
als JSON aus. Keine Last, keine Statistik, kein Bericht: in einer Sekunde zeigt sich, ob die
Konfiguration mit diesen Daten und dieser Autorisierung den Dienst erreicht, bevor eine Last einen
Bericht mit einem hunderttausendfach wiederholten Fehler füllt.

```
dry run: 2 calls, one request each, nothing measured
1/2 grpc.health.v1.Health/Check: success, OK, 1.20ms
  request: {"service":"wallet"}
  response: {"status":"SERVING"}
2/2 wallet.Wallet/Transfer: failure, InvalidArgument sent by the target, 800us
  request (record 1 of 500): {"from":"a-1","amount":"-5"}
  message: amount must be positive
metadata: authorization: Bearer ${TOKEN}, x-tenant: acme
```

- **Die erste Zeile eines Aufrufs:** der Name der Kategorie wie im Bericht, der Code, wer ihn
  gesetzt hat (`sent by the target` oder `set by the client`; bei Erfolg nichts) und die Zeit vom
  Senden bis zur Antwort. Ein Aufruf, zu dem kein Status kam (`unreachable`, `cut_off`), hat keine
  Zeit.
- **`request:` und `response:`** sind die Bytes, mit dem Schema der Methode gelesen, in den
  Feldnamen der `.proto`, in einer Zeile. Die Anfrage ist das, was über die Leitung ging, ein Feld
  mit seinem Standardwert fehlt also. Ein fehlgeschlagener Aufruf hat statt `response:` die Zeile
  `message:` (die Statusmeldung, nur wenn sie nicht leer ist). Eine Antwort, die sich nicht lesen
  lässt, steht als `response: N bytes, not decoded: <Fehler>`, die Kategorie des Aufrufs bleibt.
  Eine Methode, die die Reflection nicht kannte, geht als leere Nachricht hinaus, mit einer Warnung
  auf stderr wie im Lauf, und gibt `request: {}` aus.
- **Ein Body oder eine Meldung über 4096 Bytes** wird dort abgeschnitten und endet mit
  `… (N bytes in all)`, N ist die Länge, nachdem die Geheimnisse verborgen sind. Steuerzeichen
  einer Meldung werden als `\xNN` geschrieben.
- **Daten.** Ein Aufruf mit `dataset` sendet den ersten Datensatz der Datei, was auch
  `dataset_order`, `dataset_seed` und `dataset_reuse` sagen; der Block nennt `record 1 of N`.
- **Ein Szenario** ist eine Iteration: der Aufruf, dann seine Schritte der Reihe nach, mit den Werten,
  die die Schritte aus früheren Antworten nehmen (`extract`). Jeder Schritt hat einen eigenen Block:
  `1/2 scenario pay, step 2 of 3, wallet.Wallet/Check: success, OK, 1.20ms`; die Nummer `k/N` ist die
  Nummer des `load.calls`-Eintrags, eine für alle seine Schritte. Der erste Schritt, der nicht
  `success` ist (oder dessen Antwort den nötigen Wert nicht enthält), stoppt die Iteration, und die
  Schritte danach werden als `… step 3 of 3, <Methode>: not reached` gedruckt. Daten werden wie bei
  einem einfachen Aufruf genommen: Datensatz 1 und `seq` 1. Strg+C während eines Szenarios druckt
  keine seiner Blöcke, und es zählt als ein nicht ausgeführter Aufruf.
- **Metadaten** sind eine Zeile nach den Blöcken: Schlüssel klein geschrieben, wie sie hinausgehen,
  sortiert, Werte so, wie die Konfiguration sie schreibt, also bleibt `${ENV}` unaufgelöst. Keine
  Metadaten — keine Zeile.
- **Geheimnisse.** Der Wert jeder `${NAME}`, die in die Metadaten eingesetzt wurde, wird in
  `message:` und in `response:` durch `${NAME}` ersetzt: Ein Dienst, der den Header zurückspiegelt,
  bringt das Geheimnis weder auf den Bildschirm noch ins CI-Log, und eine Antwort, die es trägt,
  liest sich `{"tenant":"${TENANT}"}` statt `acme`. Nicht erfasst: ein Geheimnis in einem
  `bytes`-Feld als Base64. Ein Geheimnis, das im YAML selbst steht, wird so gedruckt, wie es steht,
  auch in der Metadatenzeile: Um es vom Bildschirm fernzuhalten, nehmen Sie es mit `${ENV}` aus der
  Umgebung.
- **Prüfungen wie beim Lauf.** Was ein Lauf vor dem Netz ablehnt, lehnt ein Dry Run mit demselben
  Text und Exit-Code 1 ab: eine Datei, die für den Plan zu kurz ist, ein Aufruf über der Grenze der
  Anfragen im Flug. `-max-in-flight` gilt, ebenso `-c` und
  `-connect-timeout`. `-fake`, `-fake-delay`, `-fake-jitter`, `-fake-fail-ratio`, `-output`,
  `-json-file`, `-label` und `-plain` ändern im Dry Run nichts und werden abgelehnt:
  `-<Name> with -dry-run: …`.
- **Was die Konfiguration über die Last sagt** — `rps`, `duration`, `load.ramp`, `load.warmup`,
  `pass`, `load.breakpoint` — wird angenommen und nicht verwendet: Eine Konfiguration mit
  `load.breakpoint` bekommt ihre eine Anfrage pro Aufruf und keine Suche. Für die Anfrage jedes
  Aufrufs gilt sein `timeout`.
- **Exit-Code.** `0`, wenn jeder Aufruf `success` ist. Sonst `1` und auf stderr `dry run: 1 of 2
  calls did not succeed`; dieselbe `1` gilt für alles, was einen Lauf vor dem Start stoppt
  (Konfiguration, Dateien, ein nicht erreichbarer Dienst). Ctrl+C oder SIGTERM brechen den Aufruf
  im Flug ab: Die schon gedruckten Blöcke bleiben, nichts wird mehr gesendet, auf stderr
  `dry run: stopped after K of N calls`, Exit `1`. Ein CI-Schritt liest `1` als „die Last nicht
  starten“.

## Der Offline-Check: `leettest check` (nicht veröffentlicht)

`leettest check -c scenario.yaml` (nicht veröffentlicht) prüft Konfiguration und lokale Datensätze, ohne das Ziel zu
kontaktieren, einen Metrik-Port zu öffnen oder einen Bericht zu schreiben. Eine Konfiguration, die normalerweise
Server-Reflection nutzt, lässt sich auch ohne lokales Schema prüfen: Lastparameter, Syntax der Datensätze und Anzahl
der Einträge werden geprüft, Methoden und Anfragefelder dagegen nicht. Mit `app.proto` oder `app.protoset` werden
auch die Methoden von Aufrufen, Schritten und Flow-Teilen sowie die Anfrageinhalte gegen das Schema geprüft. Ein
fehlerhaftes angegebenes Schema ist ein Fehler. Erreichbarkeit und Zugangsdaten prüft keiner der beiden Modi.

```console
$ leettest check -c examples/proto.yaml
config OK: only local inputs were checked

$ leettest check -c examples/leettest.yaml
config OK: no local schema; methods and request fields were not checked
```

- **Flags.** Genau ein `-c`. Optional ergänzt `-machine` Informationen zum lokalen Prozess (siehe unten).
  Andere Flags — `-dry-run`, `-output`, `-json-file` und ihresgleichen — und ein weiteres Positionsargument
  werden mit Exit 1 abgelehnt; `check -h` druckt die Benutzung und endet mit 0. Eine fehlende Datei, eine unlesbare Konfiguration, ein
  unbekannter Schlüssel und eine ungültige Rate scheitern wie am Start eines Laufs.
- **Exit-Code.** `0` mit einer Zeile zum Prüfumfang auf stdout, auf Wunsch ergänzt um Maschineninformationen. `1` bei jedem Problem:
  stdout bleibt leer, und stderr nennt das beanstandete Flag, den
  Konfigurationspfad, die Methode oder die dataset-Datei mit Zeile — zum Beispiel `check: load.calls[1].method wallet.Wallet/Ping: method not
  found` oder eine kaputte letzte Zeile als `users.jsonl:3`. Payloads, Metadatenwerte und Geheimnisse werden nie ausgegeben.
- **Mit lokalem Schema.** Zusätzlich zur Grundprüfung gilt: Die Schema-Dateien existieren und parsen, jede Methode
  existiert und ist unary (ein Streaming-Methode wird abgelehnt), Inline-Bodies, Vorlagen und Feldbindungen decodieren gegen das Schema, jeder
  Datensatz passt — alle Zeilen, deshalb wirft eine kaputte letzte Zeile die ganze Datei um —, und Export- und Histogramm-Einstellungen werden
  nur als Einstellungen geprüft: ein belegtes `export.prometheus.listen` oder ein vorhandener Pfad hinter `-histograms-file` fällt hier nicht
  auf, weil niemand lauscht und keine Datei geöffnet wird.
- **Eine Suche** (`load.breakpoint`) wird wie beim Lauf über ihren ersten Lauf gemessen, so wie der Lauf selbst die Engine-Optionen prüft; die
  restliche Leiter ist Sache des Laufs, dazu sagt `check` nichts.

### Lokaler Maschinencheck (nicht veröffentlicht)

```sh
leettest check -c examples/leettest.yaml -machine
```

Nach dem Offline-Check gibt die Ausgabe die beim Start der Go-Laufzeit sichtbaren logischen CPUs,
`GOMAXPROCS`, die erkannte Quote der eigenen Linux-cgroup, die konfigurierte Anzahl der Verbindungen und
das aktuelle weiche Dateideskriptorlimit des Prozesses aus (Linux/macOS; `unknown`, wenn es nicht verfügbar
ist, auch unter Windows). `not detected` bei der CPU-Quote bedeutet nicht, dass es keine Begrenzung gibt.

Eine erkannte CPU-Begrenzung unter 2 führt zu einer Warnung, die Last zu senken oder einen weniger
beschränkten Generator zu nutzen. Ein endliches Dateilimit, das die konfigurierte Anzahl der Verbindungen
nicht übersteigt, führt zu einer Warnung: Benötigt jede Verbindung einen Deskriptor, bleibt kein Platz für
weitere. Die konfigurierte Zahl ist keine Zählung tatsächlich geöffneter Sockets; `unlimited` ist der ermittelte
Wert des weichen Limits, keine unbegrenzte Kapazität. Warnungen ändern weder Exit-Code noch Systemeinstellungen.
Der Check misst weder freie CPU-Kapazität noch ungenutzte Deskriptoren, erreichbare Last, Netzwerk oder Ziel.
Auch ohne Warnung ist die gewünschte Rate nicht garantiert. `-machine=false` belässt die bisherige Ausgabe.

## Anhalten

`q` in der Vollbildansicht, Ctrl+C ohne sie:

- der erste Druck — keine neuen Anfragen gehen raus, Anfragen in Flug laufen bis zu ihrem Timeout
  und landen wie üblich im Bericht;
- der zweite — Anfragen in Flug werden abgeschnitten und gesondert gezählt (`aborted`): kein Fehler
  des Dienstes, sondern eine Untergrenze der Zeit; der Bericht wird ausgegeben;
- der dritte — sofortiges Beenden, ohne Bericht.

In der Vollbildansicht führt die oberste Zeile durch diese Schritte.

SIGTERM (`docker stop`, Kubernetes, ein abgebrochener CI-Job) schneidet die Anfragen in Flug sofort
ab und gibt den Bericht aus, ohne das sanfte Anhalten: Der Orchestrator beendet den Prozess einige
Sekunden später, und der Bericht muss rauskommen. Läuft bereits ein Abschneiden, unterbricht SIGTERM
es nicht.

Ein angehaltener Lauf wird im Bericht als unvollständig markiert (Exit 3): Seine Zahlen sind ehrlich,
decken aber weniger ab als geplant.

## Wo man es ausführt

Unter Linux neben dem Ziel: im selben Netz, im selben Cluster, auf einem CI-Runner. Alles zwischen
Generator und Ziel landet in der Latenz und sieht aus wie die Zeit des Ziels: Die Portweiterleitung
von Docker Desktop fügt im Vergleich zum Docker-Netz Latenz hinzu (ein Lauf auf unserem Stand — [Messungen](../measurements.md)).

- Den exakten Aufrufplan gibt es nur unter Linux. In einem Container mit einer CPU-Quote unter zwei
  Kernen sind seltene Startverzögerungen bis zur Quotenperiode (meist 100 ms) möglich; der Bericht
  zeigt sie.
- Hinter einem L4-Balancer wird ein Backend belastet: eine Verbindung — ein Backend. Siehe
  [den Bericht lesen](../en/report.md#reading-the-report) (englisch).
- Unter Windows springt die Uhr in Schritten von etwa 0,5 ms, und ein Lauf gegen einen schnellen
  Dienst wird für ungültig erklärt (`clock_step`, Exit-Code 2).
- Hat die Verspätung des Generators selbst das p99-Ende bestimmt, ist der Lauf ungültig
  (`generator_late`, Exit-Code 2): Der Bericht nennt die Methoden, die Zahlen zum p99-Ende
  (`tail: N generator / N stream / N connection calls`), die Grenze, an die der
  Generator gestoßen ist (`generator_limit`: `gomaxprocs`, `cpu_quota`, `cpu`, `schedule` oder
  `unknown`), und das eine, was zu ändern ist, und rät dann, die Rate zu senken oder sie auf mehrere
  Rechner aufzuteilen. Die Grenze wird nur aus einer CPU-Messung des Generators über eine volle
  Sekunde genannt; sonst ist sie `unknown`. Beurteilt werden Methoden ab 100 Beobachtungen; bei weniger ist p99 das Maximum, und der Lauf
  bleibt gültig, mit dem Hinweis und `tail_wait_cause: generator`. Ungültig ist der Lauf auch dann,
  wenn der Generator 1 % oder mehr der Aufrufe irgendeiner Methode nicht gesendet hat, was auch
  immer die Ursache des Endes sagt: Solche Aufrufe sind Verzögerung, die der Generator schuldet, und
  nicht die Schuld des Ziels. Sonst macht ein Ende, das Streams oder Verbindungen bestimmt haben,
  den Lauf nicht ungültig. Eine Suche nach dem Bruchpunkt ist
  nicht betroffen: Ihre Schritte behalten ihre eigene Ursache `generator`.
- Vor der Verspätung des Generators wird gewarnt, solange der Lauf geht.
  Einmal pro Sekunde werden die letzten fünf vollen Sekunden des Laufs betrachtet, das Warm-up
  eingeschlossen, nach der Sekunde, in der ein Aufruf endete. Starteten mehr als 1 % der Aufrufe
  später als die Warteschwelle (ab 1 ms, bei grober Uhr mehr: max(1 ms, 4 × Uhrschritt); die Regel des p99: mindestens 100 Starts, und
  2 von 100, 3 von 200, 11 von 1000) oder ließ der Generator überhaupt einen Aufruf ungesendet, geht
  eine Zeile an stderr, einmal pro Lauf, im Text- und im JSON-Modus gleich: `warning: the generator
  is behind its schedule: 2140 of 60000 calls in the last 5 s (warm-up) started more than 1.00ms
  late, at 12000 rps scheduled. If this holds, the latency measures this machine, not the target,
  and the run may end invalid (generator_late).` Der Live-Bildschirm zeigt die Zeile und wiederholt
  sie nach dem Schließen auf stderr. Das ist ein Hinweis, kein Urteil: Ob der Lauf gültig ist,
  entscheidet der Bericht. Eine Suche nach dem Bruchpunkt druckt sie nicht.

## Antwortgröße, Traffic und Warm-up im Bericht

- Unter der Zeile einer Methode `response: N B per call`: der mittlere Antwortkörper der gemessenen
  erfolgreichen Aufrufe, nach dem Entpacken, ganze Bytes. Eine leere Antwort ist `0 B`, das ist
  eine Größe; eine Methode ohne Erfolg hat keine Zeile.
- Im Kopfblock des Laufs `traffic: sent X, received Y (message bodies only, without HTTP/2, headers
  and TLS)`, in bit/s, kbit/s, Mbit/s oder Gbit/s (Schritte von 10^3, drei signifikante Stellen).
  Sent zählt die Anfragekörper aller gemessenen Aufrufe, die hinausgingen, nach ihrer Größe auf der
  Leitung; received zählt die Antworten erfolgreicher Aufrufe nach ihrer Größe vor dem Entpacken.
  Beide gelten pro Sekunde des gemessenen Sendefensters und sind eine Untergrenze dessen, was durch
  das Netz ging. Sent nimmt den letzten Versuch eines Aufrufs: Ein transparenter Wiederholversuch
  nach `REFUSED_STREAM` kann schon einen ersten Körper auf die Leitung gelegt haben, daher ist es
  ebenfalls eine Untergrenze.
- Unter der Zeile einer Methode in einem Lauf mit Warm-up `warm-up: N calls, p50 …, p99 …,
  response …`: das Warm-up, getrennt vom Lauf in einem eigenen Histogramm gemessen, nach derselben
  Regel wie die gemessene Latenz (ab dem geplanten Zeitpunkt, durch Timeout beendete und
  abgebrochene Aufrufe als Untergrenzen, `>`). `N calls` sind die Beobachtungen hinter den
  Perzentilen (Erfolge plus diese Untergrenzen), nicht das `warm-up N sent` der Laufzeile, in dem
  jeder gesendete Aufruf gezählt ist. Bei weniger als 100 Beobachtungen steht p99 als `too few
  observations (N of 100)`.

## Die Zeile zum Zeitplan

Hat der Generator nicht auf den genauen Zeitpunkt jedes Aufrufs gewartet, steht im Kopf des Berichts
eine weitere Zeile, unter `machine:` (unter `labels:`, wenn es Labels gibt):

```
schedule: not exact (no microsecond sleep on windows, clock step 1us or coarser, GOMAXPROCS below 2): calls may start late, and latencies include that delay (p99 without client-side waits does not). Start lag in this run: p99 1.30ms, max 2.10ms.
```

- Die Gründe stehen in dieser Reihenfolge, jeder nur wenn er zutrifft: der Host kann nicht
  mikrosekundengenau schlafen (`no microsecond sleep on <os>`), die Uhr springt in Schritten von
  1 µs oder mehr, `GOMAXPROCS` ist kleiner als 2. Ohne Pass steht `this host`.
- Nur Linux hat einen Mikrosekunden-Sleep. Auf macOS und Windows trifft der erste Grund immer zu, und
  auf macOS folgt das aus dem Code (der Sleep ist nur für Linux gebaut), nicht aus einer Messung.
- `clock_step` ist hier nicht das `clock_step` aus `invalid_reasons`. Hier heißt es: Der Schritt
  beträgt 1 µs oder mehr; der Lauf wird dadurch nicht ungültig. Ein Windows-Lauf mit Schritt 0,5 ms
  und p50 25 ms hat `invalid_reasons: []` und `not_exact_reasons: ["no_precise_sleep",
  "clock_step"]`. In `invalid_reasons` heißt es: Der Schritt ist größer als ein Viertel des p50 einer
  Methode oder um ein Viertel oder mehr gewachsen; bei p50 1 ms steht der Name in beiden Listen.
- Die Latenz eines Aufrufs wird ab dem geplanten Zeitpunkt gemessen, ein später Start steckt also
  darin. Das p99 ohne Wartezeiten auf Clientseite zieht die ganze Startverspätung ab und enthält sie
  nicht.
- Der letzte Satz ist die eigene Startverspätung des Laufs, dieselben Zahlen wie in der Notiz zur
  Startverspätung; ohne Startverspätung entfällt dieser Satz.
- Ein genauer Zeitplan druckt nichts.
- Eine Suche nach dem Bruchpunkt druckt eine Zeile für die ganze Suche: die Gründe aller Schritte,
  jeder Schritt hat seine eigene Uhr. Ein Grund, der nicht in jedem Schritt zutraf, sagt das, zum
  Beispiel `clock step 1us or coarser in 2 of 5 steps`. Der Satz zur Startverspätung fehlt dort.
- Dasselbe steht im JSON als `schedule` (unten). `leettest compare` nennt einen Unterschied der
  Zeitpläne so: `differs: schedule: exact -> not exact (clock_step)`, und `none` für einen Bericht,
  der vor dem Feld geschrieben wurde.

## JSON-Felder


Die Regeln des Vertrags — Schemaversion, Einheiten, `null` statt `0`, unbekannte Felder — stehen im
[Abschnitt zu JSON für Skripte](../en/report.md#json-for-scripts-and-ci) (englisch). Hier ist jedes Feld von `schema_version` 1. Ein Typ mit
`?` kann `null` sein. Aufwärm-Zähler stecken in keinem anderen Zähler; `sent` und alle seine Anteile
sind nur gemessene Aufrufe. Die erste Spalte ist der volle Pfad des Felds.

**Perzentil** — ein Objekt; `null` — keine einzige Beobachtung. `<percentile>` ist jedes Feld, das
unten den Typ „percentile?" hat.

| Feld | Typ | Bedeutung |
|---|---|---|
| `<percentile>.us` | int | Der Wert, ganze Mikrosekunden |
| `<percentile>.ns` | int | Der Wert des Histogramms in ganzen Nanosekunden, den der Textbericht mit drei signifikanten Stellen ausgibt; `us` ist derselbe Wert, auf Mikrosekunden abgeschnitten; `pass:` urteilt nach dem kleinsten Wert desselben Histogramm-Buckets, höchstens 0,1 % unter `ns` (siehe [Grenzen: pass](#grenzen-pass)), `leettest compare` nach `ns`; neben einem `fail` kann `us` gleich `limit_us` sein |
| `<percentile>.lower_bound` | bool | `true` — eine Untergrenze, kein Wert ([den Bericht lesen](../en/report.md#reading-the-report)) |

### Lauf

| Feld | Typ | Bedeutung |
|---|---|---|
| `schema_version` | int | Schemaversion, derzeit `1` |
| `mode` | string | `run` bei einem gewöhnlichen Lauf, `breakpoint` bei der Suche nach dem Bruchpunkt |
| `leettest_version` | string | Die Version des Werkzeugs; ein Build aus dem Quellcode gibt den Commit an |
| `target` | string | Die Zieladresse aus der Konfiguration, `fake target` mit `-fake` |
| `name` | string | Der Name des Laufs: `name` aus der Konfiguration, sonst der Dienstname, sonst der Name der Konfigurationsdatei; immer ein String |
| `methods_source` | string? | Woher die Methoden stammen: `reflection`, `proto` (die Dateien aus `app.proto`) oder `protoset`; `null` mit `-fake` |
| `outcome` | string | `complete`, `invalid`, `incomplete` — entspricht Exit-Code `0`, `2`, `3`; ein beendeter Lauf, der eine `pass`-Grenze verfehlt hat, ist `complete` mit Code `4`; bei `-json-file` und fehlgeschlagenem Schreiben ist der Code `1`, und `outcome` bleibt der des Laufs |
| `invalid_reasons` | []string | Warum der Lauf ungültig ist: `in_flight_cap`, `nothing_measured`, `clock_step`, `generator_late` (der Generator blieb hinter dem Plan zurück, seit v0.7; siehe „Wo man es ausführt“), `flow_starved` (ein Teil eines Flows fand nie einen Eintrag zum Senden, seit v1.1), `thresholds_undecided` (eine `pass`-Grenze lässt sich nicht entscheiden, und nicht, weil der Lauf angehalten oder schon ungültig war). Leer — gültig |
| `tail_wait_cause` | string? | Die Wartezeit auf Client-Seite, die das Ende der Verteilung bestimmt hat: `generator`, `stream`, `connection`; `null` — kein Urteil |
| `generator_limit` | string? | An welche eigene Grenze der Generator in einem `generator_late`-Lauf stieß: `gomaxprocs`, `cpu_quota`, `cpu`, `schedule`, `unknown`; `null` — der Lauf ist nicht `generator_late` |
| `clock_step_ns` | int | Der Uhrenschritt des Hosts, ns: Jede Latenz und Wartezeit ist ± dieser Wert |
| `stop_reason` | string? | `error_spike`, wenn `load.stop_on_errors` den Lauf gestoppt hat; sonst `null`. |
| `stop` | object? | Wo und auf welchen Zahlen `load.stop_on_errors` den Lauf gestoppt hat; `null`, wenn nicht. |
| `stop.method` | string | Die Methode, deren Anteil fehlgeschlagener Aufrufe die Grenze überschritten hat, genau so geschrieben wie in `methods[].method`, mit dem führenden `/`. |
| `stop.failed` | int | Ihre fehlgeschlagenen Aufrufe in den letzten 5 Sekunden. |
| `stop.total` | int | Ihre Aufrufe in denselben Sekunden (fehlgeschlagene und erfolgreiche). |
| `stop.limit` | string | Die Grenze, wie in der Konfiguration geschrieben: `"5%"`. |
| `stop.at_us` | int | Die Zeit vom Start des Laufs bis zum Stopp, in ganzen Mikrosekunden. |
| `stop.in_flight` | int | Die Aufrufe im Flug in diesem Moment (begonnen, nicht beendet): bei einem hängenden Ziel das, was das Fenster nicht zeigt. |
| `stop.planned_rps` | float? | Die Rate, die der Plan dieser Methode im Moment des Stopps vorsah, Aufrufe pro Sekunde, auf 3 Stellen gerundet; die Stopp-Zeile druckt sie auf ganze Aufrufe: `the plan offered 1700 rps at that moment`. `null`, wenn der Stopp am Ende des Plans der Methode oder danach kam; die Zeile sagt dann `the plan had ended`. Der Moment des Stopps ist der Moment des Urteils, nicht des Sendens: Die fehlgeschlagenen Aufrufe können früher hinausgegangen sein, um bis zu den Timeout des Aufrufs; die Rate, mit der sie hinausgingen, zeigt der Block `ramp by second`. |
| `seq_overflow` | object? | Wo ein `{{seq}}` nicht in sein Feld passte und der Lauf anhielt; `null`, wenn das nicht geschah. `stop_reason` ist dann `seq_overflow`, und der Lauf endet sanft (Exit 3). |
| `seq_overflow.method` | string | Die Methode, deren Feld überlief, geschrieben wie in `methods[].method`, mit führendem `/`. Das ist auch dann die Methode des Aufrufs, wenn das enge Feld in einem seiner Schritte liegt: der Textbericht nennt den Schritt, das JSON nicht. |
| `seq_overflow.limit` | int | Das größte `seq`, das das schmalste Feld der Methode fasst. |
| `started_at` | string | Beginn des Plans, RFC 3339 UTC, Aufwärmen eingeschlossen. Jedes `_us` und `_s` zählt ab hier |
| `duration_us` | int | Wie lange der Lauf ging, Aufwärmen eingeschlossen |
| `planned_us` | int | Wie lange er gehen sollte, der Anlauf eingeschlossen |
| `warmup_us` | int | Das Fenster, das die Statistik nicht zählt: Anlauf und Aufwärmen. Ohne Anlauf — die Länge des Aufwärmens; für das Aufwärmen allein nehmen Sie `warmup_us` − `settings.ramp_us` |
| `settings` | object | Womit der Lauf gestartet wurde, wie konfiguriert, nicht wie gemessen |
| `settings.mode` | string | Das `app.mode` der Konfiguration: `"local"` oder `"real"`. Nicht das oberste `mode`, das ist die Art des Berichts. |
| `settings.max_in_flight` | int; Suche: `int?` | Die Obergrenze für Anfragen im Flug: der Wert von `-max-in-flight`, sonst der Standard. Suche: `null` ohne die Option (jeder Lauf nimmt die kleinste Grenze, mit der er läuft); in ihren Läufen die Grenze dieses Laufs |
| `settings.connections` | int | `app.connections` wie konfiguriert, standardmäßig 1; `connections.open` ist, was sich geöffnet hat |
| `settings.warmup_us` | int | Das Aufwärmen wie konfiguriert. Suche: die Einschwingzeit `settle` |
| `settings.ramp_us` | int | `load.ramp` wie konfiguriert, in ganzen Mikrosekunden; 0 ohne Anlauf. Suche: der Anlauf vor der ersten Stufe; in `breakpoint.runs[0].report.settings.ramp_us` derselbe, bei den übrigen Läufen 0 |
| `settings.stop_on_errors` | string? | `load.stop_on_errors` wie geschrieben: `"5%"`, `"100%"` bleibt `"100%"`; `null` — weggelassen. |
| `settings.compression` | string? | `app.compression` wie konfiguriert: `"gzip"`, `null` — weggelassen |
| `settings.idle_timeout_us` | int? | `app.idle_timeout` in ganzen Mikrosekunden; `null` — weggelassen, also die 30 Minuten von grpc-go |
| `metadata_refresh` | object? | Was das erneute Lesen der `${file:PATH}`-Dateien getan hat, gezählt ab der Verbindung; `null` ohne `app.metadata_refresh`. Eine Suche hat es einmal auf oberster Ebene, ihre Läufe in `breakpoint.runs` `null` |
| `metadata_refresh.interval_us` | int | `app.metadata_refresh` in ganzen Mikrosekunden |
| `metadata_refresh.reads` | int | Lesevorgänge nach dem Start; der erste beim Laden zählt nicht |
| `metadata_refresh.changed` | int | Erfolgreiche Lesevorgänge mit einem anderen Wert |
| `metadata_refresh.failures` | int | Fehlgeschlagene Lesevorgänge; der letzte gute Wert blieb in Gebrauch |
| `metadata_refresh.failing_at_end` | bool | `true`, wenn der letzte Lesevorgang fehlschlug |
| `metadata_refresh.last_error` | string? | Der Text des letzten fehlgeschlagenen Lesevorgangs: Header, Datei und Grund, nie der Wert. `null`, bis einer fehlschlug; bleibt nach der Erholung |
| `closes` | object? | Wie die Verbindungen einer Suche geschlossen wurden: eine Zählung für die ganze Suche. `null` ohne Sender (`-fake`). Ein Lauf hat dieselben Zahlen in `connections`; die Läufe in `breakpoint.runs` tragen keine |
| `closes.closed_idle_ours` | int? | Verbindungen ohne Aufruf darauf, von unserem `app.idle_timeout` geschlossen; `null` — der Sender zählt nicht |
| `closes.closed_idle_peer` | int? | Verbindungen ohne Aufruf darauf, von der Gegenseite oder dem Netz geschlossen; `null` — der Sender zählt nicht |
| `closes.closed_busy` | int? | Verbindungen, die mit Aufrufen darauf geschlossen wurden; `null` — der Sender zählt nicht |
| `closes.peer_idle_min_us` | int? | Die kürzeste Leerlaufzeit ohne Aufrufe, nach der die Gegenseite eine Verbindung schloss, in ganzen Mikrosekunden; `null`, bis es so ein Schließen gab |
| `passport` | object? | Die Maschine und die Konfiguration, mit denen der Lauf gemacht wurde, um Läufe zu unterscheiden. Eine Suche hat ihn einmal auf oberster Ebene, ihre Läufe in `breakpoint.runs` nicht |
| `passport.config_sha256` | string | SHA-256 der Bytes der Konfigurationsdatei, wie gelesen, 64 Hexziffern |
| `passport.os`, `passport.arch` | string | `GOOS` und `GOARCH` des Generators, etwa `linux` und `amd64` |
| `passport.num_cpu` | int | Logische CPUs, die der Prozess des Generators sieht |
| `passport.gomaxprocs` | int | `GOMAXPROCS` beim Start |
| `passport.cpu_quota` | float? | Die CPU-Quote der cgroup in CPUs, wie gesetzt (`4`, `0.5`), nicht durch `gomaxprocs` gekappt; `null` — keine Quote oder nicht Linux |
| `passport.go_version` | string | Die Go-Version, mit der das Binary gebaut wurde |
| `passport.labels` | object | Die Labels, Schlüssel auf String; `{}` ohne welche |
| `sent` | int | Gemessene Aufrufe, außer `not_sent`. `unreachable` und `aborted` sind enthalten |
| `failed` | int | Aus `sent` — jeder Aufruf, der nicht erfolgreich war, außer `aborted` |
| `aborted` | int | Durch unser eigenes Anhalten abgeschnitten |
| `not_sent` | int | Das Timeout lief vor dem Senden ab: weder in `sent` noch in `failed` |
| `not_sent_generator`, `not_sent_stream`, `not_sent_connection` | int | `not_sent` nach Ursache: Der Generator war spät, kein freier Stream, keine bereite Verbindung. Zusammen ergeben sie `not_sent` |
| `warmup_sent`, `warmup_failed`, `warmup_not_sent` | int | Dasselbe für Aufrufe, die im ausgeschlossenen Fenster geplant waren (Anlauf und Aufwärmen) |
| `cap_hit` | object? | Die Grenze `-max-in-flight` wurde erreicht; `null` — wurde sie nicht |
| `cap_hit.at_us` | int | Wann |
| `cap_hit.unsent` | int | Aufrufe, die die Grenze abgewiesen hat. Immer `1`: Die erste Abweisung der Grenze stoppt den Lauf und macht ihn ungültig |
| `cap_hit.over_deadline` | int | Aufrufe in Flug, die in diesem Moment ihren Platz über ihre Deadline hinaus hielten |
| `start_lag` | object | Wie spät Aufrufe gegenüber dem Plan starteten |
| `start_lag.p99` | percentile? | p99 der Verspätung |
| `start_lag.max` | percentile? | Das Maximum, immer exakt; `null` ohne Aufrufe |
| `schedule` | object | Ob der Generator genau auf den Zeitpunkt jedes Aufrufs gewartet hat |
| `schedule.exact` | bool | `true` — hat er; die Liste unten ist leer |
| `schedule.not_exact_reasons` | []string | Warum nicht, in dieser Reihenfolge: `no_precise_sleep` (nur Linux hat einen Mikrosekunden-Sleep), `clock_step` (der Schritt beträgt 1 µs oder mehr; nicht das `clock_step` aus `invalid_reasons`, der Lauf wird dadurch nicht ungültig), `gomaxprocs`; `[]` wenn genau, nie `null` |
| `connections` | object? | Verbindungen; `null`, wenn der Sender sie nicht meldet |
| `connections.open` | int | Wie viele Verbindungen gleichzeitig Aufrufe trugen |
| `connections.reconnects` | int | Erfolgreiche Handshakes nach dem ersten |
| `connections.first_limit`, `connections.last_limit` | int? | `MAX_CONCURRENT_STREAMS` beim ersten und letzten Handshake; `null` — nicht angekündigt (`0` — null angekündigt). Bei mehreren Verbindungen immer `null`: jede hat eigene Limits |
| `connections.limit_changes` | int | Handshakes, die ein anderes Limit als das vorige ankündigten |
| `connections.resolved` | []string? | Die Adressen, für die das Ziel steht, in der Reihenfolge des Resolvers: alle, auch bei weniger Verbindungen. Eine IP-Adresse steht für sich; `null` bei einer Verbindung |
| `connections.in_flight_limit` | int? | Wie viele Aufrufe das Ziel gleichzeitig in Flug erlaubt: das Limit der einen Verbindung oder die Summe aller Limits; `null`, solange eine Verbindung keines angekündigt hat |
| `connections.per_connection` | []object? | Ein Objekt je Verbindung, in der Nummerierung des Berichtsblocks; `null` bei einer Verbindung |
| `connections.per_connection[].address` | string | Die Adresse der Verbindung |
| `connections.per_connection[].calls` | int | Der Verbindung zugewiesene Aufrufe, gesendet oder nicht, ohne Warm-up |
| `connections.per_connection[].failed` | int | Die Fehler der Verbindung: die Regel von `failed` des Laufs plus die Aufrufe, die nicht hinausgingen, weil die Verbindung nicht bereit war |
| `connections.per_connection[].stream_waited`, `connections.per_connection[].not_sent_stream` | int | Aufrufe der Verbindung, die auf einen freien Stream warteten: die nach dem Warten hinausgingen und die beim Warten ihr Zeitlimit erreichten |
| `connections.per_connection[].p99` | percentile? | p99 der Aufrufe der Verbindung; `null` ohne einen Aufruf mit Latenz |
| `connections.per_connection[].first_limit`, `connections.per_connection[].last_limit` | int? | Das Stream-Limit der Verbindung beim ersten und letzten Handshake; `null` — nicht angekündigt |
| `connections.per_connection[].limit_changes` | int | Handshakes der Verbindung, die ein anderes Limit als das vorige ankündigten |
| `connections.closed_idle_ours` | int? | Verbindungen ohne Aufruf darauf, von unserem `app.idle_timeout` geschlossen; `null` — der Sender zählt nicht |
| `connections.closed_idle_peer` | int? | Verbindungen ohne Aufruf darauf, von der Gegenseite oder dem Netz geschlossen; `null` — der Sender zählt nicht |
| `connections.closed_busy` | int? | Verbindungen, die mit Aufrufen darauf geschlossen wurden; `null` — der Sender zählt nicht |
| `connections.peer_idle_min_us` | int? | Die kürzeste Leerlaufzeit ohne Aufrufe, nach der die Gegenseite eine Verbindung schloss, in ganzen Mikrosekunden; `null`, bis es so ein Schließen gab |
| `client_waits` | object | Aufrufe, die auf Client-Seite über der Schwelle warteten, nach Ursache ([den Bericht lesen](../en/report.md#reading-the-report)) |
| `client_waits.generator_calls`, `client_waits.stream_calls`, `client_waits.connection_calls` | int | Alle solchen Aufrufe, gesendet oder nicht. Ein gesendeter Aufruf kann für mehrere Ursachen zählen |
| `client_waits.generator_tail_calls`, `client_waits.stream_tail_calls`, `client_waits.connection_tail_calls` | int | Nur im p99-Ende und unter den ungesendeten: Diese bestimmen `tail_wait_cause` |
| `generator_cpu` | object? | Wie viel der für LeetTest selbst verfügbaren CPU der Lauf belegte, sekundenweise; `null`, wenn die CPU-Zeit des Prozesses nicht gelesen werden konnte. Der Bericht druckt eine Zeile, wenn eine Sekunde ausgelastet ist |
| `generator_cpu.available_cores` | float | Wie viel CPU der Prozess nutzen darf: `GOMAXPROCS` oder das cgroup-Kontingent, wenn es kleiner ist |
| `generator_cpu.share` | float | CPU-Zeit geteilt durch Wanduhrzeit und `available_cores`, auf 2 Stellen gerundet, über die geplanten Sekunden nach dem Warm-up. Kann über 1 liegen: Zeit in Systemaufrufen läuft außerhalb der Ps |
| `generator_cpu.busy_seconds` | int | Wie viele dieser Sekunden einen `share` von 0.90 oder mehr haben (verglichen wird der gerundete Wert). `0`, wenn sie zusammen unter einer Sekunde liegen |
| `generator_cpu.first_busy_s` | int? | Die erste solche Sekunde ab Laufbeginn, das Warm-up zählt mit; `null`, wenn es keine gibt |
| `generator_cpu.seconds` | []float | Der Anteil jeder Sekunde ab Laufbeginn, Warm-up und Timeout-Ende eingeschlossen: so viele Einträge wie das längste `methods[].seconds`. `null` für eine Sekunde, die keine Messung abdeckt, und für eine letzte Sekunde unter einer halben, die mit der vorigen zusammen gezählt wird |
| `traffic` | object? | Nachrichtenkörper pro Sekunde des Sendefensters; `null` ohne Fenster |
| `traffic.sent_bits_per_second`, `traffic.received_bits_per_second` | float | Bit pro Sekunde, nicht skaliert: Anfragekörper nach Größe auf der Leitung, Antworten erfolgreicher Aufrufe vor dem Entpacken. Ohne HTTP/2-Frames, Header und TLS |
| `methods` | []object | Methoden, siehe unten |
| `scenarios` | []object | Szenarien des Laufs, siehe unten; ohne Szenarien ein leeres Array `[]`, nicht `null` |
| `flows` | []object | Die Flows des Laufs, einer pro Flow aus `load.flows`, mit den Zählern seiner Pools; ohne Flows ein leeres Array `[]`, nicht `null`. Werte aus Antworten stehen nicht darin (nicht veröffentlicht) |
| `flows[].name` | string | Name des Flows (nicht veröffentlicht) |
| `flows[].pools` | []object | Seine Pools (nicht veröffentlicht) |
| `flows[].pools[].name` | string | Name des Pools (nicht veröffentlicht) |
| `flows[].pools[].max_records` | int | Größe des Pools wie gesetzt (nicht veröffentlicht) |
| `flows[].pools[].consume` | bool | Ob jeder Eintrag nur einmal ausgegeben wird (nicht veröffentlicht) |
| `flows[].pools[].put` | int | Abgelegte Einträge (nicht veröffentlicht) |
| `flows[].pools[].taken` | int | Ausgegebene Einträge (nicht veröffentlicht) |
| `flows[].pools[].replaced` | int | In einem vollen Pool von neueren verdrängte Einträge (nicht veröffentlicht) |
| `flows[].pools[].empty` | int | Ticks eines Teils, die zu wenige Einträge fanden und nichts sendeten (nicht veröffentlicht) |
| `flows[].pools[].peak` | int | Das Maximum, das der Pool gleichzeitig hielt (nicht veröffentlicht) |
| `unchecked` | []object | Methoden, die über Reflection nicht geprüft werden konnten |
| `unchecked[].method` | string | Die Methode |
| `unchecked[].reason` | string | `reflection_off` oder `reflection_failed` |
| `unchecked[].error` | string | Text für Menschen, ändert sich mit grpc-go |
| `thresholds` | []object? | Urteile über die `pass`-Grenzen, ein Objekt je Grenze, alle mit denselben Schlüsseln; die, die nicht zu einer Grenze gehören, sind `null`. `null` — keine Grenzen gesetzt (keine leere Liste, die sich als „alles bestanden“ läse). Eine Suche schreibt es auf oberster Ebene |
| `thresholds[].method` | string? | Der Schlüssel der Zeile, die die Grenze beurteilt hat, mit führendem Schrägstrich, derselbe wie `methods[].method` dieser Zeile (`/pkg.Svc/Get (checkout, step 2)` für eine wiederholte Methode eines Szenarios); `null` — die Grenze einer Suche oder eines ganzen Durchlaufs |
| `thresholds[].scenario` | string? | Szenarioname, nur bei einer Grenze für den ganzen Durchlauf. (nicht veröffentlicht) |
| `thresholds[].key` | string | `p50`, `p90`, `p95`, `p99`, `p999`, `errors`, `held_rps` |
| `thresholds[].verdict` | string | `pass`, `fail`, `unknown` |
| `thresholds[].reason` | string? | Warum `unknown`, aus der Liste: `incomplete`, `invalid`, `few_observations`, `run_limit`, `generator`, `stream`, `client_errors`, `nothing_sent`, `censored`; `null` bei `pass` und `fail` |
| `thresholds[].limit_us` | int? | Eine Latenzgrenze, ganze Mikrosekunden; `null` bei den anderen Schlüsseln |
| `thresholds[].value` | percentile? | Das gemessene Perzentil, mit dem verglichen wurde; `null` — nicht gemessen, oder der Schlüssel betrifft nicht die Latenz |
| `thresholds[].limit_percent` | string? | Eine `errors`-Grenze, wie in der Konfiguration geschrieben, etwa `"0.5%"`; `null` bei den anderen Schlüsseln |
| `thresholds[].bad`, `thresholds[].bad_client`, `thresholds[].total` | int? | Der `errors`-Anteil: fehlgeschlagene Aufrufe (mit den mangels Verbindung nicht gesendeten), davon die, die nicht das Ziel entschieden hat, alle gezählten. `null` bei den anderen Schlüsseln und wenn kein einziger Aufruf gezählt wurde |
| `thresholds[].limit_rps`, `thresholds[].held_rps` | int? | Die Grenze einer Suche und was sie gehalten hat; `null` bei den anderen Schlüsseln |
| `notes` | []string | Die Hinweise des Berichts, Text für Menschen in ASCII; nicht auswerten |

### Methode: `methods[]`

`<category>` ist jede der vier Kategorien, die im JSON ein Objekt mit Antwortzeiten haben:
`request_error`, `overload`, `failure`, `bad_response` ([Kategorien](../en/report.md#reading-the-report)).
Die übrigen sind einfache Zähler.

| Feld | Typ | Bedeutung |
|---|---|---|
| `methods[].method` | string | Der Schlüssel der Zeile. Eine Methode, die im Lauf einmal vorkommt, ist der volle Methodenname; eine im Lauf wiederholte Methode ist `<Methode> (<Szenario>, Schritt <n>)`, `n` ab 1 gezählt. Der erste einfache Aufruf einer Methode wird als nackte Methode geschrieben, die folgenden als `<Methode> (call <k>)`, `k` ab 1 unter den einfachen Aufrufen |
| `methods[].grpc_method` | string | Der volle Name der gRPC-Methode, die die Zeile aufgerufen hat. Stimmt mit `methods[].method` überein, solange die Methode nicht wiederholt ist |
| `methods[].scenario` | string? | Das Szenario der Zeile; `null` bei einem einfachen Aufruf |
| `methods[].step` | int? | Die Nummer des Schritts im Szenario, ab 1; `null` bei einem einfachen Aufruf |
| `methods[].invalid_reason` | string? | Die Methode hat nichts über Last gemessen: `request_error`, `client_error`, `bad_response`, `mixed`; `null` — sie hat |
| `methods[].sent`, `methods[].failed`, `methods[].aborted`, `methods[].not_sent`, `methods[].not_sent_generator`, `methods[].not_sent_stream`, `methods[].not_sent_connection`, `methods[].warmup_sent`, `methods[].warmup_failed`, `methods[].warmup_not_sent` | int | Der Anteil der Methode an den gleichnamigen Feldern des Laufs |
| `methods[].rps` | float? | `sent/s`: gesendete Aufrufe geteilt durch die Sendezeit dieser Methode; `null` — keine Aufrufe |
| `methods[].timeout_us` | int | Das Timeout der Methode |
| `methods[].planned_rps_low`, `methods[].planned_rps_high` | int | Niedrigste und höchste geplante Rate des gemessenen Teils des Plans, nach dem ausgeschlossenen Fenster: Ein Aufruf mit Anlauf gibt sein `rps` zweimal |
| `methods[].planned_duration_us` | int | Wie lange die Methode gehen sollte, wie konfiguriert, der Anlauf eingeschlossen. `0` bei der Methode eines Szenario-Schritts (und `0` in `planned_rps_low`/`planned_rps_high`): sie hat keinen eigenen Plan, die Schritte stehen in `scenarios[].steps[].method` |
| `methods[].start_after_ns` | int | Verzögerung dieses Teils vor seiner ersten Phase in Nanosekunden; fehlt beim sofortigen Start. (nicht veröffentlicht) |
| `methods[].profile` | object? | Stufen des Aufrufs dieser Zeile (nicht veröffentlicht); `null` ohne `load.calls[].stages` |
| `methods[].profile.call_index` | int | Nummer des Aufrufs in der Konfiguration, ab 1 (nicht veröffentlicht) |
| `methods[].profile.stages` | []object | Ein Objekt je Stufe, der Reihe nach (nicht veröffentlicht) |
| `methods[].profile.stages[].index`, `scenarios[].profile.stages[].index` | int | Nummer der Stufe, ab 1 (nicht veröffentlicht) |
| `methods[].profile.stages[].start_us`, `scenarios[].profile.stages[].start_us` | int | Beginn ab Laufstart (nicht veröffentlicht) |
| `methods[].profile.stages[].duration_us`, `scenarios[].profile.stages[].duration_us` | int | Dauer (nicht veröffentlicht) |
| `methods[].profile.stages[].from_rps`, `scenarios[].profile.stages[].from_rps` | int | Geplante Rate am Anfang (nicht veröffentlicht) |
| `methods[].profile.stages[].to_rps`, `scenarios[].profile.stages[].to_rps` | int | Geplante Rate am Ende (nicht veröffentlicht) |
| `methods[].profile.stages[].planned`, `scenarios[].profile.stages[].planned` | int | Vollständig geplante Anfragen oder Durchläufe einschließlich Aufwärmphase (nicht veröffentlicht) |
| `methods[].profile.stages[].measured_planned`, `scenarios[].profile.stages[].measured_planned` | int | Geplante Takte ab Ende der Aufwärmphase; bei Aufwärmphase vorhanden, auch 0 (nicht veröffentlicht) |
| `methods[].profile.stages[].sent`, `scenarios[].profile.stages[].sent` | int | Gesendete gemessene Anfragen oder gestartete Durchläufe ohne Aufwärmphase (nicht veröffentlicht) |
| `methods[].profile.stages[].failed`, `scenarios[].profile.stages[].failed` | int | Davon fehlgeschlagen, ohne abgebrochene Ergebnisse (nicht veröffentlicht) |
| `methods[].profile.stages[].samples`, `scenarios[].profile.stages[].samples` | int | Latenzproben von Aufrufen oder ganzen Durchläufen hinter `p95_us` (nicht veröffentlicht) |
| `methods[].profile.stages[].p95_us`, `scenarios[].profile.stages[].p95_us` | int? | `null` ohne Messungen (nicht veröffentlicht) |
| `methods[].profile.stages[].p95_lower_bound`, `scenarios[].profile.stages[].p95_lower_bound` | bool | `true`: das p95 liegt über `p95_us` (nicht veröffentlicht) |
| `methods[].profile.stages[].state`, `scenarios[].profile.stages[].state` | string | `complete`, `partial` oder `pending` (nicht veröffentlicht) |
| `methods[].request_bytes` | object? | Der Anfragekörper, Mittel über die gemessenen Aufrufe, die hinausgingen; `null` ohne Kompression |
| `methods[].request_bytes.raw`, `methods[].request_bytes.wire` | float | Bytes vor der Kompression und auf der Leitung (ohne den 5-Byte-Rahmen) |
| `methods[].response_bytes` | float? | Antwortkörper, Mittel über die gemessenen erfolgreichen Aufrufe, nach dem Entpacken; `0` bei leeren Antworten, `null`, wenn keiner erfolgreich war |
| `methods[].warmup` | object? | Warm-up, getrennt vom Lauf gemessen; `null` ohne Beobachtung |
| `methods[].warmup.calls` | int | Beobachtungen hinter den Perzentilen (Erfolge und zeitüberschrittene oder abgebrochene Aufrufe als Untergrenzen), nicht die Zahl `warmup_sent` |
| `methods[].warmup.p50`, `methods[].warmup.p99` | percentile? | Latenz ab dem geplanten Zeitpunkt, `lower_bound` wie in `methods[].latency`; `p99` ist unter 100 Beobachtungen `null` |
| `methods[].warmup.response_bytes` | float? | Mittlerer Antwortkörper der Warm-up-Erfolge; `null`, wenn keiner erfolgreich war |
| `methods[].latency` | object | Latenz erfolgreicher Aufrufe, mit Timeouts und abgebrochenen Aufrufen als Untergrenzen. Ein `DEADLINE_EXCEEDED`, das das Ziel vor 90 % des Timeouts des Aufrufs geschickt hat, ist seine eigene Antwort: als gemessen aufgezeichnet, nicht als Grenze |
| `methods[].latency.min`, `methods[].latency.p50`, `methods[].latency.p90`, `methods[].latency.p95`, `methods[].latency.max` | percentile? | Minimum, Perzentile, Maximum |
| `methods[].latency.p99` | percentile? | p99 ist null, solange die Methode weniger als 100 Beobachtungen (`observations`) hat. Bei so wenigen Werten wäre p99 das Maximum. |
| `methods[].latency.p999` | percentile? | p99.9 nach derselben Regel; null, solange die Methode weniger als 1000 Beobachtungen (`observations`) hat, dann wäre p99.9 das Maximum |
| `methods[].p99_without_client_waits` | percentile? | p99 derselben Aufrufe ohne Wartezeiten auf Client-Seite; kann etwas zu niedrig ausfallen |
| `methods[].observations` | int | Beobachtungen hinter den Perzentilen von `latency` |
| `methods[].censored` | int | Davon ist nur eine Untergrenze bekannt |
| `methods[].invalid_latencies` | int | Als unmöglich verworfen (eine negative Latenz) — ein Zeichen für einen Fehler im Code, nicht im Ziel |
| `methods[].timed_out` | int | Ging raus und endete als Timeout: keine Antwort innerhalb des Timeouts, oder ein `DEADLINE_EXCEEDED` vom Ziel. Der Hinweis „got no answer" des Berichts zählt nur die erste Art |
| `methods[].timed_out_after_wait` | int | Aus `timed_out` — ging raus, als weniger als die Hälfte des Timeouts übrig war |
| `methods[].cut_off` | int | Ging raus und bekam keinen Status |
| `methods[].unreachable` | int | Hat das Ziel nie erreicht |
| `methods[].unclassified` | int | Der Sender gab keine Kategorie an — ein Defekt des Senders, keine Beobachtung des Ziels |
| `methods[].outside_timeline` | int | Nicht in `seconds`: Ein Zeitpunkt des Aufrufs passte nicht in die Zeitleiste |
| `methods[].<category>` | object | Antworten dieser Kategorie |
| `methods[].<category>.count` | int | Aufrufe darin |
| `methods[].<category>.p50`, `methods[].<category>.p90`, `methods[].<category>.p95`, `methods[].<category>.p99`, `methods[].<category>.max` | percentile? | Ihre Antwortzeit |
| `methods[].client_error` | int | Der Client verweigerte das Senden |
| `methods[].expect_failures` | []object | Fehlt ohne Prüfungen; `[]`, wenn keine gemessene Antwort eine Regel verletzt hat. Sortiert nach Feldpfad und Operator; Werte, Antwortinhalt und Regex-Muster werden nicht ausgegeben. (nicht veröffentlicht) |
| `methods[].expect_failures[].path` | string | Protobuf-Feldpfad (nicht veröffentlicht) |
| `methods[].expect_failures[].operator` | string | `equal`, `not_empty` oder `regex` (nicht veröffentlicht) |
| `methods[].expect_failures[].count` | int | Anzahl der gemessenen Antworten, die diese Regel verletzen; nicht als zusätzliche fehlgeschlagene Aufrufe zählen (nicht veröffentlicht) |
| `methods[].failure_codes` | []object | Fehlgeschlagene Aufrufe nach gRPC-Code |
| `methods[].failure_codes[].code` | string | Der kanonische Codename (`UNAVAILABLE`); die Liste kann wachsen |
| `methods[].failure_codes[].count` | int | Wie viele |
| `methods[].failure_codes[].from_target` | bool | `true` — das Ziel hat die Ablehnung geschickt: ein Status über die Leitung oder REFUSED_STREAM, `false` — der Client hat den Code gesetzt |
| `methods[].error_samples` | map | Die maskierten Beispiele je Fehlerkategorie (`request_error`, `overload`, `failure`, …), höchstens 3 je Kategorie, in der Reihenfolge der Annahme. `{}` ohne `-error-samples` und in einer Zeile ohne Beispiele. Ein Eintrag: `status` — der Codename wie in `failure_codes`, `null`, wenn es keinen gibt oder er kein gRPC-Code ist; `message` — `quota exceeded`, `invalid argument` oder `[masked]` (nicht veröffentlicht) |
| `methods[].slowest_calls` | []object | Fehlt ohne `-slowest-calls`, `[]`, wenn kein Aufruf die Bedingungen erfüllt. Bis zu 10 je Zeile, absteigend nach exakter Latenz; bei Gleichstand frühere Sendezeit, dann ID. Beispiele abgeschlossener Aufrufe, keine Perzentile; keine Bodies oder geheimen Header (nicht veröffentlicht) |
| `methods[].slowest_calls[].sent_at` | string | RFC 3339, UTC, mit bis zu 9 Nachkommastellen der Sekunden (abhängig von der Uhrauflösung): Annahme des Bodys zur Übertragung durch den Generator-Transport, nicht Ankunft beim Dienst (nicht veröffentlicht) |
| `methods[].slowest_calls[].latency_ns` | int | Exakte beobachtete clientseitige Dauer eines abgeschlossenen Aufrufs ab geplantem Tick in Nanosekunden, ohne Rundung auf Histogramm-Buckets; nicht die Verarbeitungszeit im Dienst (nicht veröffentlicht) |
| `methods[].slowest_calls[].category` | string | Kanonischer Kategoriename des abgeschlossenen Aufrufs, wie bei den übrigen Zählern (nicht veröffentlicht) |
| `methods[].slowest_calls[].request_id` | string | Vom Sender erzeugte ID: 32 kleingeschriebene Hexadezimalzeichen, exakt der gesendete Wert von `x-request-id` (nicht veröffentlicht) |
| `methods[].silent_from_s` | int? | Die Sekunde, ab der das Ziel keinen der gesendeten Aufrufe beantwortet hat; `null` — kein Schweigen |
| `methods[].silent_sent_rps` | int? | In der Sekunde davor gesendete Aufrufe (in der ersten, wenn das Schweigen dort beginnt) |
| `methods[].silent_planned_rps_low`, `methods[].silent_planned_rps_high` | int? | Die geplante Rate der Stufen in dieser Sekunde; `null` auch, wenn darin keine Stufe lief |
| `methods[].last_answer_at_us` | int? | Wann der letzte Aufruf rausging, den das Ziel beantwortet hat; `null` — es hat nie geantwortet |
| `methods[].dataset` | object? | Anfragedatei des Aufrufs oder Szenarioschritts; null, falls keine vorhanden. Für Schritte zählt die Abdeckung Zuordnungen zu ausgegebenen Iterationen, nicht erreichte Schritte. |
| `methods[].dataset.file` | string | Der Pfad, wie ihn die Konfiguration schreibt |
| `methods[].dataset.sha256` | string | SHA-256 der Datei, wie sie auf der Platte liegt, eine Byte-Order-Mark eingeschlossen, 64 Hexziffern |
| `methods[].dataset.records` | int | Anfragen in der Datei |
| `methods[].dataset.used` | int | Anzahl verschiedener mindestens einmal zugeordneter Datensätze. |
| `methods[].dataset.used_max` | int | Maximale Zahl der Zuordnungen eines Datensatzes; bei einer Suche vom ersten Suchschritt bis zum Ende dieses Laufs. |
| `methods[].dataset.order` | string | Reihenfolge oder Auswahlverteilung der Datensätze. |
| `methods[].dataset.seed` | int? | Seed einer zufälligen Auswahl, 0 bis 9007199254740991; null bei Dateireihenfolge. |
| `methods[].dataset.reuse` | bool | `false` — der Aufruf sendet jeden Datensatz höchstens einmal (`dataset_reuse: false`); sonst `true` |
| `methods[].templates` | object? | Die Templates des Aufrufs (`templates: true`); `null` — er hat keine. Ein Objekt, keine Liste. |
| `methods[].templates.placeholders` | []string | Die Platzhalter, die `data` benutzt, sortiert: `seq`, `uuid`. |
| `methods[].templates.last_seq` | int | Wie viele Anfragen des Aufrufs im Prozess an den Sender übergeben wurden, Anlauf und Aufwärmen eingeschlossen: die Nummer der letzten. In einer Suche zählt es die ganze Suche. |
| `methods[].seconds` | []object | Die Zeitleiste pro Sekunde, siehe unten |
| `methods[].windows` | []object | Der gemessene Teil des Laufs in höchstens 60 Fenstern, siehe unten; `[]`, wenn der Lauf keine hat (ein Schritt der Bruchpunkt-Suche, nichts gemessen oder die Methode liegt außerhalb der acht schnellsten geplanten — siehe `windows_omitted`). |
| `windows_omitted` | []string | Die Methoden, denen das Speicherlimit die Fenster nahm: ein Lauf fenstert nur die acht Methoden mit der höchsten geplanten Rate; leer, wenn nichts geschnitten wurde |
| `recovery` | object | Optionale clientseitige Erholungsbeobachtung; fehlt ohne `load.recovery`. Laufurteil und Exitcode bleiben unverändert (nicht veröffentlicht) |
| `recovery.call_index` | int | Index ab eins des ausgewählten ursprünglichen Aufrufs in `load.calls` (nicht veröffentlicht) |
| `recovery.method` | string | Methodenzeilenschlüssel wie in `methods[].method` (nicht veröffentlicht) |
| `recovery.spike_stage` | int | Index ab eins der ausgewählten konstanten Spitzenstufe (nicht veröffentlicht) |
| `recovery.window_us` | int | Konfigurierte Breite eines vollen Beobachtungsfensters in ganzen Mikrosekunden (nicht veröffentlicht) |
| `recovery.tolerance_percent` | string | Konfigurierter zulässiger p99-Anstieg als Prozentzeichenfolge (nicht veröffentlicht) |
| `recovery.baseline_samples` | int | Summe der einzeln nutzbaren erfolgreichen unzensierten Latenzmesswerte aus den null bis drei geplanten vollen Basisfenstern. Sie kann Messwerte aus unvollständigen oder sonst ungeeigneten Fenstern enthalten und größer als null sein, obwohl die zusammengefassten p99-Grenzen der Basis `null` sind (nicht veröffentlicht) |
| `recovery.baseline_p99_low_ns` | int? | Untere p99-Grenze der zusammengefassten Basis, um den beobachteten Uhrschritt erweitert, in ns; `null` ohne gültige Basisdaten (nicht veröffentlicht) |
| `recovery.baseline_p99_high_ns` | int? | Obere p99-Grenze der zusammengefassten Basis, um den beobachteten Uhrschritt erweitert, in ns; `null` ohne gültige Basisdaten (nicht veröffentlicht) |
| `recovery.spike_planned` | int | Anzahl geplanter Ticks in der gewählten Spitzenstufe (nicht veröffentlicht) |
| `recovery.spike_sent` | int | Anzahl der als gesendet gezählten Aufrufe aus diesen Ticks; nicht die Anzahl der Ankünfte beim Server (nicht veröffentlicht) |
| `recovery.spike_failed` | int | Fehlgeschlagene gesendete Aufrufe dieser Ticks, ohne abgebrochene Aufrufe (nicht veröffentlicht) |
| `recovery.post_tail_ns` | int | Dauer des ausgeschlossenen letzten Teilfensters nach der Spitze in ns (nicht veröffentlicht) |
| `recovery.status` | string | `confirmed`: zwei aufeinanderfolgende volle Fenster nachweislich in der Toleranz; `not_confirmed`: ausreichende Beobachtung ohne ein solches Paar; `insufficient_data`: keine verlässliche Entscheidung. Kein Urteil über das Ziel (nicht veröffentlicht) |
| `recovery.confirmation_us` | int? | Ende des zweiten aufeinanderfolgenden vollen Fensters nachweislich in der Toleranz, gemessen ab Spitzenende in ganzen Mikrosekunden; `null`, wenn nicht bestätigt. Nicht die erste schnellere Antwort (nicht veröffentlicht) |
| `recovery.reason` | string | Ursachencode: `invalid_run`, `generator_limited`, `clock_unreliable`, `baseline_incomplete`, `baseline_invalid`, `baseline_insufficient_samples`, `spike_incomplete`, `post_incomplete`, `post_invalid`, `post_insufficient_samples`, `threshold_uncertain`, `too_few_post_windows`, `no_confirmed_pair`, `confirmed_within_tolerance`, `first_two_within`. `first_two_within` bestätigt das Paar, aber keine sofortige Erholung (nicht veröffentlicht) |
| `recovery.windows` | []object | Geplante volle Beobachtungsfenster der Reihe nach, höchstens drei Basisfenster und 60 nach der Spitze; `[]`, wenn keine (nicht veröffentlicht) |
| `recovery.windows[].phase` | string | `baseline` oder `post` (nicht veröffentlicht) |
| `recovery.windows[].index` | int | Fensterindex ab eins innerhalb seiner Phase (nicht veröffentlicht) |
| `recovery.windows[].start_ns` | int | Geplanter Fensterbeginn relativ zum Beginn des Laufplans in ns; Ticks werden nach geplanter Zeit zugeordnet (nicht veröffentlicht) |
| `recovery.windows[].width_ns` | int | Geplante volle Fensterbreite in ns (nicht veröffentlicht) |
| `recovery.windows[].planned` | int | Anzahl geplanter Ticks im Fenster (nicht veröffentlicht) |
| `recovery.windows[].sent` | int | Als gesendet gezählte Aufrufe aus diesen geplanten Ticks (nicht veröffentlicht) |
| `recovery.windows[].failed` | int | Fehlgeschlagene gesendete Aufrufe aus diesen Ticks, ohne abgebrochene Aufrufe (nicht veröffentlicht) |
| `recovery.windows[].samples` | int | Anzahl unzensierter erfolgreicher Latenzmesswerte im Fenster (nicht veröffentlicht) |
| `recovery.windows[].p99_low_ns` | int? | Untere p99-Grenze, um den beobachteten Uhrschritt erweitert, in ns; `null` bei einem nicht geeigneten Fenster (nicht veröffentlicht) |
| `recovery.windows[].p99_high_ns` | int? | Obere p99-Grenze, um den beobachteten Uhrschritt erweitert, in ns; `null` bei einem nicht geeigneten Fenster (nicht veröffentlicht) |
| `recovery.windows[].quality` | string | `eligible`, `incomplete`, `invalid` oder `insufficient_samples`; ein geeignetes Fenster ist vollständig gültig abgedeckt, ohne Fehler und mit mindestens 1.000 erfolgreichen exakten Messwerten (nicht veröffentlicht) |
| `recovery.windows[].relation` | string? | `within`, wenn das ganze erweiterte p99-Intervall in der Toleranz liegt, `above`, wenn es nachweislich darüber liegt, sonst `uncertain`; `null` ohne geeignetes Fenster nach der Spitze und gültige Basisdaten (nicht veröffentlicht) |

### Sekunde: `methods[].seconds[]`

Die Zeitleiste deckt den ganzen Lauf ab, Aufwärmen eingeschlossen, bis zur letzten Sekunde, in der
etwas geschah. Anders als die Summen enthält sie jeden Aufruf. Zum Abgleich: `Σ begun` +
`outside_timeline` ist jeder Aufruf der Methode.

| Feld | Typ | Bedeutung |
|---|---|---|
| `methods[].seconds[].warmup` | bool | Die Sekunde beginnt im ausgeschlossenen Fenster (Anlauf und Aufwärmen). Endet das Fenster mitten in der Sekunde (`warmup: 1.5s`), ist diese Sekunde `true`, enthält aber sowohl Warm-up- als auch gemessene Aufrufe: `Σ succeeded` über die Sekunden mit `warmup: false` liegt um den gemessenen Teil dieser Sekunde unter der Summe |
| `methods[].seconds[].begun` | int | In dieser Sekunde begonnene Aufrufe |
| `methods[].seconds[].succeeded`, `methods[].seconds[].overload`, `methods[].seconds[].failure`, `methods[].seconds[].client_error`, `methods[].seconds[].bad_response`, `methods[].seconds[].request_error`, `methods[].seconds[].timed_out`, `methods[].seconds[].unreachable`, `methods[].seconds[].cut_off`, `methods[].seconds[].aborted`, `methods[].seconds[].unclassified` | int | In dieser Sekunde beendete Aufrufe, nach Kategorie |
| `methods[].seconds[].not_sent_generator`, `methods[].seconds[].not_sent_stream`, `methods[].seconds[].not_sent_connection` | int | Timeouts vor dem Senden, die in dieser Sekunde endeten, nach Ursache |
| `methods[].seconds[].in_flight` | int | Aufrufe in Flug am Ende der Sekunde |
| `methods[].seconds[].lag_calls`, `methods[].seconds[].lag_sum_us`, `methods[].seconds[].lag_max_us` | int | Über die in dieser Sekunde geplanten Aufrufe: Anzahl, Summe und Maximum der Startverspätung |
| `methods[].seconds[].observed_calls` | int | Davon die erfolgreichen |
| `methods[].seconds[].observed_lag_sum_us`, `methods[].seconds[].transport_wait_sum_us`, `methods[].seconds[].service_time_sum_us` | int | Über die erfolgreichen: Summe der Startverspätung, der Wartezeit vor dem Senden (Verbindung und Stream), der Zeit vom Senden bis zur Antwort. Zusammen — ihre Latenzen |
| `methods[].seconds[].planned_rps` | float | Die Rate, die der Plan in dieser Sekunde vorsah: Mittel über den Teil der Sekunde, den Plan und Senden abdeckten, auf 3 Stellen gerundet; `0`, wo der Plan schon vorbei war |
| `methods[].seconds[].scheduled_sent` | int | Für diese Sekunde geplante Aufrufe, die hinausgingen; nie gesendete zählen nicht |
| `methods[].seconds[].scheduled_failed` | int | Davon die gescheiterten, also weder in `succeeded` noch in `aborted` beendet. Nach der geplanten Sekunde gezählt, anders als die Kategoriefelder oben (nach der Sekunde des Endes); am Laufende noch fliegende Aufrufe fehlen, daher eine untere Grenze |

### Fenster: `methods[].windows[]`

Die Fenster schneiden den gemessenen Teil des Laufs, ab dem Ende des Aufwärmens, in Stücke von
`max(1 s, gemessen / 60)`, aufgerundet. Ein Aufruf gehört zum Fenster seiner geplanten Zeit, wann
immer er endete. Nur zur Anzeige: weder Summe noch Schwelle noch Urteil lesen sie, und ihr p50 und
p99 haben zwei signifikante Stellen, sie werden also nicht an der letzten Stelle mit den
Gesamtwerten verglichen. Das gedruckte `sent/s` ist die Rate nach unten abgeschnitten, nie aufgerundet:
eine Zeile behauptet keine Aufrufe, die nicht hinausgingen.

| Feld | Typ | Bedeutung |
|---|---|---|
| `methods[].windows[].start_us` | int | Beginn des Fensters in Mikrosekunden ab dem Ende des Aufwärmens. |
| `methods[].windows[].width_us` | int | Die vom Fenster abgedeckte Laufzeit: die geplante Breite, weniger beim letzten Fenster eines früher beendeten Laufs. |
| `methods[].windows[].sent` | int | Im Fenster geplante Aufrufe, die rausgingen, definiert wie `sent` der Methode. |
| `methods[].windows[].failed` | int | Davon die fehlgeschlagenen, definiert wie `failed` der Methode. |
| `methods[].windows[].p50_us`, `methods[].windows[].p99_us` | int? | Perzentile der Latenz des Fensters in Mikrosekunden; `null` in einem Fenster ohne Beobachtungen. |
| `methods[].windows[].p99_bound` | bool | Das p99 des Fensters ist eine Untergrenze: ein nicht beendeter Aufruf erreicht es. |

### Szenario: `scenarios[]`

Ein Objekt je Szenario. Gezählt wird in Iterationen: der Aufruf und die Schritte danach, ausgelöst von einem Takt des Zeitplans ([Szenario](#szenario-schritte-nach-dem-aufruf)). Die Methoden der Schritte stehen als gewöhnliche Methoden in `methods[]`, deshalb vergleicht `leettest compare` sie genauso.

| Feld | Typ | Bedeutung |
|---|---|---|
| `scenarios[].name` | string | Der Name aus `load.calls[].scenario`, wie geschrieben |
| `scenarios[].iterations` | int | Wie viele Iterationen beendet wurden; nicht die Zahl der Aufrufe |
| `scenarios[].categories` | object | Das Ergebnis jeder Iteration in einer der 11 Kategorien ([Kategorien](../en/report.md#reading-the-report), englisch); alle Schlüssel sind immer da, die Summe ist `iterations` |
| `scenarios[].categories.success`, `scenarios[].categories.request_error`, `scenarios[].categories.overload`, `scenarios[].categories.failure`, `scenarios[].categories.timed_out`, `scenarios[].categories.cut_off`, `scenarios[].categories.unreachable`, `scenarios[].categories.client_error`, `scenarios[].categories.bad_response`, `scenarios[].categories.aborted`, `scenarios[].categories.unclassified` | int | Wie viele Iterationen mit diesem Ergebnis endeten |
| `scenarios[].latency` | object | Latenz der Iteration: vom Takt des Zeitplans bis zum Ende des letzten Schritts |
| `scenarios[].latency.p50`, `scenarios[].latency.p99` | percentile? | Perzentile über `observations`; `lower_bound` wie bei `methods[].latency`: eine Iteration, die ein Timeout oder ein Stopp abbrach, dauerte mindestens so lange. Eine Iteration, deren späterer Schritt nie rausging, ist eine Untergrenze bis zu dem Moment, in dem der Schritt aufgab; ein nicht gesendeter erster Schritt wird nicht gemessen. Ein frühes `DEADLINE_EXCEEDED` vom Ziel ist seine eigene Antwort, gemessen, wie bei `methods[].latency`. `p99` ist `null` unter 100 Beobachtungen |
| `scenarios[].observations` | int | Iterationen mit einer Latenz |
| `scenarios[].censored` | int | Davon nur von unten bekannte |
| `scenarios[].steps` | []object | Die Schritte der Reihe nach, der erste ist der Aufruf selbst |
| `scenarios[].steps[].method` | string | Die Methode des Schritts, geschrieben wie `methods[].method` |
| `scenarios[].steps[].reached` | int | Iterationen, die den Schritt erreicht haben |
| `scenarios[].steps[].failed_here` | int | Davon die an diesem Schritt gescheiterten |
| `scenarios[].steps[].aborted_here` | int | Davon die an diesem Schritt abgebrochenen |
| `scenarios[].steps[].not_sent_here` | int | Davon die an diesem Schritt nicht gesendeten |
| `scenarios[].steps[].not_reached` | int | Iterationen, die den Schritt nicht erreicht haben: `reached` + `not_reached` = `iterations`, und `reached` des nächsten Schritts = `reached` minus die drei vorigen Zähler |
| `scenarios[].profile` | object | Optionales Stufenprofil ganzer Durchläufe; ohne Profil fehlt das Feld (nicht veröffentlicht) |
| `scenarios[].profile.call_index` | int | Nummer des ursprünglichen Aufrufs, ab 1 (nicht veröffentlicht) |
| `scenarios[].profile.stages` | []object | Gleiche Felder wie beim Methodenprofil, Raten und Zähler in Durchläufen; `sent` gestartete, `failed` gestartete ohne Erfolg/Abbruch (nicht veröffentlicht) |
| `scenarios[].profile.stages[].iterations` | int | Alle gemessenen Iterationsergebnisse der Stufe einschließlich eines ungesendeten ersten Schritts (nicht veröffentlicht) |

### Suche nach dem Bruchpunkt: `mode: "breakpoint"`

Die Suche schreibt ein anderes Objekt: `schema_version`, `leettest_version`, `target` und
`started_at` wie beim Lauf oben, die übrigen Felder eines gewöhnlichen Laufs stehen nicht auf der
obersten Ebene. Jeder Lauf liegt mit seinem vollständigen Bericht in `breakpoint.runs` ([die Suche](../en/report.md#breaking-point-search)).

| Feld | Typ | Bedeutung |
|---|---|---|
| `method` | string | Die Methode, die die Suche belastet hat |
| `breakpoint` | object | Ergebnis der Suche |
| `breakpoint.outcome` | string | Geschlossene Liste: `broke`, `broke_at_first`, `held_all`, `run_limit`, `stopped`, `invalid` |
| `breakpoint.held_rps` | int? | Die höchste Rate, die das Ziel gehalten hat; `null` — keine gehalten |
| `breakpoint.broke_rps` | int? | Die niedrigste Rate, bei der das Ziel brach oder ein Lauflimit die Suche stoppte; `null` — es brach nicht |
| `breakpoint.errors_limit` | string | Die Fehlergrenze der Suche als Prozent: standardmäßig `"1%"`. Eine Stufe brach darüber; `100%` — Fehler brechen keine Stufe |
| `breakpoint.why` | string? | Ursache des Laufs, der die Suche beendet hat, aus einer geschlossenen Liste: `errors`, `p99_limit`, `p99_vs_base`, `connection`, `no_recovery`, `generator`, `in_flight_cap`, `stream_limit`, `stream_wait`, `client_errors`, `clock_step`, `request_errors`; `null` — keine Ursache. `client_errors`: die Grenze wurde nur durch Fehler auf der Seite des Clients überschritten, die eigenen Fehler des Ziels liegen innerhalb davon; das Ergebnis ist `run_limit` |
| `breakpoint.stop_reason` | string? | Wer die Suche beendet hat: `dataset_exhausted` (eine Datei mit `dataset_reuse: false` war aufgebraucht), `seq_overflow` (ein `{{seq}}` passte nicht in sein Feld; nur in Builds, die neuer sind als das letzte Release), `requested` (vom Nutzer gestoppt); `null` — die Suche endete von selbst |
| `breakpoint.scenario` | string? | Name des gesuchten Szenarios; `null` — die Suche läuft über einen Aufruf |
| `breakpoint.rate_unit` | string | Was die Raten der Suche zählen: `iterations` — Iterationen eines Szenarios pro Sekunde, `calls` — Aufrufe pro Sekunde |
| `breakpoint.broke_step` | object? | Der Schritt, der im Lauf, der die Suche beendet hat, als erster brach; `null` — ein Aufruf oder kein Schritt benannt. `why` nennt die Ursache der ganzen Suche und `broke_step` den Schritt, der als erster an seinen eigenen Knick oder an Fehler stieß, daher können sie verschiedene Schritte nennen: bei `why: "errors"` und `broke_step.step: 1` konnte Schritt 1 am Knick brechen (sein p99 3,4-mal hoch, keine Fehler), während Schritt 3 der mit 7 % Fehlern ist |
| `breakpoint.broke_step.step` | int | Platz des Schritts im Szenario, ab 1: der Kopf ist 1 |
| `breakpoint.broke_step.method` | string | Methode der Zeile des Schritts, wie in `methods[].method` des Berichts des Laufs |
| `breakpoint.notes` | []string | Hinweise der Suche, Text für Menschen in ASCII; nicht auswerten |
| `breakpoint.runs` | []object | Alle Läufe der Reihe nach |
| `breakpoint.runs[].kind` | string | `step`, `repeat` oder `probe` |
| `breakpoint.runs[].planned_rps` | int | Geplante Rate des Laufs |
| `breakpoint.runs[].sent_rps` | int | Rate, mit der die Aufrufe tatsächlich hinausgingen: gehalten gilt nur, was gesendet wurde |
| `breakpoint.runs[].broken` | bool | `true` — der Lauf hat das Ziel gebrochen |
| `breakpoint.runs[].recovered` | bool? | Bei einem `probe`: das Ziel ist innerhalb des 1,5-Fachen des p99 der Basis zurück; bei `step` und `repeat` `null` |
| `breakpoint.runs[].why` | string? | Ursache des Laufs, dieselbe geschlossene Liste wie bei `breakpoint.why`; `null` — keine Ursache |
| `breakpoint.runs[].broke_step` | object? | Der Schritt, der in diesem Lauf als erster brach; `null` — ein Aufruf oder kein Schritt benannt |
| `breakpoint.runs[].broke_step.step` | int | Platz des Schritts im Szenario, ab 1: der Kopf ist 1 |
| `breakpoint.runs[].broke_step.method` | string | Methode der Zeile des Schritts |
| `breakpoint.runs[].report` | object | Vollständiger Bericht dieses Laufs, dasselbe Objekt wie das JSON eines gewöhnlichen Laufs (Felder oben) |

## Markdown-Zusammenfassung: `leettest summary` (nicht veröffentlicht)

### Methodennamen anzeigen

So zeigst du die RPC-Namen in einer Zusammenfassung für das Entwicklungsteam an:

```sh
leettest summary -method-names report.json
```

Nutze diese Option nur, wenn alle Leser der Zusammenfassung die Namen sehen dürfen. Bei einem fehlenden oder ungültigen Namen erscheint ein Strich. Die Grenzwerte verweisen weiterhin auf die Zeilennummern.

### Ohne Methodennamen (Standard)

`leettest summary report.json` liest einen `-json-file`-Bericht und gibt seine Markdown-Zusammenfassung
nach stdout — für die Seite des Build-Jobs selbst, wo sich ein Build-Log schwer liest. Die Datei ist das
einzige Argument; alles andere ist Exit-Code `1`, die Datei wird dann nicht gelesen.

| Exit-Code | Was passiert ist |
|---|---|
| `0` | Die Zusammenfassung wurde geschrieben, egal was der Bericht sagt: ein verfehlter Grenzwert oder ein ungültiger Lauf ist hier Text auf der Seite, keine Fehlermeldung |
| `1` | Die Datei war nicht lesbar oder ist kein UTF-8-JSON, das dieses LeetTest zusammenfassen kann (ein anderer `schema_version`, ein `mode` außer `run` oder `breakpoint`, ein Feld vom falschen Typ) |

Die Ausgabe ist deterministisch: dieselbe Datei ergibt immer dieselben Bytes. Sie enthält nur, was der
Bericht enthält — Methodennamen, Ziel, Notizen und sonstiger Freitext werden nie gedruckt, sodass außer
den Zahlen nichts vom Lauf auf die Seite gelangt. Ein der Zusammenfassung unbekannter Grundcode erscheint
als `unrecognized`; die Zusammenfassung erfindet keinen Grund. Meldungen nennen weder die Datei noch
ihren Inhalt.

## Berichte vergleichen: `leettest compare`

`leettest compare [Flags] vorher.json nachher.json` liest zwei `-json-file`-Berichte derselben Art —
zwei Suchen oder zwei Läufe — und gibt aus, was sich geändert hat. Flags können vor, zwischen oder nach den Dateien stehen. Beginnt ein Dateiname mit einem Bindestrich, steht davor `--`.

| Flag | Was es tut |
|---|---|
| `-max-capacity-drop` | Zwei Suchen: die Grenze für den Rückgang der Kapazität (`held_rps`) in Prozent der Kapazität „vorher“, zum Beispiel `10%`. Ohne sie wird die Kapazität ausgegeben, aber nicht beurteilt |
| `-max-p99-rise` | Zwei Läufe: die Grenze für den Anstieg des p99 jeder Methode in Prozent des p99 „vorher“, zum Beispiel `20%` |
| `-max-errors-rise` | Zwei Läufe: die Grenze für den Anstieg des Anteils fehlgeschlagener Aufrufe in Prozentpunkten, zum Beispiel `1%` |
| `-output` | Format des Berichts auf stdout: `text` (weggelassen) oder `json` für Skripte und CI. Jeder andere Wert — Code 1, die Dateien werden nicht gelesen |

Die Exit-Codes sind für beide Formate dieselben: `0` — innerhalb der Grenze oder keine Grenzen, `1` —
ein Bericht ließ sich nicht lesen oder die Flags passen nicht zusammen, `2` — die Berichte sind nicht
vergleichbar oder eine Grenze lässt sich nicht entscheiden, `4` — eine Grenze ist verletzt (auch wenn
daneben eine Prüfung steht, die sich nicht entscheiden lässt).

Der p99-Anstieg wird anhand der gedruckten `ns` berechnet und beurteilt — der Obergrenze des
Histogramm-Buckets, wie im Laufbericht; die Untergrenze des Buckets, gegen die feste Grenzen
(`pass`, `p99_limit`) verglichen werden, wird hier nicht substituiert. Die wahre p99-Differenz liegt
in [kleinster Wert „nachher“ − Obergrenze „vorher“, Obergrenze „nachher“ − kleinster Wert „vorher“],
wobei kleinster Wert und Obergrenze die Bucket-Ränder jedes p99 sind.

Den Block `scenarios` des Berichts liest `compare` nicht: Die Methoden der Schritte werden wie gewöhnliche Methoden verglichen.

## JSON des Vergleichs

`leettest compare -output json` schreibt auf stdout ein Objekt und einen Zeilenumbruch, sonst nichts;
bei Exit-Code 1 ist stdout leer. Exit-Codes und stderr sind dieselben wie beim Text. Im Objekt stehen
die eigenen Zahlen der Berichte und die Urteile; einen Änderungsprozentsatz enthält es nicht — das
Skript rechnet ihn selbst aus den Werten. Der Grund eines `unknown` ist ein Wert aus einer
geschlossenen Liste in `checks[].reason`, und `why` sind dieselben Worte, die der Text ausgibt.

Methodennamen sind auf zwei Arten geschrieben. In `differences` und im Text steht die Methode ohne
führendes `/` (`pkg.Svc/Do`). In `checks[].method` steht der Name wie im Bericht: bei einem Lauf mit
führendem `/` (`/pkg.Svc/Do`), bei einer Suche ohne.

Ein Feld, das es für die Art der Prüfung nicht gibt, ist `null`: bei `capacity` sind `*_p99` und
`*_errors` leer, bei `p99` die übrigen. Ein Urteil gibt es nur, wenn die Prüfung eine Grenze hat.

| Feld | Typ | Bedeutung |
|---|---|---|
| `schema_version` | int | Version des Schemas, derzeit `1` |
| `mode` | string | Immer `"compare"` |
| `compared_mode` | string | Art der verglichenen Berichte: `"run"` oder `"breakpoint"` |
| `leettest_version` | string | Version von LeetTest, das verglichen hat (nicht die der Berichte) |
| `base`, `new` | object | Der Bericht „vorher“ und der Bericht „nachher“ |
| `base.path`, `new.path` | string | Pfad zur Datei, wie auf der Kommandozeile angegeben |
| `base.name`, `new.name` | string | Name des Berichts; ein leerer bleibt `""` |
| `base.started_at`, `new.started_at` | string | Beginn, wie im Bericht |
| `base.leettest_version`, `new.leettest_version` | string | Version von LeetTest, das den Bericht geschrieben hat |
| `base.labels`, `new.labels` | map | Labels des Passes; `{}` ohne Pass oder ohne Labels |
| `comparable` | bool | `true` — die Berichte unterscheiden sich in nichts, was sie unvergleichbar macht, und die Läufe haben eine gemeinsame Methode |
| `differences` | []object | Was die Berichte unvergleichbar macht, in der Reihenfolge des Vergleichs; `[]`, wenn nichts |
| `differences[].field` | string | Name des Feldes wie in der Zeile `differs:` (`target`, `method`, `leettest_version`, `passport.config_sha256`, `schedule`, `methods`, `dataset <Methode>`). Fehlt der Pass — `passport` |
| `differences[].base` | string | Wert „vorher“; `none` — kein `dataset`, kein Pass oder kein `schedule` im Bericht |
| `differences[].new` | string | Wert „nachher“; bei `passport` — `present` dort, wo ein Pass da ist |
| `verdict` | string? | Das schlechteste Urteil der Prüfungen mit Grenze: `fail`, sonst `unknown`, sonst `pass`; `null` — keine Grenze gesetzt |
| `checks` | []object | Prüfungen in der Reihenfolge des Textes: bei einer Suche eine (`capacity`), bei einem Lauf für jede gemeinsame Methode in der Reihenfolge „vorher“ erst `p99`, dann `errors`; `[]`, wenn es nichts zu vergleichen gibt |
| `checks[].method` | string | Methode der Prüfung, die Namen siehe oben |
| `checks[].key` | string | `capacity`, `p99` oder `errors` |
| `checks[].base_capacity`, `checks[].new_capacity` | object? | Kapazität der Suche; `null` — nicht gemessen oder eine andere Art der Prüfung |
| `checks[].base_capacity.rps`, `checks[].new_capacity.rps` | int | Kapazität in rps |
| `checks[].base_capacity.bound`, `checks[].new_capacity.bound` | string | `exact` — die Suche brach, `rps` ist die höchste gehaltene Rate; `lower` — endete vor dem Bruch, die Kapazität ist mindestens `rps`; `upper` — brach auf der ersten Stufe, die Kapazität liegt unter `rps` |
| `checks[].base_outcome`, `checks[].new_outcome` | string? | `breakpoint.outcome` der Suche; nur bei `capacity` |
| `checks[].base_p99`, `checks[].new_p99` | object? | p99 der Methode — dasselbe Objekt wie `latency.p99` des Laufberichts; `null` — zu wenige Messungen oder eine andere Art der Prüfung |
| `checks[].base_p99.us`, `checks[].new_p99.us` | int | p99 in ganzen Mikrosekunden |
| `checks[].base_p99.ns`, `checks[].new_p99.ns` | int | p99 in ganzen Nanosekunden; der Anstieg wird danach berechnet. Bei einem Bericht ohne `ns` — `us` × 1000 |
| `checks[].base_p99.lower_bound`, `checks[].new_p99.lower_bound` | bool | `true` — das Ende der Verteilung stieß ans Timeout, der wahre p99 ist größer |
| `checks[].base_errors`, `checks[].new_errors` | object? | Anteil fehlgeschlagener Aufrufe der Methode in Teilen; `null` — eine andere Art der Prüfung |
| `checks[].base_errors.bad`, `checks[].new_errors.bad` | int | Alle fehlgeschlagenen Aufrufe und die von der Verbindung verlorenen |
| `checks[].base_errors.bad_client`, `checks[].new_errors.bad_client` | int | Der Teil von `bad`, der nichts über das Ziel sagt: abgelehnte Anfragen, Client-Fehler, unsere `bad_response` |
| `checks[].base_errors.total`, `checks[].new_errors.total` | int | Gesendete und von der Verbindung verlorene Aufrufe; `0` bleibt `0` |
| `checks[].limit_percent` | string? | Grenze der Prüfung, wie im Flag geschrieben (`"20%"`); `null` — keine Grenze gesetzt |
| `checks[].verdict` | string? | `pass`, `fail` oder `unknown`; `null` — keine Grenze |
| `checks[].reason` | string? | Nur bei `unknown`, ein Wert aus der Liste unten; sonst `null` |
| `checks[].why` | string? | Nur bei `unknown`: dieselben Worte, die der Text nach `unknown, ` ausgibt; nicht auswerten |

Die Gründe für `unknown` sind eine geschlossene Liste; von den ersten sechs gewinnt der erste, der
passt:

- `not_comparable` — die Berichte sind nicht vergleichbar, die Zahlen werden nicht gegenübergestellt;
- `method_invalid` — die Methode einer Seite ist ungültig;
- `invalid` — der Lauf einer Seite ist ungültig;
- `incomplete` — der Lauf einer Seite ist nicht zu Ende gekommen;
- `generator` — eine Seite wurde vom Generator selbst gebremst;
- `stream` — eine Seite wurde von der Stream-Grenze gebremst;
- `few_observations` — zu wenige Messungen für den p99;
- `base_zero` — die Basis ist null (p99 0 µs oder Kapazität 0 rps), einen Anteil davon gibt es nicht;
- `censored` — der p99 stieß ans Timeout und entscheidet die Grenze nicht;
- `nothing_sent` — auf einer Seite wurde nichts gesendet;
- `client_errors` — die Fehler des Clients selbst entscheiden;
- `not_measured` — die Kapazität einer Seite ist nicht gemessen;
- `broke_at_first` — die Suche brach auf der ersten Stufe, ein Rückgang ist nicht zu sehen;
- `lower_bound` — die Suche endete vor dem Bruch, die Kapazität ist eine Untergrenze.

## Verbindungszahlen vergleichen: `leettest compare-connections` (nicht veröffentlicht)

Vergleichen Sie gespeicherte, getrennte Läufe desselben Experiments:

```sh
leettest compare-connections -min-p99-improvement 5% -output json one.yaml one.json two.yaml two.json four.yaml four.json
```

Flags stehen zuerst. Jedes Paar besteht aus der ursprünglichen Konfiguration und ihrem eigenen gespeicherten `-json-file`-Bericht. Die explizite Schwelle liegt über 0% und unter 100% und hat höchstens drei Nachkommastellen. Standardausgabe ist Text. Der Befehl arbeitet offline: Er kontaktiert kein Ziel, startet keinen Lasttest, liest keine referenzierten Datendateien und ändert den normalen `leettest compare` nicht.

Die Konfigurationsbytes müssen zu `passport.config_sha256` des jeweiligen Berichts passen; die geparsten Konfigurationen müssen bis auf `app.connections` übereinstimmen. Die erste Version unterstützt genau eine Unary-Methode mit konstanter Rate und Reflection (Ramp und Warm-up sind erlaubt), ohne Profile, Szenarien, Flows, Suche, Recovery, Datensätze, Templates, DNS- oder Metadaten-Refresh, externe Deskriptor-/Zertifikatsdateien oder Metadaten-Ersetzungen. Konfigurationen dürfen höchstens 1 MiB und Berichte höchstens 64 MiB groß sein. Verschiedene Verbindungszahlen und getrennte Läufe sind erforderlich; konfigurierte und geöffnete Verbindungen müssen übereinstimmen, ohne Reconnects. Ziel, Version, Maschinenmerkmale des Passes und In-flight-Limit müssen gleich sein. Es zählen nur vollständige, gültige Läufe mit exaktem Zeitplan, allen erfolgreich gesendeten geplanten Takten und genügend exakten, nicht zensierten p99-Beobachtungen. Die gespeicherten Laufintervalle dürfen sich nicht überschneiden, auch unter Berücksichtigung der möglichen 999 ns Abschneidung in duration_us. Die Dauer muss den letzten geplanten Takt abdecken und genügend gemessene Takte müssen die Untergrenzen der p50- und p99-Histogramm-Buckets vor dem möglichen Laufende erreichen können, nach der exakten Ramp-/Warm-up-Grenze. Das ist eine notwendige Rangbedingung, keine Rekonstruktion einzelner Latenzen. Der gespeicherte p50 muss konsistent sein und der Uhrschritt der üblichen Viertel-p50-Grenze entsprechen. Fehlende, mehrdeutige, nicht unterstützte oder ungültige Daten machen die gesamte Beobachtung unbekannt; sie werden nicht stillschweigend entfernt.

Die Punkte werden nach Verbindungszahl sortiert. Die Verbesserung von a nach b ist (p99(a) − p99(b)) / p99(a); Erreichen der Schwelle zählt als Verbesserung. Ein Plateau wird nur beobachtet, wenn die p99-Werte einer Zahl und mindestens zweier höherer getesteter Zahlen paarweise in beide Richtungen strikt innerhalb der Schwelle liegen. Eine erhebliche Verschlechterung ist kein Plateau. Die Entscheidung verwendet ganze Nanosekunden und exakte Brüche, die angezeigten Prozentwerte werden auf drei Dezimalstellen gerundet. Zwei verwendbare Zahlen reichen zum Paarvergleich, nicht zum Plateau.

JSON gibt ein Objekt aus: `schema_version: 1`, `mode: compare_connections`, `outcome` (`observed_plateau`, `no_plateau_observed` oder `unknown`), `min_p99_improvement`, nullable `plateau_connections`, `points` (Eingabepaar, Verbindungen, p99 in ns, Beobachtungen, Grund bei nicht verwendbarem Punkt), benachbarte `pairs` (von, bis, p99-Verbesserung in Prozent, Beobachtung), Grund bei Unklarheit und Hinweis. Exit 0: Beobachtung entschieden, auch ohne beobachtetes Plateau; Exit 2: unbekannt; Exit 1: Bedien- oder Schreibfehler.

Dies ist nur eine Beobachtung auf Client-Seite bei getesteter Last und Verbindungszahl. Load Balancer oder DNS können verschiedene Verbindungen auf unterschiedliche Backends leiten. Wiederholen Sie das Experiment zur Prüfung von Schwankungen; ein Plateau beweist weder einen Serverengpass oder Kapazitätsgrenze noch eine optimale Verbindungszahl.

## Schema prüfen: `leettest inspect` (nicht veröffentlicht)

`leettest inspect [Flags]` liest ein Schema und druckt seine Methoden oder eine Methode mit ihren Typen.
Der Befehl ruft nichts auf: weder Service-Methoden noch den Lastgenerator; er schreibt keine Konfiguration.
Es gibt genau eine Schema-Quelle: wiederholbares `-proto` (mit optionalem wiederholbarem `-import-path`),
oder ein `-protoset`, oder ein `-target` für Reflection. Quellen lassen sich nicht mischen, ein implizites
`-target` gibt es nicht.

| Flag | Wirkung |
|---|---|
| `-proto` | Eine `.proto`-Datei; für mehrere wiederholen. Importe werden in `-import-path` gesucht, Dienste importierter Dateien erscheinen ebenfalls in der Liste (nicht veröffentlicht) |
| `-import-path` | Verzeichnis, in dem Importe gesucht werden; für mehrere wiederholen. Für `google/protobuf/…` ist kein Pfad nötig (nicht veröffentlicht) |
| `-protoset` | Deskriptor-Set, wie `protoc --include_imports --descriptor_set_out` es schreibt (nicht veröffentlicht) |
| `-target` | Adresse eines gRPC-Dienstes für Reflection; nur Reflection-RPCs, Service-Methoden werden nicht aufgerufen (nicht veröffentlicht) |
| `-tls` | TLS für `-target`, Mindestversion 1.2; ohne `-tls` ist die Verbindung unverschlüsselt. Nur mit `-target` (nicht veröffentlicht) |
| `-method` | Eine Methode `package.Service/Method`: Signatur und erreichbare Typdefinitionen statt der Liste (nicht veröffentlicht) |

Ohne `-method` wird jede Methode in einer Zeile in lexikalischer Reihenfolge des vollen Namens gedruckt:
`package.Service/Method Eingang -> Ausgang Art`, wobei Art `unary`, `server-streaming`, `client-streaming`
oder `bidirectional` ist. Ein leeres Schema druckt `no methods found`. Reflection-Dienste
(`grpc.reflection.v1.ServerReflection`, `grpc.reflection.v1alpha.ServerReflection`) erscheinen nicht in der Liste.

Mit `-method` werden die Signatur und die Definitionen aller erreichbaren Typen gedruckt: Typen nach vollem
Namen, Felder nach Nummer (Nummer, Proto-Name, JSON-Name, Typ, Wiederholung, Pflicht, explizite Präsenz,
Mitgliedschaft in einem echten oneof). Maps werden als `map<Schlüssel, Wert>` ohne synthetischen
Entry-Eintrag gedruckt; Enums in Deklarationsreihenfolge einschließlich Aliase. Jeder Typ wird einmal
definiert; Zyklen und gemeinsame Typen erscheinen als Verweise. `google.protobuf.Any` wird nicht aufgelöst.
Kommentare, Standardwerte und Custom Options werden nicht gedruckt.

Exit-Codes: `0` — vollständiges Ergebnis, `1` — Fehler (unbekannte Methode, ungültiger Name, fehlender
Import, Reflection ausgeschaltet, Timeout, Schreibfehler); bei einem Fehler ist stdout leer, die Diagnose
steht in stderr. Die Reflection-Suche ist auf 3 Sekunden begrenzt, wie bei `init`.

## Erholung nach einer Lastspitze (noch nicht veröffentlicht)

Beobachten Sie genau einen lokalen unären Aufruf mit Lastprofil, ohne Rückschlüsse auf den Serverzustand. Alle vier Felder des optionalen Blocks sind erforderlich:

    load:
      recovery: {call_index: 1, spike_stage: 2, window: 10s, tolerance_percent: 25%}

Aufrufe und explizite Stufen werden ab eins gezählt. Direkt vor und nach der Spitze liegt dieselbe positive konstante Rate; die Spitzenrate ist höher und konstant. Das Fenster ist eine positive Dauer in ganzen Mikrosekunden; die Toleranz ist eine Zeichenfolge von 0% bis 999999.999% mit höchstens drei Nachkommastellen. Höchstens 60 volle Fenster nach der Spitze; zur Bestätigung braucht es drei volle Basisfenster und zwei folgende Fenster mit je mindestens 1000 erfolgreichen exakten Messwerten. Fehlende Daten lösen keine zusätzliche Last aus. Nicht mit ramp, warmup, breakpoint, flows, Szenarien, real, -fake, -dry-run oder -repeat größer als 1 kombinieren. Die bestehenden pass-Regeln und Exitcodes bleiben gleich.

Alle konfigurierten Methoden, nicht nur der beobachtete Aufruf, müssen anhand lokaler `.proto`-Dateien, eines Protosets oder der Serverreflexion als unär erkannt werden. Bei einer nicht aufgelösten Methode oder einer Streaming-Methode wird der Lauf abgelehnt, statt nur zu warnen. Ohne lokales Schema bleibt `check` eine partielle Offline-Prüfung.

Konfiguration offline prüfen: `leettest check -c examples/recovery.yaml`. Starten Sie Ihren eigenen lokalen Referenzstand, dann `leettest -c examples/recovery.yaml -output json`. Das Beispiel hält 200 Anfragen/s, steigt auf 500 und kehrt zu 200 zurück; es ändert nicht die Serverlatenz. Die Referenz kann ohne Verlangsamung bleiben. Keine dieser Raten für ein nicht genehmigtes Ziel verwenden.

### Zwei Anfragegrößen bei derselben Rate (noch nicht veröffentlicht)

Führen Sie zwei getrennte Läufe aus, statt in einem Dataset verschiedene Größen zu mischen. Die folgenden Befehle senden aus dem Wurzelverzeichnis des Repositorys bei laufendem lokalem Referenzstand in jedem Lauf 100 Anfragen pro Sekunde. Die Methode `Transfer` liefert stets dieselbe Antwort: Eine größere Anfrage vergrößert die Antwort also nicht gleichzeitig.

```sh
dir=$(mktemp -d)
cp examples/wallet.protoset "$dir/"
cat > "$dir/small.yaml" <<'YAML'
app:
  target: {ip: 127.0.0.1, port: 50051}
  tls: false
  protoset: wallet.protoset
load:
  calls:
    - method: wallet.v1.WalletService/Transfer
      rps: 100
      duration: 10s
      timeout: 1s
      data: {from: aaa}
YAML
sed 's/from: aaa/from: aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/' "$dir/small.yaml" > "$dir/large.yaml"
leettest -plain -c "$dir/small.yaml" -json-file "$dir/small.json" &&
  leettest -plain -c "$dir/large.yaml" -json-file "$dir/large.json" &&
  leettest compare-payloads "$dir/small.yaml" "$dir/small.json" "$dir/large.yaml" "$dir/large.json"
```

Nur der letzte LeetTest-Befehl arbeitet offline. Er gibt die Größe des **konfigurierten unkomprimierten Protobuf-Anfragekörpers** (hier 5 B und 34 B), den gemessenen exakten p99 und die Anzahl fehlgeschlagener und gesendeter Aufrufe aus. Dateinamen, Zugangsdaten und Feldwerte werden nicht ausgegeben. Ein Latenzunterschied ist eine Beobachtung, kein Beweis dafür, dass die Anfragegröße ihn verursacht hat.

Bewahren Sie beide ursprünglichen YAML-Dateien, beide JSON-Berichte und das unveränderte lokale Protoset auf. Jeder Bericht muss zum SHA-256 seiner eigenen YAML-Datei passen; die Berichte belegen nicht, welches Protoset zum Zeitpunkt des Laufs verwendet wurde. Bei gzip muss außerdem die beobachtete mittlere unkomprimierte Anfragegröße mit der jeweils konfigurierten Größe übereinstimmen. Ohne gzip wird die Größe rekonstruiert, nicht auf der Leitung gemessen.

Der Befehl unterstützt einen unären Aufruf mit konstanter Rate und genau einem nicht wiederholten Feld der obersten Ebene vom Typ `string` oder `bytes` (eindeutiger Proto-Feldname). Well-known-Eingabenachrichten aus `google.protobuf.*` werden nicht unterstützt. Verwenden Sie vollständige Berichte im aktuellen JSON-Format von LeetTest; abweichend geschriebene JSON-Schlüssel, fehlende Pflichtfelder und widersprüchliche Zähler werden abgelehnt. Zulässig sind nur die oben gezeigten Schlüssel und optional `app.compression: gzip`; TLS und Timeout können weggelassen werden. Bis auf den Feldwert müssen die Konfigurationen übereinstimmen. Das Protoset muss als reguläre Datei mit der Endung `.protoset` neben seiner Konfiguration liegen. Größenlimits: 1 MiB je Konfiguration, 8 MiB je Protoset und 32 MiB je Bericht. Fehlende Präzision, unterschiedliche aufgezeichnete Einstellungen oder Maschinenpässe, unvollständige Aufrufzahlen, ungültige oder überlappende Läufe, ein nicht exakter Zeitplan und zu wenige Messwerte führen zu einem Fehler statt zu einem Vergleich. Ein exakter Zeitplan erfordert derzeit Linux; gleiche Pässe belegen nicht, dass die physischen Hosts oder die Bedingungen am Ziel identisch waren. Das gewöhnliche `leettest compare` lehnt weiterhin unterschiedliche Konfigurations-Hashes ab.
