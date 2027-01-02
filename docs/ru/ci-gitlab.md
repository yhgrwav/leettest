# LeetTest в GitLab CI

[← К документации](README.md)

Как уронить пайплайн, если сервис не держит заданные пределы. Коды выхода и JSON описаны в
[CI](ci.md), здесь только то, что отличается в GitLab.

## Образ

Job берёт LeetTest из образа ([Docker](docker.md)). Готового образа пока нет: соберите его, выложите
в реестр, доступный раннеру, и укажите в `image`:

```sh
docker buildx build --platform linux/amd64 -t registry.example.com/team/leettest:1.0.0 \
  --build-context repo=. --push examples/
```

## Job

Скопируйте [`examples/gitlab-ci.yml`](../../examples/gitlab-ci.yml) в `.gitlab-ci.yml` (или
подключите через `include`) и положите рядом конфиг нагрузки. В примере job сам поднимает стенд.
Для своего сервиса уберите строку со стендом и укажите сервис в `app.target`.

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

- Ненулевой код `leettest` роняет job. `case` печатает понятное сообщение вместо голого кода.
- Без `pass` достоверный прогон, выполнивший план, возвращает `0` независимо от ответов сервиса.
  Недостоверный прогон возвращает `2`, даже если план не завершён. Достоверный прогон,
  остановленный раньше плана и записавший отчёт, возвращает `3`.
- `artifacts.when: always` сохраняет `report.json`, даже если job упал по пределу. Если прогон не
  стартовал (код `1`), файла не будет.

## Где важен раннер

Нагрузка идёт с раннера, так что всё между ним и сервисом попадёт в задержку. Если раннеру не
хватит процессора, отчёт скажет `generator_late`, код `2`. Запускайте job рядом с сервисом (та же
сеть или service-контейнер), см. [где запускать](reference.md#где-запускать).
