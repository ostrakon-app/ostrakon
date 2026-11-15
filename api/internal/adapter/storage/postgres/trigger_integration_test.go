//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/storage/postgres"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/testing/testhelpers"
)

func TestTriggerRepository_CreateAndGetByID(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)

	now := time.Now().UTC().Truncate(time.Microsecond)
	blindIndex := "integration-blind-index"
	account := &domain.Account{
		ID:                   uuid.New(),
		PassphraseHash:       "integration-passphrase-hash",
		PassphraseBlindIndex: &blindIndex,
		Plan:                 domain.PlanFree,
		CreatedAt:            now,
	}
	require.NoError(t, accountRepo.Create(ctx, account))

	trigger := &domain.Trigger{
		ID:         uuid.New(),
		AccountID:  account.ID,
		OwnerType:  domain.OwnerTypeAccount,
		OwnerID:    account.ID,
		CreatedBy:  account.ID,
		Name:       "Integration trigger",
		Tags:       []string{"integration"},
		Visibility: domain.VisibilityPrivate,
		EventMode:  domain.EventModeBoth,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	require.NoError(t, triggerRepo.Create(ctx, trigger))

	got, err := triggerRepo.GetByID(ctx, trigger.ID)
	require.NoError(t, err)
	require.NotNil(t, got)

	assert.Equal(t, trigger.ID, got.ID)
	assert.Equal(t, account.ID, got.OwnerID)
	assert.Equal(t, domain.OwnerTypeAccount, got.OwnerType)
	assert.Equal(t, "Integration trigger", got.Name)
	assert.Equal(t, []string{"integration"}, got.Tags)
	assert.Equal(t, domain.VisibilityPrivate, got.Visibility)
	assert.Equal(t, domain.EventModeBoth, got.EventMode)
}

// TestTriggerSchema_AccountIDOwnershipCheck covers 027: account_id mirrors the
// trigger owner, so the ON DELETE CASCADE on it can only remove the deleted
// account's own triggers.
func TestTriggerSchema_AccountIDOwnershipCheck(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	creator := newIntegrationAccount(t, accountRepo, "creator")
	tenantOwner := newIntegrationAccount(t, accountRepo, "tenant-owner")
	tenant := domain.NewTenant(tenantOwner.ID, "Keeps", "keeps-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	// A tenant-owned trigger that kept its creator's account_id is exactly the
	// row the cascade used to destroy together with the account. The constraint
	// rejects the write.
	_, err := db.Pool.Exec(ctx, `
		INSERT INTO triggers (id, account_id, owner_type, owner_id, created_by, name, tags, visibility, event_mode, created_at, updated_at)
		VALUES ($1, $2, 'tenant', $3, $2, $4, '{}', 'tenant', 'both', NOW(), NOW())`,
		uuid.New(), creator.ID, tenant.ID, "bad-"+uuid.NewString()[:8])
	require.Error(t, err)
	assert.Contains(t, err.Error(), "chk_triggers_account_id_ownership")

	// The supported shape stores the trigger on the reserved account, so
	// deleting the creator leaves it untouched. An account-owned trigger still
	// goes with its account: the invariant narrows the cascade, it does not
	// remove it.
	tenantTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, creator.ID, "kept", domain.VisibilityTenant)
	accountTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, creator.ID, creator.ID, creator.ID, "owned", domain.VisibilityPrivate)
	_, err = db.Pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, creator.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, accountTrigger.ID))
	assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, tenantTrigger.ID))
}
