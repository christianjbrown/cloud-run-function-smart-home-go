package database

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

const (
	errorSensorsFormat = "reading sensors: %w"

	// sensorsQuery lists every sensor, ordered by device id as the PHP reader does.
	sensorsQuery = "SELECT device_id, label, room, temperature, temperature_at, humidity, humidity_at" +
		" FROM `" + TableSmartThingsSensors + "` ORDER BY device_id ASC"
)

// Sensor is the latest temperature and humidity one sensor reported, and when it reported each,
// in UTC. Any of them can be nil when the sensor has not reported it.
type Sensor struct {
	DeviceID      string
	Label         *string
	Room          *string
	Temperature   *float64
	TemperatureAt *time.Time
	Humidity      *float64
	HumidityAt    *time.Time
}

// SensorLister lists the latest reading of every sensor.
type SensorLister interface {
	ListAll(ctx context.Context) ([]Sensor, error)
}

// SQLSensorLister reads smartthings_sensors over database/sql.
type SQLSensorLister struct {
	db Querier
}

// NewSQLSensorLister returns a lister over db.
func NewSQLSensorLister(db Querier) *SQLSensorLister {
	return &SQLSensorLister{db: db}
}

// ListAll returns every sensor, ordered by device id.
func (l *SQLSensorLister) ListAll(ctx context.Context) ([]Sensor, error) {
	rows, err := l.db.QueryContext(ctx, sensorsQuery)
	if err != nil {
		return nil, fmt.Errorf(errorSensorsFormat, err)
	}
	defer func() { _ = rows.Close() }() // Close only reports what rows.Err already has.

	sensors := []Sensor{}
	for rows.Next() {
		var sensor Sensor
		var temperatureAt, humidityAt sql.NullString
		if err := rows.Scan(&sensor.DeviceID, &sensor.Label, &sensor.Room, &sensor.Temperature, &temperatureAt, &sensor.Humidity, &humidityAt); err != nil {
			return nil, fmt.Errorf(errorSensorsFormat, err)
		}

		if sensor.TemperatureAt, err = parseUTCDateTime(temperatureAt); err != nil {
			return nil, fmt.Errorf(errorSensorsFormat, err)
		}

		if sensor.HumidityAt, err = parseUTCDateTime(humidityAt); err != nil {
			return nil, fmt.Errorf(errorSensorsFormat, err)
		}

		sensors = append(sensors, sensor)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(errorSensorsFormat, err)
	}

	return sensors, nil
}
