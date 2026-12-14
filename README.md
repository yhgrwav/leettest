<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-ru.svg">
    <img src="assets/readme/cover-ru.svg" width="100%" alt="LeetTest — нагрузочное тестирование gRPC-сервисов.">
  </picture>
</p>

<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Поддержать](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

### Две секунды тишины

Тестовый сервис перестал отвечать. LeetTest продолжал отправлять по 200 запросов в секунду.
К концу двухсекундной паузы ответа ждали **около 400 запросов**.

Все 6 000 запросов в итоге прошли без ошибок. Тест всё равно провалился.

<details>
<summary>Почему тест провалился</summary>

По условиям теста 99 % запросов должны уложиться в 100 мс.
В демонстрационном замере p99 без паузы составил **10,6 мс**, а с паузой вырос до **1,71 с**.

Если генератор ждёт ответа перед следующим запросом, во время паузы падает и нагрузка.
[Как это меняет результат](docs/ru/compare-ghz.md)

</details>

<details>
<summary>Посмотреть запуск в терминале</summary>

<img src="assets/demo.gif" width="100%" alt="Запуск LeetTest в терминале. Сервис перестаёт отвечать, растёт число запросов без ответа, а итоговый отчёт показывает высокий p99.">

</details>

### Первый запуск

[Скачайте LeetTest](https://github.com/yhgrwav/leettest/releases/latest) и распакуйте архив.
В релизах после v0.9.0 конфиги примеров лежат в папке `examples` рядом с программой.
Откройте распакованную папку в терминале.

```sh
./leettest -c examples/stand.yaml -fake
```

В PowerShell запускайте `./leettest.exe`. LeetTest сам имитирует ответы. Через 20 секунд
появится отчёт о задержках и ошибках.

Для v0.9.0 запустите `make demo` из клона репозитория.

### Свой сценарий

Укажите адрес сервиса и gRPC-методы, задайте темп запросов и допустимые задержки.
Для точных замеров запускайте LeetTest на Linux рядом с сервисом.

<details>
<summary>Пример с двумя методами — проверка баланса и перевод</summary>

За пять секунд нагрузка вырастет до 180 проверок баланса и 20 тестовых переводов в секунду.

```yaml
name: wallet                                           # Имя прогона
labels:                                                # Метки для отчёта
  env: local                                           # Окружение

app:                                                   # Подключение к сервису
  target:                                              # Адрес сервиса
    ip: 127.0.0.1                                      # Имя хоста или IP
    port: 50051                                        # Порт gRPC
  tls: false                                           # Шифрование соединения
  connections: 2                                       # Число соединений
  metadata:                                            # gRPC-заголовки для каждого запроса
    x-request-source: leettest                         # Пример произвольного заголовка
  max_response_size: 1MiB                              # Максимальный размер ответа

load:                                                  # Профиль нагрузки
  ramp: 5s                                             # Время разгона до заданного темпа
  warmup: 2s                                           # Начальный интервал без замера задержек
  calls:                                               # Методы, которые нагружаем
    - method: wallet.v1.WalletService/GetBalance       # gRPC-метод чтения баланса
      data:                                            # Поля запроса
        wallet_id: w-42                                # Кошелёк для проверки
      rps: 180                                         # Запросов в секунду
      duration: 20s                                    # Время на заданном темпе
      timeout: 500ms                                   # Сколько ждать ответ
      pass:                                            # Условия прохождения теста
        p95: 80ms                                      # Предел задержки для 95 % запросов
        p99: 150ms                                     # Предел задержки для 99 % запросов
        errors: 1%                                     # Максимальная доля ошибок

    - method: wallet.v1.WalletService/Transfer         # gRPC-метод тестового перевода
      data:                                            # Поля запроса
        from: w-42                                     # Кошелёк отправителя
        to: w-77                                       # Кошелёк получателя
        amount: 100                                    # Сумма перевода
      rps: 20                                          # Запросов в секунду
      duration: 20s                                    # Время на заданном темпе
      timeout: 1s                                      # Сколько ждать ответ
      pass:                                            # Условия прохождения теста
        p99: 250ms                                     # Предел задержки для 99 % запросов
        errors: 0.5%                                   # Максимальная доля ошибок
```

Запустите готовый конфиг с имитацией ответов.

```sh
./leettest -c examples/wallet.yaml -fake
```

В разделе `Thresholds` видно, уложился ли каждый метод в заданные пределы задержки и доли
ошибок. Для замера своего сервиса см. [настройку подключения](docs/ru/guide/connection.md).

</details>

### Запуск без интерактивного экрана

```sh
./leettest -c examples/wallet.yaml -fake -plain
```

`-plain` выводит ход теста в stderr и итоговый отчёт в stdout. Добавьте `-output json`
для машинного разбора. `-yes` пропускает запрос подтверждения при `app.mode: real`.
[Запуск в CI](docs/ru/guide/ci.md)

[Первый прогон](docs/ru/guide/first-run.md) · [Как читать отчёт](docs/ru/report.md) · [Все параметры](docs/ru/reference.md) · [Поиск предела нагрузки](docs/ru/guide/search.md) · [Документация](docs/ru/)
