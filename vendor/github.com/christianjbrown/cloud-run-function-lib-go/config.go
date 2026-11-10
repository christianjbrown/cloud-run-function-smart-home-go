package cloudrunfunction

import (
	"fmt"
	"strings"
)

// Env is a set of environment variables, keyed by name.
type Env map[string]string

// NewEnv builds an Env from KEY=value pairs, the shape os.Environ returns.
func NewEnv(pairs []string) Env {
	env := make(Env, len(pairs))
	for _, pair := range pairs {
		key, value, _ := strings.Cut(pair, envPairSeparator)
		env[key] = value
	}

	return env
}

// FunctionConfig is the request-gating, CORS and caching configuration a function runs with.
type FunctionConfig struct {
	KRevision             string
	AllowLocalOrigins     bool
	AllowUnauthenticated  bool
	Debug                 bool
	RequiredHeaderKey     string
	RequiredHeaderValue   string
	RequiredOrigin        string
	SurrogateKey          string
	UseBrowserCacheTTL    *int
	UseCacheButRequestTTL *int
	UseCacheIfErrorTTL    *int
	UseCacheTTL           *int
}

// ConfigApplier copies one setting from the environment onto a config.
type ConfigApplier interface {
	Apply(config FunctionConfig, env Env) FunctionConfig
}

// ConfigTransformer turns an environment into a FunctionConfig.
type ConfigTransformer interface {
	Transform(env Env) (FunctionConfig, error)
}

// FunctionConfigTransformer requires K_REVISION, then runs each applier in turn.
type FunctionConfigTransformer struct {
	appliers []ConfigApplier
}

// NewFunctionConfigTransformer returns a transformer that runs the given appliers in order.
func NewFunctionConfigTransformer(appliers ...ConfigApplier) *FunctionConfigTransformer {
	return &FunctionConfigTransformer{appliers: appliers}
}

// Transform builds the config, failing when K_REVISION is missing.
func (t *FunctionConfigTransformer) Transform(env Env) (FunctionConfig, error) {
	revision := env[EnvKRevision]
	if revision == "" {
		return FunctionConfig{}, fmt.Errorf(errorMissingEnvFormat, EnvKRevision)
	}

	config := FunctionConfig{KRevision: revision}
	for _, applier := range t.appliers {
		config = applier.Apply(config, env)
	}

	return config, nil
}
