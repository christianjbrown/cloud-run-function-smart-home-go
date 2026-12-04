// Package config reads the function's settings from the environment.
package config

import (
	"fmt"
	"strconv"
	"time"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

const (
	// EnvDatabaseDSN is the Doctrine-style DSN of the database holding the climate tables.
	EnvDatabaseDSN = "CHRISTIANBROWN_DATABASE_DSN"
	// EnvIndoorStaleAfterSeconds is how old an indoor reading can be before it is flagged stale.
	EnvIndoorStaleAfterSeconds = "INDOOR_STALE_AFTER_SECONDS"
	// EnvKService is the service name Cloud Run sets, which a request through the Cloud Functions
	// URL keeps at the start of its path.
	EnvKService = "K_SERVICE"
	// EnvBundleHistoryRoute is the history route the page bundle carries, so the chart's first
	// view needs no request of its own.
	EnvBundleHistoryRoute = "BUNDLE_HISTORY_ROUTE"

	// DefaultIndoorStaleAfter is a day, as the SmartThings function flagged it.
	DefaultIndoorStaleAfter = 24 * time.Hour
	// DefaultBundleHistoryRoute is the chart's default view on the page.
	DefaultBundleHistoryRoute = "hourly-1-month"

	errorMissingEnvFormat = "%s not set or not a string"
	errorBadSecondsFormat = "%s is not a positive whole number of seconds: %q"
)

// Config is everything the function is configured with.
type Config struct {
	DatabaseDSN        string
	IndoorStaleAfter   time.Duration
	BundleHistoryRoute string
	ServiceName        string
	Function           cloudrunfunction.FunctionConfig
}

// Transformer reads the function's own variables, then hands the rest to the lib.
type Transformer struct {
	functionConfigTransformer cloudrunfunction.ConfigTransformer
}

// NewTransformer returns a transformer that reads the shared settings with functionConfigTransformer.
func NewTransformer(functionConfigTransformer cloudrunfunction.ConfigTransformer) *Transformer {
	return &Transformer{functionConfigTransformer: functionConfigTransformer}
}

// Transform builds the config, failing when the DSN or the lib's required settings are missing,
// or a setting given is not valid. Settings left out take their defaults.
func (t *Transformer) Transform(env cloudrunfunction.Env) (Config, error) {
	dsn := env[EnvDatabaseDSN]
	if dsn == "" {
		return Config{}, fmt.Errorf(errorMissingEnvFormat, EnvDatabaseDSN)
	}

	staleAfter, err := secondsOrDefault(env, EnvIndoorStaleAfterSeconds, DefaultIndoorStaleAfter)
	if err != nil {
		return Config{}, err
	}

	route := env[EnvBundleHistoryRoute]
	if route == "" {
		route = DefaultBundleHistoryRoute
	}

	functionConfig, err := t.functionConfigTransformer.Transform(env)
	if err != nil {
		return Config{}, err
	}

	return Config{DatabaseDSN: dsn, IndoorStaleAfter: staleAfter, BundleHistoryRoute: route, ServiceName: env[EnvKService], Function: functionConfig}, nil
}

func secondsOrDefault(env cloudrunfunction.Env, key string, fallback time.Duration) (time.Duration, error) {
	value := env[key]
	if value == "" {
		return fallback, nil
	}

	seconds, err := strconv.Atoi(value)
	if err != nil || seconds < 1 {
		return 0, fmt.Errorf(errorBadSecondsFormat, key, value)
	}

	return time.Duration(seconds) * time.Second, nil
}
