package climatehistory

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

func floatPointer(value float64) *float64 {
	return &value
}

func intPointer(value int) *int {
	return &value
}

func TestTransformRequiresTheDSN(t *testing.T) {
	_, err := NewConfigTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev"})
	if err == nil || err.Error() != "CHRISTIANBROWN_DATABASE_DSN not set or not a string" {
		t.Fatalf("got %v", err)
	}
}

func TestTransformPassesOnTheLibError(t *testing.T) {
	_, err := NewConfigTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn"})
	if err == nil || err.Error() != "K_REVISION not set or not a string" {
		t.Fatalf("got %v", err)
	}
}

func TestTransformReadsBoth(t *testing.T) {
	config, err := NewConfigTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", cloudrunfunction.EnvDebug: "true"})
	if err != nil || config.DatabaseDSN != "dsn" || config.Function.KRevision != "rev" || !config.Function.Debug {
		t.Fatalf("got %+v %v", config, err)
	}
}

func TestLookbackMatchesPHPDateArithmetic(t *testing.T) {
	cases := []struct {
		lookback Lookback
		end      time.Time
		want     time.Time
	}{
		{Lookback{Days: 1}, time.Date(2026, 3, 1, 0, 30, 0, 0, time.UTC), time.Date(2026, 2, 28, 0, 30, 0, 0, time.UTC)},
		{Lookback{Months: 1}, time.Date(2026, 3, 31, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 3, 12, 0, 0, 0, time.UTC)},
		{Lookback{Months: 6}, time.Date(2026, 8, 31, 12, 0, 0, 0, time.UTC), time.Date(2026, 3, 3, 12, 0, 0, 0, time.UTC)},
		{Lookback{Years: 1}, time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC), time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)},
	}

	for _, tc := range cases {
		if got := tc.lookback.Before(tc.end); !got.Equal(tc.want) {
			t.Errorf("%+v before %v: got %v, want %v", tc.lookback, tc.end, got, tc.want)
		}
	}
}

func TestParse(t *testing.T) {
	routes := MapRouteRegistry{"daily-1-month": {Resolution: database.ResolutionDaily, Lookback: Lookback{Months: 1}}}
	parser := NewRoutePathParser(routes)

	for _, path := range []string{"/daily-1-month", "daily-1-month", "/get-historical-climate-data/daily-1-month"} {
		if query, err := parser.Parse(path); err != nil || query != routes["daily-1-month"] {
			t.Errorf("%s: got %+v %v", path, query, err)
		}
	}

	for _, path := range []string{"/", "", "/daily-1-month/", "/DAILY-1-MONTH", "/daily-2-month"} {
		var badRequest *cloudrunfunction.BadRequestError
		if _, err := parser.Parse(path); !errors.As(err, &badRequest) || err.Error() != ErrorInvalidPath {
			t.Errorf("%s: got %v", path, err)
		}
	}
}

func TestBucketKeys(t *testing.T) {
	generator := DateHourKeyGenerator{}

	if got := generator.Generate(database.ClimateBucket{Date: "2026-07-19", Hour: intPointer(7)}, database.ResolutionDaily); got != "2026-07-19" {
		t.Errorf("daily: %s", got)
	}

	if got := generator.Generate(database.ClimateBucket{Date: "2026-07-19", Hour: intPointer(7)}, database.ResolutionHourly); got != "2026-07-19T07" {
		t.Errorf("hourly: %s", got)
	}

	if got := generator.Generate(database.ClimateBucket{Date: "2026-07-19"}, database.ResolutionHourly); got != "2026-07-19T00" {
		t.Errorf("hourly without an hour: %s", got)
	}
}

func TestRoundMatchesPHP(t *testing.T) {
	// Expected values are PHP 8.5's round($value, 2). The second block is values one double below
	// the half-way point, which PHP rounds down although they print as .xx5 at low precision.
	cases := map[float64]float64{
		1.005: 1.01, 2.675: 2.68, -1.005: -1.01, 0.285: 0.29, 8.345: 8.35, -0.125: -0.13,
		19.995: 20, 44: 44, 23.456789: 23.46, 1e-9: 0, -0.0025: -0, 99.99499999999: 99.99,
		1.4249999999999998: 1.42, 28.904999999999998: 28.9, -48.434999999999995: -48.43, 17.794999999999998: 17.79,
	}

	for value, want := range cases {
		if got := (TwoDecimalRounder{}).Round(&value); *got != want {
			t.Errorf("%v: got %v, want %v", value, *got, want)
		}
	}
}

func TestRoundKeepsNilAndNonFinite(t *testing.T) {
	rounder := TwoDecimalRounder{}
	if rounder.Round(nil) != nil {
		t.Error("nil")
	}

	for _, value := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		if got := rounder.Round(&value); got != &value {
			t.Errorf("%v was replaced", value)
		}
	}
}

func TestTransformMergesBothSidesEarliestFirst(t *testing.T) {
	inside := []database.ClimateBucket{
		{Date: "2026-07-20", MinTemperature: floatPointer(20.1), MaxTemperature: floatPointer(25), MinHumidity: floatPointer(39.5), MaxHumidity: floatPointer(55)},
		{Date: "2026-07-19", MinTemperature: floatPointer(19.333), MaxTemperature: floatPointer(24.1), MinHumidity: floatPointer(41.2), MaxHumidity: floatPointer(58.7)},
	}
	outside := []database.ClimateBucket{
		{Date: "2026-07-18", MinTemperature: floatPointer(10), MaxTemperature: floatPointer(20), MinHumidity: floatPointer(40), MaxHumidity: floatPointer(90)},
		{Date: "2026-07-19", MinTemperature: floatPointer(11.8), MaxTemperature: floatPointer(22.6), MinHumidity: floatPointer(44), MaxHumidity: floatPointer(89)},
	}

	rows := NewKeyedOutputTransformer(DateHourKeyGenerator{}, TwoDecimalRounder{}).Transform(inside, outside, database.ResolutionDaily)

	want := []Bucket{
		{Date: "2026-07-18", OutsideMaxTemp: floatPointer(20), OutsideMinTemp: floatPointer(10), OutsideMinHumidity: floatPointer(40), OutsideMaxHumidity: floatPointer(90)},
		{Date: "2026-07-19", InsideMaxTemp: floatPointer(24.1), InsideMinTemp: floatPointer(19.33), InsideMinHumidity: floatPointer(41.2), InsideMaxHumidity: floatPointer(58.7), OutsideMaxTemp: floatPointer(22.6), OutsideMinTemp: floatPointer(11.8), OutsideMinHumidity: floatPointer(44), OutsideMaxHumidity: floatPointer(89)},
		{Date: "2026-07-20", InsideMaxTemp: floatPointer(25), InsideMinTemp: floatPointer(20.1), InsideMinHumidity: floatPointer(39.5), InsideMaxHumidity: floatPointer(55)},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %+v", rows)
	}
}

func TestTransformHourly(t *testing.T) {
	inside := []database.ClimateBucket{{Date: "2026-07-19", Hour: intPointer(10)}, {Date: "2026-07-19", Hour: intPointer(9)}}
	outside := []database.ClimateBucket{{Date: "2026-07-19", Hour: intPointer(9), MaxTemperature: floatPointer(15)}}

	rows := NewKeyedOutputTransformer(DateHourKeyGenerator{}, TwoDecimalRounder{}).Transform(inside, outside, database.ResolutionHourly)

	if len(rows) != 2 || *rows[0].Hour != 9 || *rows[0].OutsideMaxTemp != 15 || *rows[1].Hour != 10 || rows[1].OutsideMaxTemp != nil {
		t.Fatalf("got %+v", rows)
	}
}

func TestTransformNothing(t *testing.T) {
	rows := NewKeyedOutputTransformer(DateHourKeyGenerator{}, TwoDecimalRounder{}).Transform(nil, nil, database.ResolutionDaily)
	if rows == nil || len(rows) != 0 {
		t.Fatalf("got %#v", rows)
	}
}

type readCall struct {
	table      string
	resolution database.Resolution
	start      time.Time
	end        time.Time
}

type recordingReader struct {
	calls   []readCall
	buckets map[string][]database.ClimateBucket
	errors  map[string]error
}

func (r *recordingReader) Read(_ context.Context, table string, resolution database.Resolution, start time.Time, end time.Time) ([]database.ClimateBucket, error) {
	r.calls = append(r.calls, readCall{table, resolution, start, end})

	return r.buckets[table], r.errors[table]
}

type fixedClock struct {
	now time.Time
}

func (c fixedClock) Now() time.Time {
	return c.now
}

var testNow = time.Date(2026, 7, 20, 18, 19, 48, 0, time.UTC)

func newProvider(reader database.ClimateHistoryReader) *DataProvider {
	routes := MapRouteRegistry{"hourly-day": {Resolution: database.ResolutionHourly, Lookback: Lookback{Days: 1}}}

	return NewDataProvider(reader, NewRoutePathParser(routes), NewKeyedOutputTransformer(DateHourKeyGenerator{}, TwoDecimalRounder{}), fixedClock{now: testNow}, "inside_table", "outside_table")
}

func TestGetDataReadsBothTablesOverTheWindow(t *testing.T) {
	reader := &recordingReader{buckets: map[string][]database.ClimateBucket{
		"inside_table": {{Date: "2026-07-20", Hour: intPointer(3)}},
	}}

	data, err := newProvider(reader).GetData(httptest.NewRequest(http.MethodGet, "/hourly-day", nil))
	if err != nil {
		t.Fatal(err)
	}

	start := testNow.AddDate(0, 0, -1)
	wantCalls := []readCall{{"inside_table", database.ResolutionHourly, start, testNow}, {"outside_table", database.ResolutionHourly, start, testNow}}
	if !reflect.DeepEqual(reader.calls, wantCalls) {
		t.Fatalf("calls: %+v", reader.calls)
	}

	if rows := data.([]Bucket); len(rows) != 1 || *rows[0].Hour != 3 {
		t.Fatalf("got %+v", rows)
	}
}

func TestGetDataRejectsAnUnknownRoute(t *testing.T) {
	reader := &recordingReader{}
	if _, err := newProvider(reader).GetData(httptest.NewRequest(http.MethodGet, "/weekly", nil)); err == nil || len(reader.calls) != 0 {
		t.Fatalf("got %v, %d reads", err, len(reader.calls))
	}
}

func TestGetDataPassesOnReadErrors(t *testing.T) {
	for _, table := range []string{"inside_table", "outside_table"} {
		cause := errors.New("database down")
		reader := &recordingReader{errors: map[string]error{table: cause}}

		if _, err := newProvider(reader).GetData(httptest.NewRequest(http.MethodGet, "/hourly-day", nil)); !errors.Is(err, cause) {
			t.Errorf("%s: got %v", table, err)
		}
	}
}
