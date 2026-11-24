package domain

import (
	"fmt"
	"time"
)

type PlanTier string

const (
	PlanFree       PlanTier = "free"
	PlanPremium    PlanTier = "premium"
	PlanEnterprise PlanTier = "enterprise"
	PlanAdmin      PlanTier = "admin"
)

func (p PlanTier) String() string {
	return string(p)
}

func (p PlanTier) IsValid() bool {
	switch p {
	case PlanFree, PlanPremium, PlanEnterprise, PlanAdmin:
		return true
	default:
		return false
	}
}

// PaidPlans are the plans a customer pays for. Free and the admin plan (the
// bootstrap admin of an instance) are not.
func PaidPlans() []PlanTier {
	return []PlanTier{PlanPremium, PlanEnterprise}
}

type PlanLimits struct {
	ReadRPM     int           // Requests per minute for read operations (GET)
	WriteRPM    int           // Requests per minute for write operations (POST/PUT/PATCH/DELETE)
	StatsRPM    int           // Requests per minute for stats endpoint (GET /triggers/:id/stats)
	IngestRPM   int           // Requests per minute for event ingestion (POST /triggers/:id/events)
	Retention   time.Duration // Data retention period
	MaxTriggers int           // Maximum number of triggers
	MaxTenants  int           // Maximum number of tenants an account can create
	IsUnlimited bool          // For admin plan
}

func GetPlanLimits(plan PlanTier) PlanLimits {
	switch plan {
	case PlanFree:
		return PlanLimits{
			ReadRPM:     120, // 120 read requests/minute
			WriteRPM:    60,  // 60 write requests/minute
			StatsRPM:    600, // 600 stats requests/minute (10 req/s for dashboard polling)
			IngestRPM:   300, // 300 event ingestion requests/minute (5 req/s)
			Retention:   7 * 24 * time.Hour,
			MaxTriggers: 5,
			MaxTenants:  1,
			IsUnlimited: false,
		}
	case PlanPremium:
		return PlanLimits{
			ReadRPM:     6000,  // 6000 read requests/minute
			WriteRPM:    3000,  // 3000 write requests/minute
			StatsRPM:    12000, // 12000 stats requests/minute (200 req/s for dashboard polling)
			IngestRPM:   10000, // 10000 event ingestion requests/minute (166 req/s)
			Retention:   365 * 24 * time.Hour,
			MaxTriggers: 100,
			MaxTenants:  10,
			IsUnlimited: false,
		}
	case PlanEnterprise:
		return PlanLimits{
			ReadRPM:     30000, // 30000 read requests/minute
			WriteRPM:    15000, // 15000 write requests/minute
			StatsRPM:    60000, // 60000 stats requests/minute
			IngestRPM:   50000, // 50000 event ingestion requests/minute
			Retention:   3 * 365 * 24 * time.Hour,
			MaxTriggers: 500,
			MaxTenants:  50,
			IsUnlimited: false,
		}
	case PlanAdmin:
		return PlanLimits{
			ReadRPM:     0, // Unlimited
			WriteRPM:    0, // Unlimited
			StatsRPM:    0, // Unlimited
			IngestRPM:   0, // Unlimited
			Retention:   10 * 365 * 24 * time.Hour,
			MaxTriggers: 0,  // Unlimited
			MaxTenants:  -1, // Unlimited (-1 means no limit)
			IsUnlimited: true,
		}
	default:
		return GetPlanLimits(PlanFree)
	}
}

// NoExpiry is the expires_at of an event stored while plans are disabled: far
// enough that the retention worker never purges it (the column is NOT NULL).
var NoExpiry = time.Date(9999, time.December, 31, 23, 59, 59, 0, time.UTC)

// UnlimitedLimits are the limits of an instance with plans disabled (community
// edition): nothing is capped and events are kept for good. Retention 0 means
// "kept for good", see FormatRetention.
func UnlimitedLimits() PlanLimits {
	return PlanLimits{MaxTenants: -1, IsUnlimited: true}
}

func CalculateExpiry(plan PlanTier) time.Time {
	limits := GetPlanLimits(plan)
	return time.Now().Add(limits.Retention)
}

// GetUnifiedRPM returns the maximum RPM value as a single representative value
func (p PlanLimits) GetUnifiedRPM() int {
	if p.IsUnlimited {
		return 0 // 0 indicates unlimited
	}
	maxRPM := p.ReadRPM
	if p.WriteRPM > maxRPM {
		maxRPM = p.WriteRPM
	}
	if p.StatsRPM > maxRPM {
		maxRPM = p.StatsRPM
	}
	if p.IngestRPM > maxRPM {
		maxRPM = p.IngestRPM
	}
	return maxRPM
}

// GetEventMaxForPlan returns the maximum events per month for a plan
func GetEventMaxForPlan(plan PlanTier) int64 {
	switch plan {
	case PlanFree:
		return 10000
	case PlanPremium:
		return 1000000
	case PlanEnterprise:
		return 10000000
	case PlanAdmin:
		return 0 // unlimited (0 means no limit)
	default:
		return 10000
	}
}

// FormatRetention returns retention as human-readable string (e.g., "7 days", "1 year")
func (p PlanLimits) FormatRetention() string {
	if p.Retention <= 0 {
		return "unlimited"
	}
	days := int(p.Retention.Hours() / 24)
	if days == 1 {
		return "1 day"
	}
	if days >= 365 && days%365 == 0 {
		years := days / 365
		if years == 1 {
			return "1 year"
		}
		return fmt.Sprintf("%d years", years)
	}
	return fmt.Sprintf("%d days", days)
}
