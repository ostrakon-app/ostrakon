//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hokanosekai/becounted/api/internal/adapter/storage/postgres"
	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/testing/testhelpers"
)

func seedRefreshToken(t *testing.T, repo *postgres.RefreshTokenRepository, accountID uuid.UUID) {
	t.Helper()
	require.NoError(t, repo.Create(context.Background(), &domain.RefreshToken{
		ID:         uuid.New(),
		AccountID:  accountID,
		TokenHash:  uuid.NewString(),
		FamilyID:   uuid.New(),
		Generation: 1,
		ExpiresAt:  time.Now().Add(time.Hour).UTC(),
		CreatedAt:  time.Now().UTC(),
	}))
}

// TestRotatePassphrase_Atomic covers the all-or-nothing OSP rotation against a
// real database: a failing token deletion must leave hash and blind index alone.
func TestRotatePassphrase_Atomic(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accounts := postgres.NewAccountRepository(db.DB)
	tokens := postgres.NewRefreshTokenRepository(db.DB)

	t.Run("success changes hash and blind index together and revokes tokens", func(t *testing.T) {
		acc := newIntegrationAccount(t, accounts, "ok")
		seedRefreshToken(t, tokens, acc.ID)
		oldIndex := *acc.PassphraseBlindIndex
		newIndex := "it-" + uuid.NewString()

		require.NoError(t, accounts.RotatePassphrase(ctx, acc.ID, "new-hash", newIndex))

		got, err := accounts.GetByID(ctx, acc.ID)
		require.NoError(t, err)
		assert.Equal(t, "new-hash", got.PassphraseHash)
		assert.Equal(t, newIndex, *got.PassphraseBlindIndex)
		old, err := accounts.GetByBlindIndex(ctx, oldIndex)
		require.NoError(t, err)
		assert.Nil(t, old)
		assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM refresh_tokens WHERE account_id = $1`, acc.ID))
	})

	t.Run("token deletion failure rolls everything back", func(t *testing.T) {
		acc := newIntegrationAccount(t, accounts, "fail")
		seedRefreshToken(t, tokens, acc.ID)
		oldHash, oldIndex := acc.PassphraseHash, *acc.PassphraseBlindIndex

		_, err := db.Pool.Exec(ctx, `
			CREATE FUNCTION fail_rt_delete() RETURNS trigger AS $$
			BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql;
			CREATE TRIGGER fail_rt_delete BEFORE DELETE ON refresh_tokens
			FOR EACH ROW EXECUTE FUNCTION fail_rt_delete();`)
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = db.Pool.Exec(ctx, `DROP TRIGGER fail_rt_delete ON refresh_tokens; DROP FUNCTION fail_rt_delete();`)
		})

		err = accounts.RotatePassphrase(ctx, acc.ID, "new-hash", "it-"+uuid.NewString())
		require.Error(t, err)

		got, err := accounts.GetByID(ctx, acc.ID)
		require.NoError(t, err)
		assert.Equal(t, oldHash, got.PassphraseHash)
		assert.Equal(t, oldIndex, *got.PassphraseBlindIndex)
		byOld, err := accounts.GetByBlindIndex(ctx, oldIndex)
		require.NoError(t, err)
		require.NotNil(t, byOld, "old blind index must still resolve")
		assert.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM refresh_tokens WHERE account_id = $1`, acc.ID))
	})
}
