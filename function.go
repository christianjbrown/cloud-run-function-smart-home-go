// Package smarthome is the get-smart-home Cloud Run function: everything the smart home page shows,
// read from the database in one request, plus each view of the climate history chart.
package smarthome

import (
	"io"
	"net/http"
	"os"

	"github.com/GoogleCloudPlatform/functions-framework-go/functions"
	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/bundle"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/config"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/historyrange"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/indoor"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/rounding"
	"github.com/christianjbrown/cloud-run-function-smart-home-go/internal/routing"
)

const (
	// EntryPoint is the name the deploy's entry_point points at.
	EntryPoint = "Run"
)

func init() {
	functions.HTTP(EntryPoint, NewHandler(cloudrunfunction.NewEnv(os.Environ()), os.Stderr).ServeHTTP)
}

// Readers are the things the function reads from the database.
type Readers struct {
	Sensors database.SensorLister
	Weather database.CurrentWeatherReader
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

	db, err := database.OpenDoctrineDSN(database.DoctrineDSNConverter{}, settings.DatabaseDSN, settings.DatabasePool)
	if err != nil {
		logger.Log(err)

		return cloudrunfunction.NewStartupFailureHandler(responder, &settings.Function)
	}

	readers := Readers{
		Sensors: database.NewSQLSensorLister(db),
		Weather: database.NewSQLCurrentWeatherReader(db),
		Slices:  database.NewDefaultClimateSliceReader(db),
	}

	return NewSmartHomeHandler(settings, readers, cloudrunfunction.SystemClock{}, errorLog)
}

// NewSmartHomeHandler wires the function around its readers and a clock.
func NewSmartHomeHandler(settings config.Config, readers Readers, clock cloudrunfunction.Clock, errorLog io.Writer) http.Handler {
	rangeReader := historyrange.NewSliceReader(
		readers.Slices,
		historyrange.NewCappedSlicePlanner(settings.Range.RawMaxSpan, settings.Range.MaxSlices),
		rounding.TwoDecimalRounder{},
		database.TableSmartThingsClimate,
		database.TableMetOfficeWeather,
	)
	historyRange := historyrange.NewDataProvider(historyrange.NewPathWindowParser(settings.Range.MaxSpan), rangeReader)

	page := bundle.NewProvider(
		indoor.NewSensorReader(readers.Sensors, clock, settings.IndoorStaleAfter),
		readers.Weather,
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
		routing.NewPathRouter(page, historyRange, settings.ServiceName),
		settings.Function,
		cloudrunfunction.HeaderRequestAuthorizer{},
		responder,
		cloudrunfunction.NewWriterErrorLogger(errorLog),
	)
}
