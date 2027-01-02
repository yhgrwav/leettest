<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-ru.svg">
    <img src="assets/readme/cover-ru.svg" width="100%" alt="LeetTest — нагрузочное тестирование gRPC-сервисов.">
  </picture>
</p>

<div align="center">

[English](README.md) · [Русский](README.ru.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0%20%2B%20Commons%20Clause-blue.svg)](LICENSE)
[![LeetTest Enterprise](https://img.shields.io/badge/LeetTest-Enterprise-7C3AED)](https://leettest.pages.dev/)
[![Поддержать](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

## Узнайте свои пределы раньше пользователей

LeetTest — консольная программа для нагрузочного тестирования gRPC-сервисов.

## Зачем нужно нагрузочное тестирование?

Обычные тесты проверяют, что сервис отвечает правильно. Нагрузочный тест проверяет, как он
отвечает, когда запросов много.

- Вы написали пет-проект и не знаете, сколько запросов он выдержит и что сломается первым. [Первый прогон](docs/ru/guide/first-run.md)
- Вы оптимизировали код и хотите проверить, стало ли быстрее. [Сравнение прогонов](docs/ru/guide/compare.md)
- Сервис на работе ждёт пик трафика, и нужно знать его запас. [Поиск точки отказа](docs/ru/guide/search.md)
- У сервиса есть требования к задержке и доле ошибок, и нужно проверить, что он в них укладывается. [Пороги](docs/ru/guide/thresholds.md)
- Вы хотите, чтобы сборка падала, если новая версия стала медленнее. [CI](docs/ru/guide/ci.md) · [GitLab CI](docs/ru/ci-gitlab.md)
- Нужно проверить, как сервис держит смесь запросов: чтение и запись одновременно, каждый метод со своим темпом. [Нагрузка](docs/ru/guide/load.md)
- Одинаковые запросы попадают в кэш и дают слишком хорошие цифры, нужны разные данные. [Данные в запросах](docs/ru/guide/data.md)
- Пользователь проходит цепочку вызовов, например «создать заказ → оплатить», и проверять нужно всю цепочку. [Справочник: сценарии](docs/ru/reference.md#сценарий-шаги-за-вызовом)
- Сервис стоит за балансировщиком, и нагрузка должна дойти до всех его копий. [Несколько соединений](docs/ru/guide/connections.md)
- Сервис требует TLS и токен, или у него выключен reflection. [Подключение](docs/ru/guide/connection.md) · [Схема из .proto](docs/ru/guide/proto.md)
- Вы хотите видеть задержки и ошибки во время прогона, а не только в конце. [Grafana](docs/ru/guide/grafana.md)
- Вы хотите запустить всё в контейнере, без установки на машину. [Docker](docs/ru/docker.md)

## LeetTest Enterprise

Мы готовим платную версию для команд и организаций. Чтобы узнать о старте беты, отправьте письмо.

[**Открыть готовое письмо в Gmail**](https://mail.google.com/mail/?view=cm&fs=1&to=leettest.enterprise%40gmail.com&su=LeetTest%20Enterprise%20beta&body=%D0%A5%D0%BE%D1%87%D1%83%20%D0%BF%D0%BE%D0%BB%D1%83%D1%87%D0%B8%D1%82%D1%8C%20%D1%83%D0%B2%D0%B5%D0%B4%D0%BE%D0%BC%D0%BB%D0%B5%D0%BD%D0%B8%D0%B5%20%D0%BE%20%D0%BD%D0%B0%D1%87%D0%B0%D0%BB%D0%B5%20%D0%B1%D0%B5%D1%82%D1%8B%20LeetTest%20Enterprise.%0D%0A%0D%0A%D0%9D%D0%B5%D0%BE%D0%B1%D1%8F%D0%B7%D0%B0%D1%82%D0%B5%D0%BB%D1%8C%D0%BD%D0%BE%0D%0A%D0%A0%D0%B0%D0%B7%D0%BC%D0%B5%D1%80%20%D0%BA%D0%BE%D0%BC%D0%B0%D0%BD%D0%B4%D1%8B%3A%20%0D%0A%D0%A7%D0%B5%D0%BC%20%D1%82%D0%B5%D1%81%D1%82%D0%B8%D1%80%D1%83%D0%B5%D0%BC%20%D1%81%D0%B5%D0%B9%D1%87%D0%B0%D1%81%3A%20%0D%0A%D0%A7%D1%82%D0%BE%20%D0%BC%D0%B5%D1%88%D0%B0%D0%B5%D1%82%3A%20%0D%0A%D0%9C%D0%B5%D1%81%D1%8F%D1%86%20%D0%B8%D0%BB%D0%B8%20%D0%B3%D0%BE%D0%B4%3A%20)

Из любой другой почты напишите на `leettest.enterprise@gmail.com` с темой `LeetTest Enterprise beta`.

Поддержать разработку можно [донатом](docs/support.md).

## Возможности

- нагрузка с заданным темпом, в запросах в секунду, на несколько методов одновременно;
- задержка считается от запланированного момента отправки, а не от фактического;
- перцентили p50–p99.9 и разбор ошибок по категориям и кодам gRPC;
- описание методов через reflection, файлы `.proto` или protoset;
- тела запросов из конфига, из файла JSON Lines или с подстановками `{{uuid}}` и `{{seq}}`;
- сценарии: цепочка вызовов, в которой следующий шаг берёт значения из ответа предыдущего;
- разгон, прогрев и остановка при росте ошибок;
- пределы задержки и ошибок с кодом выхода для CI;
- поиск нагрузки, при которой сервис перестаёт укладываться в пределы;
- TLS и mTLS, заголовки из переменных окружения и файлов, несколько соединений, gzip;
- отчёт в терминале или в JSON, сравнение двух отчётов, метрики для Prometheus во время прогона;
- `-dry-run`: по одному запросу на каждый вызов до нагрузки, чтобы проверить конфиг, авторизацию и данные ([подробнее](docs/ru/reference.md#проверка-перед-нагрузкой));
- честные числа: прогон, который генератор или часы не смогли измерить, объявляется недействительным (код выхода 2), а не печатает числа, которые врут ([подробнее](docs/ru/report.md#когда-прогон-недействителен));
- отчёт отделяет ожидания на стороне клиента от задержки самого сервиса и называет, что тянет самые медленные вызовы;
- `app.mode: real` для системы с живыми пользователями: обязательны разгон и остановка по ошибкам, перед стартом программа спрашивает подтверждение;
- Ctrl-C останавливает мягко и всё равно печатает отчёт; коды выхода различают завершённый, неполный и недействительный прогоны.

## Ограничения

- Поддерживаются только unary-вызовы. Методы со стримингом отклоняются при загрузке. [Подробнее](docs/ru/limitations.md#что-пока-не-умеет)
- Содержимое ответов не проверяется на соответствие ожидаемым значениям. Учитываются статус, размер и ошибки декодирования. [Подробнее](docs/ru/limitations.md#что-пока-не-умеет)
- Нагрузка идёт с одной машины. В замере генератор держал 35 550 RPS на одном ядре и 108 400 RPS на 12 ядрах. [Замер](docs/ru/limitations.md#сколько-rps-держат-ядра-генератора)
- Точное расписание отправки доступно только на Linux. На Windows прогон против быстрого сервиса может быть недействительным. [Подробнее](docs/ru/limitations.md#где-числа-перестают-быть-про-сервис)
- По умолчанию для DNS-имени без схемы при двух и более соединениях адреса выбираются на старте. Чтобы замечать изменения DNS во время прогона, задайте `app.dns_refresh_interval`. [Подробнее](docs/ru/limitations.md#что-пока-не-умеет)
- Отчёт видит только сторону клиента и не определяет, какой ресурс сервиса стал узким местом. [Подробнее](docs/ru/limitations.md#где-числа-перестают-быть-про-сервис)
- Пинги включаются через `app.keepalive`; значения бинарных заголовков `-bin` задаются в Base64. Закрытые ключи с паролем не поддерживаются. [Подробнее](docs/ru/limitations.md#что-пока-не-умеет)

## Установить

**Linux и macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows с установленным Go**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

Бинарник появится в текущей папке. Проверка: `./leettest -version`.

## Попробовать

Пример запускается без сервиса, против встроенной заглушки:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v1.0.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

В Windows используйте `curl.exe` и `./leettest.exe`. Прогон идёт 20 секунд, затем печатается отчёт.

![Запуск LeetTest: экран прогона и отчёт](assets/demo.gif)

## Конфиг

Пример с большинством настроек. Обязательны только `app.target` и в каждом вызове `method`, `rps`
и `duration`, остальное можно не указывать.

```yaml
name: wallet-load                 # имя прогона в отчёте
labels:                           # метки, чтобы различать отчёты
  env: staging
  commit: "a1b2c3d"

app:
  target:
    ip: wallet.staging.internal
    port: 443
  tls: true                       # по умолчанию true
  ca: certs/ca.pem                # свой корневой сертификат вместо системных
  cert: certs/client.pem          # клиентский сертификат для mTLS
  key: certs/client.key
  metadata:                       # заголовки каждого вызова
    authorization: "Bearer ${WALLET_TOKEN}"   # значение из переменной окружения
  connections: 4                  # число gRPC-соединений, по умолчанию 1
  compression: gzip               # сжимать тела запросов
  max_response_size: 8MiB         # по умолчанию 4MiB
  protoset: wallet.protoset       # описание методов; без него — reflection
  mode: real                      # сервис с живыми пользователями: нужны ramp и stop_on_errors

load:
  ramp: 30s                       # разгон с 0 до rps
  warmup: 10s                     # не входит в статистику
  stop_on_errors: 5%              # остановить, если у метода за 5 с упало больше 5 % вызовов
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 500
      duration: 5m                # время на заданном темпе, после разгона
      timeout: 500ms              # по умолчанию 2s
      dataset: wallets.jsonl      # тело запроса — строка файла
      dataset_order: random
      pass:                       # пределы; нарушен хотя бы один — код выхода 4
        p99: 150ms
        errors: 1%

    - method: wallet.v1.WalletService/Transfer
      rps: 50
      duration: 5m
      timeout: 1s
      templates: true             # включает {{uuid}} и {{seq}}
      data:
        from: "w-{{seq}}"
        to: "{{uuid}}"
        amount: 100
      pass:
        p99: 300ms
        p999: 800ms
        errors: 0.5%

    - method: wallet.v1.WalletService/GetBalance
      scenario: pay-and-check     # сценарий: этот вызов — шаг 1
      rps: 20
      duration: 5m
      templates: true             # нужно, чтобы шаги могли читать {{extract.…}}
      data:
        wallet_id: "w-{{seq}}"
      extract:                    # значения из ответа для следующих шагов
        wallet: wallet_id
      steps:
        - method: wallet.v1.WalletService/Transfer
          timeout: 1s
          templates: true
          data:
            from: "{{extract.wallet}}"
            to: w-77
            amount: 1

export:
  prometheus:
    listen: 127.0.0.1:9464        # /metrics во время прогона
    linger: 0s                    # сколько держать /metrics после конца
```

Поиск точки отказа: вместо `rps` и `duration` LeetTest сам поднимает темп ступенями, пока сервис
не выйдет за пределы.

```yaml
load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      timeout: 500ms
  breakpoint:
    from: 100                     # темп первой ступени
    to: 2000                      # выше не поднимать
    factor: 1.25                  # каждая ступень — прошлая × 1.25
    hold: 10s                     # длина ступени
    settle: 2s                    # начало ступени не входит в её оценку
    p99_limit: 200ms
    errors_limit: 1%
```

Запуск без интерактивного экрана, JSON-отчёт в stdout:

```sh
./leettest -c leettest.yaml -plain -output json
```

Все поля, флаги и коды выхода — в [справочнике](docs/ru/reference.md), остальная документация —
в [каталоге](docs/ru/README.md).

## Лицензия

Apache 2.0 + Commons Clause 1.0, см. [LICENSE](LICENSE). Поддержать проект: [docs/support.md](docs/support.md).

CLI и ядро можно бесплатно использовать внутри компании, в том числе в CI и для проверки платных продуктов. [Условия использования LeetTest](docs/ru/commercial.md).
