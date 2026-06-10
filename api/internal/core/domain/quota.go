package domain

import (
	"time"

	"github.com/google/uuid"
)

// PublicEventQuota manages rate limiting for public event creation on a trigger
type PublicEventQuota struct {
	TriggerID       uuid.UUID `json:"trigger_id"`
	HourlyLimit     int       `json:"hourly_limit"`      // 0 = unlimited
	DailyLimit      int       `json:"daily_limit"`       // 0 = unlimited
	CurrentHourly   int       `json:"current_hourly"`
	CurrentDaily    int       `json:"current_daily"`
	LastHourlyReset time.Time `json:"last_hourly_reset"`
	LastDailyReset  time.Time `json:"last_daily_reset"`
}

// NewPublicEventQuota creates a new quota with specified limits
func NewPublicEventQuota(triggerID uuid.UUID, hourlyLimit, dailyLimit int) *PublicEventQuota {
	now := time.Now()
	return &PublicEventQuota{
		TriggerID:       triggerID,
		HourlyLimit:     hourlyLimit,
		DailyLimit:      dailyLimit,
		CurrentHourly:   0,
		CurrentDaily:    0,
		LastHourlyReset: now,
		LastDailyReset:  now,
	}
}

// ResetIfNeeded resets counters if the time window has passed
func (q *PublicEventQuota) ResetIfNeeded() {
	now := time.Now()

	// Reset hourly counter if an hour has passed
	if now.Sub(q.LastHourlyReset) >= time.Hour {
		q.CurrentHourly = 0
		q.LastHourlyReset = now
	}

	// Reset daily counter if a day has passed
	if now.Sub(q.LastDailyReset) >= 24*time.Hour {
		q.CurrentDaily = 0
		q.LastDailyReset = now
	}
}

// CanAcceptEvent checks if another event can be accepted within quota limits
func (q *PublicEventQuota) CanAcceptEvent() bool {
	q.ResetIfNeeded()

	// Check hourly limit (0 = unlimited)
	if q.HourlyLimit > 0 && q.CurrentHourly >= q.HourlyLimit {
		return false
	}

	// Check daily limit (0 = unlimited)
	if q.DailyLimit > 0 && q.CurrentDaily >= q.DailyLimit {
		return false
	}

	return true
}

// Increment increases both counters after accepting an event
func (q *PublicEventQuota) Increment() {
	q.CurrentHourly++
	q.CurrentDaily++
}

// IsUnlimited returns true if no limits are set
func (q *PublicEventQuota) IsUnlimited() bool {
	return q.HourlyLimit == 0 && q.DailyLimit == 0
}
