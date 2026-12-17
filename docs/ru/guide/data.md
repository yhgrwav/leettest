# Данные в запросах

[← К документации](../README.md)

По умолчанию все запросы метода уходят с одним телом `data`. Если у метода ключ идемпотентности,
запись создаст только первый запрос, а вы измерите повторы. Разные запросы дают два ключа:
`dataset` — файл с телами запросов, и `templates: true` — подстановки `{{uuid}}` и `{{seq}}`.

## Минимальный конфиг

Файл `wallets.jsonl` рядом с конфигом, по одному JSON на строку:

```text
{"wallet_id": "w-1", "currency": "USD"}
{"wallet_id": "w-2", "currency": "EUR"}
{"wallet_id": "w-3", "currency": "USD"}
```

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: wallet.v1.WalletService/GetBalance
      rps: 800
      duration: 1m
      dataset: wallets.jsonl
```

```sh
leettest -c leettest.yaml
```

Строки идут по порядку, после последней снова первая. Путь считается от каталога конфига. Все строки
проверяются до старта; ошибка назовёт номер строки, но не напечатает её содержимое.

Шаблоны вместо файла — новый номер и новый uuid в каждом запросе:

```yaml
app:
  target:
    ip: localhost
    port: 50051
  tls: false

load:
  calls:
    - method: orders.v1.OrderService/Create
      rps: 500
      duration: 1m
      templates: true
      data:
        order_id: "{{seq}}"                # число: номер запроса, с 1
        idempotency_key: "key-{{uuid}}"    # строка: новый uuid в каждом запросе
```

`data` пишется обычным YAML в форме сообщения: enum по имени, `bytes` строкой в base64. Схему
LeetTest берёт у сервиса через reflection, без него — [из `.proto`](proto.md). Все правила — в
[справочнике](../reference.md#тело-запроса).

## Что появится в отчёте

- Под методом с `dataset` — сколько файла ушло в дело, например `data: 3 of 3 requests from
  wallets.jsonl, each used up to 5 times`. Это счёт отданных отправителю запросов, а не того, что
  дошло до сервиса.
- `dataset_order: random` добавляет `, random order, seed 42`. С тем же seed, файлом и числом
  запросов порядок повторится. `dataset_reuse: false` печатает `each at most once`: каждая строка
  уходит не больше одного раза.
- Под строкой метода с шаблонами: `data: templated, seq uuid (last seq 7, ramp and warm-up
  counted)`.
- В JSON — `methods[].dataset` и `methods[].templates`.

## Частые ошибки

- **Плейсхолдер без кавычек.** YAML поймёт `{{` как начало словаря. Пишите `"{{seq}}"`.
- **`{{uuid}}` в числовом поле.** В число можно подставить только `"{{seq}}"`, uuid даст ошибку.
- **`data` и `dataset` вместе.** Ошибка конфига: тело или файл, не оба.
- **Прогону не хватает строк при `dataset_reuse: false`.** Ошибка до старта, с обоими числами.
- **`{{seq}}` в 32-битном поле, а запросов больше, чем оно вмещает.** Ошибка до старта. Используйте
  64-битное поле или строку.
- **Одно тело при ключе идемпотентности.** Измерите повторы, а не создание записи. Нужен
  `{{uuid}}` или `dataset`.

## Дальше

- [Справочник: тело запроса](../reference.md#тело-запроса),
  [шаблоны](../reference.md#запрос-который-меняется-шаблоны),
  [dataset](../reference.md#каждый-раз-другой-запрос-dataset) — все правила.
- [Нагрузка](load.md) — методы, темп, длительность.
- Пример файла: [`examples/ru/wallets.jsonl`](../../../examples/ru/wallets.jsonl).
