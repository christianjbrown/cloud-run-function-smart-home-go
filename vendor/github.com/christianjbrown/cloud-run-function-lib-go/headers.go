package cloudrunfunction

import (
	"crypto/subtle"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// HeaderLine returns every value of a request header joined by ", ", as PSR-7's getHeaderLine did.
func HeaderLine(header http.Header, key string) string {
	return strings.Join(header.Values(key), headerValueSeparator)
}

// RequestAuthorizer decides whether a request may be served.
type RequestAuthorizer interface {
	IsAuthorized(request *http.Request, config FunctionConfig) bool
}

// HeaderRequestAuthorizer requires the configured header to carry the configured value.
type HeaderRequestAuthorizer struct{}

// IsAuthorized compares the header in constant time. With no header configured at all, only
// ALLOW_UNAUTHENTICATED lets a request through; half a configuration refuses everything.
func (HeaderRequestAuthorizer) IsAuthorized(request *http.Request, config FunctionConfig) bool {
	if config.RequiredHeaderKey == "" {
		if config.RequiredHeaderValue == "" {
			return config.AllowUnauthenticated
		}

		return false
	}

	if config.RequiredHeaderValue == "" {
		return false
	}

	sent := HeaderLine(request.Header, config.RequiredHeaderKey)

	return subtle.ConstantTimeCompare([]byte(config.RequiredHeaderValue), []byte(sent)) == 1
}

// AllowOriginResolver picks the Access-Control-Allow-Origin value for a request.
type AllowOriginResolver interface {
	Resolve(requiredOrigin string, requestOrigin string, debug bool, allowLocalOrigins bool) string
}

// LocalAllowOriginResolver echoes a local request origin back when debug or local origins are
// allowed, so a page served from localhost can call the function; otherwise the configured origin.
type LocalAllowOriginResolver struct{}

// Resolve returns the origin to allow.
func (LocalAllowOriginResolver) Resolve(requiredOrigin string, requestOrigin string, debug bool, allowLocalOrigins bool) string {
	if !debug && !allowLocalOrigins {
		return requiredOrigin
	}

	if !isLocalOrigin(requestOrigin) {
		return requiredOrigin
	}

	return requestOrigin
}

func isLocalOrigin(origin string) bool {
	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	return slices.Contains(localHosts(), parsed.Hostname())
}

// CORSHeaderBuilder adds the CORS headers to a response.
type CORSHeaderBuilder interface {
	Build(header http.Header, config *FunctionConfig, requestOrigin string)
}

// OriginCORSHeaderBuilder sets Allow-Origin and Vary when a required origin is configured.
type OriginCORSHeaderBuilder struct {
	resolver AllowOriginResolver
}

// NewOriginCORSHeaderBuilder returns a builder that resolves the allowed origin with resolver.
func NewOriginCORSHeaderBuilder(resolver AllowOriginResolver) *OriginCORSHeaderBuilder {
	return &OriginCORSHeaderBuilder{resolver: resolver}
}

// Build sets the CORS headers.
func (b *OriginCORSHeaderBuilder) Build(header http.Header, config *FunctionConfig, requestOrigin string) {
	if config == nil || config.RequiredOrigin == "" {
		return
	}

	header.Set(HeaderAllowOrigin, b.resolver.Resolve(config.RequiredOrigin, requestOrigin, config.Debug, config.AllowLocalOrigins))

	vary := []string{VaryAcceptEncoding, VaryOrigin}
	if config.RequiredHeaderKey != "" {
		vary = append(vary, config.RequiredHeaderKey)
	}

	header.Set(HeaderVary, strings.Join(vary, varySeparator))
}

// CacheHeaderBuilder adds the caching headers to a response.
type CacheHeaderBuilder interface {
	Build(header http.Header, config *FunctionConfig, success bool)
}

// TTLCacheHeaderBuilder turns the configured TTLs into Cache-Control, Surrogate-Control and
// Surrogate-Key. Errors are never cached. When a browser TTL is set, the stale directives go to
// the CDN only, so the browser's copy expires on its own schedule.
type TTLCacheHeaderBuilder struct{}

// Build sets the caching headers for a successful response.
func (TTLCacheHeaderBuilder) Build(header http.Header, config *FunctionConfig, success bool) {
	if !success || config == nil {
		return
	}

	splitBrowserTTL := config.UseBrowserCacheTTL != nil

	var cacheControl, surrogateControl []string
	if isEnabled(config.UseCacheTTL) {
		ttl := *config.UseCacheTTL
		browserTTL := ttl
		if splitBrowserTTL {
			browserTTL = *config.UseBrowserCacheTTL
		}

		surrogateControl = append(surrogateControl, fmt.Sprintf(directiveMaxAgeFormat, ttl))
		cacheControl = append(cacheControl, fmt.Sprintf(directiveSMaxAgeFormat, ttl), fmt.Sprintf(directiveMaxAgeFormat, browserTTL))
		if splitBrowserTTL && browserTTL == noBrowserCacheTTL {
			cacheControl = append(cacheControl, directiveMustRevalidate)
		}
	}

	cacheControl, surrogateControl = appendStaleDirective(cacheControl, surrogateControl, config.UseCacheButRequestTTL, directiveStaleWhileRevalidateFormat, splitBrowserTTL)
	cacheControl, surrogateControl = appendStaleDirective(cacheControl, surrogateControl, config.UseCacheIfErrorTTL, directiveStaleIfErrorFormat, splitBrowserTTL)

	if len(cacheControl) > 0 {
		header.Set(HeaderCacheControl, strings.Join(cacheControl, directiveSeparator))
	}

	if len(surrogateControl) > 0 {
		header.Set(HeaderSurrogateControl, strings.Join(surrogateControl, directiveSeparator))
	}

	if config.SurrogateKey != "" {
		header.Set(HeaderSurrogateKey, config.SurrogateKey)
	}
}

func appendStaleDirective(cacheControl []string, surrogateControl []string, ttl *int, format string, surrogateOnly bool) ([]string, []string) {
	if !isEnabled(ttl) {
		return cacheControl, surrogateControl
	}

	directive := fmt.Sprintf(format, *ttl)
	if !surrogateOnly {
		cacheControl = append(cacheControl, directive)
	}

	return cacheControl, append(surrogateControl, directive)
}

func isEnabled(ttl *int) bool {
	return ttl != nil && *ttl != disabledTTL
}
