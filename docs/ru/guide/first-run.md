# Первый прогон

[← К документации](../README.md)

Поставим LeetTest, опишем нагрузку на два метода, запустим и разберём отчёт. Своего сервиса не нужно:
в комплекте есть тестовый. Если работаете через ИИ-агента, дайте ему [docs/agent.md](../../agent.md),
он пройдёт эти шаги сам.

## Где запускать

На Linux или macOS, рядом с сервисом: в той же сети, кластере или на раннере CI. Всё, что лежит между
LeetTest и сервисом, попадает в задержку. Например, проброс портов Docker Desktop заметно её
увеличивает ([замеры](../../measurements.md)).

На Windows можно попробовать, но не мерить: шаг часов там около 0,5 мс, и прогон быстрого сервиса
может закончиться как недействительный (`clock_step`, код 2). Подробнее —
в [справочнике](../reference.md#где-запускать).

## Установка

**Linux и macOS:**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | sh
```

Скрипт скачает последний релиз, сверит контрольную сумму и положит `leettest` в `~/.local/bin`.
Другой каталог — `LEETTEST_INSTALL_DIR=~/bin` перед `sh`.

**Windows:** скачайте `.zip` со [страницы релизов](https://github.com/yhgrwav/leettest/releases/latest)
и положите `leettest.exe` в каталог из `PATH`.

**Через Go 1.26+:**

```sh
go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

Проверка: `leettest -version`.

<details>
<summary>Установить без скрипта</summary>

То же, что делает `install.sh`, но без запуска скачанного кода. Нужны `curl`, `tar` и `sha256sum`
(на macOS — `shasum`). Конкретная версия: `v=v0.8.0` в первой строке.

```sh
v=$(curl -fsSLI https://github.com/yhgrwav/leettest/releases/latest | tr -d '\r' | sed -n 's#.*/tag/##p')
f="leettest_${v#v}_$(uname -s | grep -qi darwin && echo darwin || echo linux)_$(uname -m)"
case $f in *_x86_64*) f=${f%_x86_64}_amd64 ;; *_aarch64*) f=${f%_aarch64}_arm64 ;; esac
f="$f.tar.gz"; d=${TMPDIR:-/tmp}/leettest-install; rm -rf "$d"; mkdir -p "$d"
for n in "$f" checksums.txt; do curl -fsSL -o "$d/$n" "https://github.com/yhgrwav/leettest/releases/download/$v/$n"; done
want=$(awk -v f="$f" '$2 == f || $2 == "*" f { print $1 }' "$d/checksums.txt")
got=$( (cd "$d" && sha256sum "$f" 2>/dev/null) || (cd "$d" && shasum -a 256 "$f") ); got=${got%% *}
[ -n "$want" ] && [ "$got" = "$want" ] || { echo "checksum mismatch for $f"; exit 1; }
mkdir -p "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}" && tar -xzf "$d/$f" -C "$d" leettest
mv "$d/leettest" "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest" && chmod 755 "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest"
rm -rf "$d"
export PATH="$PATH:${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}"
```

</details>

### Проверить подпись

`install.sh` сверяет контрольную сумму, но не подпись. Подпись `checksums.txt` и SBOM есть у релизов
после v0.7.0. Скачайте со [страницы релизов](https://github.com/yhgrwav/leettest/releases/latest)
архив, `checksums.txt` и `checksums.txt.sigstore.json` в одну папку и выполните там
([cosign](https://docs.sigstore.dev/cosign/installation/)):

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/yhgrwav/leettest/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
sha256sum -c --ignore-missing checksums.txt
```

На macOS вторая команда — `shasum -a 256 -c --ignore-missing checksums.txt`.

## Запуск

Сохраните в `leettest.yaml`, подставив адрес и методы своего сервиса:

```yaml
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

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 1m
```

- `tls: false` — сервис без шифрования. Без этой строки TLS включён.
- `method` — полное имя: `пакет.Сервис/Метод`. `.proto` не нужен, схему LeetTest берёт у сервиса
  через gRPC server reflection. Если reflection выключен, см. [подключение](connection.md).
- `rps` — запросов в секунду для этого метода, `duration` — сколько его нагружать.
- `warmup` — прогрев, в статистику не попадает.

Проверить конфиг без нагрузки (по одному запросу на метод, покажет запрос и ответ):

```sh
leettest -c leettest.yaml -dry-run
```

Запуск:

```sh
leettest -c leettest.yaml
```

Перед стартом LeetTest проверяет методы и тела запросов. Если что-то не так, код выхода 1 и к
сервису ничего не уходит. Подробнее про доступ — в [подключении](connection.md#что-важно-знать).

В терминале будет живой экран: RPS, запросы без ответа, ошибки и перцентили по секундам, вкладка на
каждый метод, `?` — справка. Первое `q` (или Ctrl+C) перестаёт слать новые запросы, второе обрывает
отправленные, отчёт всё равно будет. Третье выходит без отчёта. Без терминала (CI, ssh, вывод в
файл) вместо экрана раз в секунду печатается строка в stderr, в терминале её включает `-plain`:

```text
32.0s  sent 25600  rps 800  in-flight 47  failed 51  not-sent 0  p99 43ms
```

`in-flight` — отправлены, ответа ещё нет. `not-sent` — должны были уйти по плану, но не ушли,
например ждали свободное соединение.

Отчёт идёт в stdout, прогресс и ошибки — в stderr. При первом запуске в терминале LeetTest спросит
цветовую тему.

### Подсказки редактора (не выпущено)

Для подсказок ключей и проверки YAML сохраните [JSON Schema конфига](../../../config.schema.json)
для вашей версии LeetTest рядом с конфигом. В редакторе с YAML Language Server (например, VS Code с
расширением YAML) добавьте первой строкой конфига:

```yaml
# yaml-language-server: $schema=./config.schema.json
```

Схема проверяет документированную структуру YAML, а не все правила парсера. Например, JSON Schema
считает `10.0` целым числом, но LeetTest требует целочисленной записи RPS. Файлы, шаблоны, поля protobuf
и взаимосвязи настроек всё равно проверяет LeetTest. Для запуска схема не нужна.

## Что будет в отчёте

В конце будет строка на каждый метод: отправлено, отказы, `sent/s`, p50, p90, p95, p99. Главное:

- Задержка считается от **запланированного** момента. Если запрос задержал сервис или сам
  LeetTest, это войдёт в задержку.
- `>2.0s` значит «не меньше 2 секунд»: часть запросов оборвалась по тайм-ауту, их настоящая
  задержка больше.
- Ошибки разложены по категориям (`overload`, `failure`, `timed out` и другие). Коды gRPC под
  отчётом идут двумя строками: «sent by the target» — статус прислал сервис или прокси, «set by the
  client» — ответа не было, статус поставил LeetTest.
- Код `0` значит «план выполнен», а не «сервис здоров». Для вердикта задайте
  [пределы](../report.md#пределы-прогон-как-проверка).

Подробно — в [Как читать отчёт](../report.md#как-читать-отчёт).

Язык отчёта выбирается в меню терминала или флагом `--lang`:

```sh
bin/leettest -c examples/ru/leettest.yaml -fake -plain --lang ru
```

Доступны `en`, `ru`, `de` и `zh-CN`. Флаг важнее сохранённой настройки.

## Пробный прогон на тестовом сервисе

В репозитории есть тестовый gRPC-сервис, которым можно управлять. Он отвечает на
`grpc.health.v1.Health/Check` и `wallet.v1.WalletService` и отдаёт reflection. Вы знаете, что он
делал, и можете сверить с этим отчёт. Нужны `git` и Go 1.26+.

```sh
git clone --depth 1 https://github.com/yhgrwav/leettest && cd leettest
go build -o bin/ ./cmd/leettest ./test/stand/cmd/stand
bin/stand -delay 20ms -hang-from 25s -life 3m > stand.log 2>&1 &
sleep 1
```

Сервис запущен в фоне и сам остановится через 3 минуты (`-life 3m`). Он отвечает за 20 мс, а через
25 секунд после первого запроса замолкает, как сервис, упавший под нагрузкой.

Конфиг [`examples/ru/tour.yaml`](../../../examples/ru/tour.yaml) использует все поля, которые можно
проверить локально:

```yaml
name: tour

app:
  target:
    ip: 127.0.0.1
    port: 50051
  tls: false
  metadata:
    authorization: Bearer ${LEETTEST_TOKEN}
    x-request-source: leettest-tour
  max_response_size: 1MiB
  connections: 1

load:
  warmup: 3s
  calls:
    - method: grpc.health.v1.Health/Check
      rps: 300
      duration: 40s
      timeout: 500ms
      data:
        service: wallet.v1.WalletService
    - method: wallet.v1.WalletService/GetBalance
      rps: 50
      duration: 40s
      timeout: 500ms
      dataset: wallets.jsonl
      dataset_order: random
      dataset_seed: 42
```

- `name` — имя прогона в заголовке отчёта и в JSON.
- `metadata` — заголовки запросов. `${LEETTEST_TOKEN}` берётся из окружения, так что токена нет ни
  в конфиге, ни в истории shell, ни в отчёте. Если переменная не задана, будет ошибка до старта.
- `max_response_size` — ответ больше лимита считается `bad response`.
- `timeout` — сколько ждать ответа, по умолчанию 2 с.
- `data` — тело запроса в YAML.
- `dataset` — файл с телами запросов вместо `data`, по JSON на строку
  ([`examples/ru/wallets.jsonl`](../../../examples/ru/wallets.jsonl)). `dataset_order: random`
  перемешивает строки, `dataset_seed` фиксирует порядок.
- `connections` — сколько соединений открыть, по умолчанию 1. При двух и больше в отчёте будет блок
  `Connections:`.

```sh
export LEETTEST_TOKEN=demo
bin/leettest -c examples/ru/tour.yaml
```

Прогон закончится так:

```text
run finished: 127.0.0.1:50051 in 40.5s
name: tour
settings: warm-up 3s, max in flight 5000, connections 1
sent 12950, failed 5248

method                                           sent   failed    sent/s       p50       p90       p95       p99
grpc.health.v1.Health/Check                     11100     4499       300    20.5ms    >500ms    >500ms    >500ms
  plan: 300 rps for 40s
wallet.v1.WalletService/GetBalance               1850      749        50    20.5ms    >500ms    >500ms    >500ms
  plan: 50 rps for 40s
  data: 4 of 4 requests from wallets.jsonl, each used up to 500 times, random order, seed 42

warm-up 1050 sent, excluded from stats

grpc.health.v1.Health/Check: at 300 rps, 4499 of 11100 calls (40.5%) got no answer within 500ms,
and nothing after the call sent at 25.0s of the run got one.
...
failed calls by gRPC code:
grpc.health.v1.Health/Check codes sent by the target: DeadlineExceeded 2
grpc.health.v1.Health/Check codes set by the client: DeadlineExceeded 4497
...
start lag, how late calls began against their schedule: p99 109us, max 225us.
...
5248 requests were abandoned before answering. A percentile shown as "> value"
is a lower bound: the real tail lies above it. Raise the timeout to see it.
```

(Linux, Docker, 9a08876.) На что смотреть:

- **`name:`, `settings:`, `plan:`** — с какими настройками шёл прогон. Отчёт из тикета можно
  сравнить с другим.
- **«at 300 rps … nothing after the call sent at 25.0s»** — сервис замолчал на 25-й секунде, как и
  должен был. Момент считается по отправке, поэтому отставание LeetTest не выдаётся за молчание
  сервиса.
- **`>500ms`** — «не меньше 500 мс», часть запросов не дождалась ответа.
- **`start lag`** — на сколько LeetTest отставал от расписания. Если много, узкое место — машина с
  LeetTest. Отчёт сам скажет, если хвост задержки из-за этого.
- **`clock step`** — точность часов. На Linux строки нет. На Windows (у нас около 0,5 мс) она
  появляется, а если шаг грубее четверти p50, прогон недействителен.

Дальше тот же конфиг против других режимов сервиса. Каждый блок останавливает прежний сервис
(`kill %%`) и запускает новый.

Сервис замирает на 2 секунды при тайм-ауте 500 мс:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -freeze-at 10s -freeze-for 2s -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

p50 и p90 около 21 мс, а запросы, попавшие в паузу, не дождались ответа: около 4%
`got no answer within 500ms`, p99 — `>500ms`. Короткая заморозка видна в хвосте, а не теряется в
среднем.

Каждый десятый ответ — ошибка `RESOURCE_EXHAUSTED`:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 20ms -fail-every 10 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

Категория `overload`, код в строке «sent by the target».

Сервис разрешает один поток на соединение, и каждый ответ занимает 150 мс:

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -delay 150ms -max-streams 1 -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour.yaml
```

Через одно соединение сервис отвечает не больше чем на 6–7 запросов в секунду. Отчёт покажет
`connections: 1; target stream limit 1` и `not sent N: waited for a stream N`: запросы ждали
свободный поток и так и не ушли. Это предел соединения, а не медленный сервис.

С mTLS: сервис с `-mtls` пишет сертификаты в `test/stand/certs` и требует клиентский сертификат,
[`examples/ru/tour-tls.yaml`](../../../examples/ru/tour-tls.yaml) на них ссылается.

```sh
kill %% 2>/dev/null; sleep 1
bin/stand -mtls -delay 20ms -life 3m > stand.log 2>&1 &
sleep 1
bin/leettest -c examples/ru/tour-tls.yaml
```

Совсем без сервиса: `-fake` нагружает встроенную заглушку, `target` из конфига не используется.
Отчёт помечен `fake target`.

```sh
bin/leettest -c examples/ru/leettest.yaml -fake -fake-delay 30ms -fake-jitter 10ms
```

## Частые ошибки

- **Код `0` считают «сервис здоров».** `0` значит «план выполнен». Здоровье проверяют пределы
  `pass` и сам отчёт.
- **Сервис без TLS, а `tls: false` не задан.** TLS включён по умолчанию, будет ошибка с кодом 1.
- **Неполное имя метода.** Нужно `пакет.Сервис/Метод`, опечатка найдётся до старта.
- **Reflection выключен.** Метод с `data` не запустится, дайте схему файлом, см.
  [подключение](connection.md).
- **Код 2 и «clock step» на Windows.** Запускайте с Linux рядом с сервисом.
- **Проброс портов Docker Desktop.** Его задержка попадёт в замер.

## Дальше

- [Подключение](connection.md) — TLS, заголовки, токены.
- [Нагрузка](load.md) — методы, темп, разгон, тело запроса.
- [Справочник](../reference.md) — каждое поле и флаг.
- [Подводные камни](../pitfalls.md) — что ломает замеры.
