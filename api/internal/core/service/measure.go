package service

import (
	"errors"
	"strings"
)

// MeasureCount is the default measure of stats and breakdown: one per event.
const MeasureCount = "count"

const measureSumPrefix = "sum:"

// ErrInvalidMeasure rejects a measure that is neither count nor sum:<key> with a
// valid metadata key.
var ErrInvalidMeasure = errors.New("invalid measure")

// ParseMeasure reads the measure query parameter: "" or "count" counts the events,
// "sum:<key>" sums the numeric metadata key. It returns the key to sum, empty for
// a count. The key follows the same rules as a facet field.
func ParseMeasure(raw string) (string, error) {
	if raw == "" || raw == MeasureCount {
		return "", nil
	}
	key, ok := strings.CutPrefix(raw, measureSumPrefix)
	if !ok || !validFacetField(key) {
		return "", ErrInvalidMeasure
	}
	return key, nil
}

// measureName is the measure echoed back in responses.
func measureName(sumKey string) string {
	if sumKey == "" {
		return MeasureCount
	}
	return measureSumPrefix + sumKey
}
