# Was LeetTest nicht tut und wo seine Zahlen nicht mehr tragen

[← Zur Dokumentation](README.md)

> Übersetzt aus [docs/en/limitations.md](../en/limitations.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

LeetTest sieht nur die Clientseite: seine eigene Maschine (den Generator) und die Antworten. Die
Ressourcen des Dienstes kennt und errät es nicht. Hier steht, wann die Zahlen des Berichts nicht vom
Dienst handeln und was LeetTest noch nicht kann.

## Wo die Zahlen nicht mehr vom Dienst handeln

- **Die CPU des Generators.** Der Generator braucht CPU, damit die Aufrufe nach Plan rausgehen.
  Reicht sie nicht (wenige Kerne, `GOMAXPROCS`, CPU-Quota des Containers), starten die Aufrufe
  später als geplant, und diese Zeit steckt in der Latenz. Hat die Verspätung des Generators den
  p99-Schwanz entschieden, ist der Lauf ungültig (`generator_late`, Exit-Code 2); der Bericht nennt
  die Methoden und rät daneben, dem Generator mehr CPU zu geben, das Tempo zu senken oder sie auf
  mehrere Maschinen zu verteilen. Eine Methode wird ab 100 Beobachtungen beurteilt; bei weniger ist
  p99 das Maximum, der Lauf bleibt gültig, mit Hinweis. Eine p99-Verschiebung unter 10 % ist kein
  Urteil, sondern ein Hinweis mit der Zahl. Die Suche nach dem Bruchpunkt bekommt dieses Urteil
  nicht: ihre Stufen haben die eigene Ursache `generator`. Der Laufpass zeigt CPU-Anzahl,
  `GOMAXPROCS` und die Quota. Der Bericht nennt die Grenze, an die der
  Generator gestoßen ist (`GOMAXPROCS`, CPU-Quota, die CPU selbst oder der Zeitplan), oder sagt, dass
  er keine nennen kann; außerdem ist der Lauf ungültig, wenn der Generator 1 % oder mehr der Aufrufe
  einer Methode nicht gesendet hat.
- **Der Zeitplan unter Linux und unter Windows.** Der exakte Aufrufplan gilt nur unter Linux. In
  einem Container mit einer CPU-Quota unter zwei Kernen sind seltene Startverspätungen bis zur
  Länge der Quota-Periode (meist 100 ms) möglich; der Bericht zeigt sie. Unter Windows tickt die
  Uhr in Schritten von etwa 0,5 ms, und ein Lauf gegen einen schnellen Dienst wird für ungültig
  erklärt (`clock_step`, Exit-Code 2): Die Uhr ist gröber als ein Viertel des p50, oder der Schritt
  ist im Lauf auf 1 µs oder mehr gewachsen. Messen Sie von Linux aus, neben dem Ziel.
- **Eine Verbindung, die ohne RST zurückgesetzt wird.** Ein NAT oder eine Firewall kann eine
  leerlaufende Verbindung still vergessen: Der Client erfährt es erst beim nächsten Aufruf, und der
  sieht aus wie `timed_out`, nicht wie ein Schließen. Die Abhilfe ist
  `app.idle_timeout` unter dem Leerlauf-Limit auf ihrem Weg; der Bericht
  zählt die Schließungen, die der Client gesehen hat (die Zeile `closed with no call on it:`), und
  eine still vergessene Verbindung ist nicht darunter.
- **Eine seltene falsche Schließungsursache.** Wenn `app.idle_timeout`
  eine leerlaufende Verbindung schließt und der erste Aufruf auf der neuen stirbt, bevor seine Header
  rausgehen — zum Beispiel läuft die Deadline beim Verbinden ab —, dann kann das spätere Schließen der
  Verbindung durch das Ziel (ein GOAWAY ohne offene Aufrufe) in der Zeile `closed with no call on it:`
  als von unserem Timer geschlossen landen, obwohl das Ziel sie geschlossen hat. Der Fall ist selten:
  Latenz und Urteil bewegen sich nicht, nur die Schließungsursache lügt.
- **Das Netz zwischen Generator und Ziel.** Alles dazwischen geht in die Latenz ein und sieht aus
  wie die Zeit des Ziels. Die Netzverzögerung kennt das Werkzeug nicht gesondert und fällt darüber
  kein Urteil. Die Portweiterleitung von Docker Desktop fügt Verzögerung hinzu: auf unserem
  Teststand war p99 bei 1000 RPS über die Portweiterleitung höher als innerhalb des Docker-Netzes
  (der Lauf — [Messungen](../measurements.md)).
- **Ein L4-Balancer.** Standardmäßig läuft die ganze Last über eine Verbindung, und die landet auf
  einem Backend: hinter einem L4-Balancer (ClusterIP in Kubernetes, NLB) und auch dann, wenn der DNS
  mehrere Adressen zurückgibt. „Hält X nicht“ betrifft dann dieses Backend, nicht den Dienst, und
  der Bericht zeigt das nicht. Um mehrere zu belasten, setzen Sie `app.connections`: Der Bericht
  zeigt dann eine Zeile je Verbindung. Ein L7-Balancer, der einzelne Anfragen verteilt (Envoy,
  gRPC-Ingress), verteilt auch eine einzelne Verbindung.
- **Die Stream-Quota des Ziels.** Das Ziel gibt an, wie viele Aufrufe gleichzeitig auf einer
  Verbindung laufen dürfen (`MAX_CONCURRENT_STREAMS`). Ein Aufruf, für den kein Stream frei war,
  wartet beim Client, und diese Wartezeit geht in die Latenz ein. Ist der Grund für den Schwanz,
  dass die Streams ausgingen, sagt der Bericht das und druckt p99 ohne Wartezeiten, aber eine
  Kapazität des Ziels über „Grenze × Verbindungen“ ist nicht gemessen.
- **Die Obergrenze für Aufrufe im Flug.** `-max-in-flight` (Standard 5000) begrenzt die Aufrufe, die
  auf eine Antwort warten. Die Summe `rps × timeout` über die Methoden plus Reserve wird vor dem
  Start damit abgeglichen, daher stößt ein hängendes Ziel nicht an die Grenze. Ist sie trotzdem
  erschöpft, haben den Slot der Generator gehalten (ihm fehlte Prozessor), und der Lauf ist
  ungültig.
- **Was ein ungültiger Lauf nennt und was nicht.** Er nennt die Ursache aus einer geschlossenen
  Liste und die Methode. Er nennt keinen Engpass des Ziels, unterscheidet nicht die CPU des Ziels
  von seiner Datenbank und urteilt nicht über das, was der Client nicht sehen kann.
- **Fehlerkategorien.** Der Status kann von einem Proxy vor dem Ziel kommen, nicht vom Ziel: nginx
  ohne lebendes Backend antwortet `UNAVAILABLE`, und der Client unterscheidet das nicht. Eine zu
  große Anfrage wird am Fehlertext von grpc-go erkannt; ein Ziel auf anderer Implementierung (Envoy,
  Java) schreibt ihn anders, und die Ablehnung landet in `overload` statt in `request error`.
- **Kleine Stichprobe.** Bei weniger als 100 Beobachtungen ist p99 das Maximum. Das Urteil über den
  Generator weiß das, doch `leettest compare` und die `pass`-Grenze auf p99 beurteilen ein solches
  p99 ohne Vorbehalt.
- **Ein brüchiges Urteil über den Generator.** Bei 200 Beobachtungen hängt der p99-Schwanz an zwei
  Aufrufen: Ein einziger Aufruf, der 4–35 ms später gestartet ist, kann den Lauf ungültig machen.
  Die Zahl lügt nicht, aber das Urteil auf einer solchen Stichprobe ist brüchig.
- **Die Fenster „over time“.** Ihr p50 und p99 sind mit zwei signifikanten Stellen angegeben, daher
  vergleicht man sie nicht bis zur letzten Stelle mit dem p50 des ganzen Laufs. Die Fenster
  brauchen Speicher: etwa 74 KB je Paar „Methode — Fenster“, bei 50 Methoden rund 250 MB. Das
  Histogramm des Warm-ups braucht etwa 600 KB je Methode; bei vielen Methoden mit Warm-up addiert
  sich der Speicher.

## Wie viele RPS die Kerne des Generators halten

Die gemessene Kurve „Kerne des Generators → gehaltenes Tempo“ gegen einen Referenzstand, der sofort
antwortet. Maschine und Konfiguration: AMD Ryzen 9 5900X (12 Kerne, 24 logische), Windows 11 Pro,
Docker Desktop 29.8.0 (Linux-Container in WSL2; VM 24 CPU, 16 GB), Go 1.27.1. Der Generator ist ein
Linux-Binary im Container, `--cpus` und `GOMAXPROCS` entsprechend der Kernanzahl, 4 Verbindungen,
Timeout 1 s, `-max-in-flight` = ⌈rps×(timeout+0,1)⌉+2, 20 s pro Lauf, 3 Wiederholungen; der Stand
hat 8 Kerne (Kontrolle 12). Das Tempo gilt als gehalten, wenn mindestens 2/3 der Läufe gültig sind
(`complete`) und mindestens 99,9 % der geplanten Aufrufe des Fensters den Stand erreichen (die
ersten 2 s und die letzte volle Sekunde übersprungen). Die Stufen sind ×1,25; 1 und 4 Kerne sind
aus [der Ein-Kern-Messung](../measurements.md#requests-per-second-on-one-core) zitiert.

| Kerne des Generators | Hält, RPS |
|---|---|
| 1 | 35 550 |
| 4 | 86 750 |
| 8 | 86 750 |
| 12 | 108 400 |

Die Obergrenze ist ehrlich. Die Kapazität des Generators wächst mit den Kernen: 12 Kerne halten
108 400 bei ~80 % ihrer CPU-Quota, bei 135 550 ist er bereits CPU-bound (~97 % der Quota,
Drosselung ~11 %) und bricht ein — der Generator sättigt sich zwischen 108 400 und 135 550.
8 Kerne sind bei 108 400 nur in 1/3 der Läufe gültig (CPU-Grenze), daher halten sie 86 750.
Oberhalb des gehaltenen Tempos degradiert der Lauf nicht sanft, sondern bricht ein
(`generator_late`, `in_flight_cap`, Exit-Code 2). Die frühe Wand bei 108 400 mit einem 4-Kern-Stand
war vom Stand verursacht, nicht vom Generator: Mit 8 Kernen liefert der Stand 108 400 vollständig
(3/3 `complete`, 0 failed), der Generator liegt dabei bei ~80 % der Quota (958–977 % von 1200 %).
Der 8-Kern-Stand sättigt sich bei etwa 108 400 (~82 % CPU, Schwankungen von Sekunde zu Sekunde);
die VM mit 24 CPU platziert den 12-Kern-Generator und einen deutlich größeren Stand nicht ohne
Konkurrenz — die Kapazität des Generators über 135 550 wurde mit diesem Lauf nicht gemessen.

Lauf, Befehl und Rohzahlen — [Messungen](../measurements.md#throughput-by-generator-core-count).

## Was es noch nicht kann

- **Neben Unary nur Server-Streaming (nicht veröffentlicht).** Ein Stream braucht einen eigenständigen Aufruf mit expliziter Zeitgrenze. Client-Streaming, bidirektionales Streaming, Streams in Szenarien und Flows, `expect` für Streams sowie Streaming mit `-fake` oder `-dry-run` werden nicht unterstützt.
- ~~**Verkettung von Aufrufen.** Ein Feld aus der Antwort einer Methode lässt sich nicht in die
  Anfrage einer anderen einsetzen.~~ Das geht, innerhalb eines Szenarios und einer Iteration: siehe [Verkettung von Aufrufen](chaining.md). Einen gemeinsamen Pool von Werten
  für Aufrufe mit verschiedenem Tempo gibt es nicht.
- **Token-Erneuerung** in einem langen Lauf: `app.metadata_refresh` liest Header-Dateien `${file:PATH}`
  im konfigurierten Intervall erneut. Das Abrufen eines Tokens von einem OAuth/IdP-Endpunkt wird
  noch nicht unterstützt, siehe [Plan](roadmap.md).
- **Inhalt unärer Antworten prüfen.** `expect` prüft die angegebenen Felder, keine beliebige Geschäftslogik. Für Listen und Maps ist nur `not_empty` möglich. Mit `-fake` lässt sich der Antwortinhalt nicht prüfen. (noch nicht veröffentlicht)
- **Namensauflösung einmalig.** Bei `app.connections` ab 2 löst der Generator ein Ziel `host:port`
  (keine IP-Adresse, kein Schema) einmal beim Start auf. Die Adressen werden reihum den Verbindungen
  zugeteilt; bei einer Wiederverbindung bleibt die Adresse gleich. Später zu DNS hinzugefügte Pods
  erhalten keine Last, und der Bericht weist darauf nicht hin. Bei einer Verbindung löst grpc-go
  den Namen auf und alles geht an ein Backend. Bei einem `target` mit Schema (`dns:///host:443`)
  löst der Generator den Namen nicht auf: Jede Verbindung nutzt ihren eigenen Resolver, und alle
  können auf demselben Backend landen. `app.dns_refresh_interval` (nicht veröffentlicht) hebt das
  für zwei oder mehr Verbindungen zu einem nackten `host:port` auf: Der Name wird jeden Intervall
  erneut gesucht, und die Slots wechseln einzeln auf die neuen Adressen. Der Cache des
  Systemresolvers gilt weiterhin, eine Änderung erreicht den Pool also nicht früher, als der
  Resolver sie sieht; eine fehlgeschlagene Auflösung behält den letzten Pool, und bereits laufende
  Aufrufe enden auf ihrer ursprünglichen Verbindung, die bis zu ihrer Rückkehr auf ein entferntes
  Backend routen kann. Ein Resolver, der rotierend nur einen Teil einer längeren Liste liefert, macht
  jede solche Antwort zur Änderung, und die Verbindungen werden in jedem Intervall ersetzt.
- **Keine gRPC-Retry-Policy.** Sie ist deaktiviert, weil sie die Last ändern würde.
  Transparente grpc-go-Wiederholungen sind bei Versuchen möglich, die das Ziel nicht verarbeitet hat.
- **Keepalive** (Pings auf der Verbindung) ist aus, solange `app.keepalive` nicht gesetzt ist (nicht veröffentlicht). Die Ping-Richtlinie der Gegenseite kann der Client nicht vorab erfahren: `server_min_time` ist Ihre eigene Angabe. Der Schutz gegen Leerlauf ist weiterhin
  `app.idle_timeout`: Der Client schließt eine leerlaufende Verbindung
  selbst, vor dem Proxy, und öffnet beim nächsten Aufruf eine neue.
- **Jeder Aufruf einer Methode geht mit demselben Body raus,** solange kein `dataset` gesetzt ist.
  Mit `dataset` sind die Anfragen verschieden, doch das heißt nicht, dass das Ziel ebenso viele
  verschiedene Anfragen gesehen hat: Die Zeile `data:` im Bericht zeigt, wie viele Anfragen der
  Datei benutzt wurden.
  Ohne `dataset` kann das Ziel identische Anfragen zwischenspeichern, und die Latenzen sehen besser aus als bei unterschiedlichen Anfragen.
- **Ein privater Schlüssel mit Passwort** wird nicht unterstützt: Entschlüsseln Sie ihn vorher.
- **Ein Proxy aus der Umgebung trägt die Last.** Der gRPC-Client liest `HTTPS_PROXY` und `NO_PROXY` wie jedes Go-Programm.
  Eine andere Adresse als `127.0.0.1` geht über den Proxy, wenn `HTTPS_PROXY` gesetzt ist und die Adresse nicht in `NO_PROXY` steht;
  die Latenzen enthalten dann den Proxy. LeetTest schreibt `via proxy host:port` in die Zeile `connecting to`; Benutzername und
  Passwort aus der Proxy-Adresse werden nicht gedruckt. Um den Dienst selbst zu messen, entfernen Sie die Variable oder tragen Sie die Adresse in `NO_PROXY` ein.

## Terminologie

Die Begriffe dieser Seite und des Berichts, wie sie in den vier Dokumentationssprachen lauten.
Englisch ist die Quelle der Übersetzungen de und zh-CN; die russische Spalte hält die Formulierungen
der ru-Seite.

| Русский | English | Deutsch | 中文 |
|---|---|---|---|
| генератор | generator | Generator | 生成器 |
| ёмкость | capacity | Kapazität | 容量 |
| квота CPU | CPU quota | CPU-Quota | CPU 配额 |
| расписание | schedule | Zeitplan | 调度 |
| расписание вызовов | call schedule | Aufrufplan | 调用调度 |
| паспорт прогона | run passport | Laufpass | 运行护照 |
| опоздание старта | start lag | Startverspätung | 起始延迟 |
| поиск точки отказа | breaking-point search | Suche nach dem Bruchpunkt | 断点搜索 |
| держимая частота | held rate | gehaltenes Tempo | 撑住的频率 |
| частота | rate | Tempo | 频率 |
| недействительный прогон | invalid run | ungültiger Lauf | 无效运行 |
| вердикт | verdict | Urteil | 判定 |
| стенд (эталонный стенд) | stand (reference stand) | Stand (Referenzstand) | 测试服务（参考测试服务） |
| замеры | measurements | Messungen | 测量 |
| потолок вызовов в полёте | in-flight cap | Obergrenze für Aufrufe im Flug | 在途调用的上限 |
| квота стримов | stream quota | Stream-Quota | 流配额 |
| прогрев | warm-up | Warm-up | 预热 |
| малая выборка | small sample | kleine Stichprobe | 样本太小 |

## Wohin als Nächstes

- [Wie man den Bericht liest](../en/report.md#reading-the-report) (englisch) — Erwartungen auf
  der Clientseite, Kategorien, Uhren.
- [Wann ein Lauf ungültig ist](../en/report.md#when-a-run-is-invalid) (englisch) — die vollständige
  Liste der Ursachen.
- [Wo man startet](../en/reference.md#where-to-run) (englisch) — was die Messung stört und von wo
  man besser startet.
- [Welche Probleme des Lasttests es löst](pitfalls.md) — was das Werkzeug zu jedem tut.
