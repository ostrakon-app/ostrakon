package service

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

// consumesPublicQuota reports whether an authenticated hit must go through the
// public quota: the caller reaches the trigger only because it is public (not
// its owner, not a member of its tenant, not a grantee), the same position as an
// anonymous visitor. Without an AuthorizationService there is no public path.
func (s *EventService) consumesPublicQuota(ctx context.Context, accountID uuid.UUID, trigger *domain.Trigger) bool {
	if s.authzService == nil {
		return false
	}
	return s.authzService.IsPublicOnlyAccess(ctx, subjectFromContext(ctx, accountID), trigger, domain.ActionHit)
}

// reservePublicQuota books one event on the trigger's public quota counter (one
// counter per trigger, shared by anonymous and authenticated callers).
// ErrQuotaExceeded when it is full. Without a quota repository, or with plans
// disabled, it always passes.
func (s *EventService) reservePublicQuota(ctx context.Context, triggerID uuid.UUID) error {
	if s.quotaRepo == nil || s.plansDisabled {
		return nil
	}
	allowed, err := s.quotaRepo.IncrementAndCheck(ctx, triggerID)
	if err != nil {
		return fmt.Errorf("failed to check quota: %w", err)
	}
	if !allowed {
		telemetry.RecordQuotaRejection(telemetry.QuotaPlanUnknown, telemetry.QuotaKindPublicEvents, 1)
		return ErrQuotaExceeded
	}
	return nil
}

// reservePublicQuotaN books n events on the same counter and returns how many
// fit; ErrQuotaExceeded when none does. Without a quota repository, or with plans
// disabled, all n fit.
func (s *EventService) reservePublicQuotaN(ctx context.Context, triggerID uuid.UUID, n int) (int, error) {
	if s.quotaRepo == nil || s.plansDisabled {
		return n, nil
	}
	allowed, err := s.quotaRepo.IncrementByNAndCheck(ctx, triggerID, n)
	if err != nil {
		return 0, fmt.Errorf("failed to check quota: %w", err)
	}
	// Events beyond what fits are refused too, whether or not any fit.
	telemetry.RecordQuotaRejection(telemetry.QuotaPlanUnknown, telemetry.QuotaKindPublicEvents, n-allowed)
	if allowed == 0 {
		return 0, ErrQuotaExceeded
	}
	return allowed, nil
}
