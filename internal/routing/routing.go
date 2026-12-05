// Package routing sends each request to the provider for its path.
package routing

import (
	"net/http"
	"regexp"
	"strings"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

const (
	// ErrorInvalidPath is the 400 message for a path that is neither the bundle nor a range.
	ErrorInvalidPath = "Invalid path. Expected / for everything the page shows, or /history/range/{from}/{to} for any window of the chart."

	pathSeparator = "/"
)

// rangePath ends in /history/range/{from}/{to}, which the range provider then reads.
var rangePath = regexp.MustCompile(`(?:^|/)history/range/[0-9]+/[0-9]+$`)

// PathRouter answers the bare path with the bundle and /history/range/{from}/{to} with that window.
type PathRouter struct {
	bundle       cloudrunfunction.DataProvider
	historyRange cloudrunfunction.DataProvider
	serviceName  string
}

// NewPathRouter returns a router over the two providers. A request through the Cloud Functions URL
// keeps serviceName at the start of its path, so the bare path is / or /{serviceName}.
func NewPathRouter(bundle cloudrunfunction.DataProvider, historyRange cloudrunfunction.DataProvider, serviceName string) *PathRouter {
	return &PathRouter{bundle: bundle, historyRange: historyRange, serviceName: serviceName}
}

// GetData hands the request to the provider for its path, or refuses it.
func (r *PathRouter) GetData(request *http.Request) (any, error) {
	path := request.URL.Path
	if rangePath.MatchString(path) {
		return r.historyRange.GetData(request)
	}

	if r.isBarePath(path) {
		return r.bundle.GetData(request)
	}

	return nil, cloudrunfunction.NewBadRequestError(ErrorInvalidPath)
}

func (r *PathRouter) isBarePath(path string) bool {
	trimmed := strings.Trim(path, pathSeparator)

	return trimmed == "" || (r.serviceName != "" && trimmed == r.serviceName)
}
