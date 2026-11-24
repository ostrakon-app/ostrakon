package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// The plan enforcement points, with plans enabled (the SaaS edition, the default
// of every service) and disabled (community). Plans enabled must behave exactly
// as before the editions existed: the limits come from domain/plan.go.

var enforcedPlans = []domain.PlanTier{domain.PlanFree, domain.PlanPremium, domain.PlanEnterprise}

func createTrigger(svc *TriggerService, accountID uuid.UUID, name string) error {
	_, err := svc.Create(context.Background(), accountID, nil, name,
		nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
	return err
}

func TestPlanEnforcement_TriggerCount(t *testing.T) {
	for _, plan := range enforcedPlans {
		limit := domain.GetPlanLimits(plan).MaxTriggers
		t.Run(string(plan)+" enabled", func(t *testing.T) {
			triggerRepo := mock.NewMockTriggerRepository()
			accountRepo := mock.NewMockAccountRepository()
			svc := setupTriggerService(triggerRepo, accountRepo)
			account := seedAccount(accountRepo, plan)
			for i := 0; i < limit; i++ {
				tr := factory.ValidTrigger(account.ID)
				tr.Name = fmt.Sprintf("t-%d", i)
				require.NoError(t, triggerRepo.Create(context.Background(), tr))
			}

			assert.ErrorIs(t, createTrigger(svc, account.ID, "one-too-many"), ErrTriggerLimitReached)
		})
		t.Run(string(plan)+" disabled", func(t *testing.T) {
			triggerRepo := mock.NewMockTriggerRepository()
			accountRepo := mock.NewMockAccountRepository()
			svc := setupTriggerService(triggerRepo, accountRepo).WithPlansDisabled()
			account := seedAccount(accountRepo, plan)
			for i := 0; i < limit; i++ {
				tr := factory.ValidTrigger(account.ID)
				tr.Name = fmt.Sprintf("t-%d", i)
				require.NoError(t, triggerRepo.Create(context.Background(), tr))
			}

			assert.NoError(t, createTrigger(svc, account.ID, "past-the-limit"))
		})
	}
}

func TestPlanEnforcement_TenantOwnedTriggerCount(t *testing.T) {
	for _, disabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("plans disabled=%v", disabled), func(t *testing.T) {
			ctx := context.Background()
			triggerRepo := mock.NewMockTriggerRepository()
			accountRepo := mock.NewMockAccountRepository()
			memberRepo := mock.NewMockTenantMemberRepository()
			tenantRepo := mock.NewMockTenantRepository()
			svc := setupTriggerService(triggerRepo, accountRepo).WithTenantMemberRepo(memberRepo).WithTenantRepo(tenantRepo)
			if disabled {
				svc.WithPlansDisabled()
			}
			account := seedAccount(accountRepo, domain.PlanFree)
			tenant := factory.ValidTenant(account.ID)
			require.NoError(t, tenantRepo.Create(ctx, tenant))
			require.NoError(t, memberRepo.Create(ctx, factory.ValidTenantMember(tenant.ID, account.ID, domain.TenantRoleMember)))
			for i := 0; i < domain.GetPlanLimits(domain.PlanFree).MaxTriggers; i++ {
				tr := factory.TenantTrigger(tenant.ID, account.ID)
				tr.Name = fmt.Sprintf("tt-%d", i)
				require.NoError(t, triggerRepo.Create(ctx, tr))
			}

			_, err := svc.Create(ctx, account.ID, &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: tenant.ID},
				"one-more", nil, nil, nil, nil, nil, false, nil, nil, nil, nil)

			if disabled {
				assert.NoError(t, err)
			} else {
				assert.ErrorIs(t, err, ErrTriggerLimitReached)
			}
		})
	}
}

func TestPlanEnforcement_TenantCount(t *testing.T) {
	for _, plan := range []domain.PlanTier{domain.PlanFree, domain.PlanPremium} {
		limit := domain.GetPlanLimits(plan).MaxTenants
		for _, disabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s disabled=%v", plan, disabled), func(t *testing.T) {
				ctx := context.Background()
				accountRepo := mock.NewMockAccountRepository()
				svc := NewTenantService(mock.NewMockTenantRepository(), mock.NewMockTenantMemberRepository(),
					mock.NewMockTenantInvitationRepository(), accountRepo)
				if disabled {
					svc.WithPlansDisabled()
				}
				account := seedAccount(accountRepo, plan)
				for i := 0; i < limit; i++ {
					_, err := svc.Create(ctx, account.ID, fmt.Sprintf("org %d", i), "", nil, "#6366f1")
					require.NoError(t, err)
				}

				_, err := svc.Create(ctx, account.ID, "one too many", "", nil, "#6366f1")

				if disabled {
					assert.NoError(t, err)
				} else {
					assert.ErrorIs(t, err, ErrTenantLimitReached)
				}
			})
		}
	}
}

func TestPlanEnforcement_UsageMaxima(t *testing.T) {
	for _, plan := range []domain.PlanTier{domain.PlanFree, domain.PlanPremium, domain.PlanEnterprise, domain.PlanAdmin} {
		limits := domain.GetPlanLimits(plan)
		for _, disabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s disabled=%v", plan, disabled), func(t *testing.T) {
				accountRepo := mock.NewMockAccountRepository()
				refresh := mock.NewMockRefreshTokenRepository()
				svc := setupAuthService(accountRepo, refresh).
					WithUsageRepos(mock.NewMockTriggerRepository(), mock.NewMockEventRepository())
				if disabled {
					svc.WithPlansDisabled()
				}
				account := seedAccount(accountRepo, plan)

				usage, err := svc.GetUsage(context.Background(), account.ID)

				require.NoError(t, err)
				if disabled {
					assert.Zero(t, usage.TriggerMax, "0 means unlimited")
					assert.Zero(t, usage.EventMax)
					assert.Zero(t, usage.MaxRPM)
					return
				}
				assert.Equal(t, limits.MaxTriggers, usage.TriggerMax)
				assert.Equal(t, domain.GetEventMaxForPlan(plan), usage.EventMax)
				assert.Equal(t, limits.GetUnifiedRPM(), usage.MaxRPM)
			})
		}
	}
}

func TestPlanEnforcement_PublicQuotaAndRetention(t *testing.T) {
	ctx := context.Background()

	t.Run("enabled: quota applies and events expire with the owner plan", func(t *testing.T) {
		f := newAuthIngestQuotaFixture(t)
		stranger := uuid.New()
		for i := 0; i < publicQuotaLimit; i++ {
			require.NoError(t, f.svc.Ingest(jwtCtx(stranger), stranger, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{}))
		}
		assert.ErrorIs(t, f.svc.Ingest(jwtCtx(stranger), stranger, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{}), ErrQuotaExceeded)
		assert.ErrorIs(t, f.svc.IngestPublic(ctx, f.trigger.ID, nil, IngestOptions{}), ErrQuotaExceeded)

		for _, e := range f.buffer.events {
			assert.WithinDuration(t, time.Now().Add(domain.GetPlanLimits(domain.PlanFree).Retention), e.ExpiresAt, time.Minute)
		}
	})

	t.Run("disabled: no quota, anonymous and authenticated, single and batch", func(t *testing.T) {
		f := newAuthIngestQuotaFixture(t)
		f.svc.WithPlansDisabled()
		stranger := uuid.New()
		over := publicQuotaLimit * 3

		for i := 0; i < over; i++ {
			require.NoError(t, f.svc.Ingest(jwtCtx(stranger), stranger, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{}))
			require.NoError(t, f.svc.IngestPublic(ctx, f.trigger.ID, nil, IngestOptions{}))
		}
		accepted, err := f.svc.IngestBatch(jwtCtx(stranger), stranger, f.trigger.ID, batchOf(10), domain.AuthTypeJWT, IngestOptions{})
		require.NoError(t, err)
		assert.Equal(t, 10, accepted)
		accepted, err = f.svc.IngestPublicBatch(ctx, f.trigger.ID, batchOf(10), IngestOptions{})
		require.NoError(t, err)
		assert.Equal(t, 10, accepted)

		assert.Zero(t, f.used(t), "the quota counter is never touched")
		require.NotEmpty(t, f.buffer.events)
		for _, e := range f.buffer.events {
			assert.True(t, e.ExpiresAt.Equal(domain.NoExpiry), "events are kept for good")
		}
	})
}

func TestUnlimitedLimitsAreUnlimited(t *testing.T) {
	l := domain.UnlimitedLimits()
	assert.True(t, l.IsUnlimited)
	assert.Zero(t, l.GetUnifiedRPM())
	assert.Equal(t, "unlimited", l.FormatRetention())
	assert.Negative(t, l.MaxTenants, "-1 means no tenant limit")
}
