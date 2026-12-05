package smarthome

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/config"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/routing"
)

const (
	testHeaderKey   = "X-Request-Auth"
	testHeaderValue = "test-secret"
)

var testNow = time.Date(2026, 7, 20, 18, 19, 48, 0, time.UTC)

type fixedClock struct{}

func (fixedClock) Now() time.Time {
	return testNow
}

type stubSensors struct {
	sensors []database.Sensor
	err     error
}

func (s stubSensors) ListAll(context.Context) ([]database.Sensor, error) {
	return s.sensors, s.err
}

type stubWeather struct {
	weather *database.CurrentWeather
}

func (s stubWeather) Read(context.Context) (*database.CurrentWeather, error) {
	return s.weather, nil
}

type stubReader struct {
	buckets map[string][]database.ClimateBucket
	err     error
}

func (r stubReader) Read(_ context.Context, table string, _ database.Resolution, _ time.Time, _ time.Time) ([]database.ClimateBucket, error) {
	return r.buckets[table], r.err
}

type stubSliceReader struct {
	slices map[string][]database.ClimateSlice
	err    error
}

func (r stubSliceReader) ReadSlices(_ context.Context, table string, _ int, _ time.Time, _ time.Time) ([]database.ClimateSlice, error) {
	return r.slices[table], r.err
}

func sampleSliceReader() stubSliceReader {
	return stubSliceReader{slices: map[string][]database.ClimateSlice{
		database.TableSmartThingsClimate: {{Start: 1784566993, MinTemperature: floatPointer(21.4), MaxTemperature: floatPointer(21.4), MinHumidity: floatPointer(58), MaxHumidity: floatPointer(58)}},
		database.TableMetOfficeWeather:   {{Start: 1784567044, MinTemperature: floatPointer(12.3), MaxTemperature: floatPointer(12.3)}},
	}}
}

func floatPointer(value float64) *float64 {
	return &value
}

func intPointer(value int) *int {
	return &value
}

func testConfig() config.Config {
	ttl := 300

	return config.Config{
		IndoorStaleAfter:   24 * time.Hour,
		BundleHistoryRoute: config.DefaultBundleHistoryRoute,
		BundleHistory:      config.DefaultBundleHistory,
		Range:              config.RangeConfig{MaxSpan: config.DefaultRangeMax, RawMaxSpan: config.DefaultRangeRawMax, MaxSlices: config.DefaultRangeMaxSlices},
		ServiceName:        "get-smart-home",
		Function: cloudrunfunction.FunctionConfig{
			KRevision:           "get-smart-home-00001-abc",
			RequiredHeaderKey:   testHeaderKey,
			RequiredHeaderValue: testHeaderValue,
			RequiredOrigin:      "https://example.com",
			SurrogateKey:        "get-smart-home",
			UseCacheTTL:         &ttl,
		},
	}
}

func sampleReaders(history database.ClimateHistoryReader) Readers {
	recordedAt := testNow.Add(-10 * time.Minute)
	label, room := "Sample sensor", "Sample room"
	temperature, temperatureAt := 20.5, testNow.Add(-time.Hour)

	return Readers{
		Sensors: stubSensors{sensors: []database.Sensor{{DeviceID: "1", Label: &label, Room: &room, Temperature: &temperature, TemperatureAt: &temperatureAt}}},
		Weather: stubWeather{weather: &database.CurrentWeather{Payload: json.RawMessage(`{"temp":12.3,"humidity":81}`), RecordedAt: &recordedAt}},
		History: history,
		Slices:  sampleSliceReader(),
	}
}

func handlerFor(t *testing.T, readers Readers, errorLog io.Writer) http.Handler {
	t.Helper()

	handler, err := NewSmartHomeHandler(testConfig(), readers, fixedClock{}, errorLog)
	if err != nil {
		t.Fatal(err)
	}

	return handler
}

func sampleReader() stubReader {
	return stubReader{buckets: map[string][]database.ClimateBucket{
		database.TableSmartThingsClimate: {
			{Date: "2026-07-19", Hour: intPointer(9), MinTemperature: floatPointer(19.3), MaxTemperature: floatPointer(24.1), MinHumidity: floatPointer(41.2), MaxHumidity: floatPointer(58.7)},
		},
		database.TableMetOfficeWeather: {
			{Date: "2026-07-19", Hour: intPointer(9), MinTemperature: floatPointer(11.8), MaxTemperature: floatPointer(22.6), MinHumidity: floatPointer(44), MaxHumidity: floatPointer(89)},
			{Date: "2026-07-19", Hour: intPointer(10), MinTemperature: floatPointer(12), MaxTemperature: floatPointer(13)},
		},
	}}
}

func get(handler http.Handler, path string, authorized bool) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	if authorized {
		request.Header.Set(testHeaderKey, testHeaderValue)
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	return recorder
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	return body
}

func TestDailyResponse(t *testing.T) {
	recorder := get(handlerFor(t, sampleReaders(sampleReader()), os.Stderr), "/history/daily-1-month", true)

	want := `{
    "data": [
        {
            "date": "2026-07-19",
            "insideMaxTemp": 24.1,
            "insideMinTemp": 19.3,
            "insideMinHumidity": 41.2,
            "insideMaxHumidity": 58.7,
            "outsideMaxTemp": 13,
            "outsideMinTemp": 12,
            "outsideMinHumidity": null,
            "outsideMaxHumidity": null
        }
    ],
    "success": true,
    "timestamp_iso8601": "2026-07-20T18:19:48+00:00",
    "timestamp_unix": 1784571588,
    "version": "get-smart-home-00001-abc"
}
`
	// Both outside rows share a daily key, so the later one wins, as PHP's array_combine did.
	if recorder.Code != http.StatusOK || recorder.Body.String() != want {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}

	header := recorder.Header()
	if header.Get(cloudrunfunction.HeaderSurrogateKey) != "get-smart-home" || header.Get(cloudrunfunction.HeaderCacheControl) != "s-maxage=300, max-age=300" {
		t.Fatalf("headers %v", header)
	}
}

func TestBundleResponse(t *testing.T) {
	recorder := get(handlerFor(t, sampleReaders(sampleReader()), os.Stderr), "/get-smart-home", true)

	want := `{
    "data": {
        "indoor": [
            {
                "name": "Sample sensor",
                "roomName": "Sample room",
                "temperatureValue": 20.5,
                "temperatureTimestamp": 1784567988,
                "temperatureStale": false
            }
        ],
        "weather": {
            "temp": 12.3,
            "humidity": 81
        },
        "weatherRecordedAt": 1784570988,
        "historyRoute": "hourly-1-month",
        "history": [
            {
                "date": "2026-07-19",
                "hour": 9,
                "insideMaxTemp": 24.1,
                "insideMinTemp": 19.3,
                "insideMinHumidity": 41.2,
                "insideMaxHumidity": 58.7,
                "outsideMaxTemp": 22.6,
                "outsideMinTemp": 11.8,
                "outsideMinHumidity": 44,
                "outsideMaxHumidity": 89
            },
            {
                "date": "2026-07-19",
                "hour": 10,
                "insideMaxTemp": null,
                "insideMinTemp": null,
                "insideMinHumidity": null,
                "insideMaxHumidity": null,
                "outsideMaxTemp": 13,
                "outsideMinTemp": 12,
                "outsideMinHumidity": null,
                "outsideMaxHumidity": null
            }
        ],
        "historyRange": {
            "sliceSeconds": 3600,
            "points": [
                {
                    "t": 1784566993,
                    "insideMinTemp": 21.4,
                    "insideMaxTemp": 21.4,
                    "insideMinHumidity": 58,
                    "insideMaxHumidity": 58,
                    "outsideMinTemp": null,
                    "outsideMaxTemp": null,
                    "outsideMinHumidity": null,
                    "outsideMaxHumidity": null
                },
                {
                    "t": 1784567044,
                    "insideMinTemp": null,
                    "insideMaxTemp": null,
                    "insideMinHumidity": null,
                    "insideMaxHumidity": null,
                    "outsideMinTemp": 12.3,
                    "outsideMaxTemp": 12.3,
                    "outsideMinHumidity": null,
                    "outsideMaxHumidity": null
                }
            ]
        }
    },
    "success": true,
    "timestamp_iso8601": "2026-07-20T18:19:48+00:00",
    "timestamp_unix": 1784571588,
    "version": "get-smart-home-00001-abc"
}
`
	if recorder.Code != http.StatusOK || recorder.Body.String() != want {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}
}

func TestRangeResponse(t *testing.T) {
	recorder := get(handlerFor(t, sampleReaders(sampleReader()), os.Stderr), "/get-smart-home/history/range/1784563200/1784649600", true)
	if recorder.Code != http.StatusOK {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}

	data := decode(t, recorder)[cloudrunfunction.ResponseKeyData].(map[string]any)
	points := data["points"].([]any)
	if data["sliceSeconds"] != float64(0) || len(points) != 2 ||
		points[0].(map[string]any)["insideMaxTemp"] != 21.4 || points[1].(map[string]any)["outsideMinTemp"] != 12.3 {
		t.Fatalf("got %s", recorder.Body.String())
	}
}

func TestBundleSensorErrorIsHidden(t *testing.T) {
	var logged bytes.Buffer
	readers := sampleReaders(sampleReader())
	readers.Sensors = stubSensors{err: errors.New("sensors table gone")}
	recorder := get(handlerFor(t, readers, &logged), "/", true)

	if recorder.Code != http.StatusInternalServerError || !strings.Contains(logged.String(), "sensors table gone") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func TestAnUnknownBundleRouteIsRefused(t *testing.T) {
	settings := testConfig()
	settings.BundleHistoryRoute = "weekly"

	if _, err := NewSmartHomeHandler(settings, sampleReaders(stubReader{}), fixedClock{}, os.Stderr); err == nil || err.Error() != `BUNDLE_HISTORY_ROUTE "weekly" is not a history route` {
		t.Fatalf("got %v", err)
	}
}

func TestNewHandlerWithAnUnknownBundleRoute(t *testing.T) {
	var logged bytes.Buffer
	env := cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev", config.EnvDatabaseDSN: "mysql://user:pw@localhost/schema", config.EnvBundleHistoryRoute: "weekly"}
	recorder := get(NewHandler(env, &logged), "/", true)

	if recorder.Code != http.StatusInternalServerError || decode(t, recorder)[cloudrunfunction.ResponseKeyVersion] != "rev" || !strings.Contains(logged.String(), "weekly") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func TestEveryRouteAnswers(t *testing.T) {
	handler := handlerFor(t, sampleReaders(sampleReader()), os.Stderr)

	for route := range Routes() {
		if recorder := get(handler, "/history/"+route, true); recorder.Code != http.StatusOK {
			t.Errorf("%s: %d", route, recorder.Code)
		}
	}
}

func TestEmptyWindowLeavesOutData(t *testing.T) {
	body := decode(t, get(handlerFor(t, sampleReaders(stubReader{}), os.Stderr), "/history/daily-12-month", true))

	if _, hasData := body[cloudrunfunction.ResponseKeyData]; hasData || body[cloudrunfunction.ResponseKeySuccess] != true {
		t.Fatalf("got %v", body)
	}
}

func TestDatabaseErrorIsHidden(t *testing.T) {
	var logged bytes.Buffer
	recorder := get(handlerFor(t, sampleReaders(stubReader{err: errors.New("dial unix: no such file")}), &logged), "/history/daily-1-month", true)

	if recorder.Code != http.StatusInternalServerError || decode(t, recorder)[cloudrunfunction.ResponseKeyError] != cloudrunfunction.ErrorUnhandled || !strings.Contains(logged.String(), "no such file") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func TestNewHandlerWithoutTheDSN(t *testing.T) {
	var logged bytes.Buffer
	recorder := get(NewHandler(cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev"}, &logged), "/history/daily-1-month", true)

	body := decode(t, recorder)
	if _, hasVersion := body[cloudrunfunction.ResponseKeyVersion]; recorder.Code != http.StatusInternalServerError || hasVersion || !strings.Contains(logged.String(), "CHRISTIANBROWN_DATABASE_DSN") {
		t.Fatalf("got %d %v %q", recorder.Code, body, logged.String())
	}
}

func TestNewHandlerWithABadDSN(t *testing.T) {
	var logged bytes.Buffer
	env := cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev", "CHRISTIANBROWN_DATABASE_DSN": "pgsql://user@host/schema"}
	recorder := get(NewHandler(env, &logged), "/history/daily-1-month", true)

	if recorder.Code != http.StatusInternalServerError || decode(t, recorder)[cloudrunfunction.ResponseKeyVersion] != "rev" || !strings.Contains(logged.String(), "pgsql") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func TestNewHandlerReachesTheDatabase(t *testing.T) {
	var logged bytes.Buffer
	env := cloudrunfunction.Env{
		cloudrunfunction.EnvKRevision:           "rev",
		cloudrunfunction.EnvRequiredHeaderKey:   testHeaderKey,
		cloudrunfunction.EnvRequiredHeaderValue: testHeaderValue,
		"CHRISTIANBROWN_DATABASE_DSN":           "mysql://user:pw@localhost/schema?unix_socket=" + t.TempDir() + "/missing.sock",
	}
	recorder := get(NewHandler(env, &logged), "/history/daily-1-month", true)

	if recorder.Code != http.StatusInternalServerError || !strings.Contains(logged.String(), "missing.sock") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func loadSpec(t *testing.T) *openapi3.T {
	t.Helper()

	document, err := openapi3.NewLoader().LoadFromFile("openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}

	if err := document.Validate(context.Background()); err != nil {
		t.Fatal(err)
	}

	return document
}

func assertMatchesSpec(t *testing.T, document *openapi3.T, path string, recorder *httptest.ResponseRecorder) {
	t.Helper()

	router, err := legacy.NewRouter(document)
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, path, nil)
	route, pathParams, err := router.FindRoute(request)
	if err != nil {
		t.Fatal(err)
	}

	err = openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{Request: request, PathParams: pathParams, Route: route},
		Status:                 recorder.Code,
		Header:                 recorder.Header(),
		Body:                   recorder.Result().Body,
		Options:                &openapi3filter.Options{IncludeResponseStatus: true},
	})
	if err != nil {
		t.Fatalf("%s (%d) does not match the spec: %v\n%s", path, recorder.Code, err, recorder.Body.String())
	}
}

func TestResponsesMatchTheSpec(t *testing.T) {
	document := loadSpec(t)
	handler := handlerFor(t, sampleReaders(sampleReader()), os.Stderr)

	assertMatchesSpec(t, document, "/history/daily-1-month", get(handler, "/history/daily-1-month", true))
	assertMatchesSpec(t, document, "/history/hourly-day", get(handler, "/history/hourly-day", true))
	assertMatchesSpec(t, document, "/history/daily-6-month", get(handlerFor(t, sampleReaders(stubReader{}), os.Stderr), "/history/daily-6-month", true))
	assertMatchesSpec(t, document, "/history/daily-1-month", get(handler, "/history/daily-1-month", false))
	assertMatchesSpec(t, document, "/history/daily-1-month", get(handlerFor(t, sampleReaders(stubReader{err: errors.New("down")}), os.Stderr), "/history/daily-1-month", true))

	assertMatchesSpec(t, document, "/", get(handler, "/", true))
	assertMatchesSpec(t, document, "/", get(handlerFor(t, Readers{Sensors: stubSensors{}, Weather: stubWeather{}, History: stubReader{}, Slices: stubSliceReader{}}, os.Stderr), "/", true))

	rangePath := "/history/range/1784563200/1784649600"
	assertMatchesSpec(t, document, rangePath, get(handler, rangePath, true))
	assertMatchesSpec(t, document, rangePath, get(handlerFor(t, Readers{Sensors: stubSensors{}, Weather: stubWeather{}, History: stubReader{}, Slices: stubSliceReader{}}, os.Stderr), rangePath, true))
	assertMatchesSpec(t, document, rangePath, get(handlerFor(t, Readers{Sensors: stubSensors{}, Weather: stubWeather{}, History: stubReader{}, Slices: stubSliceReader{err: errors.New("down")}}, os.Stderr), rangePath, true))
	assertMatchesSpec(t, document, "/history/range/1784563201/1784649600", get(handler, "/history/range/1784563201/1784649600", true))

	badRoute := get(handler, "/history/weekly", true)
	if badRoute.Code != http.StatusBadRequest || decode(t, badRoute)[cloudrunfunction.ResponseKeyError] != climatehistory.ErrorInvalidPath {
		t.Fatalf("got %d %s", badRoute.Code, badRoute.Body.String())
	}

	badPath := get(handler, "/weekly", true)
	if badPath.Code != http.StatusBadRequest || decode(t, badPath)[cloudrunfunction.ResponseKeyError] != routing.ErrorInvalidPath {
		t.Fatalf("got %d %s", badPath.Code, badPath.Body.String())
	}
}

func TestSpecRoutesMatchTheRegistry(t *testing.T) {
	enum := loadSpec(t).Paths.Find("/history/{route}").Get.Parameters.GetByInAndName("path", "route").Schema.Value.Enum

	if len(enum) != len(Routes()) {
		t.Fatalf("spec has %d routes, registry has %d", len(enum), len(Routes()))
	}

	for _, route := range enum {
		if _, found := Routes().Find(route.(string)); !found {
			t.Errorf("%s is in the spec but not the registry", route)
		}
	}
}

func TestSpecEnvelopesMatchTheLib(t *testing.T) {
	lib, err := openapi3.NewLoader().LoadFromData(cloudrunfunction.EnvelopesOpenAPI)
	if err != nil {
		t.Fatal(err)
	}

	spec := loadSpec(t)
	for _, name := range []string{"SuccessEnvelope", "ErrorEnvelope"} {
		want, _ := json.Marshal(lib.Components.Schemas[name])
		got, _ := json.Marshal(spec.Components.Schemas[name])
		if !bytes.Equal(got, want) {
			t.Errorf("%s in openapi.yaml differs from the lib's copy", name)
		}
	}
}
