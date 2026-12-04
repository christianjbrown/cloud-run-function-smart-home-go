package config

import (
	"testing"
	"time"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

func transform(env cloudrunfunction.Env) (Config, error) {
	return NewTransformer(cloudrunfunction.NewDefaultConfigTransformer()).Transform(env)
}

func TestTransformRequiresTheDSN(t *testing.T) {
	_, err := transform(cloudrunfunction.Env{cloudrunfunction.EnvKRevision: "rev"})
	if err == nil || err.Error() != "CHRISTIANBROWN_DATABASE_DSN not set or not a string" {
		t.Fatalf("got %v", err)
	}
}

func TestTransformPassesOnTheLibError(t *testing.T) {
	_, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn"})
	if err == nil || err.Error() != "K_REVISION not set or not a string" {
		t.Fatalf("got %v", err)
	}
}

func TestTransformUsesTheDefaults(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", cloudrunfunction.EnvDebug: "true"})
	if err != nil || config.DatabaseDSN != "dsn" || config.Function.KRevision != "rev" || !config.Function.Debug ||
		config.IndoorStaleAfter != DefaultIndoorStaleAfter || config.BundleHistoryRoute != DefaultBundleHistoryRoute {
		t.Fatalf("got %+v %v", config, err)
	}
}

func TestTransformReadsTheSettings(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{
		EnvDatabaseDSN:                "dsn",
		cloudrunfunction.EnvKRevision: "rev",
		EnvIndoorStaleAfterSeconds:    "3600",
		EnvBundleHistoryRoute:         "daily-1-month",
		EnvKService:                   "sample-service",
	})
	if err != nil || config.IndoorStaleAfter != time.Hour || config.BundleHistoryRoute != "daily-1-month" || config.ServiceName != "sample-service" {
		t.Fatalf("got %+v %v", config, err)
	}
}

func TestTransformRefusesBadSeconds(t *testing.T) {
	for _, value := range []string{"soon", "0", "-5"} {
		_, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", EnvIndoorStaleAfterSeconds: value})
		if err == nil || err.Error() != `INDOOR_STALE_AFTER_SECONDS is not a positive whole number of seconds: "`+value+`"` {
			t.Errorf("%s: got %v", value, err)
		}
	}
}
