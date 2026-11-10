package cloudrunfunction

import (
	_ "embed"
	"io"
)

// EnvelopesOpenAPI is the OpenAPI document holding the shared SuccessEnvelope and ErrorEnvelope
// schemas, so a function's spec can be checked against the envelope this package really writes.
//
//go:embed openapi/envelopes.yaml
var EnvelopesOpenAPI []byte

// NewDefaultConfigTransformer reads every variable the package understands.
func NewDefaultConfigTransformer() *FunctionConfigTransformer {
	return NewFunctionConfigTransformer(
		NewFlagApplier(EnvAllowLocalOrigins, func(config *FunctionConfig) { config.AllowLocalOrigins = true }),
		NewFlagApplier(EnvAllowUnauthenticated, func(config *FunctionConfig) { config.AllowUnauthenticated = true }),
		NewFlagApplier(EnvDebug, func(config *FunctionConfig) { config.Debug = true }),
		NewStringApplier(EnvRequiredHeaderKey, func(config *FunctionConfig, value string) { config.RequiredHeaderKey = value }),
		NewStringApplier(EnvRequiredHeaderValue, func(config *FunctionConfig, value string) { config.RequiredHeaderValue = value }),
		NewStringApplier(EnvRequiredOrigin, func(config *FunctionConfig, value string) { config.RequiredOrigin = value }),
		NewStringApplier(EnvSurrogateKey, func(config *FunctionConfig, value string) { config.SurrogateKey = value }),
		NewTTLApplier(EnvUseBrowserCacheTTL, true, func(config *FunctionConfig, ttl int) { config.UseBrowserCacheTTL = &ttl }),
		NewTTLApplier(EnvUseCacheTTL, false, func(config *FunctionConfig, ttl int) { config.UseCacheTTL = &ttl }),
		NewTTLApplier(EnvUseCacheButRequestTTL, false, func(config *FunctionConfig, ttl int) { config.UseCacheButRequestTTL = &ttl }),
		NewTTLApplier(EnvUseCacheIfErrorTTL, false, func(config *FunctionConfig, ttl int) { config.UseCacheIfErrorTTL = &ttl }),
	)
}

// NewDefaultResponder returns the responder with the standard header builders and the real clock.
func NewDefaultResponder() *JSONResponder {
	return NewJSONResponder(EnvelopeBodyBuilder{}, NewOriginCORSHeaderBuilder(LocalAllowOriginResolver{}), TTLCacheHeaderBuilder{}, SystemClock{})
}

// New returns a function with the standard authorizer and responder, logging to errorLog.
func New(provider DataProvider, config FunctionConfig, errorLog io.Writer) *CloudRunFunction {
	return NewCloudRunFunction(provider, config, HeaderRequestAuthorizer{}, NewDefaultResponder(), NewWriterErrorLogger(errorLog))
}
