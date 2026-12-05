package historyrange

import (
	"time"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

// WindowSource decides a window without a request, for the page bundle.
type WindowSource interface {
	Window() Window
}

// TrailingWindow is the span up to the next hour from now, the same window the range route
// would be asked for, so the chart's first view and its later reads line up.
type TrailingWindow struct {
	clock cloudrunfunction.Clock
	span  time.Duration
}

// NewTrailingWindow returns a source of windows span long, ending at the next hour.
func NewTrailingWindow(clock cloudrunfunction.Clock, span time.Duration) *TrailingWindow {
	return &TrailingWindow{clock: clock, span: span}
}

// Window returns the window ending at the top of the hour after now.
func (w *TrailingWindow) Window() Window {
	hour := HourSeconds * time.Second
	to := w.clock.Now().UTC().Truncate(hour).Add(hour)

	return Window{From: to.Add(-w.span), To: to}
}
