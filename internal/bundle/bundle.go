// Package bundle answers the page's one request: the indoor readings, the current weather and the
// chart's first view together.
package bundle

import (
	"encoding/json"
	"net/http"

	database "github.com/christianjbrown/christianbrown-database-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/historyrange"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/indoor"
)

// Bundle is everything the page shows when it loads. Weather and its time are null until the
// weather poller has stored a reading.
type Bundle struct {
	Indoor            []indoor.Device         `json:"indoor"`
	Weather           json.RawMessage         `json:"weather"`
	WeatherRecordedAt *int64                  `json:"weatherRecordedAt"`
	HistoryRoute      string                  `json:"historyRoute"`
	History           []climatehistory.Bucket `json:"history"`
	HistoryRange      historyrange.Response   `json:"historyRange"`
}

// Provider reads the three parts of the bundle.
type Provider struct {
	indoorReader  indoor.Reader
	weatherReader database.CurrentWeatherReader
	historyReader climatehistory.QueryReader
	historyRoute  string
	historyQuery  climatehistory.Query
	rangeReader   historyrange.Reader
	rangeWindow   historyrange.WindowSource
}

// NewProvider returns a provider whose bundle carries the history for historyRoute, whose query is
// historyQuery.
func NewProvider(indoorReader indoor.Reader, weatherReader database.CurrentWeatherReader, historyReader climatehistory.QueryReader, historyRoute string, historyQuery climatehistory.Query, rangeReader historyrange.Reader, rangeWindow historyrange.WindowSource) *Provider {
	return &Provider{indoorReader: indoorReader, weatherReader: weatherReader, historyReader: historyReader, historyRoute: historyRoute, historyQuery: historyQuery, rangeReader: rangeReader, rangeWindow: rangeWindow}
}

// GetData reads all three parts, failing when any of them cannot be read.
func (p *Provider) GetData(request *http.Request) (any, error) {
	ctx := request.Context()

	devices, err := p.indoorReader.Read(ctx)
	if err != nil {
		return nil, err
	}

	weather, err := p.weatherReader.Read(ctx)
	if err != nil {
		return nil, err
	}

	history, err := p.historyReader.ReadQuery(ctx, p.historyQuery)
	if err != nil {
		return nil, err
	}

	historyRange, err := p.rangeReader.Read(ctx, p.rangeWindow.Window())
	if err != nil {
		return nil, err
	}

	bundle := Bundle{Indoor: devices, HistoryRoute: p.historyRoute, History: history, HistoryRange: historyRange}
	if weather != nil {
		bundle.Weather = weather.Payload
		bundle.WeatherRecordedAt = unixOrNil(weather)
	}

	return bundle, nil
}

func unixOrNil(weather *database.CurrentWeather) *int64 {
	if weather.RecordedAt == nil {
		return nil
	}

	recordedAt := weather.RecordedAt.Unix()

	return &recordedAt
}
