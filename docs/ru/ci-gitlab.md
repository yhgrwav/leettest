# LeetTest в GitLab CI

[← К документации](README.md)

Страница показывает, как завалить пайплайн, когда сервис перестал держать заданные
пределы. Полный контракт кодов выхода и чтения JSON — на странице
[CI](ci.md); здесь только то, чем GitLab отличается.

## Образ

CI-задача берёт LeetTest из контейнерного образа: он собирается из репозитория и
несёт CLI вместе с эталонным стендом
([Docker](docker.md)). Опубликованного образа пока нет, поэтому выложите собранный
образ в реестр, доступный вашему раннеру, и укажите его в `image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

Раннер должен тянуть образ из вашего реестра; для общего Docker Hub образа ещё нет.

## Job

Скопируйте [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) в
`.gitlab-ci.yml` проекта (или включите его `include`) и положите рядом конфиг
нагрузки. job делает четыре вещи, как и любой CI: ставит LeetTest (образ), запускает
сервис, запускает нагрузку, сохраняет JSON-отчёт. В примере стенд поднимает сам job,
чтобы пример был самодостаточен; против своего сервиса уберите строку со стендом и
направьте `app.target` на него.

```yaml
leettest:
  stage: test
  script:
    - stand -delay 20ms &
    - sleep 1
    - rc=0
    - leettest -c examples/ci.yaml -plain -json-file report.json || rc=$?
    - |
      case "$rc" in
        0) echo "load test passed" ;;
        2) echo "invalid run: the numbers are not about the service's load"; exit 1 ;;
        3) echo "the run stopped before its plan"; exit 1 ;;
        4) echo "a pass limit was missed"; exit 1 ;;
        *) echo "leettest exited with $rc and no report"; exit 1 ;;
      esac
  artifacts:
    when: always
    paths:
      - report.json
```

## Вердикт и отчёт

- Код выхода `leettest` — вердикт: ненулевой роняет shell-скрипт, а с ним и job.
  `exit 1` в ветках `case` даёт одно понятное сообщение вместо голого кода.
- Пределы решает `pass` в конфиге: прогон без них вернёт `0`, как бы сервис ни
  отвечал, — это не подтверждение пропускной способности.
- `artifacts.when: always` загружает `report.json` и когда job упал по пределу:
  именно этот отчёт читают разработчики сервиса. Прогон, который не стартовал
  (код выхода `1`), файла не оставляет.

## Где важен раннер

Нагрузка уходит с раннера, поэтому всё между раннером и сервисом входит в латенси,
а раннер без запаса процессора не удержит расписание — отчёт скажет
`generator_late`, код выхода `2`. Запускайте job рядом с сервисом (та же сеть или
service-контейнер) и читайте [где запускать](reference.md#где-запускать).
