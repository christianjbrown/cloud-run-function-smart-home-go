package historyrange

import (
	"testing"
	"time"
)

type clockAt time.Time

func (c clockAt) Now() time.Time {
	return time.Time(c)
}

func TestTrailingWindowEndsAtTheNextHour(t *testing.T) {
	now := time.Date(2026, 7, 20, 18, 19, 48, 0, time.FixedZone("BST", 3600))
	window := NewTrailingWindow(clockAt(now), 30*24*time.Hour).Window()

	to := time.Date(2026, 7, 20, 18, 0, 0, 0, time.UTC)
	if !window.To.Equal(to) || !window.From.Equal(to.Add(-30*24*time.Hour)) || window.To.Location() != time.UTC {
		t.Fatalf("got %+v", window)
	}
}
