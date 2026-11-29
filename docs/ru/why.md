# LeetTest, ghz, k6 и JMeter: сравнение

[← К документации](README.md)

LeetTest — инструмент для gRPC. Главный вопрос, на который он отвечает: при какой нагрузке сервис
перестаёт справляться. Страница сравнивает его с ghz, k6 и JMeter по конкретным пунктам; для каждого
пункта указан источник. Приоритеты проекта: сначала корректность измерений, затем удобство, затем
скорость.

## Сравнение с ghz, k6 и JMeter

🟢 есть · 🔴 нет · 🟡 частично или с доработкой (слово в ячейке — какой именно). Числа в
квадратных скобках — [источники](#источники) внизу страницы. JMeter — версия 5.6.3 с плагином для gRPC: сам
JMeter gRPC не умеет [20][21].

**Что можно запустить**

| Что проверяем | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| gRPC без плагина | 🟢 [1] | 🟢 [13] | 🟡 плагин [20][21] | 🟢 |
| Метод без `.proto`, по server reflection | 🟢 [3] | 🟢 [14] | 🔴 нужны `.proto` [21] | 🟢 |
| Сервис без reflection: схема из `.proto` или protoset | 🟢 [3] | 🟢 [15] | 🟢 [21] | 🟢 |
| Несколько методов, у каждого свой RPS, в одном прогоне | 🔴 один метод [1] | 🟡 сценарии в скрипте [10] | 🟡 группы потоков [22] | 🟢 |
| Нагрузка описана без своего кода | 🟢 флаги, JSON, TOML [2] | 🔴 JavaScript [10] | 🟢 план `.jmx` [28] | 🟢 YAML |
| Разгон до целевого RPS, затем ровная нагрузка | 🟢 [7] | 🟢 [16] | 🟡 экспериментально [23] | 🟢 |
| Пороги и код выхода для CI | 🔴 [8] | 🟢 [17] | 🔴 [20][26] | 🟢 |
| Поле ответа идёт в следующий запрос | 🔴 [9] | 🟡 скрипт [18] | 🟢 постпроцессоры [27] | 🔴 [roadmap](roadmap.md#дальше) |
| Поиск нагрузки, на которой цель ломается | 🔴 [8] | 🟡 скрипт [19] | 🔴 [20] | 🟢 ступени |

**Как измеряется**

| Что проверяем | ghz | k6 | JMeter | LeetTest |
|---|---|---|---|---|
| Нагрузка не падает, когда цель замедлилась (открытая модель) | 🟡 `--async`, не по умолчанию [4] | 🟡 свой исполнитель, не по умолчанию [11] | 🟡 экспериментально, не по умолчанию [23] | 🟢 только открытая модель |
| Опоздание самого генератора попадает в латенси | 🔴 нет: от отправки [5] | 🔴 нет: от отправки, неотправленные — в `dropped_iterations` [12][13] | 🔴 нет: от отправки [24] | 🟢 |
| Упавшие и оборванные таймаутом вызовы входят в перцентили | 🟡 `--count-errors`, не по умолчанию [6] | 🟢 [13] | 🟢 [25] | 🟢 упавшие — своими перцентилями по категориям, оборванные — нижней границей |

**Сколько выдерживает и насколько ровно**

| Что меряем | ghz | k6 | LeetTest |
|---|---|---|---|
| Запросов в секунду, которые держит одно ядро; цель отвечает сразу (больше — лучше) | 9 300 | 4 750 | 35 550 |
| Ровность расписания при 1000 запросов в секунду: разрыв между соседними запросами у цели, медиана / p99 / p99,9 / максимум; идеал — 1 мс (медиана: ближе к 1 мс — лучше; p99 / p99,9 / максимум: меньше — лучше) ² | 1,1 / 1,75 / 3,5 / 9,3 мс | 0,59 / 1,8 / 2,05 / 14,7 мс | 1,5 / 1,68 / 1,88 / 3,1 мс |
| Сколько инструмент добавляет к латенси; цель отвечает за 20 мс, 500 запросов в секунду; p50 / p99 (меньше — лучше) | 0,33 / 0,31 мс | 0,33 / 0,49 мс | 0,98 / 1,3 мс ¹ |

Эти три строки меряют разные вещи, общего зачёта по ним нет. Пропускная способность на ядро выше у
LeetTest; медиана разрыва ближе к 1 мс у ghz, а p99 и хвост разрыва — у LeetTest; добавка к латенси
меньше у ghz и k6. JMeter не измерялся. ¹ LeetTest
считает латенси от момента, на который вызов был запланирован, ghz и k6 — от отправки (строка
«Опоздание самого генератора попадает в латенси» выше); при `GOMAXPROCS=1` LeetTest в этом прогоне
начинал вызовы позже срока (p99 около 1,1 мс, отдельные — до 2,5 мс), и это опоздание попадает
только в его число. Источник этой оценки — прогон `compare-perf`, описанный ниже; отдельного
вывода для неё в репозитории нет. ² В прогоне инструменты посылали 999–1001 запрос в каждую
устойчивую секунду, так что средний разрыв — 1 мс; медиана не в 1 мс значит, что запросы идут
неровно, а не что скорость другая.

Как измерено. Каждый инструмент работает в своём Docker-контейнере с одним ядром (`--cpus=1`,
`GOMAXPROCS=1`), эталонный стенд — в другом, с четырьмя. Числа считает стенд по тому, когда к нему
пришли вызовы, а не отчёты инструментов; в третьей строке — p50 и p99 самого инструмента минус
время, которое стенд держал ответ, на том же перцентиле. ghz v0.121.0 с `--async`; k6 v2.3.0 с
постоянной скоростью прибытия и 100 заранее созданными виртуальными пользователями (он открывает
соединение на каждого); LeetTest с одним соединением. Три прогона по 20 секунд, во второй и третьей
строках — медиана. Скорость в первой строке выдержана, если, не считая первых двух секунд и
последней, до стенда дошло не менее 99,9% запланированных вызовов и ни одна секунда не упала ниже
99% скорости; точка засчитана, когда её выдержали минимум два прогона из трёх. LeetTest с четырьмя
ядрами выдержал 86 750 запросов в секунду, а 108 400 — нет, так что в первой строке стенд не был
пределом. Одна машина: 24 логических ядра, Linux в WSL2 под Docker Desktop. Первая строка снята
30 ноября 2026 — [прогон](../../test/measure/numbers/rps-1core-2026-11-30.txt), вторая и третья —
12–13 октября 2026.

Повторить (нужны Docker и Go, команда запускается из корня репозитория):

```
go run ./test/compare-perf -runs 3 -duration 20s
```

В конце команда печатает таблицы и сохраняет их в `test/compare-perf/out/summary.md`; полный
прогон занимает до трёх часов. `-plan` печатает все настройки и команды, ничего не запуская.

В таблице 🟢 только у LeetTest: открытая модель как единственная, учёт опоздания генератора, поиск
точки отказа. Там, где у LeetTest 🔴, — связывание вызовов (поле ответа идёт в следующий запрос): оно
есть у k6 и JMeter, у LeetTest его пока нет, порядок — в [roadmap](roadmap.md). Разгон до целевого
RPS (`load.ramp`), пороги для CI (`pass`) и работа без reflection (`.proto`, protoset) у LeetTest
есть.

## Несколько методов в одном прогоне

Нагрузка описывается как несколько методов одновременно: у каждого своя интенсивность и своя
длительность, всё в одном прогоне и одном отчёте. ghz запускает один метод на прогон [1]; k6 и
JMeter описывают несколько методов сценариями или группами потоков [10][22].

## Отсчёт латенси от расписания

Латенси отсчитывается от момента, на который запрос был запланирован, а не от момента, когда его
удалось отправить, и включает время в очереди на стороне генератора. Пример: цель зависла на секунду,
запрос по расписанию вышел в начале паузы и ответ пришёл через 1005 мс. Отсчёт от расписания
даёт `1005ms`; отсчёт от отправки (ghz, k6, JMeter [5][13][24]) при запросе, вставшем в очередь у
генератора, даёт меньшее число. Опыт на стенде — на странице [LeetTest и ghz](compare-ghz.md).

Нагрузка подаётся по расписанию: заданный RPS не зависит от того, успевает ли сервис отвечать.

Запрос, оборванный таймаутом, не подменяется числом. Про него известно одно — он длился дольше
таймаута, — и если такие запросы могли бы занять место перцентиля, отчёт печатает не число, а
нижнюю границу: `p99 >2.0s`.

## Работа без подготовки

Для запуска достаточно адреса сервиса и имени метода. Описание метода инструмент получает у
самого сервиса через gRPC server reflection: ни файлов `.proto`, ни кодогенерации, ни сборочных
шагов. Тело запроса пишется в конфиге обычным YAML и собирается по схеме сервиса до старта.

## Декларативное описание

Нагрузка задаётся конфигурационным файлом, а не программой. Файл хранится вместе с кодом
сервиса и проходит через код-ревью. Программы-сценария нет, поэтому нет и её ошибок; ошибки в
самом файле (неверные пределы, не тот метод) остаются возможными.

## Сообщения об ошибках и ход прогона

Сообщения об ошибках называют место и причину. Неизвестный ключ в конфигурации и нулевая
интенсивность считаются ошибками, а не молчаливо принимаются: прогон, который не отправил ни
одного запроса, не выглядит успешным. Состояние прогона видно в реальном времени: текущая
интенсивность, количество запросов в полёте, доля ошибок, перцентили.

## Источники

Версии: ghz v0.121.0 (последний релиз), k6 v2.3.0, JMeter 5.6.3 с плагином jmeter-grpc-request
v2.0.2. Проверено 2026-10-12. Исходники — на теге версии, документация k6 — на коммите
[`b5fdef3`](https://github.com/grafana/k6-docs/tree/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x).

**ghz**

1. Один метод на прогон: `--call` принимает одно имя, запуск — `runner.Run(cfg.Call, …)` —
   [`cmd/ghz/main.go` L40](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L40),
   [L334](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334).
2. Нагрузка задаётся флагами или файлом JSON/TOML —
   [`cmd/ghz/main.go` L28](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28).
3. Описание метода берётся из `.proto`, protoset, а без них — через reflection —
   [`runner/requester.go` L79–L113](https://github.com/bojand/ghz/blob/v0.121.0/runner/requester.go#L79-L113).
4. Синхронный воркер ждёт вызов, с `--async` запускает горутину на вызов —
   [`runner/worker.go` L47–L70](https://github.com/bojand/ghz/blob/v0.121.0/runner/worker.go#L47-L70);
   флаг — [`cmd/ghz/main.go` L78](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L78).
5. Длительность вызова — `EndTime − BeginTime` из событий gRPC stats —
   [`runner/stats_handler.go` L44](https://github.com/bojand/ghz/blob/v0.121.0/runner/stats_handler.go#L44).
6. В перцентили и гистограмму идут только вызовы без ошибки, пока не задан `--count-errors` —
   [`runner/reporter.go` L259–L264](https://github.com/bojand/ghz/blob/v0.121.0/runner/reporter.go#L259-L264),
   [`cmd/ghz/main.go` L218](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L218).
   Ответ мейнтейнера: «the stats are only based on successful / OK responses» —
   [issue 248](https://github.com/bojand/ghz/issues/248).
7. `--rps` и профили `--load-schedule` const/step/line —
   [`cmd/ghz/main.go` L82–L109](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L82-L109).
8. Ненулевой код выхода — только если не удалось запустить прогон или записать отчёт; флагов
   порогов нет. Весь список флагов —
   [`cmd/ghz/main.go` L28–L279](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L28-L279),
   выход — [L334–L342](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L334-L342), [L385–L392](https://github.com/bojand/ghz/blob/v0.121.0/cmd/ghz/main.go#L385-L392).
9. Данные шаблона вызова (`CallData`) не содержат ответа предыдущего вызова —
   [`runner/calldata.go` L32–L46](https://github.com/bojand/ghz/blob/v0.121.0/runner/calldata.go#L32-L46).

**k6**

10. Несколько сценариев в одном скрипте, у каждого свой исполнитель и своя JavaScript-функция
    (`exec`) —
    [Scenarios](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L13-L18),
    [таблица опций, `exec`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/_index.md#L90).
11. Открытая модель — только в исполнителях arrival-rate; `vus` с `duration` — это
    исполнитель constant-vus, то есть закрытая модель —
    [Open and closed models](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/open-vs-closed.md#L9-L13),
    [Options, `duration`](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/k6-options/reference.md#L329).
12. Без свободного VU итерация отбрасывается и попадает в счётчик `dropped_iterations` —
    [Dropped iterations](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/concepts/dropped-iterations.md#L10-L25).
13. `grpc_req_duration` пишется на событии End каждого вызова как `EndTime − BeginTime`, статус
    — тегом —
    [`internal/lib/netext/grpcext/conn.go` L282–L295](https://github.com/grafana/k6/blob/v2.3.0/internal/lib/netext/grpcext/conn.go#L282-L295).
14. `reflect: true` в параметрах `connect` —
    [Client.connect](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-connect-connect-address-params.md#L26).
15. `Client.load` читает `.proto` —
    [Client.load](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-load.md#L11-L18).
16. Исполнитель `ramping-arrival-rate` меняет темп по стадиям —
    [Ramping arrival rate](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/scenarios/executors/ramping-arrival-rate.md#L8-L16).
17. Проваленный порог — ненулевой код выхода, 99 —
    [Thresholds](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/using-k6/thresholds.md#L70-L80),
    [`errext/exitcodes/codes.go` L18](https://github.com/grafana/k6/blob/v2.3.0/errext/exitcodes/codes.go#L18).
18. `Client.invoke` возвращает объект ответа в скрипт —
    [Client.invoke](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/javascript-api/k6-net-grpc/client/client-invoke.md#L24-L28).
19. Тест точки отказа — `ramping-arrival-rate` и порог с `abortOnFail` —
    [Breakpoint testing](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L66-L75),
    [L102–L106](https://github.com/grafana/k6-docs/blob/b5fdef340160ab85c28de9b918726a6729dbc0f1/docs/sources/k6/v2.3.x/testing-guides/test-types/breakpoint-testing.md#L102-L106).

**JMeter**

20. В справочнике компонентов JMeter 5.6.3 нет gRPC-сэмплера (слова gRPC в нём нет), нет порогов
    по перцентилю и поиска точки отказа —
    [`xdocs/usermanual/component_reference.xml`](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml).
21. Плагин jmeter-grpc-request v2.0.2 — продолжение архивного zalopay-oss, его ставит JMeter
    Plugins Manager: только unary-вызовы, на входе папка с `.proto` —
    [README L19, L28](https://github.com/bakthava/jmeter-grpc-request/blob/v2.0.2/README.md#L19),
    [Plugins Manager](https://github.com/undera/jmeter-plugins/blob/cdaa5ac7d27f081787f57d69133e8c34b14b133f/site/dat/repo/various.json#L1752-L1826).
22. Один план — несколько групп потоков; у Constant Throughput Timer и у Open Model Thread Group
    свой темп на группу —
    [`component_reference.xml` L5153](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5153),
    [L5228](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5228),
    [L6517–L6521](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6517-L6521).
23. Open Model Thread Group «is experimental»; расписание `rate(…) random_arrivals(…) rate(…)`
    меняет темп линейно; обычная Thread Group — пул потоков с числом итераций —
    [`component_reference.xml` L6519–L6526](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6519-L6526),
    [L6619–L6621](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6619-L6621).
24. Elapsed time — «от момента перед отправкой запроса до получения последнего ответа» —
    [`xdocs/usermanual/glossary.xml` L34–L35](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/glossary.xml#L34-L35).
25. В Aggregate Report и в HTML-отчёт время каждого вызова попадает и при ошибке —
    [`SamplingStatCalculator.java` L185](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/visualizers/SamplingStatCalculator.java#L185),
    [`StatisticsSummaryConsumer.java` L79–L88](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/report/processor/StatisticsSummaryConsumer.java#L79-L88).
26. В коде запуска `System.exit(1)` — только при ошибке запуска, плюс свойство, выключенное по
    умолчанию, для остановки потоков; Duration Assertion помечает проваленным отдельный ответ, а
    не прогон —
    [`JMeter.java` L519](https://github.com/apache/jmeter/blob/rel/v5.6.3/src/core/src/main/java/org/apache/jmeter/JMeter.java#L519),
    [`get-started.xml` L476–L478](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L476-L478),
    [`component_reference.xml` L4695–L4698](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L4695-L4698).
27. Постпроцессоры JSON Extractor и Regular Expression Extractor берут значения из ответа
    сэмплера и сохраняют в переменную —
    [`component_reference.xml` L6334](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L6334),
    [L5797](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/component_reference.xml#L5797).
28. План хранится в файле `.jmx`, запускается `jmeter -n -t план.jmx` —
    [`xdocs/usermanual/get-started.xml` L474](https://github.com/apache/jmeter/blob/rel/v5.6.3/xdocs/usermanual/get-started.xml#L474).

