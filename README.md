# Historical Climate Data 🌦️

[![CI](https://github.com/christianjbrown/cloud-run-function-historical-climate-data-go/actions/workflows/ci.yml/badge.svg)](https://github.com/christianjbrown/cloud-run-function-historical-climate-data-go/actions/workflows/ci.yml) ![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)

A tiny [Cloud Run function](https://cloud.google.com/run), in Go, that tells you how hot and how damp it's been, inside (from [SmartThings](https://www.smartthings.com/)) and outside (from the [Met Office](https://datahub.metoffice.gov.uk/)), a day or an hour at a time.

It's the Go twin of `cloud-run-function-historical-climate-data-php`: same routes, same JSON, same envelope. A page calling it can swap one for the other by changing a URL and nothing else.

## 🛣️ Routes

The path picks a resolution and how far back to look:

| Route | Resolution | Window |
| --- | --- | --- |
| `/hourly-day` | hourly | last day |
| `/hourly-1-month` | hourly | last month |
| `/daily-1-month` | daily | last month |
| `/daily-3-month` | daily | last 3 months |
| `/daily-6-month` | daily | last 6 months |
| `/daily-12-month` | daily | last 12 months |

Hourly stops at a month, because nobody wants 8,760 rows 🙃 Buckets are **UTC**, and the window runs from that far before *now* up to now.

## 📦 Response

```json
{
    "data": [
        {
            "date": "2026-07-19",
            "insideMaxTemp": 24.1,
            "insideMinTemp": 19.3,
            "insideMinHumidity": 41.2,
            "insideMaxHumidity": 58.7,
            "outsideMaxTemp": 22.6,
            "outsideMinTemp": 11.8,
            "outsideMinHumidity": 44,
            "outsideMaxHumidity": 89
        }
    ],
    "success": true,
    "timestamp_iso8601": "2026-07-20T18:19:48+00:00",
    "timestamp_unix": 1784571588,
    "version": "get-historical-climate-data-go-00001-abc"
}
```

- `data` is earliest first, and left out entirely when nothing fell in the window.
- `hour` (0 to 23, UTC) only turns up on the hourly routes.
- The eight min/max fields are always there. A bucket only one side reported keeps `null` for the other side.
- Everything is rounded to two decimals, exactly the way PHP 8.5's `round()` does it (checked against half a million values, because floating point is like that).

The full contract is in [`openapi.yaml`](openapi.yaml), and the tests check real responses against it.

## ⚙️ Configuration

| Variable | Required | What it's for |
| --- | --- | --- |
| `CHRISTIANBROWN_DATABASE_DSN` | ✅ | Doctrine-style DSN for the database with the climate tables. The same secret the PHP function reads. |
| `K_REVISION` | ✅ | Cloud Run sets it. Locally, set it to anything. |
| `REQUIRED_HEADER_KEY` / `REQUIRED_HEADER_VALUE` | | Only serve requests carrying this header. |
| `REQUIRED_ORIGIN` / `ALLOW_LOCAL_ORIGINS` | | CORS. |
| `USE_CACHE_TTL`, `USE_CACHE_BUT_REQUEST_TTL`, `USE_CACHE_IF_ERROR_TTL`, `SURROGATE_KEY` | | CDN caching. |
| `DEBUG` | | `true` for real error messages. |

The shared ones are described in `cloud-run-function-lib-go`.

## 💻 Running it locally

Put the variables in a git-ignored `.local.env`:

```env
CHRISTIANBROWN_DATABASE_DSN=mysql://user:password@localhost/schema?unix_socket=/tmp/cloudsql/project:region:instance
K_REVISION=local
ALLOW_UNAUTHENTICATED=true
```

The socket comes from a running [Cloud SQL Auth Proxy](https://cloud.google.com/sql/docs/mysql/connect-auth-proxy). Then:

```bash
make start
```

```bash
curl http://localhost:8080/daily-1-month
```

## 🧪 Checks

```bash
make check
```

gofmt, a vendor drift check, `go vet`, staticcheck, govulncheck, and the tests with the race detector and a 100% coverage floor. CI and `.githooks/pre-push` run the same thing.

The docs tooling is optional and Node-based:

```bash
npm install
npm run docs:lint
npm run docs:preview
```

## 🚀 Deploying

Merging to `main` runs CI, then `deploy.yml`: it deploys `get-historical-climate-data-go` (runtime `go127`, `europe-west2`) through Workload Identity Federation, attaches Cloud SQL the first time, smoke-tests the new revision, purges Fastly by surrogate key, and puts traffic back on the previous revision if the smoke test fails.

The private `christianjbrown` modules are **vendored**, so Cloud Build never needs a GitHub token. After changing a dependency, run `go mod vendor` and commit `vendor/`; `make check` fails if you forget.

## 🧱 How it fits together

- `function.go` is the composition root: it reads the environment, opens the database pool and wires everything up. If that fails, every request still gets a JSON error envelope.
- `internal/climatehistory` has the parts: `RoutePathParser` and `MapRouteRegistry` turn the path into a `Query`, `DataProvider` reads both tables over the window from an injected clock, and `KeyedOutputTransformer` merges the two sides, earliest first.
- `christianbrown-database-go` runs the grouped `MIN`/`MAX` queries.
- `cloud-run-function-lib-go` does the auth, CORS, caching headers and envelope.

## 📄 License

MIT, see [LICENSE](LICENSE).
