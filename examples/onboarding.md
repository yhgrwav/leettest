# Interactive onboarding · Интерактивный урок

## English

The lesson uses invented reports to practice deciding whether a latency limit holds, whether two runs are comparable, and whether a load search has measured the service's capacity. It runs locally without a service or an account.

From the repository root, build and start the lesson in a terminal:

```sh
go build -o bin/leettest ./cmd/leettest
./bin/leettest onboarding
```

Choose a goal, answer the questions and use the feedback to retry. Choose `s` to see commands for reproducing the results, or `q` to leave. The lesson menu returns after each exercise.

For a scripted session, supply choices one per line using `-script`:

```sh
printf '1\n2\n2\n3\nq\n' | ./bin/leettest onboarding -script
```

You can save the invented reports to a new directory and run the actual comparison yourself:

```sh
./bin/leettest onboarding -save ./leettest-lesson
./bin/leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/new.json
./bin/leettest compare -max-p99-rise 30% leettest-lesson/base.json leettest-lesson/new.json
./bin/leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/different.json
./bin/leettest compare -max-capacity-drop 10% leettest-lesson/late.json leettest-lesson/capacity.json
```

The comparisons exit with codes 4 (limit missed), 0 (configured limit holds), 2 (runs are incomparable) and 2 (the first search did not measure capacity). The 30% result applies to the selected latency check only.

The example Python script turns the comparison JSON into Markdown for a review or CI step. It keeps the comparison's exit code:

```sh
status=0
./bin/leettest compare -output json -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/new.json > comparison.json || status=$?
python3 examples/report-summary.py --exit-code "$status" comparison.json
```

You should see a failed p99 check, the measured values and the configured limit. The script exits with code 4. It also accepts ordinary run reports. For a first run with no baseline, use `--missing-baseline` and pass its JSON report and exit code.

## Русский

Урок учит на вымышленных отчётах проверять предел задержки, определять сопоставимость прогонов и понимать, удалось ли найти предел нагрузки сервиса. Для него не нужно запускать сервис или регистрироваться.

В корне репозитория соберите программу и запустите урок в терминале:

```sh
go build -o bin/leettest ./cmd/leettest
./bin/leettest onboarding
```

Выберите цель, ответьте на вопросы и попробуйте ещё раз после пояснения. Клавиша `s` показывает команды для повторения результата, `q` завершает урок. После каждого упражнения можно вернуться в меню.

Для запуска из скрипта передавайте по одному ответу на строку с флагом `-script`:

```sh
printf '1\n2\n2\n3\nq\n' | ./bin/leettest onboarding -script
```

Сохраните учебные отчёты в новую папку и самостоятельно выполните сравнения:

```sh
./bin/leettest onboarding -save ./leettest-lesson
./bin/leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/new.json
./bin/leettest compare -max-p99-rise 30% leettest-lesson/base.json leettest-lesson/new.json
./bin/leettest compare -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/different.json
./bin/leettest compare -max-capacity-drop 10% leettest-lesson/late.json leettest-lesson/capacity.json
```

Коды выхода сравнений — 4 (предел нарушен), 0 (заданный предел соблюдён), 2 (прогоны несопоставимы) и 2 (первый поиск не измерил предел). Результат с 30% относится только к выбранной проверке задержки.

Пример скрипта Python формирует Markdown-сводку из JSON для ревью или шага CI, сохраняя код выхода сравнения:

```sh
status=0
./bin/leettest compare -output json -max-p99-rise 20% leettest-lesson/base.json leettest-lesson/new.json > comparison.json || status=$?
python3 examples/report-summary.py --exit-code "$status" comparison.json
```

В сводке будет нарушенная проверка p99, измеренные значения и заданный предел. Скрипт завершится с кодом 4. Он принимает и отчёты обычных прогонов. При первом запуске без эталона добавьте `--missing-baseline`, указав JSON-отчёт прогона и его код выхода.
