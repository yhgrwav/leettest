# Что не меняется внутри версии 1.x

[← К документации](README.md)

Действует с v1.0.0. До 1.0 минорные версии могли ломать совместимость, каждая поломка описана в
разделе «Upgrading» [заметок к релизу](https://github.com/yhgrwav/leettest/releases).

Скрипт, конфиг или дашборд, которые работают на `1.0`, будут работать на любой `1.y`. Ниже — что
меняется только в `2.0` и что может поменяться в минорной версии. Текстовый отчёт сюда не входит,
скрипты читают JSON и код выхода.

## Не меняется до `2.0`

### Коды выхода

| Код | Что случилось |
|---|---|
| `0` | План выполнен, отчёт полный; с `pass` — все пределы выдержаны |
| `1` | Отчёт, который просили, не получен: прогон не состоялся или отчёт не записан |
| `2` | Прогон недействителен или предел `pass` нельзя решить |
| `3` | Прогон остановлен раньше плана |
| `4` | Законченный прогон пропустил предел `pass` |
| `130` | Аварийный выход без отчёта после Ctrl+C |
| `143` | Аварийный выход без отчёта после SIGTERM |

Полное описание — [коды выхода](report.md#коды-выхода).

### JSON отчёта: `-output json`, `schema_version` 1

Каждое существующее поле сохраняет имя, тип и смысл, а `schema_version` растёт только с мажорной
версией. Поля верхнего уровня:

- Прогон (`mode: "run"`): `schema_version`, `mode`, `leettest_version`, `target`, `name`,
  `methods_source`, `outcome`, `invalid_reasons`, `tail_wait_cause`,
  `generator_limit`, `stop_reason`, `stop`, `seq_overflow`, `clock_step_ns`, `started_at`, `duration_us`, `planned_us`, `warmup_us`,
  `settings`, `passport`, `sent`, `failed`, `aborted`, `not_sent`, `not_sent_generator`,
  `not_sent_stream`, `not_sent_connection`, `warmup_sent`, `warmup_failed`, `warmup_not_sent`,
  `cap_hit`, `start_lag`, `schedule`, `connections`, `client_waits`, `generator_cpu`, `traffic`,
  `methods`, `scenarios`, `flows`, (не выпущено) `unchecked`, `thresholds`, `notes`,
  `windows_omitted`, `metadata_refresh`.
- Поиск точки отказа (`mode: "breakpoint"`): `schema_version`, `mode`, `leettest_version`, `target`,
  `name`, `methods_source`, `method`, `started_at`, `settings`, `passport`, `breakpoint`,
  `invalid_reasons`, `thresholds`,
  `metadata_refresh`, `closes`.

Вложенные поля, их типы и смысл — в [полях JSON](reference.md#поля-json). Правила схемы (единицы,
`null` вместо `0`, что делать с неизвестными полями) — в
[JSON для скриптов и CI](report.md#json-для-скриптов-и-ci). `notes` и `unchecked[].error` — текст
для людей, он может меняться, не разбирайте его. В перечисления (`outcome`, `invalid_reasons`,
`stop_reason`, `unchecked[].reason`, коды в `failure_codes`) могут добавляться значения, скрипт не
должен на них падать.

### 11 названий категорий вызова

`success`, `request_error`, `overload`, `failure`, `timed_out`, `cut_off`, `unreachable`,
`client_error`, `bad_response`, `aborted`, `unclassified`. Они же — имена полей в JSON и значения
метки `category` в Prometheus. Что значит каждая — в
[как читать отчёт](report.md#как-читать-отчёт).

### Ключи конфига и флаги

Каждый ключ конфига и каждый флаг, которые есть в 1.0: имя, смысл и допустимые значения.
Полный список — [конфиг](reference.md#конфиг), [флаги](reference.md#флаги) и
[сравнение отчётов](reference.md#сравнение-отчётов-leettest-compare) со своими флагами.

### Метрики Prometheus

Имена серий и имена меток, и их смысл. Сейчас серии такие:

`leettest_planned_rps`, `leettest_calls_total`, `leettest_latency_seconds`,
`leettest_censored_total`, `leettest_excluded_total`, `leettest_not_sent_total`,
`leettest_in_flight`, `leettest_start_lag_seconds`, `leettest_warmup_sent_total`,
`leettest_warmup`.

Метки: `method`, `category`, `cause`, `le`. У гистограмм — обычные `_bucket`, `_sum`, `_count`. Какая
серия что считает, какие у неё метки и тип — в [метриках Prometheus](reference.md#метрики-prometheus).

Для строк серверных потоков добавлены отдельные серии (не выпущено); потоковые задержки не попадают в серии задержек unary.

`leettest_stream_first_message_seconds`, `leettest_stream_duration_seconds`, `leettest_stream_gap_seconds`, `leettest_stream_messages_received_total`, `leettest_stream_bytes_received_total`, `leettest_stream_stalled_total`, `leettest_stream_unexpected_breaks_total`, `leettest_stream_censored_total`, `leettest_stream_active`.

## Можно менять в минорной версии

- Добавлять поля JSON, флаги, ключи конфига, серии и метки.
- Менять текст человеческого отчёта.
- Менять стенд и инструменты для CI.
- Ужесточать проверку конфига: отвергается только то, что и раньше было неверным или не определено.
- Исправлять неверные числа: это исправление бага, а не нарушение обещания.
- Менять Go-пакеты `pkg/*`. Обещание касается программы `leettest`: конфига, JSON, кодов выхода и
  метрик. Если вы импортируете `pkg/*`, закрепите версию.

## Устаревание

Устаревший флаг, ключ или поле объявляется в «Upgrading», печатает предупреждение в stderr и
работает до конца мажорной версии. Сейчас устаревшего нет.

## Где смотреть дальше

- [Справочник](reference.md) — каждый ключ, флаг, серия и поле JSON.
- [Отчёт, коды выхода, JSON](report.md) — как читать отчёт и что в нём можно разбирать скриптом.
- [Чего LeetTest не делает](limitations.md) — границы, в которых числа отчёта перестают быть про цель.
