package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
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
		// tenantPlans seeds one tenant per plan, owned by a free account.
		tenantPlans []domain.PlanTier
		wantErr     bool
	}{
		{"plans enabled, premium present", true, []domain.PlanTier{domain.PlanPremium}, nil, false},
		{"disabled, no account", false, nil, nil, false},
		{"disabled, free and admin only", false, []domain.PlanTier{domain.PlanFree, domain.PlanAdmin}, nil, false},
		{"disabled, premium", false, []domain.PlanTier{domain.PlanFree, domain.PlanPremium}, nil, true},
		{"disabled, enterprise", false, []domain.PlanTier{domain.PlanEnterprise}, nil, true},
		{"disabled, free tenant of a free owner", false, []domain.PlanTier{domain.PlanFree}, []domain.PlanTier{domain.PlanFree}, false},
		{"disabled, premium tenant of a free owner", false, []domain.PlanTier{domain.PlanFree}, []domain.PlanTier{domain.PlanPremium}, true},
		{"disabled, enterprise tenant of a free owner", false, []domain.PlanTier{domain.PlanFree}, []domain.PlanTier{domain.PlanEnterprise}, true},
		{"plans enabled, premium tenant", true, []domain.PlanTier{domain.PlanFree}, []domain.PlanTier{domain.PlanPremium}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := mock.NewMockAccountRepository()
			var owner *domain.Account
			for _, p := range tt.plans {
				owner = seedAccount(repo, p)
			}
			tenants := mock.NewMockTenantRepository()
			for _, p := range tt.tenantPlans {
				tenant := domain.NewTenant(owner.ID, "org", "org-"+uuid.NewString()[:8], nil)
				tenant.Plan = p
				require.NoError(t, tenants.Create(ctx, tenant))
			}
			err := CheckPlansConfig(ctx, tt.enabled, repo, tenants)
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
		tenants := mock.NewMockTenantRepository()
		tenants.HasTenantOnPlansErr = errors.New("db down")
		assert.NoError(t, CheckPlansConfig(ctx, true, repo, tenants))
	})

	t.Run("a database error stops the startup (fail closed)", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		repo.HasAccountOnPlansErr = errors.New("db down")
		err := CheckPlansConfig(ctx, false, repo, mock.NewMockTenantRepository())
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrPaidAccountsWithoutPlans)
		assert.ErrorContains(t, err, "db down")
	})

	t.Run("a tenant check error stops the startup (fail closed)", func(t *testing.T) {
		tenants := mock.NewMockTenantRepository()
		tenants.HasTenantOnPlansErr = errors.New("db down")
		err := CheckPlansConfig(ctx, false, mock.NewMockAccountRepository(), tenants)
		require.Error(t, err)
		assert.NotErrorIs(t, err, ErrPaidAccountsWithoutPlans)
		assert.ErrorContains(t, err, "db down")
	})
}
