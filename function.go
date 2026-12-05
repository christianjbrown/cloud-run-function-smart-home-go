// Package smarthome is the get-smart-home Cloud Run function: everything the smart home page shows,
// read from the database in one request, plus each view of the climate history chart.
package smarthome

import (
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/bundle"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/climatehistory"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/config"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/historyrange"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/indoor"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/routing"
)

const (
	// EntryPoint is the name the deploy's entry_point points at.
	EntryPoint = "Run"

	errorUnknownBundleRouteFormat = "%s %q is not a history route"
)

func init() {
	functions.HTTP(EntryPoint, NewHandler(cloudrunfunction.NewEnv(os.Environ()), os.Stderr).ServeHTTP)
}

// Routes is the curated whitelist of {resolution}-{lookback}. Hourly stops at a month, because
// longer hourly windows return too many buckets.
func Routes() climatehistory.MapRouteRegistry {
	return climatehistory.MapRouteRegistry{
		"hourly-day":     {Resolution: database.ResolutionHourly, Lookback: climatehistory.Lookback{Days: 1}},
		"hourly-1-month": {Resolution: database.ResolutionHourly, Lookback: climatehistory.Lookback{Months: 1}},
		"daily-1-month":  {Resolution: database.ResolutionDaily, Lookback: climatehistory.Lookback{Months: 1}},
		"daily-3-month":  {Resolution: database.ResolutionDaily, Lookback: climatehistory.Lookback{Months: 3}},
		"daily-6-month":  {Resolution: database.ResolutionDaily, Lookback: climatehistory.Lookback{Months: 6}},
		"daily-12-month": {Resolution: database.ResolutionDaily, Lookback: climatehistory.Lookback{Years: 1}},
	}
}

// Readers are the things the function reads from the database.
type Readers struct {
	Sensors database.SensorLister
	Weather database.CurrentWeatherReader
	History database.ClimateHistoryReader
	Slices  database.ClimateSliceReader
}

// NewHandler builds the function from the environment. When it cannot be built, every request
// gets the JSON error envelope and the reason goes to errorLog.
func NewHandler(env cloudrunfunction.Env, errorLog io.Writer) http.Handler {
	logger := cloudrunfunction.NewWriterErrorLogger(errorLog)
	responder := cloudrunfunction.NewDefaultResponder()

	settings, err := config.NewTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(env)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, nil)
	}

	db, err := database.OpenDoctrineDSN(database.DoctrineDSNConverter{}, settings.DatabaseDSN)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, &settings.Function)
	}

	readers := Readers{
		Sensors: database.NewSQLSensorLister(db),
		Weather: database.NewSQLCurrentWeatherReader(db),
		History: database.NewDefaultClimateHistoryReader(db),
		Slices:  database.NewDefaultClimateSliceReader(db),
	}

	handler, err := NewSmartHomeHandler(settings, readers, cloudrunfunction.SystemClock{}, errorLog)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, &settings.Function)
	}

	return handler
}

// NewSmartHomeHandler wires the function around its readers and a clock. It fails when the
// configured bundle history route is not one of the routes.
func NewSmartHomeHandler(settings config.Config, readers Readers, clock cloudrunfunction.Clock, errorLog io.Writer) (http.Handler, error) {
	routes := Routes()
	bundleQuery, found := routes.Find(settings.BundleHistoryRoute)
	if !found {
		return nil, fmt.Errorf(errorUnknownBundleRouteFormat, config.EnvBundleHistoryRoute, settings.BundleHistoryRoute)
	}

	history := climatehistory.NewDataProvider(
		readers.History,
		climatehistory.NewRoutePathParser(routes),
		climatehistory.NewKeyedOutputTransformer(climatehistory.DateHourKeyGenerator{}, climatehistory.TwoDecimalRounder{}),
		clock,
		database.TableSmartThingsClimate,
		database.TableMetOfficeWeather,
	)

	rangeReader := historyrange.NewSliceReader(
		readers.Slices,
		historyrange.NewCappedSlicePlanner(settings.Range.RawMaxSpan, settings.Range.MaxSlices),
		climatehistory.TwoDecimalRounder{},
		database.TableSmartThingsClimate,
		database.TableMetOfficeWeather,
	)
	historyRange := historyrange.NewDataProvider(historyrange.NewPathWindowParser(settings.Range.MaxSpan), rangeReader)

	page := bundle.NewProvider(
		indoor.NewSensorReader(readers.Sensors, clock, settings.IndoorStaleAfter),
		readers.Weather,
		history,
		settings.BundleHistoryRoute,
		bundleQuery,
		rangeReader,
		historyrange.NewTrailingWindow(clock, settings.BundleHistory),
	)

	// One clock for the window, the staleness and the envelope's timestamps.
	responder := cloudrunfunction.NewJSONResponder(
		cloudrunfunction.EnvelopeBodyBuilder{},
		cloudrunfunction.NewOriginCORSHeaderBuilder(cloudrunfunction.LocalAllowOriginResolver{}),
		cloudrunfunction.TTLCacheHeaderBuilder{},
		clock,
	)

	return cloudrunfunction.NewCloudRunFunction(
		routing.NewPathRouter(page, history, historyRange, settings.ServiceName),
		settings.Function,
		cloudrunfunction.HeaderRequestAuthorizer{},
		responder,
		cloudrunfunction.NewWriterErrorLogger(errorLog),
	), nil
}
