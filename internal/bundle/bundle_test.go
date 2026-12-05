package bundle

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/historyrange"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/indoor"
)

type stubIndoor struct {
	devices []indoor.Device
	err     error
}

func (s stubIndoor) Read(context.Context) ([]indoor.Device, error) {
	return s.devices, s.err
}

type stubWeather struct {
	weather *database.CurrentWeather
	err     error
}

func (s stubWeather) Read(context.Context) (*database.CurrentWeather, error) {
	return s.weather, s.err
}

type stubHistory struct {
	buckets []climatehistory.Bucket
	err     error
	asked   *climatehistory.Query
}

func (s stubHistory) ReadQuery(_ context.Context, query climatehistory.Query) ([]climatehistory.Bucket, error) {
	*s.asked = query

	return s.buckets, s.err
}

type stubRange struct {
	response historyrange.Response
	err      error
	asked    *historyrange.Window
}

func (s stubRange) Read(_ context.Context, window historyrange.Window) (historyrange.Response, error) {
	*s.asked = window

	return s.response, s.err
}

type fixedWindow struct{}

func (fixedWindow) Window() historyrange.Window {
	return testWindow
}

var testWindow = historyrange.Window{From: time.Unix(1782136800, 0).UTC(), To: time.Unix(1784728800, 0).UTC()}

func noRange() stubRange {
	return stubRange{asked: &historyrange.Window{}}
}

var testQuery = climatehistory.Query{Resolution: database.ResolutionHourly, Lookback: climatehistory.Lookback{Months: 1}}

func provide(t *testing.T, indoorReader indoor.Reader, weatherReader database.CurrentWeatherReader, history stubHistory, ranges stubRange) (string, error) {
	t.Helper()

	data, err := NewProvider(indoorReader, weatherReader, history, "hourly-1-month", testQuery, ranges, fixedWindow{}).GetData(httptest.NewRequest(http.MethodGet, "/", nil))
	if err != nil {
		return "", err
	}

	encoded, _ := json.Marshal(data)

	return string(encoded), nil
}

func TestGetDataBundlesAllThree(t *testing.T) {
	recordedAt := time.Date(2026, 7, 22, 14, 0, 0, 0, time.UTC)
	asked := climatehistory.Query{}
	askedWindow := historyrange.Window{}
	got, err := provide(t,
		stubIndoor{devices: []indoor.Device{{Name: "Sample sensor"}}},
		stubWeather{weather: &database.CurrentWeather{Payload: json.RawMessage(`{"temp":18.5}`), RecordedAt: &recordedAt}},
		stubHistory{buckets: []climatehistory.Bucket{{Date: "2026-07-22"}}, asked: &asked},
		stubRange{response: historyrange.Response{SliceSeconds: 3600, Points: []historyrange.Point{{Time: 1784725200}}}, asked: &askedWindow},
	)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"indoor":[{"name":"Sample sensor"}],"weather":{"temp":18.5},"weatherRecordedAt":1784728800,"historyRoute":"hourly-1-month",` +
		`"history":[{"date":"2026-07-22","insideMaxTemp":null,"insideMinTemp":null,"insideMinHumidity":null,"insideMaxHumidity":null,"outsideMaxTemp":null,"outsideMinTemp":null,"outsideMinHumidity":null,"outsideMaxHumidity":null}],` +
		`"historyRange":{"sliceSeconds":3600,"points":[{"t":1784725200,"insideMinTemp":null,"insideMaxTemp":null,"insideMinHumidity":null,"insideMaxHumidity":null,"outsideMinTemp":null,"outsideMaxTemp":null,"outsideMinHumidity":null,"outsideMaxHumidity":null}]}}`
	if got != want || asked != testQuery || askedWindow != testWindow {
		t.Fatalf("got %s for %+v", got, asked)
	}
}

func TestGetDataBeforeThereIsAnyWeather(t *testing.T) {
	asked := climatehistory.Query{}
	got, err := provide(t, stubIndoor{devices: []indoor.Device{}}, stubWeather{}, stubHistory{buckets: []climatehistory.Bucket{}, asked: &asked}, noRange())
	if err != nil || got != `{"indoor":[],"weather":null,"weatherRecordedAt":null,"historyRoute":"hourly-1-month","history":[],"historyRange":{"sliceSeconds":0,"points":null}}` {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestGetDataWithWeatherButNoTime(t *testing.T) {
	asked := climatehistory.Query{}
	got, err := provide(t, stubIndoor{}, stubWeather{weather: &database.CurrentWeather{Payload: json.RawMessage(`{}`)}}, stubHistory{asked: &asked}, noRange())
	if err != nil || got != `{"indoor":null,"weather":{},"weatherRecordedAt":null,"historyRoute":"hourly-1-month","history":null,"historyRange":{"sliceSeconds":0,"points":null}}` {
		t.Fatalf("got %s %v", got, err)
	}
}

func TestGetDataPassesOnEachError(t *testing.T) {
	cause := errors.New("down")
	asked := climatehistory.Query{}
	cases := map[string]func() (string, error){
		"indoor": func() (string, error) {
			return provide(t, stubIndoor{err: cause}, stubWeather{}, stubHistory{asked: &asked}, noRange())
		},
		"weather": func() (string, error) {
			return provide(t, stubIndoor{}, stubWeather{err: cause}, stubHistory{asked: &asked}, noRange())
		},
		"history": func() (string, error) {
			return provide(t, stubIndoor{}, stubWeather{}, stubHistory{err: cause, asked: &asked}, noRange())
		},
		"range": func() (string, error) {
			return provide(t, stubIndoor{}, stubWeather{}, stubHistory{asked: &asked}, stubRange{err: cause, asked: &historyrange.Window{}})
		},
	}
	for name, run := range cases {
		if _, err := run(); !errors.Is(err, cause) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
