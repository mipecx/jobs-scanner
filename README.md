# jobs-scanner

Collects Go/backend vacancies from several job boards into one sorted stream
(JSON Lines) and renders a self-contained HTML page for reviewing them.

## Sources

| `type`                | board                                     |
| --------------------- | ----------------------------------------- |
| `hh` (alias `hhweb`)  | hh.ru website (server-rendered HTML)      |
| `golangprojects`      | golangprojects.com RSS feed               |
| `habr`                | career.habr.com (Хабр Карьера)            |
| `workingnomads`       | workingnomads.com JSON feed               |
| `wellfound`           | wellfound.com role pages                  |
| `reddit`              | subreddit Atom feed                       |
| `himalayas`           | himalayas.app JSON feed                   |

## Usage

```sh
go run .                         # collect, serve the review page, open the browser
go run . --html vacancies.html   # write a standalone page and exit
go run . --only hh,habr          # run selected sources only
go run . --out vacancies.jsonl   # write JSON Lines to a file (default: stdout)
```

Flags: `--config`, `--only`, `--out`, `--html`, `--serve`, `--addr`, `--open`.

## Configuration

Everything lives in `config.yaml`:

- `output` — format (`jsonl`/`json`), output path, HTML page, marks file, server address.
- `scoring` — keyword rules (`contains` / `absent` and weights), salary bonus, recency decay.
- `sources` — one entry per board; set `enabled: false` to skip it.

Unknown keys are rejected, so a typo fails loudly instead of being ignored.

## Review page

The page is self-contained: the records are embedded as JSON and the table,
search, filters and sorting run client-side. Each row can be marked with
`★` shortlist, `✓` applied or `✕` hidden.

Marks are stored in `vacancies.marks.json` when the page is served with
`--serve`, or in the browser's `localStorage` for a static `--html` page.

## Development

```sh
gofmt -l .
go build ./... && go vet ./... && go test ./...
```

## Notes

- `api.hh.ru` answers 403 from non-Russian IPs, so the hh source scrapes the
  public `hh.ru` website instead (no proxy needed).
- Reddit's JSON API is blocked from many datacenter IPs; the Atom feed is used.
