package historicalclimatedata

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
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

type stubReader struct {
	buckets map[string][]database.ClimateBucket
	err     error
}

func (r stubReader) Read(_ context.Context, table string, _ database.Resolution, _ time.Time, _ time.Time) ([]database.ClimateBucket, error) {
	return r.buckets[table], r.err
}

func floatPointer(value float64) *float64 {
	return &value
}

func intPointer(value int) *int {
	return &value
}

func testConfig() cloudrunfunction.FunctionConfig {
	ttl := 3600

	return cloudrunfunction.FunctionConfig{
		KRevision:           "get-historical-climate-data-go-00001-abc",
		RequiredHeaderKey:   testHeaderKey,
		RequiredHeaderValue: testHeaderValue,
		RequiredOrigin:      "https://example.com",
		SurrogateKey:        "get-historical-climate-data-go",
		UseCacheTTL:         &ttl,
	}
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
	recorder := get(NewClimateHandler(testConfig(), sampleReader(), fixedClock{}, os.Stderr), "/daily-1-month", true)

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
    "version": "get-historical-climate-data-go-00001-abc"
}
`
	// Both outside rows share a daily key, so the later one wins, as PHP's array_combine did.
	if recorder.Code != http.StatusOK || recorder.Body.String() != want {
		t.Fatalf("got %d %s", recorder.Code, recorder.Body.String())
	}

	header := recorder.Header()
	if header.Get(cloudrunfunction.HeaderSurrogateKey) != "get-historical-climate-data-go" || header.Get(cloudrunfunction.HeaderCacheControl) != "s-maxage=3600, max-age=3600" {
		t.Fatalf("headers %v", header)
	}
}

func TestEveryRouteAnswers(t *testing.T) {
	handler := NewClimateHandler(testConfig(), sampleReader(), fixedClock{}, os.Stderr)

	for route := range Routes() {
		if recorder := get(handler, "/"+route, true); recorder.Code != http.StatusOK {
			t.Errorf("%s: %d", route, recorder.Code)
		}
	}
}

func TestEmptyWindowLeavesOutData(t *testing.T) {
	body := decode(t, get(NewClimateHandler(testConfig(), stubReader{}, fixedClock{}, os.Stderr), "/daily-12-month", true))

	if _, hasData := body[cloudrunfunction.ResponseKeyData]; hasData || body[cloudrunfunction.ResponseKeySuccess] != true {
		t.Fatalf("got %v", body)
	}
}

func TestDatabaseErrorIsHidden(t *testing.T) {
	var logged bytes.Buffer
	recorder := get(NewClimateHandler(testConfig(), stubReader{err: errors.New("dial unix: no such file")}, fixedClock{}, &logged), "/daily-1-month", true)

	if recorder.Code != http.StatusInternalServerError || decode(t, recorder)[cloudrunfunction.ResponseKeyError] != cloudrunfunction.ErrorUnhandled || !strings.Contains(logged.String(), "no such file") {
		t.Fatalf("got %d %s %q", recorder.Code, recorder.Body.String(), logged.String())
	}
}

func TestNewHandlerWithoutTheDSN(t *testing.T) {
	var logged bytes.Buffer
	recorder := get(NewHandler(cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev"}, &logged), "/daily-1-month", true)

	body := decode(t, recorder)
	if _, hasVersion := body[cloudrunfunction.ResponseKeyVersion]; recorder.Code != http.StatusInternalServerError || hasVersion || !strings.Contains(logged.String(), "CHRISTIANBROWN_DATABASE_DSN") {
		t.Fatalf("got %d %v %q", recorder.Code, body, logged.String())
	}
}

func TestNewHandlerWithABadDSN(t *testing.T) {
	var logged bytes.Buffer
	env := cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev", "CHRISTIANBROWN_DATABASE_DSN": "pgsql://user@host/schema"}
	recorder := get(NewHandler(env, &logged), "/daily-1-month", true)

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
	recorder := get(NewHandler(env, &logged), "/daily-1-month", true)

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
	handler := NewClimateHandler(testConfig(), sampleReader(), fixedClock{}, os.Stderr)

	assertMatchesSpec(t, document, "/daily-1-month", get(handler, "/daily-1-month", true))
	assertMatchesSpec(t, document, "/hourly-day", get(handler, "/hourly-day", true))
	assertMatchesSpec(t, document, "/daily-6-month", get(NewClimateHandler(testConfig(), stubReader{}, fixedClock{}, os.Stderr), "/daily-6-month", true))
	assertMatchesSpec(t, document, "/daily-1-month", get(handler, "/daily-1-month", false))
	assertMatchesSpec(t, document, "/daily-1-month", get(NewClimateHandler(testConfig(), stubReader{err: errors.New("down")}, fixedClock{}, os.Stderr), "/daily-1-month", true))

	badRequest := get(handler, "/weekly", true)
	if badRequest.Code != http.StatusBadRequest || decode(t, badRequest)[cloudrunfunction.ResponseKeyError] != "Invalid path. Expected one of /hourly-day, /hourly-1-month, /daily-1-month, /daily-3-month, /daily-6-month, /daily-12-month." {
		t.Fatalf("got %d %s", badRequest.Code, badRequest.Body.String())
	}
}

func TestSpecRoutesMatchTheRegistry(t *testing.T) {
	enum := loadSpec(t).Paths.Find("/{route}").Get.Parameters.GetByInAndName("path", "route").Schema.Value.Enum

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
