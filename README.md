# Smart Home 🏠

[![CI](https://github.com/christianjbrown/cloud-run-function-smart-home-go/actions/workflows/ci.yml/badge.svg)](https://github.com/christianjbrown/cloud-run-function-smart-home-go/actions/workflows/ci.yml) ![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)

A tiny [Cloud Run function](https://cloud.google.com/run), in Go, that hands a smart home page everything it shows in one go: how warm and damp each room is right now (from [SmartThings](https://www.smartthings.com/) sensors), what the weather's doing outside (from the [Met Office](https://datahub.metoffice.gov.uk/)), and how both have been lately.

It never talks to SmartThings or the Met Office itself. Other things write to the database (the hub's readings arrive through their own function, and a poller fetches the weather on a schedule), and this just reads it back.

The rest of the indoor half lives next door:

- [smartthings-edge-climate-drivers](https://github.com/christianjbrown/smartthings-edge-climate-drivers): hub drivers that send every reading to your home network
- [smartthings-relay](https://github.com/christianjbrown/smartthings-relay): a little Pi app that batches them up for the cloud
- [cloud-run-function-smartthings-readings-php](https://github.com/christianjbrown/cloud-run-function-smartthings-readings-php): the function that files them into the database One request, one cold start, one thing to keep an eye on 🙂

## 🛣️ Routes

`/` is the page's one request. It answers with:

- `indoor`: every sensor's latest temperature and humidity, sorted by name, with anything older than a day flagged `stale`.
- `weather`: the current weather exactly as the poller stored it, plus `weatherRecordedAt`, when it was fetched. Both are `null` until the poller has run.
- `historyRange`: the chart's first view, the last 30 days up to the next hour, shaped exactly like a `/history/range` answer, so it needs no request of its own.
- `history` and `historyRoute`: the same view the old way, kept until the site has moved over.

Change the chart's range and it asks for `/history/{route}`, where the route picks a resolution and how far back to look:

| Route | Resolution | Window |
| --- | --- | --- |
| `/history/hourly-day` | hourly | last day |
| `/history/hourly-1-month` | hourly | last month |
| `/history/daily-1-month` | daily | last month |
| `/history/daily-3-month` | daily | last 3 months |
| `/history/daily-6-month` | daily | last 6 months |
| `/history/daily-12-month` | daily | last 12 months |

Hourly stops at a month, because nobody wants 8,760 rows 🙃 Buckets are **UTC**, and the window runs from that far before *now* up to now.

### 🔍 Any window

Zoom or drag on the chart and it asks for `/history/range/{from}/{to}` instead: Unix seconds, both on the hour, `to` after `from`, and no more than a year and a day apart. The hour rule means the same view always asks for the same path, so the CDN can cache it (Fastly drops query strings, which is why it's a path).

What comes back depends on how long the window is:

- Up to a fortnight: every reading, as recorded. That's around 3,000 points.
- Longer: the lowest and highest per slice, using the shortest of 5, 15 or 30 minutes, 1, 2, 3, 6 or 12 hours, or a day that keeps it to 1,000 slices. A full year comes out at 12 hours.

```json
{
    "data": {
        "sliceSeconds": 0,
        "points": [
            { "t": 1784566993, "insideMinTemp": 21.4, "insideMaxTemp": 21.4, "insideMinHumidity": 58, "insideMaxHumidity": 58, "outsideMinTemp": null, "outsideMaxTemp": null, "outsideMinHumidity": null, "outsideMaxHumidity": null }
        ]
    }
}
```

`sliceSeconds` is `0` for raw readings, otherwise the slice length. Slices count from the Unix epoch, so they're UTC like everything else. Inside and outside readings rarely land on the same second, so a raw point usually only has one side filled in. The envelope around `data` is the same as below.

## 📦 A history response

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
    "version": "get-smart-home-00001-abc"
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
| `CHRISTIANBROWN_DATABASE_DSN` | ✅ | Doctrine-style DSN for the database. The same secret the PHP functions read. |
| `INDOOR_STALE_AFTER_SECONDS` | | How old an indoor reading gets before it's flagged stale. A day if you leave it out. |
| `BUNDLE_HISTORY_ROUTE` | | Which history route `/` carries. `hourly-1-month` if you leave it out, which is the chart's default view. |
| `HISTORY_RANGE_MAX_SECONDS` | | The longest window `/history/range` reads. A year and a day if you leave it out. |
| `HISTORY_RANGE_RAW_MAX_SECONDS` | | The longest window it answers reading by reading. A fortnight if you leave it out. |
| `HISTORY_RANGE_MAX_SLICES` | | How many slices a longer window gets at most. 1,000 if you leave it out. |
| `BUNDLE_HISTORY_SECONDS` | | How far back `historyRange` in `/` reaches. 30 days if you leave it out. |
| `K_REVISION` | ✅ | Cloud Run sets it. Locally, set it to anything. |
| `REQUIRED_HEADER_KEY` / `REQUIRED_HEADER_VALUE` | | Only serve requests carrying this header. |
| `REQUIRED_ORIGIN` / `ALLOW_LOCAL_ORIGINS` | | CORS. |
| `USE_CACHE_TTL`, `USE_CACHE_BUT_REQUEST_TTL`, `USE_CACHE_IF_ERROR_TTL`, `SURROGATE_KEY` | | CDN caching. |
| `DEBUG` | | `true` for real error messages. |

The shared ones are described in [cloud-run-function-lib-go](https://github.com/christianjbrown/cloud-run-function-lib-go).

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
curl http://localhost:8080/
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

Merging to `main` runs CI, then `deploy.yml`: it deploys `get-smart-home` (runtime `go127`, `europe-west1`) through Workload Identity Federation, attaches Cloud SQL the first time, smoke-tests the new revision, purges Fastly by surrogate key, and puts traffic back on the previous revision if the smoke test fails.

To run it from your own copy, give the repo these Actions variables: `GCP_PROJECT_ID`, `GCP_WIF_POOL`, `GCP_WIF_PROVIDER`, `GCP_SERVICE_ACCOUNT`, `GCP_CLOUD_FUNCTION_ENDPOINT`, `GCP_CLOUD_SQL_INSTANCE`, `REQUIRED_ORIGIN` and `FASTLY_SERVICE_ID`. It also needs the `FASTLY_REQUIRED_HEADER_VALUE` and `FASTLY_PURGE_API_KEY` secrets, and Secret Manager needs `CHRISTIANBROWN_DATABASE_DSN` and `FASTLY_REQUIRED_HEADER_VALUE`. Without `GCP_PROJECT_ID` the deploy simply skips itself, so a fork's CI stays green 🍴

Dependencies are **vendored**, so Cloud Build compiles exactly what CI tested without downloading anything. After changing a dependency, run `go mod vendor` and commit `vendor/`; `make check` fails if you forget.

## 🧱 How it fits together

- `function.go` is the composition root: it reads the environment, opens the database pool and wires everything up. If that fails, every request still gets a JSON error envelope.
- `internal/config` reads the environment, with defaults for the tunables.
- `internal/routing` sends `/` to the bundle, `/history/range/{from}/{to}` to the range and `/history/{route}` to the history.
- `internal/bundle` puts the page's three parts together, and `internal/indoor` turns each stored sensor into a row.
- `internal/climatehistory` has the history parts: `RoutePathParser` and `MapRouteRegistry` turn the path into a `Query`, `DataProvider` reads both tables over the window from an injected clock, and `KeyedOutputTransformer` merges the two sides, earliest first.
- `internal/historyrange` has the range parts: `PathWindowParser` reads and checks the window, `CappedSlicePlanner` picks raw or a slice length, and `DataProvider` reads both sides and merges them on time.
- [christianbrown-database-go](https://github.com/christianjbrown/christianbrown-database-go) does the SQL: the sensors, the current weather and the grouped `MIN`/`MAX` history and slice queries.
- [cloud-run-function-lib-go](https://github.com/christianjbrown/cloud-run-function-lib-go) does the auth, CORS, caching headers and envelope.

## 📄 License

MIT, see [LICENSE](LICENSE).
