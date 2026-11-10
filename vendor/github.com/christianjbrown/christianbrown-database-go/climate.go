package database

import (
	"context"
	"database/sql"
	"fmt"
	"regexp"
	"time"
)

const (
	// queryTimeLayout is how the window bounds are sent: recorded_at is a UTC DATETIME.
	queryTimeLayout = "2006-01-02 15:04:05"

	errorInvalidTableFormat      = "invalid table name: %s"
	errorInvalidResolutionFormat = "invalid resolution: %s"
	errorQueryFormat             = "reading climate history: %w"
)

// ClimateBucket is the lowest and highest readings in one time bucket. Hour is nil at daily
// resolution; a value is nil when the bucket had no reading for it.
type ClimateBucket struct {
	Date           string
	Hour           *int
	MinTemperature *float64
	MaxTemperature *float64
	MinHumidity    *float64
	MaxHumidity    *float64
}

// ClimateHistoryReader reads per-bucket minimums and maximums from a climate table.
type ClimateHistoryReader interface {
	Read(ctx context.Context, table string, resolution Resolution, start time.Time, end time.Time) ([]ClimateBucket, error)
}

// ClimateQueryBuilder writes the grouped MIN/MAX query for one resolution.
type ClimateQueryBuilder interface {
	Build(table string) string
}

// ClimateQueryRunner runs a climate query over the [start, end) window.
type ClimateQueryRunner interface {
	FetchAll(ctx context.Context, query string, start string, end string) ([]ClimateBucket, error)
}

// TableNameValidator refuses a table name that is not safe to put in SQL.
type TableNameValidator interface {
	Validate(table string) error
}

// SQLClimateHistoryReader runs one grouped query per read.
type SQLClimateHistoryReader struct {
	queryBuilders map[Resolution]ClimateQueryBuilder
	queryRunner   ClimateQueryRunner
	validator     TableNameValidator
}

// NewSQLClimateHistoryReader returns a reader that uses the builder registered for each resolution.
func NewSQLClimateHistoryReader(queryBuilders map[Resolution]ClimateQueryBuilder, queryRunner ClimateQueryRunner, validator TableNameValidator) *SQLClimateHistoryReader {
	return &SQLClimateHistoryReader{queryBuilders: queryBuilders, queryRunner: queryRunner, validator: validator}
}

// NewDefaultClimateHistoryReader returns a reader over db with the daily and hourly builders.
func NewDefaultClimateHistoryReader(db Querier) *SQLClimateHistoryReader {
	return NewSQLClimateHistoryReader(
		map[Resolution]ClimateQueryBuilder{
			ResolutionDaily:  DailyClimateQueryBuilder{},
			ResolutionHourly: HourlyClimateQueryBuilder{},
		},
		NewSQLClimateQueryRunner(db),
		PatternTableNameValidator{},
	)
}

// Read returns the buckets in [start, end), earliest first. Times are compared in UTC.
func (r *SQLClimateHistoryReader) Read(ctx context.Context, table string, resolution Resolution, start time.Time, end time.Time) ([]ClimateBucket, error) {
	if err := r.validator.Validate(table); err != nil {
		return nil, err
	}

	builder, known := r.queryBuilders[resolution]
	if !known {
		return nil, fmt.Errorf(errorInvalidResolutionFormat, resolution)
	}

	return r.queryRunner.FetchAll(ctx, builder.Build(table), start.UTC().Format(queryTimeLayout), end.UTC().Format(queryTimeLayout))
}

// PatternTableNameValidator allows letters, digits and underscores only.
type PatternTableNameValidator struct{}

var tableNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

// Validate returns an error for any other table name.
func (PatternTableNameValidator) Validate(table string) error {
	if !tableNamePattern.MatchString(table) {
		return fmt.Errorf(errorInvalidTableFormat, table)
	}

	return nil
}

// DailyClimateQueryBuilder groups readings by UTC date.
type DailyClimateQueryBuilder struct{}

// Build returns the daily query. bucket_hour is always NULL, so both resolutions scan the same way.
func (DailyClimateQueryBuilder) Build(table string) string {
	return fmt.Sprintf(
		"SELECT DATE(%[1]s) AS bucket_date, NULL AS bucket_hour,"+
			" MIN(%[2]s) AS min_temperature, MAX(%[2]s) AS max_temperature,"+
			" MIN(%[3]s) AS min_humidity, MAX(%[3]s) AS max_humidity"+
			" FROM `%[4]s`"+
			" WHERE %[1]s >= ? AND %[1]s < ?"+
			" GROUP BY bucket_date"+
			" ORDER BY bucket_date ASC",
		ColumnRecordedAt, ColumnTemperature, ColumnHumidity, table,
	)
}

// HourlyClimateQueryBuilder groups readings by UTC date and hour.
type HourlyClimateQueryBuilder struct{}

// Build returns the hourly query.
func (HourlyClimateQueryBuilder) Build(table string) string {
	return fmt.Sprintf(
		"SELECT DATE(%[1]s) AS bucket_date, HOUR(%[1]s) AS bucket_hour,"+
			" MIN(%[2]s) AS min_temperature, MAX(%[2]s) AS max_temperature,"+
			" MIN(%[3]s) AS min_humidity, MAX(%[3]s) AS max_humidity"+
			" FROM `%[4]s`"+
			" WHERE %[1]s >= ? AND %[1]s < ?"+
			" GROUP BY bucket_date, bucket_hour"+
			" ORDER BY bucket_date ASC, bucket_hour ASC",
		ColumnRecordedAt, ColumnTemperature, ColumnHumidity, table,
	)
}

// Querier is the part of *sql.DB the runner needs.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// SQLClimateQueryRunner runs climate queries over database/sql.
type SQLClimateQueryRunner struct {
	db Querier
}

// NewSQLClimateQueryRunner returns a runner over db.
func NewSQLClimateQueryRunner(db Querier) *SQLClimateQueryRunner {
	return &SQLClimateQueryRunner{db: db}
}

// FetchAll runs the query and scans every row into a bucket.
func (r *SQLClimateQueryRunner) FetchAll(ctx context.Context, query string, start string, end string) ([]ClimateBucket, error) {
	rows, err := r.db.QueryContext(ctx, query, start, end)
	if err != nil {
		return nil, fmt.Errorf(errorQueryFormat, err)
	}
	defer func() { _ = rows.Close() }() // Close only reports what rows.Err already has.

	buckets := []ClimateBucket{}
	for rows.Next() {
		var bucket ClimateBucket
		if err := rows.Scan(&bucket.Date, &bucket.Hour, &bucket.MinTemperature, &bucket.MaxTemperature, &bucket.MinHumidity, &bucket.MaxHumidity); err != nil {
			return nil, fmt.Errorf(errorQueryFormat, err)
		}

		buckets = append(buckets, bucket)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(errorQueryFormat, err)
	}

	return buckets, nil
}
