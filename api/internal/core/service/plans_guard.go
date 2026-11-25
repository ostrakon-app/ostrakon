package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// ErrPaidAccountsWithoutPlans is returned when plans are disabled on a database
// that holds accounts or tenants on a paid plan: starting would silently lift their limits
// (a hosted instance whose config lost edition: saas).
var ErrPaidAccountsWithoutPlans = errors.New(
	"refusing to start: plans are disabled but the database has accounts on a paid plan; " +
		"set edition: saas (OSTRAKON_EDITION) or plans.enabled: true (OSTRAKON_PLANS_ENABLED)")

// CheckPlansConfig is the startup guard. With plans enabled it checks nothing.
// With plans disabled it fails when an account or a tenant is on a paid plan, and it fails
// closed: a database error also stops the startup. No bypass.
func CheckPlansConfig(ctx context.Context, plansEnabled bool, accounts port.AccountRepository, tenants port.TenantRepository) error {
	if plansEnabled {
		return nil
	}
	paid, err := accounts.HasAccountOnPlans(ctx, domain.PaidPlans())
	if err != nil {
		return fmt.Errorf("refusing to start: cannot check for paid accounts while plans are disabled: %w", err)
	}
	if paid {
		return ErrPaidAccountsWithoutPlans
	}
	// A tenant keeps its own plan, whatever its owner's.
	paid, err = tenants.HasTenantOnPlans(ctx, domain.PaidPlans())
	if err != nil {
		return fmt.Errorf("refusing to start: cannot check for paid tenants while plans are disabled: %w", err)
	}
	if paid {
		return ErrPaidAccountsWithoutPlans
	}
	return nil
}
