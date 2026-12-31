# Server-Streaming-RPCs (nicht veröffentlicht)

[English](../../en/guide/server-streaming.md) · [Русский](../../ru/guide/server-streaming.md) · [Deutsch](../../de/guide/server-streaming.md) · [简体中文](../../zh-CN/guide/server-streaming.md)

Jeder RPC startet einmal und belegt während seiner Laufzeit einen In-flight-Platz. RPS bezeichnet die Anzahl der RPC-Starts pro Sekunde, nicht die Nachrichtenrate. Verwenden Sie einen eigenständigen Server-Streaming-Aufruf mit einer positiven Zeitgrenze unterhalb des RPC-Timeouts. Reflection, `.proto`-Dateien und Deskriptorsätze können die Methode bestimmen. Client-Streaming und bidirektionales Streaming werden abgelehnt.

Starten Sie im Stammverzeichnis des Quellcode-Repositories das lokale Testziel in einem Terminal:

```sh
go run ./examples/serverstream
```

In einem zweiten Terminal, im selben Stammverzeichnis:

```sh
go run ./cmd/leettest -c examples/server-stream.yaml
```

Das lokale Ziel sendet zwei Statusmeldungen und beendet den Stream regulär. Der Bericht zeigt die Zeit bis zur ersten Nachricht, die Streamdauer und die Nachrichtenabstände. Die Zeiten hängen vom Rechner und vom Client ab; das Beispiel ist kein Leistungsvergleich. Beenden Sie das Ziel mit Strg+C (es endet spätestens nach einer Minute).

Ein vom Client erreichtes Nachrichten- oder Zeitlimit beendet den Stream, gilt aber weder als Servererfolg noch als Serverfehler. Ein abgelaufener RPC-Timeout ist ein Fehler. Beim Ende der Drain-Phase nicht abgeschlossene Streams werden separat gezählt und fehlen in der Verteilung der vollen Dauern. Längere Stille als der optionale Grenzwert markiert den Stream, ohne ihn zu beenden. Ein leerer Stream mit OK ist zulässig und liefert keinen Messwert für die erste Nachricht. Die maximale Antwortgröße gilt pro Nachricht, nicht für die Gesamtheit.

- [Server-Streaming-RPCs — Referenz](../reference.md)
