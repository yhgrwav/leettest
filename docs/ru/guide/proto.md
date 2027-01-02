# Схема из `.proto`

[← К документации](../README.md)

По умолчанию LeetTest берёт схему у сервиса через gRPC server reflection. Если reflection
выключен, метод с `data` не запустится. Тогда схему можно дать файлом: `app.proto` (файлы `.proto`)
или `app.protoset` (набор дескрипторов, собранный `protoc`).

## Минимальный конфиг

С файлами `.proto` (пути от каталога конфига, подставьте свои):

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  proto:
    files:
      - proto/wallet/v1/wallet.proto
    import_paths:
      - proto

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

```sh
leettest -c leettest.yaml
```

Каждый файл должен лежать внутри одного из `import_paths`, там же ищутся импорты. По умолчанию это
каталог конфига. Для `google/protobuf/…` путь не нужен. Методы и тела запросов проверяются до старта
так же, как с reflection.

Набор дескрипторов собирает `protoc`:

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

Конфиг с ним:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false
  protoset: wallet.protoset

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      data:
        wallet_id: "w-123"
```

`app.proto` и `app.protoset` вместе — ошибка конфига.

## Что появится в отчёте

- В JSON `methods_source` называет, откуда взяты методы: `reflection`, `proto` или `protoset`.
- Без reflection и без схемы метод без `data` всё равно работает: уходит пустое сообщение. Проверить
  его нечем, поэтому будет предупреждение в stderr и строка в отчёте.

## Частые ошибки

- **Reflection выключен, `data` есть, схемы файлом нет.** Ошибка до старта. Дайте `app.proto` или
  `app.protoset`, либо уберите `data`.
- **Файл `.proto` вне `import_paths`.** Ошибка конфига.
- **Пути от текущего каталога.** Пути считаются от каталога конфига.
- **Набор собран без `--include_imports`.** Без импортов набор не годится, флаг обязателен.

## Осмотр схемы: `leettest inspect` (не выпущено)

`leettest inspect` читает схему, не создавая конфиг и не вызывая прикладных методов. Укажите один источник:
с `-proto` или `-protoset` команда читает локальные файлы, а с `-target` обращается к серверу через gRPC reflection.

Список методов из файлов (порядок лексический, вид RPC у каждого):

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto
```

```text
wallet.v1.WalletService/GetBalance wallet.v1.GetBalanceRequest -> wallet.v1.Balance unary
wallet.v1.WalletService/Transfer wallet.v1.TransferRequest -> wallet.v1.TransferReply unary
```

Тот же список из набора дескрипторов или через reflection у живого сервиса:

```sh
leettest inspect -protoset wallet.protoset
leettest inspect -target localhost:50051
```

Для сервиса с авторизацией используйте свой доверенный сценарий. Например, для локального стенда с mTLS из `examples/tour-tls.yaml`:

```sh
leettest inspect -c examples/tour-tls.yaml
```

Команда покажет методы через reflection с адресом, параметрами TLS и заголовками из конфига. Нагрузки и вызова методов приложения нет. При `tls: false` заголовки идут без шифрования.

Один метод с сигнатурой и определениями типов (поля по номеру, map как `map<ключ, значение>`, enum в
порядке объявления; каждый тип один раз, циклы — ссылками, `google.protobuf.Any` не раскрывается):

```sh
leettest inspect -proto proto/wallet/v1/wallet.proto -import-path proto \
  -method wallet.v1.WalletService/GetBalance
```

Коды выхода: `0` — результат полный, `1` — ошибка с пустым stdout и диагностикой в stderr. Подробно —
[справочник](../reference.md#осмотр-схемы-leettest-inspect-не-выпущено).

## Дальше

- [Подключение](connection.md#схема-методов-reflection-или-proto) — reflection и схема файлом.
- Примеры на тестовом сервисе без reflection:
  [`examples/ru/proto.yaml`](../../../examples/ru/proto.yaml),
  [`examples/ru/protoset.yaml`](../../../examples/ru/protoset.yaml).
- [Справочник](../reference.md#конфиг) — ключи `app.proto` и `app.protoset`.
