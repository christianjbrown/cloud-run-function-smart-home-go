// Package rounding rounds readings for responses.
package rounding

import "math"

const (
	// scale keeps two decimal places.
	scale = 100
	// half is the fraction at and above which a value rounds away from zero.
	half = 0.5
)

// ValueRounder rounds a reading for the response.
type ValueRounder interface {
	Round(value *float64) *float64
}

// TwoDecimalRounder rounds half away from zero to two decimals, exactly as PHP 8.5's round($v, 2):
// a value rounds up when it is at or above the double nearest the half-way point, so 1.005
// becomes 1.01 although 1.005 cannot be stored exactly.
type TwoDecimalRounder struct{}

// Round returns the rounded value, keeping nil and non-finite values as they are.
func (TwoDecimalRounder) Round(value *float64) *float64 {
	if value == nil || math.IsInf(*value, 0) || math.IsNaN(*value) {
		return value
	}

	magnitude := math.Abs(*value)
	integral := math.Trunc(magnitude * scale)
	if magnitude >= (integral+half)/scale {
		integral++
	}

	rounded := math.Copysign(integral/scale, *value)

	return &rounded
}
