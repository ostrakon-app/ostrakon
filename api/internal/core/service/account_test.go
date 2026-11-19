package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
	"github.com/hokanosekai/becounted/api/internal/testing/factory"
	"github.com/hokanosekai/becounted/api/internal/testing/mock"
)

// storeAccountWithOSP stores an account whose Argon2 hash matches osp.
func storeAccountWithOSP(t *testing.T, repo *mock.MockAccountRepository, svc *AuthService, osp string) *domain.Account {
	t.Helper()
	hash, err := HashArgon2(osp, svc.cfg)
	require.NoError(t, err)
	account := factory.NewAccountBuilder().WithPassphraseHash(hash).Build()
	require.NoError(t, repo.Create(context.Background(), account))
	return account
}

func TestAuthService_DeleteAccount(t *testing.T) {
	t.Run("marks the account as being deleted with a valid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")
		require.NoError(t, err)

		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		require.NotNil(t, stored, "the row stays until the purge worker erases it")
		assert.True(t, stored.IsPendingDeletion(), "the account must be marked as being deleted")
		assert.Equal(t, []uuid.UUID{account.ID}, accountRepo.DeletionRequestedIDs,
			"the deletion should be requested once for the caller's account")
	})

	t.Run("rejects a wrong OSP and keeps the account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "real-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "wrong-osp-value")

		assert.ErrorIs(t, err, ErrInvalidOSP)
		assert.Empty(t, accountRepo.DeletionRequestedIDs, "nothing may be deleted on a failed confirmation")
		stored, getErr := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, stored, "account must survive a failed confirmation")
	})

	t.Run("rejects an empty OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "real-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "")

		assert.ErrorIs(t, err, ErrInvalidOSP)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("returns ErrAccountNotFound for an unknown account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		err := svc.DeleteAccount(context.Background(), uuid.New(), "any-osp")

		assert.ErrorIs(t, err, ErrAccountNotFound)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("refuses to delete the reserved system account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		// The system account exists and owns the global triggers.
		systemAccount := factory.NewAccountBuilder().
			WithID(uuid.Nil).
			WithPassphraseHash("$argon2id$v=19$m=65536,t=3,p=4$SYSTEM$SYSTEM_ACCOUNT_NOT_FOR_LOGIN").
			Build()
		require.NoError(t, accountRepo.Create(context.Background(), systemAccount))

		err := svc.DeleteAccount(context.Background(), uuid.Nil, "any-osp")

		assert.ErrorIs(t, err, ErrInvalidOSP)
		assert.Empty(t, accountRepo.DeletionRequestedIDs)
	})

	t.Run("refuses to delete an account that owns a shared tenant", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")
		accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")

		assert.ErrorIs(t, err, ErrAccountOwnsSharedTenant)
		stored, getErr := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, getErr)
		assert.NotNil(t, stored, "the account must survive a refused deletion")
	})

	t.Run("wraps a repository failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")
		accountRepo.RequestDeletionErr = fmt.Errorf("db error")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to request account deletion")
		assert.NotErrorIs(t, err, ErrAccountOwnsSharedTenant)
	})

	t.Run("wraps an account lookup failure", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		accountRepo.GetByIDErr = fmt.Errorf("db error")

		err := svc.DeleteAccount(context.Background(), uuid.New(), "any-osp")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to get account")
	})

	t.Run("revokes cached API keys, JWTs and SSE streams after deletion", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		credentials := mock.NewMockCredentialCache()
		streams := mock.NewMockStreamRegistry()
		svc.WithCredentialRevocation(credentials, credentials).WithStreamRegistry(streams)
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")

		require.NoError(t, svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value"))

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
		account := storeAccountWithOSP(t, accountRepo, svc, "real-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "wrong-osp-value")

		assert.ErrorIs(t, err, ErrInvalidOSP)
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
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")
		accountRepo.RequestDeletionErr = port.ErrSharedTenantOwned

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")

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
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")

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
		registered, err := svc.Register(ctx, client)
		require.NoError(t, err)

		_, err = svc.Login(ctx, registered.OSP, client)
		require.NoError(t, err, "a live account logs in")

		require.NoError(t, svc.DeleteAccount(ctx, registered.AccountID, registered.OSP))

		_, err = svc.Login(ctx, registered.OSP, client)
		assert.ErrorIs(t, err, ErrInvalidOSP)
	})

	t.Run("refuses refresh while the deletion is pending", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshRepo)
		registered, err := svc.Register(ctx, client)
		require.NoError(t, err)
		login, err := svc.Login(ctx, registered.OSP, client)
		require.NoError(t, err)

		// The mock repository does not cascade: flag the account directly so
		// the refresh token is still readable and only the account check refuses.
		require.NoError(t, accountRepo.RequestDeletion(ctx, registered.AccountID))

		_, err = svc.Refresh(ctx, login.RefreshToken)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})

	t.Run("hides an account pending deletion", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		registered, err := svc.Register(ctx, client)
		require.NoError(t, err)
		require.NoError(t, accountRepo.RequestDeletion(ctx, registered.AccountID))

		_, err = svc.GetAccount(ctx, registered.AccountID)
		assert.ErrorIs(t, err, ErrAccountNotFound)
	})
}
