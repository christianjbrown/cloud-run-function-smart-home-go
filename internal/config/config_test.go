package config

import (
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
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
		config.IndoorStaleAfter != DefaultIndoorStaleAfter || config.BundleHistory != DefaultBundleHistory {
		t.Fatalf("got %+v %v", config, err)
	}
}

func TestTransformReadsTheSettings(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{
		EnvDatabaseDSN:                "dsn",
		cloudrunfunction.EnvKRevision: "rev",
		EnvIndoorStaleAfterSeconds:    "3600",
		EnvBundleHistorySeconds:       "86400",
		EnvKService:                   "sample-service",
	})
	if err != nil || config.IndoorStaleAfter != time.Hour || config.BundleHistory != 24*time.Hour || config.ServiceName != "sample-service" {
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

func TestTransformUsesTheRangeDefaults(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev"})
	want := RangeConfig{MaxSpan: DefaultRangeMax, RawMaxSpan: DefaultRangeRawMax, MaxSlices: DefaultRangeMaxSlices}
	if err != nil || config.Range != want {
		t.Fatalf("got %+v %v", config.Range, err)
	}
}

func TestTransformReadsTheRangeSettings(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{
		EnvDatabaseDSN:                "dsn",
		cloudrunfunction.EnvKRevision: "rev",
		EnvRangeMaxSeconds:            "86400",
		EnvRangeRawMaxSeconds:         "3600",
		EnvRangeMaxSlices:             "50",
	})
	want := RangeConfig{MaxSpan: 24 * time.Hour, RawMaxSpan: time.Hour, MaxSlices: 50}
	if err != nil || config.Range != want {
		t.Fatalf("got %+v %v", config.Range, err)
	}
}

func TestTransformRefusesBadRangeSettings(t *testing.T) {
	for key, message := range map[string]string{
		EnvBundleHistorySeconds: `BUNDLE_HISTORY_SECONDS is not a positive whole number of seconds: "0"`,
		EnvRangeMaxSeconds:      `HISTORY_RANGE_MAX_SECONDS is not a positive whole number of seconds: "0"`,
		EnvRangeRawMaxSeconds:   `HISTORY_RANGE_RAW_MAX_SECONDS is not a positive whole number of seconds: "0"`,
		EnvRangeMaxSlices:       `HISTORY_RANGE_MAX_SLICES is not a positive whole number: "0"`,
	} {
		_, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", key: "0"})
		if err == nil || err.Error() != message {
			t.Errorf("%s: got %v", key, err)
		}
	}

	_, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", EnvRangeMaxSlices: "many"})
	if err == nil || err.Error() != `HISTORY_RANGE_MAX_SLICES is not a positive whole number: "many"` {
		t.Fatalf("got %v", err)
	}
}

func TestTransformUsesThePoolDefaults(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev"})
	want := database.PoolSettings{MaxIdleTime: DefaultDatabaseMaxIdle, MaxLifetime: DefaultDatabaseMaxLifetime, VerifyAfter: DefaultDatabaseVerifyAfter}
	if err != nil || config.DatabasePool != want {
		t.Fatalf("got %+v %v", config.DatabasePool, err)
	}
}

func TestTransformReadsThePoolSettings(t *testing.T) {
	config, err := transform(cloudrunfunction.Env{
		EnvDatabaseDSN:                "dsn",
		cloudrunfunction.EnvKRevision: "rev",
		EnvDatabaseMaxIdleSeconds:     "60",
		EnvDatabaseMaxLifetimeSeconds: "600",
		EnvDatabaseVerifyAfterSeconds: "2",
	})
	want := database.PoolSettings{MaxIdleTime: time.Minute, MaxLifetime: 10 * time.Minute, VerifyAfter: 2 * time.Second}
	if err != nil || config.DatabasePool != want {
		t.Fatalf("got %+v %v", config.DatabasePool, err)
	}
}

func TestTransformRefusesBadPoolSettings(t *testing.T) {
	for _, key := range []string{EnvDatabaseMaxIdleSeconds, EnvDatabaseMaxLifetimeSeconds, EnvDatabaseVerifyAfterSeconds} {
		_, err := transform(cloudrunfunction.Env{EnvDatabaseDSN: "dsn", cloudrunfunction.EnvKRevision: "rev", key: "0"})
		if err == nil || err.Error() != key+` is not a positive whole number of seconds: "0"` {
			t.Errorf("%s: got %v", key, err)
		}
	}
}
