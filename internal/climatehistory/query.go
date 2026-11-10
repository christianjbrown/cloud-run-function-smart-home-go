package climatehistory

import (
	"regexp"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

// ErrorInvalidPath is the 400 message for a path that is not a known route.
const ErrorInvalidPath = "Invalid path. Expected one of /hourly-day, /hourly-1-month, /daily-1-month, /daily-3-month, /daily-6-month, /daily-12-month."

// Lookback is how far before now a window starts, in calendar units.
type Lookback struct {
	Years  int
	Months int
	Days   int
}

// Before returns the start of a window ending at end. Month arithmetic overflows the way PHP's
// DateTime::sub does: 31 March less a month is 3 March.
func (l Lookback) Before(end time.Time) time.Time {
	return end.AddDate(-l.Years, -l.Months, -l.Days)
}

// Query is a resolution and how far back it reaches.
type Query struct {
	Resolution database.Resolution
	Lookback   Lookback
}

// RouteRegistry looks a route up.
type RouteRegistry interface {
	Find(route string) (Query, bool)
}

// MapRouteRegistry is a fixed set of routes. A new route is one more entry.
type MapRouteRegistry map[string]Query

// Find returns the query for route.
func (r MapRouteRegistry) Find(route string) (Query, bool) {
	query, found := r[route]

	return query, found
}

// QueryParser turns a request path into a query.
type QueryParser interface {
	Parse(path string) (Query, error)
}

// RoutePathParser reads the last path segment and looks it up, so /daily-1-month and
// /get-historical-climate-data/daily-1-month both work.
type RoutePathParser struct {
	routes RouteRegistry
}

var routeSegmentPattern = regexp.MustCompile(`(?:^|/)([a-z0-9-]+)$`)

const routeSegmentGroup = 1

// NewRoutePathParser returns a parser over routes.
func NewRoutePathParser(routes RouteRegistry) *RoutePathParser {
	return &RoutePathParser{routes: routes}
}

// Parse returns the route's query, or a bad request error.
func (p *RoutePathParser) Parse(path string) (Query, error) {
	match := routeSegmentPattern.FindStringSubmatch(path)
	if match == nil {
		return Query{}, cloudrunfunction.NewBadRequestError(ErrorInvalidPath)
	}

	query, found := p.routes.Find(match[routeSegmentGroup])
	if !found {
		return Query{}, cloudrunfunction.NewBadRequestError(ErrorInvalidPath)
	}

	return query, nil
}
