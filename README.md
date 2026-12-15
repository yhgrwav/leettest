<div align="center">

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Поддержать](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

[Русский](README.md) · [English](README.en.md) · [Deutsch](README.de.md) · [简体中文](README.zh-CN.md)

</div>

<p align="center">
  <picture>
    <source media="(max-width: 640px)" srcset="assets/readme/cover-mobile-ru.svg">
    <img src="assets/readme/cover-ru.svg" width="100%" alt="LeetTest — нагрузочное тестирование gRPC-сервисов.">
  </picture>
</p>

LeetTest — утилита для нагрузочного тестирования gRPC-сервисов.

## Установить

**Linux и macOS**

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/install.sh | LEETTEST_INSTALL_DIR="$PWD" sh
```

**Windows с установленным Go**

```powershell
$env:GOBIN = $PWD.Path; go install github.com/yhgrwav/leettest/cmd/leettest@v0.9.0
```

Бинарник появится в текущей папке. Проверьте установку командой `./leettest -version`.

## Попробовать

Скачайте конфиг примера и запустите тест со встроенной заглушкой.

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
./leettest -c stand.yaml -fake
```

В Windows используйте `curl.exe` и `./leettest.exe`. Через 20 секунд LeetTest
выведет отчёт о задержках и ошибках.

<img src="assets/demo.gif" width="100%" alt="LeetTest в терминале во время прогона и итоговый отчёт.">

## Настроить тест

Этот конфиг одновременно проверяет баланс и отправляет переводы. Сохраните его как `leettest.yaml`.
Укажите адрес тестового сервиса, его методы и поля запросов.

```yaml
name: wallet-load                                # Имя прогона в отчёте
labels:                                          # Метки для сравнения отчётов
  env: staging                                   # Окружение

app:                                             # Подключение
  target:                                        # Адрес gRPC-сервиса
    ip: 127.0.0.1                                # Имя хоста или IP
    port: 50051                                  # Порт
  tls: false                                     # Без TLS на локальном стенде
  connections: 2                                 # Число gRPC-соединений
  metadata:                                      # Заголовки каждого вызова
    x-request-source: leettest                   # Метка тестового трафика

load:                                            # План нагрузки
  ramp: 10s                                      # Разгон до заданного темпа
  warmup: 5s                                     # Первые 5 с на заданном темпе исключаются из замера
  stop_on_errors: 5%                             # Остановка, если за 5 с у метода более 5 % ошибок
  calls:                                         # Оба метода идут одновременно
    - method: wallet.v1.WalletService/GetBalance # Проверка баланса
      data: {wallet_id: w-42}                    # Кошелёк для запроса баланса
      rps: 180                                   # Запросов в секунду
      duration: 1m                               # Время на заданном темпе, включая прогрев
      timeout: 500ms                             # Сколько ждать ответа
      pass:                                      # Условия прохождения
        p99: 150ms                               # Предел задержки для 99 % запросов
        errors: 1%                               # Допустимая доля ошибок

    - method: wallet.v1.WalletService/Transfer   # Перевод
      data:                                      # Тело запроса
        from: w-42                               # Кошелёк отправителя
        to: w-77                                 # Кошелёк получателя
        amount: 100                              # Сумма перевода
      rps: 20                                    # Запросов в секунду
      duration: 1m                               # Время на заданном темпе, включая прогрев
      timeout: 1s                                # Сколько ждать ответа
      pass:                                      # Условия прохождения
        p99: 300ms                               # Предел задержки для 99 % запросов
        errors: 0.5%                             # Допустимая доля ошибок

export:                                          # Экспорт метрик
  prometheus:                                    # Метрики во время прогона
    listen: 127.0.0.1:9464                       # Адрес, на котором доступен /metrics
    linger: 0s                                   # Закрыть /metrics сразу после прогона
```

Запуск без интерактивного экрана. JSON-отчёт выводится в stdout.

```sh
./leettest -c leettest.yaml -plain -output json
```

TLS, наборы запросов, многошаговые сценарии и поиск предельной нагрузки описаны в [справочнике](docs/ru/reference.md#конфиг).
