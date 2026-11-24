package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func TestCheckPlansConfig(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		enabled bool
		plans   []domain.PlanTier
		wantErr bool
	}{
		{"plans enabled, premium present", true, []domain.PlanTier{domain.PlanPremium}, false},
		{"disabled, no account", false, nil, false},
		{"disabled, free and admin only", false, []domain.PlanTier{domain.PlanFree, domain.PlanAdmin}, false},
		{"disabled, premium", false, []domain.PlanTier{domain.PlanFree, domain.PlanPremium}, true},
		{"disabled, enterprise", false, []domain.PlanTier{domain.PlanEnterprise}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockAccountRepository()
			for _, p := range tt.plans {
				seedAccount(repo, p)
			}
			err := CheckPlansConfig(ctx, tt.enabled, repo)
			if tt.wantErr {
				require.ErrorIs(t, err, ErrPaidAccountsWithoutPlans)
				assert.Contains(t, err.Error(), "edition: saas")
				return
			}
			assert.NoError(t, err)
		})
	}

	t.Run("plans enabled does not even query", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		repo.HasAccountOnPlansErr = errors.New("db down")
		assert.NoError(t, CheckPlansConfig(ctx, true, repo))
	})

	t.Run("a database error stops the startup (fail closed)", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		repo.HasAccountOnPlansErr = errors.New("db down")
		err := CheckPlansConfig(ctx, false, repo)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrPaidAccountsWithoutPlans)
		assert.ErrorContains(t, err, "db down")
	})
}
