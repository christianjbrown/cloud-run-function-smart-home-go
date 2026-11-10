package cloudrunfunction

// Environment variables a function reads its configuration from.
const (
	EnvAllowLocalOrigins     = "ALLOW_LOCAL_ORIGINS"
	EnvAllowUnauthenticated  = "ALLOW_UNAUTHENTICATED"
	EnvDebug                 = "DEBUG"
	EnvKRevision             = "K_REVISION"
	EnvRequiredHeaderKey     = "REQUIRED_HEADER_KEY"
	EnvRequiredHeaderValue   = "REQUIRED_HEADER_VALUE"
	EnvRequiredOrigin        = "REQUIRED_ORIGIN"
	EnvSurrogateKey          = "SURROGATE_KEY"
	EnvUseBrowserCacheTTL    = "USE_BROWSER_CACHE_TTL"
	EnvUseCacheButRequestTTL = "USE_CACHE_BUT_REQUEST_TTL"
	EnvUseCacheIfErrorTTL    = "USE_CACHE_IF_ERROR_TTL"
	EnvUseCacheTTL           = "USE_CACHE_TTL"

	// EnvTrue is the only value that switches a flag variable on.
	EnvTrue = "true"
)

// HTTP header names and values the responses carry.
const (
	HeaderAllowMethods     = "Access-Control-Allow-Methods"
	HeaderAllowOrigin      = "Access-Control-Allow-Origin"
	HeaderCacheControl     = "Cache-Control"
	HeaderContentType      = "Content-Type"
	HeaderOrigin           = "Origin"
	HeaderSurrogateControl = "Surrogate-Control"
	HeaderSurrogateKey     = "Surrogate-Key"
	HeaderVary             = "Vary"

	AllowMethodsValue  = "GET, OPTIONS"
	ContentTypeJSON    = "application/json; charset=utf-8"
	VaryAcceptEncoding = "Accept-Encoding"
	VaryOrigin         = "Origin"
)

// Error messages a function returns in the envelope's error field.
const (
	ErrorJSONEncoding  = "Problem encoding JSON in response"
	ErrorNotAuthorized = "Not authorized"
	ErrorUnhandled     = "An unhandled error occurred"
)

// Keys of the JSON response envelope.
const (
	ResponseKeyData             = "data"
	ResponseKeyError            = "error"
	ResponseKeySuccess          = "success"
	ResponseKeyTimestampISO8601 = "timestamp_iso8601"
	ResponseKeyTimestampUnix    = "timestamp_unix"
	ResponseKeyVersion          = "version"
)

const (
	errorMissingEnvFormat = "%s not set or not a string"
	panicFormat           = "panic: %v"

	directiveMaxAgeFormat               = "max-age=%d"
	directiveMustRevalidate             = "must-revalidate"
	directiveSMaxAgeFormat              = "s-maxage=%d"
	directiveStaleIfErrorFormat         = "stale-if-error=%d"
	directiveStaleWhileRevalidateFormat = "stale-while-revalidate=%d"

	directiveSeparator   = ", "
	headerValueSeparator = ", "
	varySeparator        = ","
	envPairSeparator     = "="

	// timestampISO8601Layout matches PHP's gmdate('c'), so a UTC time prints "+00:00", not "Z".
	timestampISO8601Layout = "2006-01-02T15:04:05-07:00"
	jsonIndent             = "    "
	jsonPrefix             = ""

	// disabledTTL is the TTL that turns a cache directive off.
	disabledTTL = 0
	// noBrowserCacheTTL is the browser TTL that makes the browser revalidate every time.
	noBrowserCacheTTL = 0
	// envZero is treated as unset by the TTL variables that ignore zero, as PHP's empty() did.
	envZero = "0"
)

// localHosts are the origin hosts treated as a developer's own machine.
func localHosts() []string {
	return []string{"localhost", "127.0.0.1", "0.0.0.0", "::1"}
}
