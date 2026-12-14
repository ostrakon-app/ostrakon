//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
	"github.com/ostrakon-app/ostrakon/api/migrations"
)

// TestSessionFamilyBackfill covers 028. The migration runs before any test data
// exists, so its file is replayed here against legacy rows.
func TestSessionFamilyBackfill(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	refreshTokenRepo := postgres.NewRefreshTokenRepository(db.DB)

	backfill, err := migrations.FS.ReadFile("028_backfill_session_family_id.up.sql")
	require.NoError(t, err)

	account := newIntegrationAccount(t, accountRepo, "backfill")
	other := newIntegrationAccount(t, accountRepo, "backfill-other")

	// Legacy sessions carry a NULL family: the API writes NULL for uuid.Nil.
	insertSession := func(hash string) uuid.UUID {
		id := uuid.New()
		_, err := db.Pool.Exec(ctx, `
			INSERT INTO sessions (id, account_id, refresh_token_hash, user_agent, expires_at)
			VALUES ($1, $2, $3, 'ua', NOW() + INTERVAL '1 hour')`, id, account.ID, hash)
		require.NoError(t, err)
		return id
	}
	insertToken := func(accountID uuid.UUID, hash string, family uuid.UUID, generation int) {
		token := domain.NewRefreshToken(accountID, hash, time.Now().Add(time.Hour))
		token.FamilyID = family
		token.Generation = generation
		require.NoError(t, refreshTokenRepo.Create(ctx, token))
	}
	familyOf := func(id uuid.UUID) uuid.UUID {
		var family uuid.UUID
		require.NoError(t, db.Pool.QueryRow(ctx, `SELECT family_id FROM sessions WHERE id = $1`, id).Scan(&family))
		return family
	}

	liveFamily := uuid.New()
	insertToken(account.ID, "hash-live", liveFamily, 0)
	live := insertSession("hash-live")

	// Two rows share the hash: the highest generation is the current token.
	currentFamily := uuid.New()
	insertToken(account.ID, "hash-multi", uuid.New(), 1)
	insertToken(account.ID, "hash-multi", currentFamily, 4)
	multi := insertSession("hash-multi")

	// The same hash on another account must not leak its family across accounts.
	foreignFamily := uuid.New()
	insertToken(other.ID, "hash-foreign", foreignFamily, 0)
	foreign := insertSession("hash-foreign")

	// No token row at all: the session still gets a family of its own.
	orphan := insertSession("hash-gone")

	_, err = db.Pool.Exec(ctx, string(backfill))
	require.NoError(t, err)

	assert.Equal(t, liveFamily, familyOf(live))
	assert.Equal(t, currentFamily, familyOf(multi))
	assert.NotEqual(t, foreignFamily, familyOf(foreign))
	assert.NotEqual(t, uuid.Nil, familyOf(foreign))
	assert.NotEqual(t, uuid.Nil, familyOf(orphan))

	// Replaying the file is a no-op: families already assigned are kept.
	orphanFamily := familyOf(orphan)
	_, err = db.Pool.Exec(ctx, string(backfill))
	require.NoError(t, err)
	assert.Equal(t, liveFamily, familyOf(live))
	assert.Equal(t, orphanFamily, familyOf(orphan))
}

// TestSessionRevocationReturnsFamilies covers the family ids the revoking
// statements return, which the API uses to deny the access tokens of those
// sessions.
func TestSessionRevocationReturnsFamilies(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	accountRepo := postgres.NewAccountRepository(db.DB)
	sessionRepo := postgres.NewSessionRepository(db.DB)
	refreshTokenRepo := postgres.NewRefreshTokenRepository(db.DB)

	account := newIntegrationAccount(t, accountRepo, "revoke-families")
	other := newIntegrationAccount(t, accountRepo, "revoke-families-other")

	newSession := func(accountID, family uuid.UUID, hash string) *domain.Session {
		session := domain.NewSession(accountID, family, hash, domain.ClientInfo{UserAgent: "ua"}, time.Now().Add(time.Hour))
		require.NoError(t, sessionRepo.Create(ctx, session))
		return session
	}

	t.Run("RevokeByAccountID returns the families of the active sessions only", func(t *testing.T) {
		first, second, revoked := uuid.New(), uuid.New(), uuid.New()
		newSession(account.ID, first, "acc-hash-1")
		newSession(account.ID, second, "acc-hash-2")
		already := newSession(account.ID, revoked, "acc-hash-3")
		require.NoError(t, sessionRepo.RevokeByFamilyID(ctx, already.FamilyID))
		// A legacy session has a NULL family: it must not break the scan.
		newSession(account.ID, uuid.Nil, "acc-hash-null")
		newSession(other.ID, uuid.New(), "acc-hash-other")

		families, err := sessionRepo.RevokeByAccountID(ctx, account.ID)
		require.NoError(t, err)

		assert.ElementsMatch(t, []uuid.UUID{first, second}, families)

		again, err := sessionRepo.RevokeByAccountID(ctx, account.ID)
		require.NoError(t, err)
		assert.Empty(t, again, "nothing is left to revoke")
	})

	t.Run("RevokeByRefreshTokenHash returns the family of the active session", func(t *testing.T) {
		family := uuid.New()
		newSession(account.ID, family, "hash-active")
		other := newSession(account.ID, uuid.New(), "hash-revoked")
		require.NoError(t, sessionRepo.RevokeByFamilyID(ctx, other.FamilyID))

		families, err := sessionRepo.RevokeByRefreshTokenHash(ctx, "hash-active")
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{family}, families)

		families, err = sessionRepo.RevokeByRefreshTokenHash(ctx, "hash-revoked")
		require.NoError(t, err)
		assert.Empty(t, families)

		families, err = sessionRepo.RevokeByRefreshTokenHash(ctx, "hash-unknown")
		require.NoError(t, err)
		assert.Empty(t, families)
	})

	t.Run("RefreshTokenRepository.DeleteByAccountID returns each deleted family once", func(t *testing.T) {
		family := uuid.New()
		insert := func(accountID uuid.UUID, hash string, family uuid.UUID, generation int) {
			token := domain.NewRefreshToken(accountID, hash, time.Now().Add(time.Hour))
			token.FamilyID = family
			token.Generation = generation
			require.NoError(t, refreshTokenRepo.Create(ctx, token))
		}
		// Two generations of one family, a second family, and another account's.
		secondFamily, foreign := uuid.New(), uuid.New()
		insert(account.ID, "rt-1", family, 0)
		insert(account.ID, "rt-2", family, 1)
		insert(account.ID, "rt-3", secondFamily, 0)
		insert(other.ID, "rt-other", foreign, 0)

		families, err := refreshTokenRepo.DeleteByAccountID(ctx, account.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []uuid.UUID{family, secondFamily}, families)

		kept, err := refreshTokenRepo.GetByHash(ctx, "rt-other")
		require.NoError(t, err)
		assert.NotNil(t, kept, "another account's token is untouched")
	})
}
