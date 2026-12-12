// Package config reads the function's settings from the environment.
package config

import (
	"fmt"
	"strconv"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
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
	// EnvBundleHistorySeconds is how far back the window the page bundle carries reaches.
	EnvBundleHistorySeconds = "BUNDLE_HISTORY_SECONDS"
	// EnvRangeMaxSeconds is the longest window /history/range/{from}/{to} will read.
	EnvRangeMaxSeconds = "HISTORY_RANGE_MAX_SECONDS"
	// EnvRangeRawMaxSeconds is the longest window it answers with every reading.
	EnvRangeRawMaxSeconds = "HISTORY_RANGE_RAW_MAX_SECONDS"
	// EnvRangeMaxSlices is how many slices a longer window is grouped into at most.
	EnvRangeMaxSlices = "HISTORY_RANGE_MAX_SLICES"
	// EnvDatabaseMaxIdleSeconds is how long a database connection may sit unused before the pool closes it.
	EnvDatabaseMaxIdleSeconds = "DATABASE_MAX_IDLE_SECONDS"
	// EnvDatabaseMaxLifetimeSeconds is how long a database connection may live before the pool closes it.
	EnvDatabaseMaxLifetimeSeconds = "DATABASE_MAX_LIFETIME_SECONDS"
	// EnvDatabaseVerifyAfterSeconds is how long a database connection may go undrawn before the pool pings it ahead of reuse.
	EnvDatabaseVerifyAfterSeconds = "DATABASE_VERIFY_AFTER_SECONDS"

	// DefaultIndoorStaleAfter is a day, as the SmartThings function flagged it.
	DefaultIndoorStaleAfter = 24 * time.Hour
	// DefaultBundleHistory is 30 days: hourly slices, the chart's first view.
	DefaultBundleHistory = 30 * 24 * time.Hour
	// DefaultRangeMax is a year and a day, so a year ending on the hour always fits.
	DefaultRangeMax = 366 * 24 * time.Hour
	// DefaultRangeRawMax is a fortnight: about 3,000 readings across both sides.
	DefaultRangeRawMax = 14 * 24 * time.Hour
	// DefaultRangeMaxSlices keeps a grouped response to a thousand points or so per side.
	DefaultRangeMaxSlices = 1000
	// DefaultDatabaseMaxIdle retires an idle connection well before anything on the way to Cloud SQL
	// drops it, which otherwise surfaces as "invalid connection" on the next request.
	DefaultDatabaseMaxIdle = 5 * time.Minute
	// DefaultDatabaseMaxLifetime renews even a busy connection every half hour.
	DefaultDatabaseMaxLifetime = 30 * time.Minute
	// DefaultDatabaseVerifyAfter pings a connection ahead of the first query of a request that comes
	// after a pause, which is when the server may have dropped it, and leaves the queries that
	// follow within the same request alone.
	DefaultDatabaseVerifyAfter = 5 * time.Second

	errorMissingEnvFormat = "%s not set or not a string"
	errorBadSecondsFormat = "%s is not a positive whole number of seconds: %q"
	errorBadCountFormat   = "%s is not a positive whole number: %q"
)

// Config is everything the function is configured with.
type Config struct {
	DatabaseDSN      string
	DatabasePool     database.PoolSettings
	IndoorStaleAfter time.Duration
	BundleHistory    time.Duration
	Range            RangeConfig
	ServiceName      string
	Function         cloudrunfunction.FunctionConfig
}

// RangeConfig limits what /history/range/{from}/{to} reads.
type RangeConfig struct {
	MaxSpan    time.Duration
	RawMaxSpan time.Duration
	MaxSlices  int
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

	bundleHistory, err := secondsOrDefault(env, EnvBundleHistorySeconds, DefaultBundleHistory)
	if err != nil {
		return Config{}, err
	}

	rangeConfig, err := rangeConfigFrom(env)
	if err != nil {
		return Config{}, err
	}

	pool, err := poolSettingsFrom(env)
	if err != nil {
		return Config{}, err
	}

	functionConfig, err := t.functionConfigTransformer.Transform(env)
	if err != nil {
		return Config{}, err
	}

	return Config{DatabaseDSN: dsn, DatabasePool: pool, IndoorStaleAfter: staleAfter, BundleHistory: bundleHistory, Range: rangeConfig, ServiceName: env[EnvKService], Function: functionConfig}, nil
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

func rangeConfigFrom(env cloudrunfunction.Env) (RangeConfig, error) {
	maxSpan, err := secondsOrDefault(env, EnvRangeMaxSeconds, DefaultRangeMax)
	if err != nil {
		return RangeConfig{}, err
	}

	rawMaxSpan, err := secondsOrDefault(env, EnvRangeRawMaxSeconds, DefaultRangeRawMax)
	if err != nil {
		return RangeConfig{}, err
	}

	maxSlices, err := countOrDefault(env, EnvRangeMaxSlices, DefaultRangeMaxSlices)
	if err != nil {
		return RangeConfig{}, err
	}

	return RangeConfig{MaxSpan: maxSpan, RawMaxSpan: rawMaxSpan, MaxSlices: maxSlices}, nil
}

func poolSettingsFrom(env cloudrunfunction.Env) (database.PoolSettings, error) {
	maxIdle, err := secondsOrDefault(env, EnvDatabaseMaxIdleSeconds, DefaultDatabaseMaxIdle)
	if err != nil {
		return database.PoolSettings{}, err
	}

	maxLifetime, err := secondsOrDefault(env, EnvDatabaseMaxLifetimeSeconds, DefaultDatabaseMaxLifetime)
	if err != nil {
		return database.PoolSettings{}, err
	}

	verifyAfter, err := secondsOrDefault(env, EnvDatabaseVerifyAfterSeconds, DefaultDatabaseVerifyAfter)
	if err != nil {
		return database.PoolSettings{}, err
	}

	return database.PoolSettings{MaxIdleTime: maxIdle, MaxLifetime: maxLifetime, VerifyAfter: verifyAfter}, nil
}

func countOrDefault(env cloudrunfunction.Env, key string, fallback int) (int, error) {
	value := env[key]
	if value == "" {
		return fallback, nil
	}

	count, err := strconv.Atoi(value)
	if err != nil || count < 1 {
		return 0, fmt.Errorf(errorBadCountFormat, key, value)
	}

	return count, nil
}
