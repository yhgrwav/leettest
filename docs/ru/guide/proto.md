# Схема из `.proto`

[← К документации](../README.md)

Схему методов и сообщений LeetTest по умолчанию берёт у сервиса через gRPC server reflection
(сервис сам отдаёт список своих методов и сообщений). Если reflection выключен, метод с телом
`data` не запустится: ошибка скажет это прямо. Схема файлом — два ключа: `app.proto` (файлы
`.proto`) и `app.protoset` (набор описаний методов в одном файле, собранный `protoc`).

## Минимальный конфиг

Файлы `.proto`; пути считаются от каталога файла конфига, здесь они для примера — подставьте свои:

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

Каждый файл должен лежать внутри одного из `import_paths`; там же ищутся его импорты. Не указано —
каталог файла конфига. Стандартным типам (`google/protobuf/…`) путь не нужен. Методы и тела
запросов проверяются до старта по схеме из файлов, как с reflection.

Набор дескрипторов вместо файлов собирает `protoc` (пути для примера, подставьте свои файлы):

```sh
protoc -I proto --include_imports --descriptor_set_out=wallet.protoset proto/wallet/v1/wallet.proto
```

Файл `wallet.protoset` — набор описаний методов со всеми импортами. Конфиг с ним:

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
- Без reflection и без схемы файлом метод без `data` работает: уходит пустое сообщение. Проверить
  его нечем, и об этом печатается предупреждение — в stderr перед прогоном и строкой в отчёте.

## Частые ошибки

- **Reflection выключен, `data` есть, схемы файлом нет.** Ошибка до старта. Дайте `app.proto` или
  `app.protoset`, либо уберите `data`.
- **Файл `.proto` вне `import_paths`.** Ошибка конфига: каждый файл должен лежать внутри одного из
  путей.
- **Пути посчитаны от текущего каталога.** Они считаются от каталога файла конфига.
- **Набор собран без `--include_imports`.** Набор должен содержать импорты файлов; флаг обязателен.

## Дальше

- [Подключение](connection.md#схема-методов-reflection-или-proto) — reflection и схема файлом.
- Примеры на тестовом сервисе без reflection:
  [`examples/ru/proto.yaml`](../../../examples/ru/proto.yaml),
  [`examples/ru/protoset.yaml`](../../../examples/ru/protoset.yaml).
- [Справочник](../reference.md#конфиг) — ключи `app.proto` и `app.protoset`.
