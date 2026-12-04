// Package database reads the shared christianbrown schema: the climate history the SmartThings
// and Met Office functions append to, each sensor's latest reading and the current weather.
package database

// Tables in the christianbrown schema. These are the single source of the names, as the Doctrine
// entity mapping is on the PHP side.
const (
	// TableSmartThingsClimate holds the inside readings.
	TableSmartThingsClimate = "smartthings_climate"
	// TableMetOfficeWeather holds the outside readings.
	TableMetOfficeWeather = "met_office_weather"
	// TableSmartThingsSensors holds each sensor's latest reading, one row per sensor.
	TableSmartThingsSensors = "smartthings_sensors"
	// TableMetOfficeCurrent holds the current weather, in one row.
	TableMetOfficeCurrent = "met_office_current"
)

// Columns every climate table has.
const (
	ColumnRecordedAt  = "recorded_at"
	ColumnTemperature = "temperature"
	ColumnHumidity    = "humidity"
)

// Resolution is the size of the time bucket readings are grouped into.
type Resolution string

// The resolutions a climate history can be read at.
const (
	ResolutionDaily  Resolution = "daily"
	ResolutionHourly Resolution = "hourly"
)
