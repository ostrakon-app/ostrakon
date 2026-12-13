package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// storeAccountWithPassword stores an account whose Argon2 hash matches password.
func storeAccountWithPassword(t *testing.T, repo *mock.MockAccountRepository, svc *AuthService, password string) *domain.Account {
	t.Helper()
	hash, err := HashArgon2(password, svc.cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().
		WithUsername("alice").
		WithEmail("alice@example.com").
		WithPasswordHash(hash).
		Build()
	require.NoError(t, repo.Create(context.Background(), account))
	return account
}

func TestAuthService_DeleteAccount(t *testing.T) {
	t.Run("marks the account as being deleted with a valid password", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false)
		require.NoError(t, err)

		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored, "the row stays until the purge worker erases it")
		assert.True(t, stored.IsPendingDeletion(), "the account must be marked as being deleted")
		assert.Equal(t, []uuid.UUID{account.ID}, accountRepo.DeletionRequestedIDs,
			"the deletion should be requested once for the caller's account")
	})

	t.Run("rejects a wrong password and keeps the account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "real-password-123")

		err := svc.DeleteAccount(context.Background(), account.ID, "wrong-password-123", "", false)

		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Empty(t, accountRepo.DeletionRequestedIDs, "nothing may be deleted on a failed confirmation")
		stored, getErr := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, stored, "account must survive a failed confirmation")
	})

	t.Run("rejects an empty password on a password account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "real-password-123")

		err := svc.DeleteAccount(context.Background(), account.ID, "", "alice", false)

		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("an empty password hash counts as no password, like a NULL one", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := factory.NewAccountBuilder().WithUsername("alice").WithEmail("alice@example.com").WithPasswordHash("").Build()
		require.NoError(t, accountRepo.Create(context.Background(), account))

		err := svc.DeleteAccount(context.Background(), account.ID, "", "alice", true)

		require.NoError(t, err, "the step-up path applies, not a password check against an empty hash")
		assert.Equal(t, []uuid.UUID{account.ID}, accountRepo.DeletionRequestedIDs)
	})

	t.Run("deletes an SSO-only account with matching confirmUsername", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		sso := factory.NewAccountBuilder().
			WithUsername("sso_alice").
			WithEmail("sso@example.com").
			WithoutPassword().
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), sso))

		err := svc.DeleteAccount(context.Background(), sso.ID, "", "  SSO_ALICE ", true)
		require.NoError(t, err)

		stored, err := accountRepo.GetByID(context.Background(), sso.ID)
		require.NoError(t, err)
		require.NotNil(t, stored)
		assert.True(t, stored.IsPendingDeletion())
	})

	t.Run("refuses an SSO-only account without step-up confirmation, whatever the username", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		sso := factory.NewAccountBuilder().WithUsername("sso_alice").WithEmail("sso@example.com").WithoutPassword().Build()
		require.NoError(t, accountRepo.Create(context.Background(), sso))

		err := svc.DeleteAccount(context.Background(), sso.ID, "", "sso_alice", false)

		assert.ErrorIs(t, err, ErrStepUpRequired)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("rejects an SSO-only account with mismatched or empty confirmUsername", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		sso := factory.NewAccountBuilder().
			WithUsername("sso_alice").
			WithEmail("sso@example.com").
			WithoutPassword().
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), sso))

		err := svc.DeleteAccount(context.Background(), sso.ID, "", "wrong_user", true)
		assert.ErrorIs(t, err, ErrConfirmUsernameMismatch)

		err = svc.DeleteAccount(context.Background(), sso.ID, "", "", true)
		assert.ErrorIs(t, err, ErrConfirmUsernameMismatch)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("rejects an SSO-only account with nil username", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		sso := factory.NewAccountBuilder().WithoutPassword().Build()
		require.NoError(t, accountRepo.Create(context.Background(), sso))

		err := svc.DeleteAccount(context.Background(), sso.ID, "", "", true)
		assert.ErrorIs(t, err, ErrConfirmUsernameMismatch)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("returns ErrAccountNotFound for an unknown account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		err := svc.DeleteAccount(context.Background(), uuid.New(), "any-password", "", false)

		assert.ErrorIs(t, err, ErrAccountNotFound)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("refuses to delete the reserved system account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		systemAccount := factory.NewAccountBuilder().
			WithID(uuid.Nil).
			WithUsername("system").
			WithoutPassword().
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), systemAccount))

		err := svc.DeleteAccount(context.Background(), uuid.Nil, "any-password", "system", false)

		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("refuses to delete an account that owns a shared tenant", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")
		accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false)

		assert.ErrorIs(t, err, ErrAccountOwnsSharedTenant)
		stored, getErr := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, stored, "the account must survive a refused deletion")
	})

	t.Run("wraps a repository failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")
		accountRepo.RequestDeletionErr = fmt.Errorf("db error")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to request account deletion")
		assert.NotErrorIs(t, err, ErrAccountOwnsSharedTenant)
	})

	t.Run("wraps an account lookup failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		accountRepo.GetByIDErr = fmt.Errorf("db error")

		err := svc.DeleteAccount(context.Background(), uuid.New(), "any-password", "", false)

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to get account")
	})

	t.Run("revokes cached API keys, JWTs and SSE streams after deletion", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		credentials := mock.NewMockCredentialCache()
		streams := mock.NewMockStreamRegistry()
		svc.WithCredentialRevocation(credentials, credentials).WithStreamRegistry(streams)
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")

		require.NoError(t, svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false))

		assert.Equal(t, []uuid.UUID{account.ID}, credentials.InvalidatedAccountIDs(),
			"the cached API keys of the deleted account must be purged")
		denied := credentials.DeniedAccounts()
		require.Len(t, denied, 1, "the deleted account's JWTs must be denied")
		assert.Equal(t, account.ID, denied[0].AccountID)
		assert.Equal(t, svc.jwtService.GetExpiry(), denied[0].TTL,
			"the denylist entry must outlive every token issued before the deletion")
		assert.Equal(t, []uuid.UUID{account.ID}, streams.ClosedAccountIDs(),
			"the deleted account's streams must be closed")
	})

	t.Run("revokes nothing when the confirmation fails", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		credentials := mock.NewMockCredentialCache()
		streams := mock.NewMockStreamRegistry()
		svc.WithCredentialRevocation(credentials, credentials).WithStreamRegistry(streams)
		account := storeAccountWithPassword(t, accountRepo, svc, "real-password-123")

		err := svc.DeleteAccount(context.Background(), account.ID, "wrong-password-123", "", false)

		assert.ErrorIs(t, err, ErrInvalidCredentials)
		assert.Empty(t, credentials.InvalidatedAccountIDs())
		assert.Empty(t, credentials.DeniedAccounts())
		assert.Empty(t, streams.ClosedAccountIDs())
	})

	t.Run("revokes nothing when the cascade fails", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		credentials := mock.NewMockCredentialCache()
		streams := mock.NewMockStreamRegistry()
		svc.WithCredentialRevocation(credentials, credentials).WithStreamRegistry(streams)
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")
		accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false)

		assert.ErrorIs(t, err, ErrAccountOwnsSharedTenant)
		assert.Empty(t, credentials.InvalidatedAccountIDs(),
			"a surviving account must keep its credentials")
		assert.Empty(t, credentials.DeniedAccounts())
		assert.Empty(t, streams.ClosedAccountIDs())
	})

	t.Run("keeps the deletion successful when a revocation fails", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		credentials := mock.NewMockCredentialCache()
		credentials.InvalidateByAccountErr = fmt.Errorf("redis unavailable")
		credentials.DenyAccountErr = fmt.Errorf("redis unavailable")
		svc.WithCredentialRevocation(credentials, credentials)
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-password-123", "", false)

		require.NoError(t, err, "the committed deletion must not be reported as failed")
		stored, getErr := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, getErr)
		require.NotNil(t, stored)
		assert.True(t, stored.IsPendingDeletion())
	})
}

func TestAuthService_AccountPendingDeletion(t *testing.T) {
	ctx := context.Background()
	client := domain.ClientInfo{}

	t.Run("refuses login while the deletion is pending", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		registered, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, client)
		require.NoError(t, err)

		_, err = svc.Login(ctx, "alice", testPassword, client)
		require.NoError(t, err, "a live account logs in")

		require.NoError(t, svc.DeleteAccount(ctx, registered.AccountID, testPassword, "", false))

		_, err = svc.Login(ctx, "alice", testPassword, client)
		assert.ErrorIs(t, err, ErrInvalidCredentials)
	})

	t.Run("refuses refresh while the deletion is pending", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshRepo)
		registered, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, client)
		require.NoError(t, err)

		// The mock repository does not cascade: flag the account directly so
		// the refresh token is still readable and only the account check refuses.
		require.NoError(t, accountRepo.RequestDeletion(ctx, registered.AccountID))

		_, err = svc.Refresh(ctx, registered.RefreshToken)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})

	t.Run("hides an account pending deletion", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		registered, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, client)
		require.NoError(t, err)
		require.NoError(t, accountRepo.RequestDeletion(ctx, registered.AccountID))

		_, err = svc.GetAccount(ctx, registered.AccountID)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})
}
