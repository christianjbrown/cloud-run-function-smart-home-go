package rounding

import (
	"math"
	"testing"
)

func TestRoundMatchesPHP(t *testing.T) {
	// Expected values are PHP 8.5's round($value, 2). The second block is values one double below
	// the half-way point, which PHP rounds down although they print as .xx5 at low precision.
	cases := map[float64]float64{
		1.005: 1.01, 2.675: 2.68, -1.005: -1.01, 0.285: 0.29, 8.345: 8.35, -0.125: -0.13,
		19.995: 20, 44: 44, 23.456789: 23.46, 1e-9: 0, -0.0025: -0, 99.99499999999: 99.99,
		1.4249999999999998: 1.42, 28.904999999999998: 28.9, -48.434999999999995: -48.43, 17.794999999999998: 17.79,
	}

	for value, want := range cases {
		if got := (TwoDecimalRounder{}).Round(&value); *got != want {
			t.Errorf("%v: got %v, want %v", value, *got, want)
		}
	}
}

func TestRoundKeepsNilAndNonFinite(t *testing.T) {
	rounder := TwoDecimalRounder{}
	if rounder.Round(nil) != nil {
		t.Error("nil")
	}

	for _, value := range []float64{math.Inf(1), math.Inf(-1), math.NaN()} {
		if got := rounder.Round(&value); got != &value {
			t.Errorf("%v was replaced", value)
		}
	}
}
