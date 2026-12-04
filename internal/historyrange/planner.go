package historyrange

import (
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
)

// SliceLengths are the slice lengths a long window is grouped into, shortest first: lengths a
// person reads easily, each dividing a day.
var SliceLengths = []time.Duration{
	5 * time.Minute,
	15 * time.Minute,
	30 * time.Minute,
	time.Hour,
	2 * time.Hour,
	3 * time.Hour,
	6 * time.Hour,
	12 * time.Hour,
	24 * time.Hour,
}

// SlicePlanner decides how a window is read.
type SlicePlanner interface {
	// Plan returns database.RawSlices for every reading, or a slice length in seconds.
	Plan(window Window) int
}

// CappedSlicePlanner reads every reading in a window up to rawMaxSpan long. A longer window is
// grouped into the shortest slice length that keeps it to maxSlices slices.
type CappedSlicePlanner struct {
	rawMaxSpan time.Duration
	maxSlices  int
}

// NewCappedSlicePlanner returns a planner with those limits.
func NewCappedSlicePlanner(rawMaxSpan time.Duration, maxSlices int) *CappedSlicePlanner {
	return &CappedSlicePlanner{rawMaxSpan: rawMaxSpan, maxSlices: maxSlices}
}

// Plan returns how to read the window.
func (p *CappedSlicePlanner) Plan(window Window) int {
	if window.Span() <= p.rawMaxSpan {
		return database.RawSlices
	}

	for _, length := range SliceLengths {
		if window.Span() <= length*time.Duration(p.maxSlices) {
			return int(length.Seconds())
		}
	}

	return int(SliceLengths[len(SliceLengths)-1].Seconds())
}
