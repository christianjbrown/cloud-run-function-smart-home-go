package database

import (
	"database/sql"
	"fmt"
	"time"
)

// errorTimestampFormat wraps a DATETIME that does not parse.
const errorTimestampFormat = "parsing timestamp %q: %w"

// parseUTCDateTime reads a DATETIME column as the UTC time it was written in, or nil when it is
// NULL. The pool does not set parseTime, so DATETIME arrives as text in queryTimeLayout.
func parseUTCDateTime(value sql.NullString) (*time.Time, error) {
	if !value.Valid {
		return nil, nil
	}

	parsed, err := time.ParseInLocation(queryTimeLayout, value.String, time.UTC)
	if err != nil {
		return nil, fmt.Errorf(errorTimestampFormat, value.String, err)
	}

	return &parsed, nil
}
