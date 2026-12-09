//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestTriggerRepository_CreateAndGetByID(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)

	now := time.Now().UTC().Truncate(time.Microsecond)
	username := "it-trigger-" + uuid.NewString()[:8]
	email := username + "@example.test"
	hash := "integration-password-hash"
	account := &domain.Account{
		ID:           uuid.New(),
		Username:     &username,
		Email:        &email,
		PasswordHash: &hash,
		Plan:         domain.PlanFree,
		CreatedAt:    now,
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
		VALUES ($1, $2, 'tenant', $3, $2, $4, '{}', 'private', 'both', NOW(), NOW())`,
		uuid.New(), creator.ID, tenant.ID, "bad-"+uuid.NewString()[:8])
	require.Error(t, err)
	assert.Contains(t, err.Error(), "chk_triggers_account_id_ownership")

	// The supported shape stores the trigger on the reserved account, so
	// deleting the creator leaves it untouched. An account-owned trigger still
	// goes with its account: the invariant narrows the cascade, it does not
	// remove it.
	tenantTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, creator.ID, "kept", domain.VisibilityPrivate)
	accountTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, creator.ID, creator.ID, creator.ID, "owned", domain.VisibilityPrivate)
	_, err = db.Pool.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, creator.ID)
	require.NoError(t, err)
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, accountTrigger.ID))
	assert.Equal(t, 1, countRows(t, db.Pool, `SELECT COUNT(*) FROM triggers WHERE id = $1`, tenantTrigger.ID))
}

// TestTriggerRepository_PublicOwnerResolution covers BEC-129: public reads
// resolve the owner label from the owner type — tenant name for tenant-owned
// triggers, short account id otherwise — and carry the trigger tags.
func TestTriggerRepository_PublicOwnerResolution(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	triggerRepo := postgres.NewTriggerRepository(db.DB)
	tenantRepo := postgres.NewTenantRepository(db.DB)

	owner := newIntegrationAccount(t, accountRepo, "public-owner")
	tenant := domain.NewTenant(owner.ID, "Acme Analytics", "acme-"+uuid.NewString()[:8], nil)
	require.NoError(t, tenantRepo.Create(ctx, tenant))

	accountTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeAccount, owner.ID, owner.ID, owner.ID, "public-account", domain.VisibilityPublic)
	tenantTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, tenant.ID, uuid.Nil, owner.ID, "public-tenant", domain.VisibilityPublic)
	systemTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeSystem, uuid.Nil, uuid.Nil, owner.ID, "public-system", domain.VisibilityPublic)
	// A tenant-owned trigger whose tenant row is gone: TenantService.Delete can
	// leave these behind, and there is no FK from triggers.owner_id to tenants.
	orphanTenantID := uuid.New()
	orphanTrigger := newIntegrationTrigger(t, triggerRepo, domain.OwnerTypeTenant, orphanTenantID, uuid.Nil, owner.ID, "public-orphan", domain.VisibilityPublic)

	// newIntegrationTrigger stores empty tags; set some so the read path carries them.
	accountTrigger.Tags = []string{"analytics", "signup"}
	require.NoError(t, triggerRepo.Update(ctx, accountTrigger))

	got, err := triggerRepo.GetPublicByID(ctx, tenantTrigger.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Acme Analytics", got.OwnerName)
	assert.Equal(t, []string{}, got.Tags)

	got, err = triggerRepo.GetPublicByID(ctx, accountTrigger.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, owner.ID.String()[:8], got.OwnerName)
	assert.Equal(t, []string{"analytics", "signup"}, got.Tags)

	got, err = triggerRepo.GetPublicByID(ctx, systemTrigger.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "Ostrakon", got.OwnerName)

	got, err = triggerRepo.GetPublicByID(ctx, orphanTrigger.ID)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.NotEmpty(t, got.OwnerName)
	assert.Equal(t, orphanTenantID.String()[:8], got.OwnerName)

	// The list path resolves the owner too.
	list, err := triggerRepo.ListPublicFiltered(ctx, port.PublicTriggerFilters{Limit: 10})
	require.NoError(t, err)
	owners := make(map[uuid.UUID]string, len(list))
	for _, tr := range list {
		owners[tr.ID] = tr.OwnerName
	}
	assert.Equal(t, "Acme Analytics", owners[tenantTrigger.ID])
	assert.Equal(t, owner.ID.String()[:8], owners[accountTrigger.ID])
	assert.Equal(t, "Ostrakon", owners[systemTrigger.ID])
	assert.Equal(t, orphanTenantID.String()[:8], owners[orphanTrigger.ID])
}
