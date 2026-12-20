# Сайт LeetTest

Статический сайт: чистые HTML и CSS, без сборки, зависимостей, аналитики и трекеров.

- `index.html` — главная;
- `enterprise/`, `pricing/`, `method/`, `accuracy/`, `security/`, `support/`, `faq/` — страницы с адресами `/enterprise`, `/pricing` и так далее;
- `style.css` — стили, светлая и тёмная тема по настройке системы.

Цены, скидка беты и условия поддержки — решения владельца: меняются прямо в `pricing/index.html`, `support/index.html` и `faq/index.html`.

Посмотреть локально: `python3 -m http.server -d site 8000`, затем открыть `http://localhost:8000`.

## Подключить к Cloudflare Pages

Делается один раз, в панели Cloudflare.

1. Откройте [dash.cloudflare.com](https://dash.cloudflare.com), слева выберите **Workers & Pages**.
2. Нажмите **Create application**, затем вкладку **Pages** и **Connect to Git**.
3. Войдите через GitHub и разрешите доступ к репозиторию `yhgrwav/leettest`. Достаточно выдать доступ только к нему.
4. Выберите репозиторий и ветку `main` (**Production branch**).
5. В настройках сборки:
   - **Framework preset**: `None`;
   - **Build command**: оставьте пустым;
   - **Build output directory**: `site`;
   - **Root directory**: оставьте пустым.
6. Нажмите **Save and Deploy**. Через минуту сайт откроется по адресу вида `имя-проекта.pages.dev`.

## Как обновлять

Ничего делать в панели не нужно. Правка файлов в `site/`, слитая в `main`, публикуется сама. Каждый PR получает свой временный адрес для проверки, он виден в проверках PR.

## Когда выберете адрес

- Свой домен: в проекте Pages откройте **Custom domains** и добавьте домен.
- Ссылку на сайт в `README.md` репозитория добавим после того, как адрес решён окончательно.
