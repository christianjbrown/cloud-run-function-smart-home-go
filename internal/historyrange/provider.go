package historyrange

import (
	"context"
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

// Reader reads both sides of a window and merges them.
type Reader interface {
	Read(ctx context.Context, window Window) (Response, error)
}

// SliceReader reads each side with a slice reader, grouped as the planner decides.
type SliceReader struct {
	reader       database.ClimateSliceReader
	planner      SlicePlanner
	rounder      climatehistory.ValueRounder
	insideTable  string
	outsideTable string
}

// NewSliceReader returns a reader over insideTable and outsideTable.
func NewSliceReader(reader database.ClimateSliceReader, planner SlicePlanner, rounder climatehistory.ValueRounder, insideTable string, outsideTable string) *SliceReader {
	return &SliceReader{reader: reader, planner: planner, rounder: rounder, insideTable: insideTable, outsideTable: outsideTable}
}

// Read returns the merged points for the window.
func (r *SliceReader) Read(ctx context.Context, window Window) (Response, error) {
	sliceSeconds := r.planner.Plan(window)
	inside, err := r.reader.ReadSlices(ctx, r.insideTable, sliceSeconds, window.From, window.To)
	if err != nil {
		return Response{}, err
	}

	outside, err := r.reader.ReadSlices(ctx, r.outsideTable, sliceSeconds, window.From, window.To)
	if err != nil {
		return Response{}, err
	}

	return Response{SliceSeconds: sliceSeconds, Points: r.merge(inside, outside)}, nil
}

// DataProvider answers the range route: the window in the path, read by reader.
type DataProvider struct {
	parser WindowParser
	reader Reader
}

// NewDataProvider returns a provider that parses the path with parser and reads with reader.
func NewDataProvider(parser WindowParser, reader Reader) *DataProvider {
	return &DataProvider{parser: parser, reader: reader}
}

// GetData returns the merged points for the window in the request path.
func (p *DataProvider) GetData(request *http.Request) (any, error) {
	window, err := p.parser.Parse(request.URL.Path)
	if err != nil {
		return nil, err
	}

	response, err := p.reader.Read(request.Context(), window)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// merge joins the two sides on their start time, earliest first.
func (r *SliceReader) merge(inside []database.ClimateSlice, outside []database.ClimateSlice) []Point {
	points := map[int64]*Point{}
	pointAt := func(start int64) *Point {
		if points[start] == nil {
			points[start] = &Point{Time: start}
		}

		return points[start]
	}

	for _, slice := range inside {
		point := pointAt(slice.Start)
		point.InsideMinTemp = r.rounder.Round(slice.MinTemperature)
		point.InsideMaxTemp = r.rounder.Round(slice.MaxTemperature)
		point.InsideMinHumidity = r.rounder.Round(slice.MinHumidity)
		point.InsideMaxHumidity = r.rounder.Round(slice.MaxHumidity)
	}

	for _, slice := range outside {
		point := pointAt(slice.Start)
		point.OutsideMinTemp = r.rounder.Round(slice.MinTemperature)
		point.OutsideMaxTemp = r.rounder.Round(slice.MaxTemperature)
		point.OutsideMinHumidity = r.rounder.Round(slice.MinHumidity)
		point.OutsideMaxHumidity = r.rounder.Round(slice.MaxHumidity)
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
