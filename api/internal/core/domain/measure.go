package domain

import (
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MeasureCount is the default measure of stats and breakdown: one per event.
const MeasureCount = "count"

const measureSumPrefix = "sum:"

// MaxMeasureKeyLength is the maximum length, in characters, of the key of a sum
// (the same bound as a facet field or a pane dimension).
const MaxMeasureKeyLength = 128

// ErrInvalidMeasure rejects a measure that is neither count nor sum:<key> with a
// valid metadata key.
var ErrInvalidMeasure = errors.New("invalid measure")

// ParseMeasure reads a measure: "" or "count" counts the events, "sum:<key>" sums
// the numeric metadata key. It returns the key to sum, empty for a count. A key is
// a non-empty name of valid UTF-8 without control characters, at most
// MaxMeasureKeyLength characters, the rules of a facet field.
func ParseMeasure(raw string) (string, error) {
	if raw == "" || raw == MeasureCount {
		return "", nil
	}
	key, ok := strings.CutPrefix(raw, measureSumPrefix)
	if !ok || key == "" || !utf8.ValidString(key) || utf8.RuneCountInString(key) > MaxMeasureKeyLength {
		return "", ErrInvalidMeasure
	}
	for _, r := range key {
		if unicode.IsControl(r) {
			return "", ErrInvalidMeasure
		}
	}
	return key, nil
}
