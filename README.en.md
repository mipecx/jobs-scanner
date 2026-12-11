# jobs-scanner

[![CI](https://github.com/mipecx/jobs-scanner/actions/workflows/ci.yml/badge.svg)](https://github.com/mipecx/jobs-scanner/actions/workflows/ci.yml)

[Русский](README.md) · **English**

Collects Go/backend vacancies from several job boards into one sorted stream
(JSON Lines) and renders a self-contained HTML page for reviewing them.

![Review page](docs/preview.png)

## Features

- **7 sources** in one uniform format: hh.ru, golangprojects, Хабр Карьера,
  workingnomads, wellfound, reddit, himalayas.
- **Scoring 0..100**: keyword rules (including penalties for noise), a salary
  bonus and a recency bonus; results are sorted by score.
- **Uniform output**: JSON Lines (default) or a single JSON array.
- **Review page**: search, filters by source and score, sorting, and marks
  ★ shortlist / ✓ applied / ✕ hide.
- **Shared HTTP layer**: throttling, retries with backoff, `Retry-After`,
  HTTP(S) and SOCKS5 proxies.

## Sources

| `type`               | Board                | How it is fetched                        |
| -------------------- | -------------------- | ---------------------------------------- |
| `hh` (alias `hhweb`) | hh.ru                | website (SSR HTML), 20 cards per page    |
| `golangprojects`     | golangprojects.com   | RSS `/rss.xml`                           |
| `habr`               | career.habr.com      | search page (SSR HTML)                   |
| `workingnomads`      | workingnomads.com    | JSON `/api/exposed_jobs/`                |
| `wellfound`          | wellfound.com        | `__NEXT_DATA__` (Apollo cache)           |
| `reddit`             | subreddit            | Atom `/r/<sub>/.rss`                     |
| `himalayas`          | himalayas.app        | JSON `/jobs/api` (cursor pagination)     |

## Usage

Requires Go 1.26+.

```sh
go run .                         # collect, serve the review page, open the browser
go run . --html vacancies.html   # write a standalone page and exit
go run . --only hh,habr          # run selected sources only
go run . --out vacancies.jsonl   # write JSON Lines to a file (default: stdout)
```

| Flag       | Default          | Meaning                                        |
| ---------- | ---------------- | ---------------------------------------------- |
| `--config` | `config.yaml`    | path to the YAML config                        |
| `--only`   | all `enabled`    | comma-separated list of `type`s                |
| `--out`    | stdout           | file for the JSON output                       |
| `--html`   | —                | write a standalone page and exit               |
| `--serve`  | from config      | serve the review page locally                  |
| `--addr`   | `127.0.0.1:8080` | server listen address                          |
| `--open`   | from config      | open the page in the browser                   |

Mode precedence: if `--html` is set, a static file is written and the command
exits; otherwise `--serve` (or `output.serve: true`) starts the local server.

## Example output

Each line is one object (empty fields are omitted):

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

Record fields: `score`, `title`, `company`, `salary`, `location`, `experience`,
`schedule`, `url`, `source`, `published_at`, `raw_date`, `skills`,
`description`, `raw_text`.

## Configuration

Everything lives in `config.yaml`. Unknown keys are rejected, so a typo fails
loudly instead of being ignored.

### `output`

| Key      | Meaning                                                          |
| -------- | ---------------------------------------------------------------- |
| `format` | `jsonl` (default) or `json` (a single array)                      |
| `path`   | file for the JSON output; empty means stdout                      |
| `serve`  | serve the review page on a local web server                       |
| `addr`   | server address, e.g. `127.0.0.1:8080`                             |
| `open`   | open the page in the browser                                      |
| `marks`  | marks file, default `vacancies.marks.json`                        |
| `html`   | path of the static page (server-less mode)                        |

### `scoring`

Rules are applied in order; a rule adds its `weight` when the chosen field
contains any of `contains` (and none of `absent`). `weight` may be negative.
The total is clamped to 0..100.

Available fields: `title`, `company`, `salary`, `location`, `experience`,
`schedule`, `description`, `raw_text`, `source`, `any` (all fields, the default).

Rules shipped in `config.yaml`:

| Field        | Condition                                                              | Weight |
| ------------ | ---------------------------------------------------------------------- | ------ |
| `title`      | contains `go` / `golang`                                                | +45 |
| `title`      | contains `junior` / `intern` / `стажёр`                                 | +20 |
| `experience` | contains `junior` / `no experience` / `без опыта` / `1-3`               | +10 |
| `schedule`   | contains `remote` / `удалённо`                                          | +15 |
| `location`   | contains `remote` / `удалённо`                                          | +10 |
| `title`      | **lacks** any of `developer`, `engineer`, `разработ…`, `backend`, `инжен…` — i.e. the "Яндекс Go" brand without a developer role | −80 |
| `title`      | other stacks: `python`, `java`, `php`, `node`, `react`, `frontend`, `qa`, `тест`, `1с`, `c++`, `.net`, … | −60 |
| `title`      | non-engineering roles: `диспетчер`, `поддержка`, `менеджер`, `аналитик`, `рекрутер`, `support`, … | −60 |
| `title`      | above target seniority: `senior`, `lead`, `principal`, `architect`, `head` | −40 |

Plus `salary_bonus: 5` when a salary is listed, and a recency bonus
(`recency: {weight: 15, days: 30}` — decaying linearly to zero over 30 days).

Note: the lone word `go` matches on word boundaries (so it does not match
`google`), but it also matches `golang`.

### `sources`

One array entry per board. Common fields: `type`, `enabled` (`false` skips the
source), `base_url`, `user_agent`, `proxy_url`, `min_interval` (e.g. `200ms` or
`-1`), `max_retries`.

Type-specific fields:

- **hh**: `query`, `area`, `experience`, `schedule`, `employment`,
  `work_format`, `professional_role`, `search_field`, `label`, `salary`,
  `only_with_salary`, `order_by`, `page`, `max_pages`, `detailed`.
- **habr**: `query`, `qid`, `vacancy_type`, `remote`, `page`, `max_pages`.
- **golangprojects**: `query`.
- **workingnomads**: `query`.
- **wellfound**: `role` (role slug, e.g. `backend-engineer`), `query`.
- **reddit**: `subreddit`, `query`, `keywords`.
- **himalayas**: `query`, `max_pages`.

## Review page

The page is self-contained: the records are embedded as JSON and the table,
search, filters and sorting run client-side. Each vacancy can be marked:

- **★** — shortlist,
- **✓** — applied,
- **✕** — hide (removed from the default list; use the "hidden" filter to see it).

Marks live in `output.marks` (`vacancies.marks.json`) when running with
`--serve`, or in the browser's `localStorage` for a static page (`--html`).
Marks are keyed by URL and survive restarts.

## Development

```sh
gofmt -l .
go build ./... && go vet ./... && go test ./...
```

## Notes

- `api.hh.ru` answers 403 from non-Russian IPs, so the hh source scrapes the
  public `hh.ru` website instead (no proxy needed).
- Reddit's JSON API is often blocked (403); its Atom feed is used.
- Himalayas has no server-side search: `query` is applied client-side, so the
  Go yield is small (tune `max_pages`).
