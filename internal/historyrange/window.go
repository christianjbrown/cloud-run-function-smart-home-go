// Package historyrange answers /history/range/{from}/{to}: the climate history between two times,
// every reading when the window is short, or the lowest and highest per slice of time when it is
// long, so a response never grows past a fixed number of points.
package historyrange

import (
	"regexp"
	"strconv"
	"time"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

const (
	// ErrorInvalidRange is the 400 message for a range the function will not read.
	ErrorInvalidRange = "Invalid range. Expected /history/range/{from}/{to} in Unix seconds, each on the hour, from before to, and no longer than the longest range allowed."

	// HourSeconds is what from and to must be whole multiples of, so the same window always
	// has the same path and the CDN can cache it.
	HourSeconds = 3600

	fromGroup = 1
	toGroup   = 2
	intBase   = 10
	intBits   = 64
)

// PathPattern matches a range path, with or without anything in front of /history.
var PathPattern = regexp.MustCompile(`(?:^|/)history/range/([0-9]+)/([0-9]+)$`)

// Window is the [From, To) range a request asks for.
type Window struct {
	From time.Time
	To   time.Time
}

// Span is the window's length.
func (w Window) Span() time.Duration {
	return w.To.Sub(w.From)
}

// WindowParser turns a request path into a window.
type WindowParser interface {
	Parse(path string) (Window, error)
}

// PathWindowParser reads from and to out of the path and refuses anything it should not read.
type PathWindowParser struct {
	maxSpan time.Duration
}

// NewPathWindowParser returns a parser that allows windows up to maxSpan long.
func NewPathWindowParser(maxSpan time.Duration) *PathWindowParser {
	return &PathWindowParser{maxSpan: maxSpan}
}

// Parse returns the window, or a bad request error.
func (p *PathWindowParser) Parse(path string) (Window, error) {
	match := PathPattern.FindStringSubmatch(path)
	if match == nil {
		return Window{}, invalid()
	}

	from, fromErr := strconv.ParseInt(match[fromGroup], intBase, intBits)
	to, toErr := strconv.ParseInt(match[toGroup], intBase, intBits)
	if fromErr != nil || toErr != nil || from%HourSeconds != 0 || to%HourSeconds != 0 || to <= from {
		return Window{}, invalid()
	}

	window := Window{From: time.Unix(from, 0).UTC(), To: time.Unix(to, 0).UTC()}
	if window.Span() > p.maxSpan {
		return Window{}, invalid()
	}

	return window, nil
}

func invalid() error {
	return cloudrunfunction.NewBadRequestError(ErrorInvalidRange)
}
