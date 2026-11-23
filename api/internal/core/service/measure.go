package service

import "github.com/hokanosekai/becounted/api/internal/core/domain"

// MeasureCount is the default measure of stats and breakdown: one per event.
const MeasureCount = domain.MeasureCount

// ErrInvalidMeasure rejects a measure that is neither count nor sum:<key> with a
// valid metadata key.
var ErrInvalidMeasure = domain.ErrInvalidMeasure

// ParseMeasure reads the measure query parameter, see domain.ParseMeasure.
func ParseMeasure(raw string) (string, error) {
	return domain.ParseMeasure(raw)
}

// measureName is the measure echoed back in responses.
func measureName(sumKey string) string {
	if sumKey == "" {
		return MeasureCount
	}
	return "sum:" + sumKey
}
