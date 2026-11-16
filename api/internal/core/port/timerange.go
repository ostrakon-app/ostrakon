package port

import (
	"fmt"
	"time"
)

// ParseTimeRange converts relative or absolute time strings to time.Time
func ParseTimeRange(from, to string) (time.Time, time.Time, error) {
	now := time.Now()

	fromTime, err := parseTimeString(from, now)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid 'from': %v", ErrInvalidTimeRange, err)
	}

	toTime, err := parseTimeString(to, now)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("%w: invalid 'to': %v", ErrInvalidTimeRange, err)
	}

	return fromTime, toTime, nil
}

// parseTimeString parses absolute (RFC3339) or relative (now-1h) time strings
func parseTimeString(s string, now time.Time) (time.Time, error) {
	if s == "" || s == "now" {
		return now, nil
	}

	// Try relative format: now-1h, now-7d, now-30m
	if len(s) > 4 && s[:4] == "now-" {
		duration, err := time.ParseDuration(s[4:])
		if err != nil {
			// Try day format: 7d -> 168h
			if s[len(s)-1] == 'd' {
				days := s[4 : len(s)-1]
				duration, err = time.ParseDuration(days + "h")
				if err == nil {
					// Convert to days
					var d int
					fmt.Sscanf(days, "%d", &d)
					return now.Add(-time.Duration(d) * 24 * time.Hour), nil
				}
			}
			return time.Time{}, fmt.Errorf("invalid relative time: %s", s)
		}
		return now.Add(-duration), nil
	}

	// Try absolute format
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time format: %s", s)
	}
	return t, nil
}
