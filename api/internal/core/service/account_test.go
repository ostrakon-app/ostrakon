package service

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
	"github.com/hoka/becounted/internal/testing/factory"
	"github.com/hoka/becounted/internal/testing/mock"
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
	t.Run("deletes the account with a valid OSP", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")
		require.NoError(t, err)

		stored, err := accountRepo.GetByID(context.Background(), account.ID)
		require.NoError(t, err)
		assert.Nil(t, stored, "account row should be gone")
		assert.Equal(t, []uuid.UUID{account.ID}, accountRepo.DeletedAccountIDs,
			"the cascade should be requested once for the caller's account")
	})

	t.Run("rejects a wrong OSP and keeps the account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "real-osp-value")

		err := svc.DeleteAccount(context.Background(), account.ID, "wrong-osp-value")

		assert.ErrorIs(t, err, ErrInvalidOSP)
		assert.Empty(t, accountRepo.DeletedAccountIDs, "nothing may be deleted on a failed confirmation")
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
		assert.Empty(t, accountRepo.DeletedAccountIDs)
	})

	t.Run("returns ErrAccountNotFound for an unknown account", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())

		err := svc.DeleteAccount(context.Background(), uuid.New(), "any-osp")

		assert.ErrorIs(t, err, ErrAccountNotFound)
		assert.Empty(t, accountRepo.DeletedAccountIDs)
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
		assert.Empty(t, accountRepo.DeletedAccountIDs)
	})

	t.Run("refuses to delete an account that owns a shared tenant", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithOSP(t, accountRepo, svc, "valid-osp-value")
		accountRepo.DeleteAccountErr = port.ErrSharedTenantOwned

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
		accountRepo.DeleteAccountErr = fmt.Errorf("db error")

		err := svc.DeleteAccount(context.Background(), account.ID, "valid-osp-value")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "failed to delete account")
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
}
