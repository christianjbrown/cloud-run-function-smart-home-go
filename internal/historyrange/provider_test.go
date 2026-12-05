package historyrange

import (
	"context"
	"errors"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
)

const (
	insideTable  = "inside_table"
	outsideTable = "outside_table"
	rangePath    = "/history/range/1784563200/1784649600"
)

type stubSliceReader struct {
	slices map[string][]database.ClimateSlice
	errs   map[string]error
	asked  []int
}

func (r *stubSliceReader) ReadSlices(_ context.Context, table string, sliceSeconds int, _ time.Time, _ time.Time) ([]database.ClimateSlice, error) {
	r.asked = append(r.asked, sliceSeconds)

	return r.slices[table], r.errs[table]
}

type fixedPlanner struct{}

func (fixedPlanner) Plan(Window) int {
	return 3600
}

func value(v float64) *float64 {
	return &v
}

func providerOver(reader *stubSliceReader) *DataProvider {
	return NewDataProvider(NewPathWindowParser(24*time.Hour), NewSliceReader(reader, fixedPlanner{}, climatehistory.TwoDecimalRounder{}, insideTable, outsideTable))
}

func TestGetDataMergesBothSidesEarliestFirst(t *testing.T) {
	reader := &stubSliceReader{slices: map[string][]database.ClimateSlice{
		insideTable: {
			{Start: 1784570400, MinTemperature: value(20.123), MaxTemperature: value(21.456), MinHumidity: value(50), MaxHumidity: value(55)},
			{Start: 1784563200, MinTemperature: value(19)},
		},
		outsideTable: {
			{Start: 1784566800, MinTemperature: value(11), MaxTemperature: value(12), MinHumidity: value(80), MaxHumidity: value(90)},
			{Start: 1784570400, MaxTemperature: value(13.005)},
		},
	}}

	data, err := providerOver(reader).GetData(httptest.NewRequest("GET", rangePath, nil))
	if err != nil {
		t.Fatal(err)
	}

	want := Response{SliceSeconds: 3600, Points: []Point{
		{Time: 1784563200, InsideMinTemp: value(19)},
		{Time: 1784566800, OutsideMinTemp: value(11), OutsideMaxTemp: value(12), OutsideMinHumidity: value(80), OutsideMaxHumidity: value(90)},
		{Time: 1784570400, InsideMinTemp: value(20.12), InsideMaxTemp: value(21.46), InsideMinHumidity: value(50), InsideMaxHumidity: value(55), OutsideMaxTemp: value(13.01)},
	}}
	if !reflect.DeepEqual(data, want) {
		t.Fatalf("got %+v", data)
	}

	if !reflect.DeepEqual(reader.asked, []int{3600, 3600}) {
		t.Fatalf("asked for %v", reader.asked)
	}
}

func TestGetDataOfAnEmptyWindow(t *testing.T) {
	data, err := providerOver(&stubSliceReader{}).GetData(httptest.NewRequest("GET", rangePath, nil))
	if err != nil || data.(Response).Points == nil || len(data.(Response).Points) != 0 {
		t.Fatalf("got %+v %v", data, err)
	}
}

func TestGetDataRefusesABadPath(t *testing.T) {
	_, err := providerOver(&stubSliceReader{}).GetData(httptest.NewRequest("GET", "/history/range/1/2", nil))
	if err == nil || err.Error() != ErrorInvalidRange {
		t.Fatalf("got %v", err)
	}
}

func TestGetDataReportsEitherSidesError(t *testing.T) {
	for _, table := range []string{insideTable, outsideTable} {
		cause := errors.New("down")
		_, err := providerOver(&stubSliceReader{errs: map[string]error{table: cause}}).GetData(httptest.NewRequest("GET", rangePath, nil))
		if !errors.Is(err, cause) {
			t.Errorf("%s: got %v", table, err)
		}
	}
}
