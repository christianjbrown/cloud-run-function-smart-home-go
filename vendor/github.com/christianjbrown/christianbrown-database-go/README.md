# christianbrown Database for Go 🌡️

[![CI](https://github.com/christianjbrown/christianbrown-database-go/actions/workflows/ci.yml/badge.svg)](https://github.com/christianjbrown/christianbrown-database-go/actions/workflows/ci.yml) ![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)

Reads the shared `christianbrown` MySQL schema: the climate history the SmartThings and Met Office functions keep appending to, each sensor's latest reading, and the current weather. It's the Go twin of the read side of [christianbrown-database-orm-php](https://github.com/christianjbrown/christianbrown-database-orm-php), minus the ORM, because Go is happier with plain `database/sql` 🙂

## 🚀 Using it

```go
pool := database.PoolSettings{MaxIdleTime: 5 * time.Minute, MaxLifetime: 30 * time.Minute, VerifyAfter: 5 * time.Second}
db, err := database.OpenDoctrineDSN(database.DoctrineDSNConverter{}, os.Getenv("CHRISTIANBROWN_DATABASE_DSN"), pool)
if err != nil {
	return err
}

reader := database.NewDefaultClimateHistoryReader(db)
buckets, err := reader.Read(ctx, database.TableMetOfficeWeather, database.ResolutionDaily, start, end)
```

Each `ClimateBucket` has the date (and hour, when hourly) plus the min and max temperature and humidity in it. Any of those can be `nil` when a bucket had nothing to report.

Want any window at all? `ClimateSliceReader` reads every reading in it, or groups it into equal slices of time:

```go
slices := database.NewDefaultClimateSliceReader(db)
everyReading, err := slices.ReadSlices(ctx, database.TableSmartThingsClimate, database.RawSlices, start, end)
threeHourly, err := slices.ReadSlices(ctx, database.TableSmartThingsClimate, 3*60*60, start, end)
```

Each `ClimateSlice` starts at a Unix time and carries the min and max in that slice. A raw reading is a slice of one, so its min and max are the same number. Slices count from the epoch, so a day-long slice starts at midnight UTC.

## 🔌 The DSN

It takes the same Doctrine-style URL the PHP side uses, so both read one secret:

```text
mysql://user:password@localhost/schema?unix_socket=/cloudsql/project:region:instance
```

A `unix_socket` wins over the host (that's how Cloud Run reaches Cloud SQL). Without one, it connects over TCP, on port 3306 unless you say otherwise.

## 🏊 The pool

`PoolSettings` says how long a connection may sit idle, and how long it may live at all, before the pool closes it. Set both, and keep them short. A connection that something between Cloud Run and MySQL has quietly dropped otherwise waits in the pool until a request picks it up and gets `invalid connection` for its trouble 😬

That still leaves the sneaky case: the server hangs up on a connection *before* the idle limit, or while Cloud Run has your instance paused, and the socket looks perfectly fine from this end 🕵️ So `VerifyAfter` pings a connection before reusing it if it hasn't been drawn from the pool for that long. A failed ping means the pool bins it and opens a fresh one, before your query ever goes near it. No query is ever sent twice.

The numbers are yours to choose, so read them from your own config.

## 🗂️ What's in here

- `TableSmartThingsClimate`, `TableMetOfficeWeather`, `TableSmartThingsSensors` and `TableMetOfficeCurrent`: the table names, kept in exactly one place.
- `DailyClimateQueryBuilder` and `HourlyClimateQueryBuilder`: one grouped `MIN`/`MAX` query per table, covered by the `(recorded_at, temperature, humidity)` index.
- `RawSliceQueryBuilder` and `GroupedSliceQueryBuilder`: every reading in a window, or its `MIN`/`MAX` per slice, on the same index.
- `PatternTableNameValidator`: a table name goes into SQL, so it's letters, digits and underscores or nothing.
- `VerifyingConnector`: the wrapper that does the ping-before-reuse, if you'd rather build the pool yourself.
- `SQLClimateQueryRunner` and `SQLSliceQueryRunner`: run them and scan the rows.
- `SQLSensorLister`: every sensor's latest temperature and humidity from `smartthings_sensors`, with when each came in.
- `SQLCurrentWeatherReader`: the one `met_office_current` row the weather poller keeps overwriting, payload untouched, or `nil` before it has run.

## 🏠 Who uses it

[cloud-run-function-smart-home-go](https://github.com/christianjbrown/cloud-run-function-smart-home-go), the one request behind a smart home page.

## 🧪 Checks

```bash
make check
```

gofmt, `go vet`, staticcheck, govulncheck, and the tests (against sqlmock) with a 100% coverage floor. CI and `.githooks/pre-push` run the same thing.

## 📄 License

MIT, see [LICENSE](LICENSE).
