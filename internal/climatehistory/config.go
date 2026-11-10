// Package climatehistory turns a route into per-bucket inside and outside climate history.
package climatehistory

import (
	"fmt"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

const (
	// EnvDatabaseDSN is the Doctrine-style DSN of the database holding the climate tables.
	EnvDatabaseDSN = "CHRISTIANBROWN_DATABASE_DSN"

	errorMissingEnvFormat = "%s not set or not a string"
)

// Config is everything the function is configured with.
type Config struct {
	DatabaseDSN string
	Function    cloudrunfunction.FunctionConfig
}

// ConfigTransformer reads the function's own variable, then hands the rest to the lib.
type ConfigTransformer struct {
	functionConfigTransformer cloudrunfunction.ConfigTransformer
}

// NewConfigTransformer returns a transformer that reads the shared settings with functionConfigTransformer.
func NewConfigTransformer(functionConfigTransformer cloudrunfunction.ConfigTransformer) *ConfigTransformer {
	return &ConfigTransformer{functionConfigTransformer: functionConfigTransformer}
}

// Transform builds the config, failing when the DSN or the lib's required settings are missing.
func (t *ConfigTransformer) Transform(env cloudrunfunction.Env) (Config, error) {
	dsn := env[EnvDatabaseDSN]
	if dsn == "" {
		return Config{}, fmt.Errorf(errorMissingEnvFormat, EnvDatabaseDSN)
	}

	functionConfig, err := t.functionConfigTransformer.Transform(env)
	if err != nil {
		return Config{}, err
	}

	return Config{DatabaseDSN: dsn, Function: functionConfig}, nil
}
