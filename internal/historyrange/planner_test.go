package historyrange

import (
	"testing"
	"time"

	database "github.com/christianjbrown/christianbrown-database-go"
)

func windowOf(span time.Duration) Window {
	from := time.Unix(1784563200, 0).UTC()

	return Window{From: from, To: from.Add(span)}
}

func TestPlan(t *testing.T) {
	planner := NewCappedSlicePlanner(14*24*time.Hour, 1000)
	for span, want := range map[time.Duration]int{
		time.Hour:            database.RawSlices,
		14 * 24 * time.Hour:  database.RawSlices,
		15 * 24 * time.Hour:  1800,
		30 * 24 * time.Hour:  3600,
		366 * 24 * time.Hour: 43200,
	} {
		if got := planner.Plan(windowOf(span)); got != want {
			t.Errorf("%s: got %d, want %d", span, got, want)
		}
	}
}

func TestPlanFallsBackToTheLongestSlice(t *testing.T) {
	if got := NewCappedSlicePlanner(time.Hour, 1).Plan(windowOf(48 * time.Hour)); got != 86400 {
		t.Fatalf("got %d", got)
	}
}
