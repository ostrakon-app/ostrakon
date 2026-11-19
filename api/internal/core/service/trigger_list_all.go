package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// AllTriggers is the result of a GET /triggers?owner=all list.
type AllTriggers struct {
	// Triggers in (created_at, id) order, capped at MaxScopeTriggersAll.
	Triggers []*domain.Trigger
	// Quotas of the returned triggers, keyed by trigger.
	Quotas map[uuid.UUID]*domain.PublicEventQuota
	// TenantNames maps the organizations the caller belongs to to their name.
	TenantNames map[uuid.UUID]string
	// Truncated is true when more triggers were accessible than the cap kept.
	Truncated bool
}

// ListAll returns every trigger the subject sees: personal, those of the
// organizations it belongs to (and, for an API key, holds tenant:read on) and
// those shared by grant. The set is the one of scope=all (ScopeResolver), read
// access instead of stats. Third-party public triggers are not part of it. A
// non-empty tags keeps the triggers carrying at least one of them, applied after
// the cap.
func (s *TriggerService) ListAll(ctx context.Context, subject *AuthSubject, tags []string) (*AllTriggers, error) {
	if s.scopeResolver == nil {
		return nil, fmt.Errorf("list all triggers: scope resolver not configured")
	}
	resolved, err := s.scopeResolver.ResolveAllReadable(ctx, subject)
	if err != nil {
		return nil, fmt.Errorf("list all triggers: %w", err)
	}

	triggers := make([]*domain.Trigger, 0, len(resolved.Triggers))
	for _, t := range resolved.Triggers {
		// A trigger reached by its public visibility alone is a third party's.
		if resolved.PublicOnly[t.ID] {
			continue
		}
		if len(tags) > 0 && !hasAnyTag(t.Tags, tags) {
			continue
		}
		triggers = append(triggers, t)
	}

	result := &AllTriggers{Triggers: triggers, Truncated: resolved.Truncated, TenantNames: map[uuid.UUID]string{}}

	ids := make([]uuid.UUID, len(triggers))
	for i, t := range triggers {
		ids[i] = t.ID
	}
	if s.quotaRepo != nil && len(ids) > 0 {
		// Like the other trigger lists, a quota lookup failure drops the quotas
		// rather than the list.
		result.Quotas, _ = s.quotaRepo.GetByTriggerIDs(ctx, ids)
	}

	if s.tenantRepo != nil {
		// The organization names are an optional enrichment (owner_name): a failure
		// is logged and the list goes out without them.
		tenants, err := s.tenantRepo.GetByAccountID(ctx, subject.AccountID)
		if err != nil {
			slog.Warn("owner names skipped, tenant lookup failed", "account_id", subject.AccountID, "error", err)
		} else {
			for _, tn := range tenants {
				result.TenantNames[tn.ID] = tn.Name
			}
		}
	}
	return result, nil
}

func hasAnyTag(have, want []string) bool {
	for _, h := range have {
		for _, w := range want {
			if h == w {
				return true
			}
		}
	}
	return false
}
