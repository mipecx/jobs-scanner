# jobs-scanner

[![CI](https://github.com/mipecx/jobs-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/mipecx/jobs-scanner/actions/workflows/ci.yml)

**Русский** · [English](README.en.md)

Собирает Go/backend-вакансии с нескольких джоб-бордов в один отсортированный
поток (JSON Lines) и рисует самодостаточную HTML-страницу для отбора.

![Страница ревью](docs/preview.png)

## Возможности

- **17 типов источников** в едином формате: hh.ru, Хабр Карьера, getmatch,
  Работа России, golangprojects, wellfound, himalayas, remoteok, remotive,
  We Work Remotely, Jobicy, Arbeitnow, workingnomads, reddit — и **публичные
  Telegram-каналы** (в поставляемом конфиге около двух десятков каналов про Go и IT).
- **Чистка между источниками**: вакансии старше `max_age_days` отбрасываются,
  а одна и та же вакансия, пришедшая дважды (с двух бордов или репостом в
  нескольких каналах), остаётся одна.
- **Скоринг 0..100**: правила по ключевым словам (в т.ч. штрафы за мусор),
  бонус за зарплату и за свежесть; сортировка по скору.
- **Единый вывод**: JSON Lines (по умолчанию) или один JSON-массив.
- **Страница ревью**: поиск, фильтры по источнику и скору, сортировка,
  отметки ★ шорт-лист / ✓ откликнулся / ✕ скрыть.
- **Общий HTTP-слой**: троттлинг, ретраи с backoff, `Retry-After`,
  прокси HTTP(S) и SOCKS5.

## Запуск по расписанию

`-headless` выключает веб-сервер и браузер (даже если `serve: true` в конфиге)
и только пишет результат: `jobs-scanner -headless -out vacancies.json`. Этот режим
нужен для cron и launchd.

## Источники

| `type`               | Борд                 | Как берём                                |
| -------------------- | -------------------- | ---------------------------------------- |
| `hh` (алиас `hhweb`) | hh.ru                | сайт (SSR HTML), по 20 карточек на страницу |
| `golangprojects`     | golangprojects.com   | RSS `/rss.xml`                           |
| `habr`               | career.habr.com      | страница поиска (SSR HTML)               |
| `workingnomads`      | workingnomads.com    | JSON `/api/exposed_jobs/`                |
| `wellfound`          | wellfound.com        | `__NEXT_DATA__` (Apollo-кеш)             |
| `reddit`             | сабреддит            | Atom `/r/<sub>/.rss`                     |
| `himalayas`          | himalayas.app        | JSON `/jobs/api/search?q=` (постранично) |
| `remoteok`           | remoteok.com         | JSON `/api`, фильтр на нашей стороне     |
| `remotive`           | remotive.com         | JSON `/api/remote-jobs`                  |
| `weworkremotely`     | weworkremotely.com   | RSS, по ленте на категорию               |
| `jobicy`             | jobicy.com           | JSON `/api/v2/remote-jobs`               |
| `arbeitnow`          | arbeitnow.com        | JSON `/api/job-board-api` (постранично)  |
| `trudvsem`           | trudvsem.ru          | открытые данные, JSON `/api/v1/vacancies`|
| `getmatch`           | getmatch.ru          | JSON `/api/offers`, фильтр у нас         |
| `telegram`           | публичные каналы     | веб-превью `t.me/s/<канал>`              |
| `hackernews`         | Hacker News          | посты «Ask HN: Who is hiring?» через Algolia API |
| `rss`                | любая RSS-лента      | список `urls`, фильтр `query` у нас      |

### Telegram-каналы

Источник `telegram` читает публичные каналы через их веб-превью: ключ API,
бот и логин не нужны. Каналы перечисляются в `channels`; на странице превью
около 20 постов, `max_pages` задаёт глубину, `max_age_days` отбрасывает
старые посты. Канал работает, только если у него включено превью (проверь,
открыв `https://t.me/s/<канал>` в браузере).

```yaml
- type: telegram
  channels: [go_vacancies, godevjob]   # каналы про Go: берём все вакансии
  max_pages: 3
  max_age_days: 60

- type: telegram
  query: go                            # общие IT-каналы: только посты с упоминанием Go
  channels: [backend_frontend_jobs, ITStartJob]
```

Заголовком становится первая содержательная строка поста; зарплата, место,
компания, уровень и удалёнка берутся из привычных пометок (`Зарплата:`, `📍`,
`#remote`), весь текст сохраняется как описание. Посты, не похожие на
вакансию (реклама, дайджесты), пропускаются. Мёртвые каналы попадают в лог и
не ломают запуск.

`reddit` в поставляемом конфиге выключен: reddit.com отвечает 404/429 на
запросы ленты без авторизации из многих сетей.

## Запуск

Требуется Go 1.26+.

```sh
go run .                         # собрать, поднять страницу и открыть браузер
go run . --html vacancies.html   # записать статичную страницу и выйти
go run . --only hh,habr          # только выбранные источники
go run . --out vacancies.jsonl   # писать JSON Lines в файл (по умолчанию — stdout)
```

| Флаг       | По умолчанию | Значение                                              |
| ---------- | ------------ | ----------------------------------------------------- |
| `--config` | `config.yaml`| путь к YAML-конфигу                                    |
| `--only`   | все `enabled`| список `type` через запятую                            |
| `--out`    | stdout       | файл для JSON                                          |
| `--html`   | —            | записать статичную страницу и выйти                    |
| `--serve`  | из конфига   | поднять локальный сервер со страницей ревью            |
| `--addr`   | `127.0.0.1:8080` | адрес сервера                                      |
| `--open`   | из конфига   | открыть страницу в браузере                            |

Приоритет режимов: если задан `--html` — пишется статичный файл и команда
завершается; иначе `--serve` (или `output.serve: true`) поднимает сервер.

## Пример вывода

Каждая строка — один объект (пустые поля опускаются):

```json
{
  "score": 100,
  "title": "Junior Go Developer",
  "company": "ITK academy",
  "salary": "от 75 000 до 125 000 ₽",
  "location": "Казань",
  "experience": "Junior",
  "schedule": "Можно удалённо",
  "url": "https://career.habr.com/vacancies/1000168365",
  "source": "habr",
  "published_at": "2026-10-14T11:27:12Z",
  "raw_date": "2026-10-14T14:27:12+03:00"
}
```

Поля записи: `score`, `title`, `company`, `salary`, `location`, `experience`,
`schedule`, `url`, `source`, `published_at`, `raw_date`, `skills`,
`description`, `raw_text`.

## Конфигурация

Всё лежит в `config.yaml`. Неизвестные ключи отклоняются — опечатка падает
с ошибкой, а не игнорируется молча.

### `output`

| Ключ     | Значение                                                         |
| -------- | ---------------------------------------------------------------- |
| `format` | `jsonl` (по умолчанию) или `json` (массив)                        |
| `path`   | файл для JSON; пусто — stdout                                     |
| `serve`  | поднимать локальный сервер со страницей ревью                    |
| `addr`   | адрес сервера, например `127.0.0.1:8080`                          |
| `open`   | открывать страницу в браузере                                    |
| `marks`  | файл отметок, по умолчанию `vacancies.marks.json`                 |
| `html`   | путь статичной страницы (режим без сервера)                       |

### `scoring`

Правила применяются по порядку; правило добавляет `weight`, если в выбранном
поле нашлось любое из `contains` (и не нашлось ничего из `absent`).
`weight` может быть отрицательным. Итог зажимается в 0..100.

Доступные поля: `title`, `company`, `salary`, `location`, `experience`,
`schedule`, `description`, `raw_text`, `source`, `any` (все поля вместе,
по умолчанию).

Правила из поставляемого `config.yaml`:

| Поле         | Условие                                                              | Вес |
| ------------ | -------------------------------------------------------------------- | --- |
| `title`      | есть `go` / `golang`                                                  | +45 |
| `title`      | есть `junior` / `intern` / `стажёр` / `джун` / `trainee`              | +35 |
| `experience` | есть `junior` / `no experience` / `без опыта` / `1-3`                 | +10 |
| `schedule`   | есть `remote` / `удалённо`                                            | +15 |
| `location`   | есть `remote` / `удалённо`                                            | +10 |
| `title`      | **нет** ни `developer`, `engineer`, `разработ…`, `backend`, `инжен…` — то есть бренд «Яндекс Go» без роли разработчика | −80 |
| `title`      | чужой стек: `python`, `java`, `php`, `node`, `react`, `frontend`, `qa`, `тест`, `1с`, `c++`, `.net`, … | −60 |
| `title`      | не-инженерные роли: `диспетчер`, `поддержка`, `менеджер`, `аналитик`, `рекрутер`, `support`, … | −60 |
| `title`      | выше цели: `senior`, `lead`, `principal`, `architect`, `head`         | −40 |

Плюс `salary_bonus: 5`, если указана зарплата, и бонус за свежесть
(`recency: {weight: 15, days: 30}` — линейно затухает до нуля за 30 дней).

Важно: одиночное слово `go` матчится по границам слова (не ловит `google`),
но при этом дополнительно ловит `golang`.

### `sources`

Один элемент массива — один борд. Общие поля: `type`, `enabled`
(`false` — пропустить), `base_url`, `user_agent`, `proxy_url`,
`min_interval` (например `200ms` или `-1`), `max_retries`.

Специфичные поля по типам:

- **hh**: `query`, `area`, `experience`, `schedule`, `employment`,
  `work_format`, `professional_role`, `search_field`, `label`, `salary`,
  `only_with_salary`, `order_by`, `page`, `max_pages`, `detailed`.
- **habr**: `query`, `qid`, `vacancy_type`, `remote`, `page`, `max_pages`.
- **golangprojects**: `query`.
- **workingnomads**: `query`.
- **wellfound**: `role` (слаг роли, напр. `backend-engineer`), `query`.
- **reddit**: `subreddit`, `query`, `keywords`.
- **himalayas**: `query`, `max_pages`.

## Страница ревью

Страница самодостаточна: записи встроены как JSON, таблица, поиск, фильтры и
сортировка работают на клиенте. Каждую вакансию можно отметить:

- **★** — шорт-лист,
- **✓** — откликнулся,
- **✕** — скрыть (убирается из общего списка; смотреть через фильтр «скрытые»).

Отметки хранятся в `output.marks` (`vacancies.marks.json`) при запуске с
`--serve`, либо в `localStorage` браузера для статичной страницы (`--html`).
Отметки привязаны к URL и переживают перезапуски.

## Разработка

```sh
gofmt -l .
go build ./... && go vet ./... && go test ./...
```

## Заметки

- `api.hh.ru` отдаёт 403 с не-российских IP, поэтому hh берётся с сайта
  `hh.ru` (прокси не нужен).
- У reddit JSON API часто блокируется (403) — используется Atom-лента.
- В himalayas нет серверного поиска: `query` фильтруется на клиенте, поэтому
  выход по Go небольшой (задаётся `max_pages`).
