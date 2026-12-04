package database

import (
	"context"
	"fmt"
	"time"
)

const (
	// RawSlices asks for every reading as it was recorded, rather than grouped into slices.
	RawSlices = 0

	// epochStart is where slice boundaries are counted from. Counting seconds from it with
	// TIMESTAMPDIFF rather than UNIX_TIMESTAMP keeps the result independent of the session's
	// time zone, since recorded_at is a UTC DATETIME.
	epochStart = "1970-01-01 00:00:00"

	errorNegativeSliceFormat = "invalid slice length: %d seconds"
	errorSliceQueryFormat    = "reading climate slices: %w"
)

// ClimateSlice is the lowest and highest readings in one slice of time, or a single reading when
// the slices are raw, in which case each minimum equals its maximum. Start is in Unix seconds. A
// value is nil when the slice had no reading for it.
type ClimateSlice struct {
	Start          int64
	MinTemperature *float64
	MaxTemperature *float64
	MinHumidity    *float64
	MaxHumidity    *float64
}

// ClimateSliceReader reads a climate table over a window, either reading by reading or grouped
// into equal slices of time.
type ClimateSliceReader interface {
	ReadSlices(ctx context.Context, table string, sliceSeconds int, start time.Time, end time.Time) ([]ClimateSlice, error)
}

// SliceQueryBuilder writes the query for one slice length.
type SliceQueryBuilder interface {
	Build(table string, sliceSeconds int) string
}

// SliceQueryRunner runs a slice query over the [start, end) window.
type SliceQueryRunner interface {
	FetchSlices(ctx context.Context, query string, start string, end string) ([]ClimateSlice, error)
}

// SQLClimateSliceReader runs one query per read.
type SQLClimateSliceReader struct {
	rawBuilder   SliceQueryBuilder
	groupBuilder SliceQueryBuilder
	runner       SliceQueryRunner
	validator    TableNameValidator
}

// NewSQLClimateSliceReader returns a reader that writes raw reads with rawBuilder and grouped
// ones with groupBuilder.
func NewSQLClimateSliceReader(rawBuilder SliceQueryBuilder, groupBuilder SliceQueryBuilder, runner SliceQueryRunner, validator TableNameValidator) *SQLClimateSliceReader {
	return &SQLClimateSliceReader{rawBuilder: rawBuilder, groupBuilder: groupBuilder, runner: runner, validator: validator}
}

// NewDefaultClimateSliceReader returns a reader over db with the raw and grouped builders.
func NewDefaultClimateSliceReader(db Querier) *SQLClimateSliceReader {
	return NewSQLClimateSliceReader(RawSliceQueryBuilder{}, GroupedSliceQueryBuilder{}, NewSQLSliceQueryRunner(db), PatternTableNameValidator{})
}

// ReadSlices returns the slices in [start, end), earliest first. sliceSeconds is RawSlices for
// every reading, or the length of each slice.
func (r *SQLClimateSliceReader) ReadSlices(ctx context.Context, table string, sliceSeconds int, start time.Time, end time.Time) ([]ClimateSlice, error) {
	if err := r.validator.Validate(table); err != nil {
		return nil, err
	}

	if sliceSeconds < RawSlices {
		return nil, fmt.Errorf(errorNegativeSliceFormat, sliceSeconds)
	}

	builder := r.groupBuilder
	if sliceSeconds == RawSlices {
		builder = r.rawBuilder
	}

	return r.runner.FetchSlices(ctx, builder.Build(table, sliceSeconds), start.UTC().Format(queryTimeLayout), end.UTC().Format(queryTimeLayout))
}

// RawSliceQueryBuilder selects every reading, each as a slice whose minimum and maximum are the
// reading itself.
type RawSliceQueryBuilder struct{}

// Build returns the raw query; sliceSeconds is not used.
func (RawSliceQueryBuilder) Build(table string, _ int) string {
	return fmt.Sprintf(
		"SELECT TIMESTAMPDIFF(SECOND, '%[5]s', %[1]s) AS slice_start,"+
			" %[2]s AS min_temperature, %[2]s AS max_temperature,"+
			" %[3]s AS min_humidity, %[3]s AS max_humidity"+
			" FROM `%[4]s`"+
			" WHERE %[1]s >= ? AND %[1]s < ?"+
			" ORDER BY %[1]s ASC",
		ColumnRecordedAt, ColumnTemperature, ColumnHumidity, table, epochStart,
	)
}

// GroupedSliceQueryBuilder groups readings into slices of sliceSeconds, counted from the Unix
// epoch, so a slice of a day runs from midnight UTC.
type GroupedSliceQueryBuilder struct{}

// Build returns the grouped query. The slice length is an int, so it is safe to write into SQL.
func (GroupedSliceQueryBuilder) Build(table string, sliceSeconds int) string {
	return fmt.Sprintf(
		"SELECT FLOOR(TIMESTAMPDIFF(SECOND, '%[5]s', %[1]s) / %[6]d) * %[6]d AS slice_start,"+
			" MIN(%[2]s) AS min_temperature, MAX(%[2]s) AS max_temperature,"+
			" MIN(%[3]s) AS min_humidity, MAX(%[3]s) AS max_humidity"+
			" FROM `%[4]s`"+
			" WHERE %[1]s >= ? AND %[1]s < ?"+
			" GROUP BY slice_start"+
			" ORDER BY slice_start ASC",
		ColumnRecordedAt, ColumnTemperature, ColumnHumidity, table, epochStart, sliceSeconds,
	)
}

// SQLSliceQueryRunner runs slice queries over database/sql.
type SQLSliceQueryRunner struct {
	db Querier
}

// NewSQLSliceQueryRunner returns a runner over db.
func NewSQLSliceQueryRunner(db Querier) *SQLSliceQueryRunner {
	return &SQLSliceQueryRunner{db: db}
}

// FetchSlices runs the query and scans every row into a slice.
func (r *SQLSliceQueryRunner) FetchSlices(ctx context.Context, query string, start string, end string) ([]ClimateSlice, error) {
	rows, err := r.db.QueryContext(ctx, query, start, end)
	if err != nil {
		return nil, fmt.Errorf(errorSliceQueryFormat, err)
	}
	defer func() { _ = rows.Close() }() // Close only reports what rows.Err already has.

	slices := []ClimateSlice{}
	for rows.Next() {
		var slice ClimateSlice
		if err := rows.Scan(&slice.Start, &slice.MinTemperature, &slice.MaxTemperature, &slice.MinHumidity, &slice.MaxHumidity); err != nil {
			return nil, fmt.Errorf(errorSliceQueryFormat, err)
		}

		slices = append(slices, slice)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(errorSliceQueryFormat, err)
	}

	return slices, nil
}
