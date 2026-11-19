package service

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
)

// AllGroups is the result of a GET /groups?owner=all list.
type AllGroups struct {
	// Groups: the personal ones first, then those of each organization.
	Groups []*domain.Group
	// TenantNames maps the organizations of the list to their name.
	TenantNames map[uuid.UUID]string
}

// ListAll returns the groups of every workspace the subject sees: its own and
// those of the organizations it is a member of, whatever its role (the read rule
// of getForAction). An API key only gets an organization it holds tenant:read on.
// Groups carry no grants, so nothing is shared by that route.
func (s *GroupService) ListAll(ctx context.Context, subject *AuthSubject) (*AllGroups, error) {
	groups, err := s.groupRepo.GetByOwner(ctx, string(domain.OwnerTypeAccount), subject.AccountID)
	if err != nil {
		return nil, fmt.Errorf("list all groups: %w", err)
	}
	result := &AllGroups{Groups: append([]*domain.Group{}, groups...), TenantNames: map[uuid.UUID]string{}}

	if s.tenantMemberRepo == nil {
		return result, nil
	}
	memberships, err := s.tenantMemberRepo.GetByAccountID(ctx, subject.AccountID)
	if err != nil {
		return nil, fmt.Errorf("list all groups: memberships: %w", err)
	}
	for _, m := range memberships {
		if subject.Type == "api_key" && !domain.MatchScope(subject.Scopes, domain.ScopeTenantRead(m.TenantID.String())) {
			continue
		}
		tenantGroups, err := s.groupRepo.GetByOwner(ctx, string(domain.OwnerTypeTenant), m.TenantID)
		if err != nil {
			return nil, fmt.Errorf("list all groups: tenant groups: %w", err)
		}
		result.Groups = append(result.Groups, tenantGroups...)
		result.TenantNames[m.TenantID] = ""
	}

	if s.tenantRepo != nil && len(result.TenantNames) > 0 {
		// The organization names are an optional enrichment (owner_name): a failure
		// is logged and the groups keep an empty name, which the DTO omits.
		tenants, err := s.tenantRepo.GetByAccountID(ctx, subject.AccountID)
		if err != nil {
			slog.Warn("owner names skipped, tenant lookup failed", "account_id", subject.AccountID, "error", err)
		} else {
			for _, tn := range tenants {
				if _, ok := result.TenantNames[tn.ID]; ok {
					result.TenantNames[tn.ID] = tn.Name
				}
			}
		}
	}
	return result, nil
}
