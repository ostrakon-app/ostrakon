//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

// BEC-272: GET /account/usage answered fetch_failed because the query compared
// the owner_type enum to ”. It must count the events of the account's own
// triggers inside the period, and nothing else.
func TestEventRepository_CountByAccountIDInPeriod(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	repo := postgres.NewEventRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "count-period")
	other := newIntegrationAccount(t, accountRepo, "count-period-other")
	mine := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "mine", domain.VisibilityPrivate)
	theirs := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, other.ID, other.ID, other.ID, "theirs", domain.VisibilityPrivate)

	insert := func(trigger string, at string) {
		_, err := db.Pool.Exec(ctx, `INSERT INTO events VALUES ($2::timestamptz, $1, '{}', now() + interval '30 days')`, trigger, at)
		require.NoError(t, err)
	}
	insert(mine.ID.String(), "2026-11-10T10:00:00Z")
	insert(mine.ID.String(), "2026-11-12T10:00:00Z")
	insert(mine.ID.String(), "2026-10-01T10:00:00Z") // before the period
	insert(theirs.ID.String(), "2026-11-11T10:00:00Z")

	from := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	got, err := repo.CountByAccountIDInPeriod(ctx, owner.ID, from, to)
	require.NoError(t, err)
	require.EqualValues(t, 2, got)

	none, err := repo.CountByAccountIDInPeriod(ctx, other.ID, to.AddDate(0, 1, 0), to.AddDate(0, 2, 0))
	require.NoError(t, err)
	require.EqualValues(t, 0, none)
}
