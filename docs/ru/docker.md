# LeetTest в контейнере Docker

[← Назад к документации](README.md)

В образе есть CLI и тестовый стенд. Готового образа в реестре пока нет, соберите его сами:

```sh
git clone https://github.com/yhgrwav/leettest && cd leettest
docker buildx build --platform linux/amd64 -t leettest:local \
  --build-context repo=. --load examples/
```

Прогон с конфигом и отчётом на хосте:

```sh
curl -fLo stand.yaml https://raw.githubusercontent.com/yhgrwav/leettest/v0.9.0/examples/stand.yaml
mkdir -p out
docker run --rm -v "$PWD/stand.yaml:/work/load.yaml:ro" -v "$PWD/out:/work/out" \
  leettest:local -c load.yaml -fake -plain -json-file out/report.json
```

`-fake` нагружает встроенную заглушку. Без него нагрузка пойдёт на `app.target`. До сервиса
на хосте можно достучаться через `--add-host=host.docker.internal:host-gateway`, до другого
контейнера — через `--network container:<имя>`.

Отчёт идёт в stdout, ход прогона — в stderr. `out/report.json` появится на хосте и будет
принадлежать вам, а не root.

## Про образ

- `--load` собирает одну архитектуру. Образ для `linux/amd64` и `linux/arm64` под одним тегом
  собирается только с `--push` в ваш реестр, команда — в начале `examples/Dockerfile`.
- Процесс работает не от root, а под uid 10001.
- Внутри только два бинарника, без Go и исходников.
- Точка входа — `leettest`, флаги пишутся после имени образа. Чтобы запустить стенд
  (`/usr/local/bin/stand`), переопределите entrypoint:

```sh
docker run -d --name lt-stand --entrypoint /usr/local/bin/stand \
  leettest:local -delay 20ms
docker run --rm --network container:lt-stand \
  -v "$PWD/load.yaml:/work/load.yaml:ro" leettest:local -c load.yaml -plain
docker rm -f lt-stand
```

Коды выхода те же: 0 — всё в порядке, 1 — отчёта нет, 2 — прогон недействителен, 3 — остановлен
раньше плана, 4 — предел не выдержан. Как их использовать в CI — в [CI](ci.md).

## compose

`examples/docker-compose.yml` поднимает стенд, даёт короткую нагрузку и кладёт отчёт в `./out`:

```sh
docker compose -f examples/docker-compose.yml up --build
```
