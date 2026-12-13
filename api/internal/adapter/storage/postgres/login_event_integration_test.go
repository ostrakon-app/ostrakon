//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

func TestLoginEventMetadata(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	accounts := postgres.NewAccountRepository(db.DB)
	events := postgres.NewLoginEventRepository(db.DB)
	account := newIntegrationAccount(t, accounts, "lemeta")

	linked := domain.NewLoginEvent(account.ID, domain.LoginEventOIDCLink, true, domain.ClientInfo{IP: "203.0.113.7"}).
		WithMetadata(map[string]string{"provider": "keycloak"})
	require.NoError(t, events.Create(ctx, linked))
	plain := domain.NewLoginEvent(account.ID, domain.LoginEventLogin, true, domain.ClientInfo{})
	require.NoError(t, events.Create(ctx, plain))

	got, err := events.ListByAccountID(ctx, account.ID, 10, nil)
	require.NoError(t, err)
	require.Len(t, got, 2)
	byID := map[string]*domain.LoginEvent{got[0].ID.String(): got[0], got[1].ID.String(): got[1]}
	assert.Equal(t, domain.LoginEventOIDCLink, byID[linked.ID.String()].EventType)
	assert.Equal(t, map[string]string{"provider": "keycloak"}, byID[linked.ID.String()].Metadata)
	assert.Nil(t, byID[plain.ID.String()].Metadata)
	assert.Equal(t, 1, countRows(t, db.Pool, `SELECT count(*) FROM login_events WHERE account_id = $1 AND metadata IS NULL`, account.ID))
}

func TestMigration048(t *testing.T) {
	db := testhelpers.NewTestDBAt(t, 47)
	ctx := context.Background()

	require.NoError(t, db.DB.MigrateTo(48))
	require.NoError(t, db.DB.MigrateTo(47), "down")
	require.NoError(t, db.DB.MigrateTo(48), "up again")

	accounts := postgres.NewAccountRepository(db.DB)
	account := newIntegrationAccount(t, accounts, "mig048")
	insert := func(subject string) error {
		_, err := db.Pool.Exec(ctx,
			`INSERT INTO auth_identities (account_id, provider, issuer, subject) VALUES ($1, 'keycloak', 'https://idp.example', $2)`,
			account.ID, subject)
		return err
	}
	require.NoError(t, insert("sub-1"))
	err := insert("sub-2")
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr))
	assert.Equal(t, "23505", pgErr.Code)
	assert.Equal(t, "auth_identities_account_provider_key", pgErr.ConstraintName)

	_, err = db.Pool.Exec(ctx,
		`INSERT INTO login_events (id, account_id, event_type, success) VALUES (gen_random_uuid(), $1, 'bogus', true)`, account.ID)
	require.Error(t, err)

	// Down removes the oidc events and restores the old check.
	_, err = db.Pool.Exec(ctx,
		`INSERT INTO login_events (id, account_id, event_type, success, metadata) VALUES (gen_random_uuid(), $1, 'oidc_login', true, '{"provider":"keycloak"}')`, account.ID)
	require.NoError(t, err)
	require.NoError(t, db.DB.MigrateTo(47))
	assert.Equal(t, 0, countRows(t, db.Pool, `SELECT count(*) FROM login_events WHERE event_type = 'oidc_login'`))
}
