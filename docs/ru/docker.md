# LeetTest в контейнере Docker

[← Назад к документации](README.md)

Образ несёт CLI и эталонный стенд. Он собирается из этого репозитория;
опубликованного образа пока нет, поэтому соберите его один раз:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

Прогон с конфигом с хоста и отчётом на хосте:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` нагружает встроенную заглушку, больше ничего поднимать не нужно; без неё
идти по `app.target`. Сервис на хосте доступен через
`--add-host=host.docker.internal:host-gateway`, либо контейнер входит в сеть
другого контейнера: `--network container:<имя>`.

На stdout — обычный отчёт, на stderr — ход прогона; `out/report.json` лежит на
хосте и принадлежит вашему пользователю, а не root.

## Что даёт сборка

- Образ собирается из клона репозитория; готового образа в реестре нет. `--load` кладёт
  в локальный Docker одну архитектуру; `linux/amd64` и `linux/arm64` под одним тегом
  собирает только `--push` в ваш реестр (команда — в начале `examples/Dockerfile`).
- Не от root: процесс идёт под uid 10001, `/work/out` остаётся записываемым для
  смонтированной папки хоста.
- Только два бинаря: в финальном слое нет ни тулчейна Go, ни исходников.
- Точка входа — `leettest`; любой флаг пишется после имени образа. Стенд лежит в
  `/usr/local/bin/stand` — чтобы его запустить, переопределите entrypoint:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Коды выхода — тот же контракт, что у любого прогона: 0 — нормально, 1 — отчёта
нет (прогон не состоялся или отчёт не записан), 2 — прогон невалиден, 3 — остановлен
до плана, 4 — предел не выдержан. В CI этот код и
есть вердикт — см. [CI](ci.md).

## compose

`examples/docker-compose.yml` поднимает эталонный стенд и прогоняет короткую
нагрузку против него, отчёт кладёт в `./out`:

```sh
docker compose -f examples/docker-compose.yml up --build
```
