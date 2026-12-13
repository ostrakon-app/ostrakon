//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// newSSOAccount inserts an account without a password.
func newSSOAccount(t *testing.T, repo *postgres.AccountRepository, suffix string) *domain.Account {
	t.Helper()
	account := factory.NewAccountBuilder().
		WithUsername("it-" + suffix + "-" + uuid.NewString()[:8]).
		WithoutPassword().
		Build()
	account.CreatedAt = account.CreatedAt.UTC().Truncate(time.Microsecond)
	require.NoError(t, repo.Create(context.Background(), account))
	return account
}

func TestAuthIdentityRepository(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accounts := postgres.NewAccountRepository(db.DB)
	identities := postgres.NewAuthIdentityRepository(db.DB)

	t.Run("create and read back keeps the issuer", func(t *testing.T) {
		account := newIntegrationAccount(t, accounts, "idrt")
		email := "idp@example.test"
		identity := domain.NewAuthIdentity(account.ID, "keycloak", "https://idp.example.test", "sub-rt", &email)
		require.NoError(t, identities.Create(ctx, identity))

		got, err := identities.GetByProviderSubject(ctx, "keycloak", "sub-rt")
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, account.ID, got.AccountID)
		assert.Equal(t, "https://idp.example.test", got.Issuer)
		assert.Equal(t, &email, got.Email)

		list, err := identities.ListByAccount(ctx, account.ID)
		require.NoError(t, err)
		require.Len(t, list, 1)
		assert.Equal(t, identity.ID, list[0].ID)

		missing, err := identities.GetByProviderSubject(ctx, "keycloak", "nope")
		require.NoError(t, err)
		assert.Nil(t, missing)
	})

	t.Run("same provider and subject on another account is taken", func(t *testing.T) {
		a := newIntegrationAccount(t, accounts, "taken-a")
		b := newIntegrationAccount(t, accounts, "taken-b")
		require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-taken")))

		err := identities.Create(ctx, factory.AuthIdentity(b.ID, "authelia", "sub-taken"))
		assert.ErrorIs(t, err, port.ErrIdentityTaken)
	})

	t.Run("second identity for the same provider on one account", func(t *testing.T) {
		a := newIntegrationAccount(t, accounts, "prov")
		require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-p1")))

		err := identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-p2"))
		assert.ErrorIs(t, err, port.ErrProviderAlreadyLinked)
	})

	t.Run("CreateAccountWithIdentity rolls the account back", func(t *testing.T) {
		owner := newIntegrationAccount(t, accounts, "rb-owner")
		require.NoError(t, identities.Create(ctx, factory.AuthIdentity(owner.ID, "authelia", "sub-rb")))

		fresh := factory.NewAccountBuilder().WithUsername("rb-fresh-" + owner.ID.String()[:8]).WithoutPassword().Build()
		err := identities.CreateAccountWithIdentity(ctx, fresh, factory.AuthIdentity(fresh.ID, "authelia", "sub-rb"))
		assert.ErrorIs(t, err, port.ErrIdentityTaken)
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM accounts WHERE id = $1`, fresh.ID))

		ok := factory.NewAccountBuilder().WithUsername("ok-fresh-" + owner.ID.String()[:8]).WithoutPassword().Build()
		require.NoError(t, identities.CreateAccountWithIdentity(ctx, ok, factory.AuthIdentity(ok.ID, "authelia", "sub-ok")))
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM accounts WHERE id = $1`, ok.ID))
	})

	t.Run("CreateAccountWithIdentity maps a taken username", func(t *testing.T) {
		owner := newIntegrationAccount(t, accounts, "un-owner")
		dup := factory.NewAccountBuilder().WithUsername(*owner.Username).WithoutPassword().Build()
		err := identities.CreateAccountWithIdentity(ctx, dup, factory.AuthIdentity(dup.ID, "authelia", "sub-un"))
		assert.ErrorIs(t, err, port.ErrUsernameTaken)
	})

	t.Run("DeleteGuarded", func(t *testing.T) {
		usable := []string{"authelia", "keycloak"}

		t.Run("last method of a password-less account is refused", func(t *testing.T) {
			a := newSSOAccount(t, accounts, "dg-last")
			require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-dg1")))
			assert.ErrorIs(t, identities.DeleteGuarded(ctx, a.ID, "authelia", usable), port.ErrLastLoginMethod)
			list, err := identities.ListByAccount(ctx, a.ID)
			require.NoError(t, err)
			assert.Len(t, list, 1)
		})

		t.Run("an empty password hash counts as no password", func(t *testing.T) {
			a := newIntegrationAccount(t, accounts, "dg-empty")
			_, err := db.Pool.Exec(ctx, `UPDATE accounts SET password_hash = '' WHERE id = $1`, a.ID)
			require.NoError(t, err)
			require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-dg-empty")))
			assert.ErrorIs(t, identities.DeleteGuarded(ctx, a.ID, "authelia", usable), port.ErrLastLoginMethod)
		})

		t.Run("an identity at a removed provider is not a login method", func(t *testing.T) {
			a := newSSOAccount(t, accounts, "dg-removed")
			require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-dg2")))
			require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "gone", "sub-dg3")))
			assert.ErrorIs(t, identities.DeleteGuarded(ctx, a.ID, "authelia", usable), port.ErrLastLoginMethod)
		})

		t.Run("an account with a password can unlink its last identity", func(t *testing.T) {
			a := newIntegrationAccount(t, accounts, "dg-pw")
			require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-dg4")))
			require.NoError(t, identities.DeleteGuarded(ctx, a.ID, "authelia", usable))
			list, err := identities.ListByAccount(ctx, a.ID)
			require.NoError(t, err)
			assert.Empty(t, list)
		})

		t.Run("nothing to delete", func(t *testing.T) {
			a := newIntegrationAccount(t, accounts, "dg-none")
			assert.ErrorIs(t, identities.DeleteGuarded(ctx, a.ID, "authelia", usable), port.ErrIdentityNotFound)
		})

		t.Run("two concurrent unlinks leave one identity", func(t *testing.T) {
			// Several rounds behind a start barrier: without the row lock both
			// transactions count the other identity and both delete.
			for round := 0; round < 15; round++ {
				a := newSSOAccount(t, accounts, "dg-race")
				require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "authelia", "sub-dg5-"+a.ID.String())))
				require.NoError(t, identities.Create(ctx, factory.AuthIdentity(a.ID, "keycloak", "sub-dg6-"+a.ID.String())))

				errs := make([]error, 2)
				start := make(chan struct{})
				var wg sync.WaitGroup
				for i, provider := range []string{"authelia", "keycloak"} {
					wg.Add(1)
					go func() {
						defer wg.Done()
						<-start
						errs[i] = identities.DeleteGuarded(ctx, a.ID, provider, usable)
					}()
				}
				close(start)
				wg.Wait()

				failed := 0
				for _, err := range errs {
					if err != nil {
						assert.ErrorIs(t, err, port.ErrLastLoginMethod)
						failed++
					}
				}
				assert.Equal(t, 1, failed, "round %d", round)
				list, err := identities.ListByAccount(ctx, a.ID)
				require.NoError(t, err)
				assert.Len(t, list, 1, "round %d", round)
			}
		})
	})
}
