// Package historicalclimatedata is the get-historical-climate-data Cloud Run function: per-day or
// per-hour inside and outside temperature and humidity extremes over a lookback window.
package historicalclimatedata

import (
	"io"
	"net/http"
	"os"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
	database "github.com/christianjbrown/christianbrown-database-go"
	"github.com/christianjbrown/cloud-run-function-historical-climate-data-go/internal/climatehistory"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

// EntryPoint is the name the deploy's entry_point points at.
const EntryPoint = "Run"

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

// NewHandler builds the function from the environment. When it cannot be built, every request
// gets the JSON error envelope and the reason goes to errorLog.
func NewHandler(env cloudrunfunction.Env, errorLog io.Writer) http.Handler {
	logger := cloudrunfunction.NewWriterErrorLogger(errorLog)
	responder := cloudrunfunction.NewDefaultResponder()

	config, err := climatehistory.NewConfigTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(env)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, nil)
	}

	db, err := database.OpenDoctrineDSN(database.DoctrineDSNConverter{}, config.DatabaseDSN)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, &config.Function)
	}

	return NewClimateHandler(config.Function, database.NewDefaultClimateHistoryReader(db), cloudrunfunction.SystemClock{}, errorLog)
}

// NewClimateHandler wires the function around a reader and a clock.
func NewClimateHandler(config cloudrunfunction.FunctionConfig, reader database.ClimateHistoryReader, clock cloudrunfunction.Clock, errorLog io.Writer) http.Handler {
	provider := climatehistory.NewDataProvider(
		reader,
		climatehistory.NewRoutePathParser(Routes()),
		climatehistory.NewKeyedOutputTransformer(climatehistory.DateHourKeyGenerator{}, climatehistory.TwoDecimalRounder{}),
		clock,
		database.TableSmartThingsClimate,
		database.TableMetOfficeWeather,
	)

	// One clock for the window and the envelope's timestamps, as PHP's NativeClock was.
	responder := cloudrunfunction.NewJSONResponder(
		cloudrunfunction.EnvelopeBodyBuilder{},
		cloudrunfunction.NewOriginCORSHeaderBuilder(cloudrunfunction.LocalAllowOriginResolver{}),
		cloudrunfunction.TTLCacheHeaderBuilder{},
		clock,
	)

	return cloudrunfunction.NewCloudRunFunction(provider, config, cloudrunfunction.HeaderRequestAuthorizer{}, responder, cloudrunfunction.NewWriterErrorLogger(errorLog))
}
