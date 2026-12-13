package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/telemetry"
)

// revocationTimeout bounds the best-effort credential revocation that follows
// an account deletion.
const revocationTimeout = 5 * time.Second

// ErrAccountOwnsSharedTenant is returned when the account owns a tenant that
// still has other members. Deleting the account would silently destroy their
// workspace, so the owner must transfer or delete the tenant first.
var ErrAccountOwnsSharedTenant = errors.New("account owns a tenant with other members")

// ErrConfirmUsernameMismatch is returned when the confirm_username typo guard of
// a password-less account deletion does not match.
var ErrConfirmUsernameMismatch = errors.New("confirm_username does not match")

// DeleteAccount permanently erases the account and everything it owns.
//
// Deletion is irreversible, so a live JWT is not enough: accounts with a
// password must confirm with their current password. SSO-only accounts
// (PasswordHash == nil) need a step-up confirmation, proved by the caller
// (stepUpConfirmed, see OIDCService.RequireConfirmation), plus their username
// as a typo guard: the username alone is never proof.
//
// Deletion is asynchronous. This method verifies the confirmation, then marks
// the account as being deleted in a short transaction
// (AccountRepository.RequestDeletion, which also drops its refresh tokens,
// sessions and API keys) and maps the repository's tenant-ownership refusal to
// a domain error. The data purge runs later in the background
// (worker.AccountPurgeWorker). Once the request commits, it revokes the
// account's live credentials: cached API keys are purged, unexpired JWTs are
// denied, and open SSE streams are closed.
func (s *AuthService) DeleteAccount(ctx context.Context, accountID uuid.UUID, password, confirmUsername string, stepUpConfirmed bool) error {
	// The reserved system account (uuid.Nil) owns the global triggers and must
	// never be deletable through this path.
	if accountID == uuid.Nil {
		return ErrInvalidCredentials
	}

	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil {
		return fmt.Errorf("failed to get account: %w", err)
	}
	if account == nil {
		return ErrAccountNotFound
	}

	if account.PasswordHash != nil {
		// An unparseable hash fails verification: such an account cannot confirm
		// its own deletion.
		valid, err := VerifyArgon2(password, *account.PasswordHash, s.cfg)
		if err != nil || !valid {
			return ErrInvalidCredentials
		}
	} else {
		if !stepUpConfirmed {
			return ErrStepUpRequired
		}
		// Typo guard (case-insensitive), not proof of identity.
		if account.Username == nil || *account.Username == "" ||
			!strings.EqualFold(strings.TrimSpace(confirmUsername), *account.Username) {
			return ErrConfirmUsernameMismatch
		}
	}

	if err := s.accountRepo.RequestDeletion(ctx, accountID); err != nil {
		if errors.Is(err, port.ErrSharedTenantOwned) {
			return ErrAccountOwnsSharedTenant
		}
		return fmt.Errorf("failed to request account deletion: %w", err)
	}

	telemetry.RecordAccountDeleted()

	// The account is cut off, but credentials issued before the deletion are still
	// live: purge the cached API keys, deny the unexpired JWTs, and close the
	// open SSE streams. The request is committed, so these are best-effort and
	// never turn into a failure — each error is logged instead. The context is
	// detached from the request — a client hanging up must not leave credentials
	// valid behind it — but bounded, so a hung cache cannot stall the response.
	revokeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), revocationTimeout)
	defer cancel()

	if s.apiKeyCache != nil {
		if err := s.apiKeyCache.InvalidateAPIKeysByAccount(revokeCtx, accountID); err != nil {
			slog.Error("failed to invalidate cached API keys of deleted account",
				"error", err, "account_id", accountID)
		}
	}
	if s.denylist != nil {
		if err := s.denylist.DenyAccount(revokeCtx, accountID, s.jwtService.GetExpiry()); err != nil {
			slog.Error("failed to deny JWTs of deleted account",
				"error", err, "account_id", accountID)
		}
	}
	if s.streams != nil {
		s.streams.CloseAccountStreams(accountID)
	}

	return nil
}

// UpdateDisplayName sets the display name of the account, or clears it when
// name is nil. A name is trimmed and validated (domain.NormalizeDisplayName).
// It returns the updated account.
func (s *AuthService) UpdateDisplayName(ctx context.Context, accountID uuid.UUID, name *string) (*domain.Account, error) {
	if name != nil {
		normalized, err := domain.NormalizeDisplayName(*name)
		if err != nil {
			return nil, err
		}
		name = &normalized
	}

	account, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}

	if err := s.accountRepo.UpdateDisplayName(ctx, accountID, name); err != nil {
		return nil, fmt.Errorf("service.UpdateDisplayName: %w", err)
	}
	account.DisplayName = name
	return account, nil
}

// UpdateUsername renames the account. The username is normalized
// (domain.NormalizeUsername); ErrUsernameTaken when another account has it
// (case-insensitive). It returns the updated account.
func (s *AuthService) UpdateUsername(ctx context.Context, accountID uuid.UUID, username string) (*domain.Account, error) {
	normalized, err := domain.NormalizeUsername(username)
	if err != nil {
		return nil, err
	}

	account, err := s.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}

	if err := s.accountRepo.UpdateUsername(ctx, accountID, normalized); err != nil {
		if errors.Is(err, port.ErrUsernameTaken) {
			return nil, ErrUsernameTaken
		}
		return nil, fmt.Errorf("service.UpdateUsername: %w", err)
	}
	account.Username = &normalized
	return account, nil
}
