package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

// ErrInvalidOwnerFilter is returned when the owner query parameter does not
// match the "personal" or "tenant:<uuid>" forms.
var ErrInvalidOwnerFilter = errors.New("invalid owner filter")

// OwnerFilter scopes a list endpoint to a single owner workspace: a personal
// account or a tenant. A nil filter means "no owner scoping" (current behavior).
type OwnerFilter struct {
	OwnerType domain.OwnerType
	OwnerID   uuid.UUID
}

// ParseOwnerFilter parses the owner query parameter.
//
//   - "" returns nil (no filter, current behavior)
//   - "personal" returns the caller's account workspace
//   - "tenant:<uuid>" returns that tenant workspace
//
// Anything else returns ErrInvalidOwnerFilter.
func ParseOwnerFilter(raw string, callerID uuid.UUID) (*OwnerFilter, error) {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return nil, nil
	case raw == "personal":
		return &OwnerFilter{OwnerType: domain.OwnerTypeAccount, OwnerID: callerID}, nil
	case strings.HasPrefix(raw, "tenant:"):
		id, err := uuid.Parse(strings.TrimSpace(strings.TrimPrefix(raw, "tenant:")))
		if err != nil {
			return nil, ErrInvalidOwnerFilter
		}
		return &OwnerFilter{OwnerType: domain.OwnerTypeTenant, OwnerID: id}, nil
	default:
		return nil, ErrInvalidOwnerFilter
	}
}

// requireTenantMembership fails closed when the caller is not a member of the
// tenant. A nil member repository is a misconfiguration, so access is denied
// rather than granted.
func requireTenantMembership(ctx context.Context, repo port.TenantMemberRepository, accountID, tenantID uuid.UUID) error {
	if repo == nil {
		return ErrTenantForbidden
	}
	member, err := repo.GetMembership(ctx, tenantID, accountID)
	if err != nil {
		return fmt.Errorf("failed to check tenant membership: %w", err)
	}
	if member == nil {
		return ErrTenantForbidden
	}
	return nil
}

// requireTenantManager fails closed unless the caller is a member of the tenant
// with a role allowed to manage its triggers and groups (not a viewer). Both a
// non-member and a viewer get ErrTenantForbidden so callers can map either to
// the same refusal.
func requireTenantManager(ctx context.Context, repo port.TenantMemberRepository, accountID, tenantID uuid.UUID) error {
	if repo == nil {
		return ErrTenantForbidden
	}
	member, err := repo.GetMembership(ctx, tenantID, accountID)
	if err != nil {
		return fmt.Errorf("failed to check tenant membership: %w", err)
	}
	if member == nil || !member.CanManageTriggers() {
		return ErrTenantForbidden
	}
	return nil
}
