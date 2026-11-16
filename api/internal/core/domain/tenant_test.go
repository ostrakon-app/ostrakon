package domain

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTenantCanCreateTrigger(t *testing.T) {
	tests := []struct {
		name         string
		plan         PlanTier
		currentCount int
		want         bool
	}{
		{
			name:         "admin plan is unlimited regardless of count",
			plan:         PlanAdmin,
			currentCount: 0,
			want:         true,
		},
		{
			name:         "admin plan is unlimited with many triggers",
			plan:         PlanAdmin,
			currentCount: 1000000,
			want:         true,
		},
		{
			name:         "free plan allows under the limit",
			plan:         PlanFree,
			currentCount: 4,
			want:         true,
		},
		{
			name:         "free plan blocks at the limit",
			plan:         PlanFree,
			currentCount: 5,
			want:         false,
		},
		{
			name:         "free plan blocks above the limit",
			plan:         PlanFree,
			currentCount: 6,
			want:         false,
		},
		{
			name:         "premium plan respects its limit",
			plan:         PlanPremium,
			currentCount: 100,
			want:         false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenant := &Tenant{Plan: tt.plan}
			require.Equal(t, tt.want, tenant.CanCreateTrigger(tt.currentCount))
		})
	}
}

func TestCanCreateTriggerNegativeMaxTriggers(t *testing.T) {
	// No shipped plan uses a negative MaxTriggers (admin uses 0 + IsUnlimited),
	// so exercise the sentinel branch directly through the pure helper.
	require.True(t, canCreateTrigger(PlanLimits{MaxTriggers: -1}, 0))
	require.True(t, canCreateTrigger(PlanLimits{MaxTriggers: -1}, 1000))
}
