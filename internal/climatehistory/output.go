package climatehistory

import (
	"fmt"
	"math"
	"slices"

	database "github.com/christianjbrown/christianbrown-database-go"
)

const (
	hourlyBucketKeyFormat = "%sT%02d"

	// roundingScale keeps two decimal places.
	roundingScale = 100
	// roundingHalf is the fraction at and above which a value rounds away from zero.
	roundingHalf = 0.5
)

// Bucket is one row of the response: the inside and outside extremes in one time bucket.
type Bucket struct {
	Date               string   `json:"date"`
	Hour               *int     `json:"hour,omitempty"`
	InsideMaxTemp      *float64 `json:"insideMaxTemp"`
	InsideMinTemp      *float64 `json:"insideMinTemp"`
	InsideMinHumidity  *float64 `json:"insideMinHumidity"`
	InsideMaxHumidity  *float64 `json:"insideMaxHumidity"`
	OutsideMaxTemp     *float64 `json:"outsideMaxTemp"`
	OutsideMinTemp     *float64 `json:"outsideMinTemp"`
	OutsideMinHumidity *float64 `json:"outsideMinHumidity"`
	OutsideMaxHumidity *float64 `json:"outsideMaxHumidity"`
}

// BucketKeyGenerator gives each bucket a key that sorts chronologically.
type BucketKeyGenerator interface {
	Generate(bucket database.ClimateBucket, resolution database.Resolution) string
}

// DateHourKeyGenerator keys a bucket by its date, plus its hour at hourly resolution.
type DateHourKeyGenerator struct{}

// Generate returns 2026-07-19 or 2026-07-19T07.
func (DateHourKeyGenerator) Generate(bucket database.ClimateBucket, resolution database.Resolution) string {
	if resolution != database.ResolutionHourly {
		return bucket.Date
	}

	return fmt.Sprintf(hourlyBucketKeyFormat, bucket.Date, hourOf(bucket))
}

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
	integral := math.Trunc(magnitude * roundingScale)
	if magnitude >= (integral+roundingHalf)/roundingScale {
		integral++
	}

	rounded := math.Copysign(integral/roundingScale, *value)

	return &rounded
}

// OutputTransformer merges the inside and outside buckets into response rows.
type OutputTransformer interface {
	Transform(inside []database.ClimateBucket, outside []database.ClimateBucket, resolution database.Resolution) []Bucket
}

// KeyedOutputTransformer joins the two sides on their bucket key, earliest first. A bucket only
// one side reported keeps nulls for the other.
type KeyedOutputTransformer struct {
	keyGenerator BucketKeyGenerator
	rounder      ValueRounder
}

// NewKeyedOutputTransformer returns a transformer that keys with keyGenerator and rounds with rounder.
func NewKeyedOutputTransformer(keyGenerator BucketKeyGenerator, rounder ValueRounder) *KeyedOutputTransformer {
	return &KeyedOutputTransformer{keyGenerator: keyGenerator, rounder: rounder}
}

type bucketPair struct {
	inside  *database.ClimateBucket
	outside *database.ClimateBucket
}

// Transform returns one row per key, sorted by key.
func (t *KeyedOutputTransformer) Transform(inside []database.ClimateBucket, outside []database.ClimateBucket, resolution database.Resolution) []Bucket {
	pairs := map[string]*bucketPair{}
	pairFor := func(key string) *bucketPair {
		if pairs[key] == nil {
			pairs[key] = &bucketPair{}
		}

		return pairs[key]
	}

	for index := range inside {
		pairFor(t.keyGenerator.Generate(inside[index], resolution)).inside = &inside[index]
	}

	for index := range outside {
		pairFor(t.keyGenerator.Generate(outside[index], resolution)).outside = &outside[index]
	}

	keys := make([]string, 0, len(pairs))
	for key := range pairs {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	rows := make([]Bucket, 0, len(keys))
	for _, key := range keys {
		rows = append(rows, t.row(pairs[key], resolution))
	}

	return rows
}

func (t *KeyedOutputTransformer) row(pair *bucketPair, resolution database.Resolution) Bucket {
	present := pair.inside
	if present == nil {
		present = pair.outside
	}

	row := Bucket{Date: present.Date}
	if resolution == database.ResolutionHourly {
		hour := hourOf(*present)
		row.Hour = &hour
	}

	if pair.inside != nil {
		row.InsideMaxTemp = t.rounder.Round(pair.inside.MaxTemperature)
		row.InsideMinTemp = t.rounder.Round(pair.inside.MinTemperature)
		row.InsideMinHumidity = t.rounder.Round(pair.inside.MinHumidity)
		row.InsideMaxHumidity = t.rounder.Round(pair.inside.MaxHumidity)
	}

	if pair.outside != nil {
		row.OutsideMaxTemp = t.rounder.Round(pair.outside.MaxTemperature)
		row.OutsideMinTemp = t.rounder.Round(pair.outside.MinTemperature)
		row.OutsideMinHumidity = t.rounder.Round(pair.outside.MinHumidity)
		row.OutsideMaxHumidity = t.rounder.Round(pair.outside.MaxHumidity)
	}

	return row
}

// hourOf reads a bucket's hour, treating a missing one as midnight as PHP's (int) cast did.
func hourOf(bucket database.ClimateBucket) int {
	if bucket.Hour == nil {
		return 0
	}

	return *bucket.Hour
}
