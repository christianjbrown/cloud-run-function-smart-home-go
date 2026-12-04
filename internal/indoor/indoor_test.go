package indoor

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
)

var testNow = time.Date(2026, 7, 22, 14, 0, 0, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return testNow
}

type stubLister struct {
	sensors []database.Sensor
	err     error
}

func (l stubLister) ListAll(context.Context) ([]database.Sensor, error) {
	return l.sensors, l.err
}

func pointer[T any](value T) *T {
	return &value
}

func TestReadBuildsSortedRowsAndFlagsStaleReadings(t *testing.T) {
	lister := stubLister{sensors: []database.Sensor{
		{DeviceID: "1", Label: pointer("Sample sensor B"), Room: pointer("Sample room"), Temperature: pointer(20.5), TemperatureAt: pointer(testNow.Add(-time.Hour)), Humidity: pointer(48.0), HumidityAt: pointer(testNow.Add(-25 * time.Hour))},
		{DeviceID: "2", Label: pointer("Sample sensor A"), Temperature: pointer(19.0), TemperatureAt: pointer(testNow)},
		{DeviceID: "3", Label: pointer("No readings")},
		{DeviceID: "4", Label: pointer("No time"), Temperature: pointer(18.0)},
		{DeviceID: "5", Humidity: pointer(55.0), HumidityAt: pointer(testNow)},
	}}

	devices, err := NewSensorReader(lister, fixedClock{}, 24*time.Hour).Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	got, _ := json.Marshal(devices)
	want := `[{"name":"","humidityValue":55,"humidityTimestamp":1784728800,"humidityStale":false},` +
		`{"name":"Sample sensor A","temperatureValue":19,"temperatureTimestamp":1784728800,"temperatureStale":false},` +
		`{"name":"Sample sensor B","roomName":"Sample room","temperatureValue":20.5,"temperatureTimestamp":1784725200,"temperatureStale":false,"humidityValue":48,"humidityTimestamp":1784638800,"humidityStale":true}]`
	if string(got) != want {
		t.Fatalf("got %s", got)
	}
}

func TestReadWithNoSensorsIsAnEmptyList(t *testing.T) {
	devices, err := NewSensorReader(stubLister{}, fixedClock{}, time.Hour).Read(context.Background())
	if err != nil || devices == nil || len(devices) != 0 {
		t.Fatalf("got %v %v", devices, err)
	}
}

func TestReadPassesOnTheListerError(t *testing.T) {
	cause := errors.New("down")
	if _, err := NewSensorReader(stubLister{err: cause}, fixedClock{}, time.Hour).Read(context.Background()); !errors.Is(err, cause) {
		t.Fatalf("got %v", err)
	}
}
