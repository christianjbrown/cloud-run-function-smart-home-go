package climatehistory

import (
	"net/http"

	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

// DataProvider reads both sides of the window the route asks for and merges them.
type DataProvider struct {
	reader       database.ClimateHistoryReader
	parser       QueryParser
	transformer  OutputTransformer
	clock        cloudrunfunction.Clock
	insideTable  string
	outsideTable string
}

// NewDataProvider returns a provider that reads insideTable and outsideTable with reader.
func NewDataProvider(reader database.ClimateHistoryReader, parser QueryParser, transformer OutputTransformer, clock cloudrunfunction.Clock, insideTable string, outsideTable string) *DataProvider {
	return &DataProvider{reader: reader, parser: parser, transformer: transformer, clock: clock, insideTable: insideTable, outsideTable: outsideTable}
}

// GetData returns the merged buckets for [now - lookback, now), read fresh from the clock each time.
func (p *DataProvider) GetData(request *http.Request) (any, error) {
	query, err := p.parser.Parse(request.URL.Path)
	if err != nil {
		return nil, err
	}

	end := p.clock.Now()
	start := query.Lookback.Before(end)

	inside, err := p.reader.Read(request.Context(), p.insideTable, query.Resolution, start, end)
	if err != nil {
		return nil, err
	}

	outside, err := p.reader.Read(request.Context(), p.outsideTable, query.Resolution, start, end)
	if err != nil {
		return nil, err
	}

	return p.transformer.Transform(inside, outside, query.Resolution), nil
}
