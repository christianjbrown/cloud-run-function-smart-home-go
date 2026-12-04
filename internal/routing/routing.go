// Package routing sends each request to the provider for its path.
package routing

import (
	"net/http"
	"regexp"
	"strings"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

const (
	// ErrorInvalidPath is the 400 message for a path that is neither the bundle nor a history route.
	ErrorInvalidPath = "Invalid path. Expected / for everything the page shows, or /history/{route} for one view of the chart."

	pathSeparator = "/"
)

// historyPath ends in /history/ and a route, which the history provider then looks up.
var historyPath = regexp.MustCompile(`(?:^|/)history/[a-z0-9-]+$`)

// PathRouter answers the bare path with the bundle and /history/{route} with that view.
type PathRouter struct {
	bundle      cloudrunfunction.DataProvider
	history     cloudrunfunction.DataProvider
	serviceName string
}

// NewPathRouter returns a router over the two providers. A request through the Cloud Functions URL
// keeps serviceName at the start of its path, so the bare path is / or /{serviceName}.
func NewPathRouter(bundle cloudrunfunction.DataProvider, history cloudrunfunction.DataProvider, serviceName string) *PathRouter {
	return &PathRouter{bundle: bundle, history: history, serviceName: serviceName}
}

// GetData hands the request to the provider for its path, or refuses it.
func (r *PathRouter) GetData(request *http.Request) (any, error) {
	path := request.URL.Path
	if historyPath.MatchString(path) {
		return r.history.GetData(request)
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
