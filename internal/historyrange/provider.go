package historyrange

import (
	"net/http"
	"slices"

	database "github.com/christianjbrown/christianbrown-database-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
)

// Point is one row of the response: the inside and outside extremes at one time. Raw readings
// rarely line up between the two sides, so a row often has only one of them.
type Point struct {
	Time               int64    `json:"t"`
	InsideMinTemp      *float64 `json:"insideMinTemp"`
	InsideMaxTemp      *float64 `json:"insideMaxTemp"`
	InsideMinHumidity  *float64 `json:"insideMinHumidity"`
	InsideMaxHumidity  *float64 `json:"insideMaxHumidity"`
	OutsideMinTemp     *float64 `json:"outsideMinTemp"`
	OutsideMaxTemp     *float64 `json:"outsideMaxTemp"`
	OutsideMinHumidity *float64 `json:"outsideMinHumidity"`
	OutsideMaxHumidity *float64 `json:"outsideMaxHumidity"`
}

// Response is the range and how it was read: SliceSeconds is 0 for every reading, otherwise the
// length of each slice.
type Response struct {
	SliceSeconds int     `json:"sliceSeconds"`
	Points       []Point `json:"points"`
}

// DataProvider reads both sides of the window in the path and merges them.
type DataProvider struct {
	reader       database.ClimateSliceReader
	parser       WindowParser
	planner      SlicePlanner
	rounder      climatehistory.ValueRounder
	insideTable  string
	outsideTable string
}

// NewDataProvider returns a provider that reads insideTable and outsideTable with reader.
func NewDataProvider(reader database.ClimateSliceReader, parser WindowParser, planner SlicePlanner, rounder climatehistory.ValueRounder, insideTable string, outsideTable string) *DataProvider {
	return &DataProvider{reader: reader, parser: parser, planner: planner, rounder: rounder, insideTable: insideTable, outsideTable: outsideTable}
}

// GetData returns the merged points for the window in the request path.
func (p *DataProvider) GetData(request *http.Request) (any, error) {
	window, err := p.parser.Parse(request.URL.Path)
	if err != nil {
		return nil, err
	}

	sliceSeconds := p.planner.Plan(window)
	inside, err := p.reader.ReadSlices(request.Context(), p.insideTable, sliceSeconds, window.From, window.To)
	if err != nil {
		return nil, err
	}

	outside, err := p.reader.ReadSlices(request.Context(), p.outsideTable, sliceSeconds, window.From, window.To)
	if err != nil {
		return nil, err
	}

	return Response{SliceSeconds: sliceSeconds, Points: p.merge(inside, outside)}, nil
}

// merge joins the two sides on their start time, earliest first.
func (p *DataProvider) merge(inside []database.ClimateSlice, outside []database.ClimateSlice) []Point {
	points := map[int64]*Point{}
	pointAt := func(start int64) *Point {
		if points[start] == nil {
			points[start] = &Point{Time: start}
		}

		return points[start]
	}

	for _, slice := range inside {
		point := pointAt(slice.Start)
		point.InsideMinTemp = p.rounder.Round(slice.MinTemperature)
		point.InsideMaxTemp = p.rounder.Round(slice.MaxTemperature)
		point.InsideMinHumidity = p.rounder.Round(slice.MinHumidity)
		point.InsideMaxHumidity = p.rounder.Round(slice.MaxHumidity)
	}

	for _, slice := range outside {
		point := pointAt(slice.Start)
		point.OutsideMinTemp = p.rounder.Round(slice.MinTemperature)
		point.OutsideMaxTemp = p.rounder.Round(slice.MaxTemperature)
		point.OutsideMinHumidity = p.rounder.Round(slice.MinHumidity)
		point.OutsideMaxHumidity = p.rounder.Round(slice.MaxHumidity)
	}

	starts := make([]int64, 0, len(points))
	for start := range points {
		starts = append(starts, start)
	}
	slices.Sort(starts)

	merged := make([]Point, 0, len(starts))
	for _, start := range starts {
		merged = append(merged, *points[start])
	}

	return merged
}
