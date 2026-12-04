// Package indoor turns each SmartThings sensor's latest reading into the rows the page shows.
package indoor

import (
	"context"
	"slices"
	"strings"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

// Device is one sensor's row, in the shape the SmartThings climate function answered with. The
// name is always there; the room and each measurement only when the sensor has one.
type Device struct {
	Name                 string   `json:"name"`
	RoomName             *string  `json:"roomName,omitempty"`
	TemperatureValue     *float64 `json:"temperatureValue,omitempty"`
	TemperatureTimestamp *int64   `json:"temperatureTimestamp,omitempty"`
	TemperatureStale     *bool    `json:"temperatureStale,omitempty"`
	HumidityValue        *float64 `json:"humidityValue,omitempty"`
	HumidityTimestamp    *int64   `json:"humidityTimestamp,omitempty"`
	HumidityStale        *bool    `json:"humidityStale,omitempty"`
}

// Reader reads every sensor that has something to report.
type Reader interface {
	Read(ctx context.Context) ([]Device, error)
}

// SensorReader builds the rows from the stored sensors, flagging any measurement older than
// staleAfter against the clock, and sorts them by name.
type SensorReader struct {
	lister     database.SensorLister
	clock      cloudrunfunction.Clock
	staleAfter time.Duration
}

// NewSensorReader returns a reader over lister.
func NewSensorReader(lister database.SensorLister, clock cloudrunfunction.Clock, staleAfter time.Duration) *SensorReader {
	return &SensorReader{lister: lister, clock: clock, staleAfter: staleAfter}
}

// Read returns a row for every sensor with a temperature or humidity, sorted by name.
func (r *SensorReader) Read(ctx context.Context) ([]Device, error) {
	sensors, err := r.lister.ListAll(ctx)
	if err != nil {
		return nil, err
	}

	staleBefore := r.clock.Now().Add(-r.staleAfter)
	devices := []Device{}
	for _, sensor := range sensors {
		device := Device{Name: nameOf(sensor), RoomName: sensor.Room}
		device.TemperatureValue, device.TemperatureTimestamp, device.TemperatureStale = measurement(sensor.Temperature, sensor.TemperatureAt, staleBefore)
		device.HumidityValue, device.HumidityTimestamp, device.HumidityStale = measurement(sensor.Humidity, sensor.HumidityAt, staleBefore)
		if device.TemperatureValue == nil && device.HumidityValue == nil {
			continue
		}

		devices = append(devices, device)
	}

	slices.SortStableFunc(devices, func(a, b Device) int { return strings.Compare(a.Name, b.Name) })

	return devices, nil
}

// nameOf is the sensor's label, or nothing when it has none, as the PHP function sent it.
func nameOf(sensor database.Sensor) string {
	if sensor.Label == nil {
		return ""
	}

	return *sensor.Label
}

// measurement is a value with when it was read and whether that is before staleBefore, or nothing
// at all when either the value or its time is missing.
func measurement(value *float64, at *time.Time, staleBefore time.Time) (*float64, *int64, *bool) {
	if value == nil || at == nil {
		return nil, nil, nil
	}

	timestamp := at.Unix()
	stale := at.Before(staleBefore)

	return value, &timestamp, &stale
}
