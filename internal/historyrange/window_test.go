package historyrange

import (
	"errors"
	"testing"
	"time"

	cloudrunfunction "github.com/christianjbrown/cloud-run-function-lib-go"
)

func TestParseReadsTheWindow(t *testing.T) {
	window, err := NewPathWindowParser(24 * time.Hour).Parse("/get-smart-home/history/range/1784563200/1784649600")
	if err != nil {
		t.Fatal(err)
	}

	if window.From.Unix() != 1784563200 || window.To.Unix() != 1784649600 || window.Span() != 24*time.Hour || window.From.Location() != time.UTC {
		t.Fatalf("got %+v", window)
	}
}

func TestParseRefusesWhatItShouldNotRead(t *testing.T) {
	parser := NewPathWindowParser(24 * time.Hour)
	for _, path := range []string{
		"/history/range/1784563200",
		"/history/range/1784563201/1784649600",
		"/history/range/1784563200/1784649601",
		"/history/range/1784649600/1784563200",
		"/history/range/1784563200/1784563200",
		"/history/range/1784563200/1784653200",
		"/history/range/99999999999999999999/1784649600",
		"/history/range/1784563200/99999999999999999999",
	} {
		_, err := parser.Parse(path)

		var badRequest *cloudrunfunction.BadRequestError
		if !errors.As(err, &badRequest) || err.Error() != ErrorInvalidRange {
			t.Errorf("%s: got %v", path, err)
		}
	}
}
