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
