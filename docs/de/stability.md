# Was sich innerhalb der Version 1.x nicht ändert

[← Zur Dokumentation](README.md)

> Übersetzt aus [docs/en/stability.md](../en/stability.md) bei 1da8ba0, 2026-12-20. Bei Abweichungen gilt die englische Fassung.

Gilt ab v1.0.0. Vor 1.0 konnten Minor-Versionen die Kompatibilität brechen, jeder Bruch steht unter
„Upgrading“ in den [Release Notes](https://github.com/yhgrwav/leettest/releases).

Ein Skript, eine Konfiguration oder ein Dashboard, die auf `1.0` laufen, laufen auf jeder `1.y`
weiter. Unten steht, was sich nur in `2.0` ändert und was sich in einer Minor-Version ändern darf. Der
Textbericht gehört nicht dazu, Skripte lesen das JSON und den Exit-Code.

## Ändert sich nicht bis `2.0`

### Exit-Codes

| Code | Was geschah |
|---|---|
| `0` | Der Plan ist durchgelaufen, der Bericht vollständig; mit `pass` — alle Grenzen eingehalten |
| `1` | Der gewünschte Bericht liegt nicht vor: Der Lauf fand nicht statt oder der Bericht wurde nicht geschrieben |
| `2` | Der Lauf ist ungültig oder eine `pass`-Grenze lässt sich nicht entscheiden |
| `3` | Der Lauf wurde vor dem Plan gestoppt |
| `4` | Ein beendeter Lauf hat eine `pass`-Grenze verfehlt |
| `130` | Abbruch ohne Bericht nach Strg+C |
| `143` | Abbruch ohne Bericht nach SIGTERM |

Die vollständige Beschreibung — [Exit-Codes](../en/report.md#exit-codes) (englisch).

### Bericht als JSON: `-output json`, `schema_version` 1

Jedes vorhandene Feld behält Namen, Typ und Bedeutung, und `schema_version` wächst nur mit der
Major-Version. Felder der obersten Ebene:

- Lauf (`mode: "run"`): `schema_version`, `mode`, `leettest_version`, `target`, `name`,
  `methods_source`, `outcome`, `invalid_reasons`, `tail_wait_cause`,
  `generator_limit`, `stop_reason`, `stop`, `seq_overflow`, `clock_step_ns`, `started_at`, `duration_us`, `planned_us`, `warmup_us`,
  `settings`, `passport`, `sent`, `failed`, `aborted`, `not_sent`, `not_sent_generator`,
  `not_sent_stream`, `not_sent_connection`, `warmup_sent`, `warmup_failed`, `warmup_not_sent`,
  `cap_hit`, `start_lag`, `schedule`, `connections`, `client_waits`, `generator_cpu`, `traffic`,
  `methods`, `scenarios`, `flows`, (nicht veröffentlicht) `unchecked`, `thresholds`, `notes`,
  `windows_omitted`, `metadata_refresh`.
- Suche nach dem Bruchpunkt (`mode: "breakpoint"`): `schema_version`, `mode`, `leettest_version`,
  `target`, `name`, `methods_source`, `method`, `started_at`, `settings`, `passport`, `breakpoint`,
  `invalid_reasons`, `thresholds`,
  `metadata_refresh`, `closes`.

Verschachtelte Felder, ihre Typen und ihre Bedeutung stehen in den [JSON-Feldern](../en/reference.md#json-fields)
(englisch). Die Regeln des Schemas (Einheiten, `null` statt `0`, was mit unbekannten Feldern zu tun
ist) stehen in [JSON für Skripte und CI](../en/report.md#json-for-scripts-and-ci) (englisch). `notes`
und `unchecked[].error` sind Text für Menschen; er kann sich ändern, werten Sie ihn nicht aus. Zu den
Aufzählungen (`outcome`, `invalid_reasons`, `stop_reason`, `unchecked[].reason`, die Codes in
`failure_codes`) können Werte hinzukommen, ein Skript darf daran nicht scheitern.

### 11 Namen der Aufruf-Kategorien

`success`, `request_error`, `overload`, `failure`, `timed_out`, `cut_off`, `unreachable`,
`client_error`, `bad_response`, `aborted`, `unclassified`. Sie sind auch die Feldnamen im JSON und
die Werte des Labels `category` in Prometheus. Was jede bedeutet, steht in
[Den Bericht lesen](../en/report.md#reading-the-report) (englisch).

### Konfigurationsschlüssel und Flags

Jeder Konfigurationsschlüssel und jedes Flag, die es in 1.0 gibt: Name, Bedeutung und zulässige
Werte. Die vollständige Liste — [Konfiguration](../en/reference.md#config), [Flags](../en/reference.md#flags) und
[Berichte vergleichen](../en/reference.md#comparing-reports-leettest-compare) mit ihren eigenen Flags
(alle englisch).

### Prometheus-Metriken

Die Namen der Serien und der Labels und ihre Bedeutung. Derzeit gibt es diese Serien:

`leettest_planned_rps`, `leettest_calls_total`, `leettest_latency_seconds`,
`leettest_censored_total`, `leettest_excluded_total`, `leettest_not_sent_total`,
`leettest_in_flight`, `leettest_start_lag_seconds`, `leettest_warmup_sent_total`,
`leettest_warmup`.

Labels: `method`, `category`, `cause`, `le`. Histogramme haben die üblichen `_bucket`, `_sum`,
`_count`. Welche Serie was zählt, welche Labels und welchen Typ sie hat, steht in den
[Prometheus-Metriken](../en/reference.md#prometheus-metrics) (englisch).

Für Server-Streaming-Zeilen gibt es zusätzliche eigene Metrikfamilien (nicht veröffentlicht); Streaming-Zeiten fließen nicht in Unary-Latenz-Samples ein.

`leettest_stream_first_message_seconds`, `leettest_stream_duration_seconds`, `leettest_stream_gap_seconds`, `leettest_stream_messages_received_total`, `leettest_stream_bytes_received_total`, `leettest_stream_stalled_total`, `leettest_stream_unexpected_breaks_total`, `leettest_stream_censored_total`, `leettest_stream_active`.

## In einer Minor-Version änderbar

- JSON-Felder, Flags, Konfigurationsschlüssel, Serien und Labels hinzufügen.
- Den Text des Berichts für Menschen ändern.
- Den Teststand und die Werkzeuge für CI ändern.
- Die Prüfung der Konfiguration verschärfen: Abgelehnt wird nur, was auch vorher falsch oder
  undefiniert war.
- Falsche Zahlen korrigieren: Das ist eine Fehlerbehebung, kein gebrochenes Versprechen.
- Die Go-Pakete unter `pkg/*` ändern. Das Versprechen gilt für das Programm `leettest`: seine
  Konfiguration, JSON, Exit-Codes und Metriken. Wer `pkg/*` importiert, legt eine Version fest.

## Veralten

Ein veraltetes Flag, ein Schlüssel oder ein Feld wird unter „Upgrading“ angekündigt, gibt eine
Warnung auf stderr aus und funktioniert bis zum Ende der Major-Version. Derzeit ist nichts veraltet.

## Wohin als Nächstes

- [Referenz](../en/reference.md) (englisch) — jeder Schlüssel, jedes Flag, jede Serie und jedes
  JSON-Feld.
- [Bericht, Exit-Codes, JSON](../en/report.md) (englisch) — wie man den Bericht liest und was man
  darin per Skript auswerten kann.
- [Was LeetTest nicht tut](limitations.md) — die Grenzen, an denen die Zahlen des Berichts nicht
  mehr vom Ziel handeln.
