# christianbrown Database for Go 🌡️

[![CI](https://github.com/christianjbrown/christianbrown-database-go/actions/workflows/ci.yml/badge.svg)](https://github.com/christianjbrown/christianbrown-database-go/actions/workflows/ci.yml) ![Coverage](https://img.shields.io/badge/coverage-100%25-brightgreen)

Reads the shared `christianbrown` MySQL schema: the climate history the SmartThings and Met Office functions keep appending to, each sensor's latest reading, and the current weather. It's the Go twin of the read side of `christianbrown-database-orm-php`, minus the ORM, because Go is happier with plain `database/sql` 🙂

## 🚀 Using it

```go
db, err := database.OpenDoctrineDSN(database.DoctrineDSNConverter{}, os.Getenv("CHRISTIANBROWN_DATABASE_DSN"))
if err != nil {
	return err
}

reader := database.NewDefaultClimateHistoryReader(db)
buckets, err := reader.Read(ctx, database.TableMetOfficeWeather, database.ResolutionDaily, start, end)
```

Each `ClimateBucket` has the date (and hour, when hourly) plus the min and max temperature and humidity in it. Any of those can be `nil` when a bucket had nothing to report.

## 🔌 The DSN

It takes the same Doctrine-style URL the PHP side uses, so both read one secret:

```text
mysql://user:password@localhost/schema?unix_socket=/cloudsql/project:region:instance
```

A `unix_socket` wins over the host (that's how Cloud Run reaches Cloud SQL). Without one, it connects over TCP, on port 3306 unless you say otherwise.

## 🗂️ What's in here

- `TableSmartThingsClimate`, `TableMetOfficeWeather`, `TableSmartThingsSensors` and `TableMetOfficeCurrent`: the table names, kept in exactly one place.
- `DailyClimateQueryBuilder` and `HourlyClimateQueryBuilder`: one grouped `MIN`/`MAX` query per table, covered by the `(recorded_at, temperature, humidity)` index.
- `PatternTableNameValidator`: a table name goes into SQL, so it's letters, digits and underscores or nothing.
- `SQLClimateQueryRunner`: runs it and scans the rows.
- `SQLSensorLister`: every sensor's latest temperature and humidity from `smartthings_sensors`, with when each came in.
- `SQLCurrentWeatherReader`: the one `met_office_current` row the weather poller keeps overwriting, payload untouched, or `nil` before it has run.

## 🧪 Checks

```bash
make check
```

gofmt, `go vet`, staticcheck, govulncheck, and the tests (against sqlmock) with a 100% coverage floor. CI and `.githooks/pre-push` run the same thing.

## 📄 License

MIT, see [LICENSE](LICENSE).
