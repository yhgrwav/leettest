<div align="center">

<h1><img src="assets/logo.png" width="360" alt="LeetTest"></h1>

[Русский](docs/ru/) · [English](docs/en/) · [Deutsch](docs/de/) · [简体中文](docs/zh-CN/)

[![CI](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/yhgrwav/leettest/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/yhgrwav/leettest.svg)](https://pkg.go.dev/github.com/yhgrwav/leettest)
[![Go version](https://img.shields.io/github/go-mod/go-version/yhgrwav/leettest)](go.mod)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/16533/badge)](https://www.bestpractices.dev/projects/16533)
[![Поддержать](https://img.shields.io/badge/поддержать-USDT%20TRC20-26A17B?logo=tether&logoColor=white)](docs/support.md)

</div>

---

# LeetTest

Нагрузочное тестирование gRPC-сервисов.

<img src="assets/demo.gif" width="100%" alt="Запуск LeetTest в терминале: экран нагрузки, сервис перестаёт отвечать, отчёт показывает запросы без ответа и высокий p99">

### Пример

Сервис посреди прогона перестаёт отвечать на 2 секунды. Нагрузка — 200 запросов в секунду.

| | p99 |
|---|---|
| ghz, по умолчанию (`-c 50`) | 11.6 ms |
| ghz, `--async` | 1.71 s |
| LeetTest | 1.71 s |

p99 — задержка, которую превысил 1 запрос из 100. [ghz](https://github.com/bojand/ghz) — другой
инструмент нагрузки на gRPC: `-c 50` — его 50 воркеров по умолчанию (каждый ждёт ответа перед
следующим запросом), `--async` — режим, где запросы уходят по расписанию, не дожидаясь ответов.
Методика замера и другие режимы — [сравнение с ghz](docs/ru/compare-ghz.md).

### Установка

**Через ИИ-агента** (Claude Code, Cursor и подобные): вставьте ему это и ответьте на его вопросы

```text
Set up LeetTest for my gRPC service following https://raw.githubusercontent.com/yhgrwav/leettest/main/docs/agent.md
```

**Вручную**

Linux и macOS (нужны `curl`, `tar` и `sha256sum`; на macOS — `shasum`). Скопируйте блок целиком и
вставьте в терминал: скачает последний релиз, сверит контрольную сумму с `checksums.txt` релиза,
положит бинарь в `~/.local/bin`:

```sh
v=$(curl -fsSLI https://github.com/yhgrwav/leettest/releases/latest | tr -d '\r' | sed -n 's#.*/tag/##p')
f="leettest_${v#v}_$(uname -s | grep -qi darwin && echo darwin || echo linux)_$(uname -m)"
case $f in *_x86_64*) f=${f%_x86_64}_amd64 ;; *_aarch64*) f=${f%_aarch64}_arm64 ;; esac
f="$f.tar.gz"; d=${TMPDIR:-/tmp}/leettest-install; rm -rf "$d"; mkdir -p "$d"
for n in "$f" checksums.txt; do curl -fsSL -o "$d/$n" "https://github.com/yhgrwav/leettest/releases/download/$v/$n"; done
want=$(awk -v f="$f" '$2 == f || $2 == "*" f { print $1 }' "$d/checksums.txt")
got=$( (cd "$d" && sha256sum "$f" 2>/dev/null) || (cd "$d" && shasum -a 256 "$f") ); got=${got%% *}
[ -n "$want" ] && [ "$got" = "$want" ] || { echo "checksum mismatch for $f"; exit 1; }
mkdir -p "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}" && tar -xzf "$d/$f" -C "$d" leettest
mv "$d/leettest" "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest" && chmod 755 "${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}/leettest"
rm -rf "$d"
export PATH="$PATH:${LEETTEST_INSTALL_DIR:-$HOME/.local/bin}"
```

Другая версия — в первой строке `v=v0.2.0`; другой каталог — `LEETTEST_INSTALL_DIR=~/bin` перед
вставкой и тот же путь вместо `$HOME/.local/bin` в последних трёх строках. Полная установка с
проверкой подписи релиза — в [docs/ru/guide/first-run.md](docs/ru/guide/first-run.md).

Есть и однострочный установщик: он делает те же шаги, но исполняет скачанный скрипт без
собственной проверки — запускайте его только с источника, которому доверяете:

```sh
curl -fsSL https://raw.githubusercontent.com/yhgrwav/leettest/main/install.sh | sh
```

Windows: архив `.zip` со [страницы релизов](https://github.com/yhgrwav/leettest/releases/latest).

Любая ОС с Go 1.26 или новее:

```sh
go install github.com/yhgrwav/leettest/cmd/leettest@latest
```

**Проверить скачанное.** У каждого релиза есть `checksums.txt`, подписанный workflow'ом релиза без
ключа (`checksums.txt.sigstore.json`, [cosign](https://docs.sigstore.dev/cosign/installation/)), и SBOM
на каждый архив (`<архив>.sbom.json`, SPDX JSON; контрольные суммы покрывают и его). Скачайте со
[страницы релизов](https://github.com/yhgrwav/leettest/releases/latest) `checksums.txt`,
`checksums.txt.sigstore.json` и свой архив в одну папку и выполните в ней. Сначала проверка, что
подпись принадлежит workflow'у релиза:

```sh
cosign verify-blob --bundle checksums.txt.sigstore.json --certificate-identity-regexp 'https://github.com/yhgrwav/leettest/.github/workflows/release.yml@refs/tags/v.*' --certificate-oidc-issuer https://token.actions.githubusercontent.com checksums.txt
```

Затем что архив тот, что в списке (на macOS: `shasum -a 256 -c --ignore-missing checksums.txt`):

```sh
sha256sum -c --ignore-missing checksums.txt
```

Блок выше сверяет архив с `checksums.txt`; `install.sh` — тоже, но подпись он не проверяет: эти две
команды и проверяют, что файл выпущен workflow'ом релиза.

Сохраните конфиг как `leettest.yaml`; адрес, порт и метод здесь для примера, подставьте свои:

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
```

```sh
leettest -c leettest.yaml
```

Где запускать и как прочитать отчёт — [первый прогон](docs/ru/guide/first-run.md).

### Документация

| | |
|---|---|
| [Первый прогон](docs/ru/guide/first-run.md) | Пошаговая инструкция: установка, конфиг, отчёт |
| [Подключение](docs/ru/guide/connection.md) | Адрес, TLS, заголовки и токены |
| [Нагрузка](docs/ru/guide/load.md) | Методы, запросы в секунду, длительность, разгон |
| [Поиск точки отказа](docs/ru/guide/search.md) | При какой нагрузке сервис перестаёт справляться |
| [Данные в запросах](docs/ru/guide/data.md) | Разные данные в каждом запросе: файл, шаблоны |
| [Несколько соединений](docs/ru/guide/connections.md) | Нагрузка на все серверы за балансировщиком |
| [Схема из `.proto`](docs/ru/guide/proto.md) | Для сервиса без reflection |
| [Сравнение прогонов](docs/ru/guide/compare.md) | До и после изменения |
| [Grafana](docs/ru/guide/grafana.md) | Прогон в реальном времени |
| [Пороги](docs/ru/guide/thresholds.md) | Критерии прохождения прогона, в том числе для CI |
| [Отчёт](docs/ru/report.md#как-читать-отчёт) | Что значит каждая цифра |
| [Недостоверный прогон](docs/ru/guide/invalid.md) | Когда отчёт отказывается от цифр и почему |
| [CI](docs/ru/guide/ci.md) | Коды выхода, JSON |
| [Справочник](docs/ru/reference.md) | Все поля конфига и флаги |

### О проекте

[Сравнение с ghz, k6, JMeter](docs/ru/why.md#сравнение-с-ghz-k6-и-jmeter) · [План](docs/ru/roadmap.md) ·
[Платная версия](docs/ru/commercial.md) · [Вопросы и отзывы](docs/ru/feedback.md) ·
[Участие](CONTRIBUTING.md) · [Безопасность](SECURITY.md) · [Поддержать](docs/support.md) · Apache 2.0, [лицензия](LICENSE)
