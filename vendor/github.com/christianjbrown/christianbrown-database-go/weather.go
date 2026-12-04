package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	errorCurrentWeatherFormat = "reading current weather: %w"

	// currentWeatherQuery reads the one row the weather poller keeps overwriting.
	currentWeatherQuery = "SELECT payload, recorded_at FROM `" + TableMetOfficeCurrent + "` LIMIT 1"
)

// CurrentWeather is the weather poller's last response, as it stored it, and when it fetched it.
type CurrentWeather struct {
	Payload    json.RawMessage
	RecordedAt *time.Time
}

// CurrentWeatherReader reads the current weather, or nil before the poller has stored any.
type CurrentWeatherReader interface {
	Read(ctx context.Context) (*CurrentWeather, error)
}

// RowQuerier is the part of *sql.DB a single-row read needs.
type RowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// SQLCurrentWeatherReader reads met_office_current over database/sql.
type SQLCurrentWeatherReader struct {
	db RowQuerier
}

// NewSQLCurrentWeatherReader returns a reader over db.
func NewSQLCurrentWeatherReader(db RowQuerier) *SQLCurrentWeatherReader {
	return &SQLCurrentWeatherReader{db: db}
}

// Read returns the stored weather, or nil when the table has no row or the row has no payload yet.
func (r *SQLCurrentWeatherReader) Read(ctx context.Context) (*CurrentWeather, error) {
	var payload []byte
	var recordedAt sql.NullString
	err := r.db.QueryRowContext(ctx, currentWeatherQuery).Scan(&payload, &recordedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf(errorCurrentWeatherFormat, err)
	}

	if payload == nil {
		return nil, nil
	}

	weather := CurrentWeather{Payload: json.RawMessage(payload)}
	if weather.RecordedAt, err = parseUTCDateTime(recordedAt); err != nil {
		return nil, fmt.Errorf(errorCurrentWeatherFormat, err)
	}

	return &weather, nil
}
