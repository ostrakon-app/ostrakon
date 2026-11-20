package domain

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// docRow renders the runbook table row of a plan from its definition.
func docRow(plan PlanTier) string {
	l := GetPlanLimits(plan)
	num := func(n int) string {
		if l.IsUnlimited || n <= 0 {
			return "unlimited"
		}
		return fmt.Sprint(n)
	}
	events := "unlimited"
	if max := GetEventMaxForPlan(plan); max > 0 {
		events = fmt.Sprint(max)
	}
	return fmt.Sprintf("| `%s` | %s | %s | %s | %s | %s | %s | %s | %s |",
		plan, num(l.MaxTenants), num(l.MaxTriggers), num(l.ReadRPM), num(l.WriteRPM),
		num(l.StatsRPM), num(l.IngestRPM), l.FormatRetention(), events)
}

// TestPlanDocMatchesPlanLimits pins the plan table of the manual plan change
// runbook (docs/configuration.md) to GetPlanLimits and GetEventMaxForPlan.
func TestPlanDocMatchesPlanLimits(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "configuration.md"))
	require.NoError(t, err)

	doc := string(raw)
	start := strings.Index(doc, "<!-- plan-table:start -->")
	end := strings.Index(doc, "<!-- plan-table:end -->")
	require.True(t, start >= 0 && end > start, "plan table markers missing in docs/configuration.md")
	table := doc[start:end]

	plans := []PlanTier{PlanFree, PlanPremium, PlanEnterprise, PlanAdmin}
	for _, plan := range plans {
		require.True(t, plan.IsValid())
		require.Contains(t, table, docRow(plan), "docs/configuration.md row for %q is out of date", plan)
	}

	rows := 0
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, "| `") {
			rows++
		}
	}
	require.Equal(t, len(plans), rows, "docs/configuration.md lists a plan that is not tested, or misses one")
}
