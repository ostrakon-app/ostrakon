package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/hoka/becounted/internal/core/port"
)

// ErrAccountOwnsSharedTenant is returned when the account owns a tenant that
// still has other members. Deleting the account would silently destroy their
// workspace, so the owner must transfer or delete the tenant first.
var ErrAccountOwnsSharedTenant = errors.New("account owns a tenant with other members")

// DeleteAccount permanently erases the account and everything it owns.
//
// The OSP is the identity confirmation: deletion is irreversible, so a live JWT
// is not enough, the caller must prove it still holds the account secret. The
// cascade itself runs in a single transaction in the repository
// (AccountRepository.DeleteAccount); this method verifies the OSP and maps the
// repository's tenant-ownership refusal to a domain error.
func (s *AuthService) DeleteAccount(ctx context.Context, accountID uuid.UUID, osp string) error {
	// The reserved system account (uuid.Nil) owns the global triggers and must
	// never be deletable through this path. Its unparseable hash would already
	// fail verification; the explicit guard keeps that guarantee independent of
	// the hash format.
	if accountID == uuid.Nil {
		return ErrInvalidOSP
	}

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil {
		return ErrAccountNotFound
	}

	// An unparseable hash fails verification: such an account cannot confirm
	// its own deletion.
	valid, err := VerifyArgon2(osp, account.PassphraseHash, s.cfg)
	if err != nil || !valid {
		return ErrInvalidOSP
	}

	if err := s.accountRepo.DeleteAccount(ctx, accountID); err != nil {
		if errors.Is(err, port.ErrSharedTenantOwned) {
			return ErrAccountOwnsSharedTenant
		}
		return fmt.Errorf("failed to delete account: %w", err)
	}

	return nil
}
