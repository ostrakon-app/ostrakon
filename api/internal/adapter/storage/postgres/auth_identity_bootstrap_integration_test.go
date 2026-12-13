//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// TestAuthIdentityRepository_CreateAccountWithIdentity_NeverBootstraps checks that
// an SSO signup never makes an admin, even on an empty instance (the service
// refuses that case; the repository must not paper over it): the account keeps the
// plan it asked for.
func TestAuthIdentityRepository_CreateAccountWithIdentity_NeverBootstraps(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()
	identities := postgres.NewAuthIdentityRepository(db.DB)

	first := bootstrapCandidate()
	first.PasswordHash = nil
	require.NoError(t, identities.CreateAccountWithIdentity(ctx, first, factory.AuthIdentity(first.ID, "keycloak", "sub-first")))
	assert.Equal(t, domain.PlanFree, first.Plan)

	var stored domain.PlanTier
	require.NoError(t, db.Pool.QueryRow(ctx, `SELECT plan FROM accounts WHERE id = $1`, first.ID).Scan(&stored))
	assert.Equal(t, domain.PlanFree, stored)

	second := bootstrapCandidate()
	second.PasswordHash = nil
	require.NoError(t, identities.CreateAccountWithIdentity(ctx, second, factory.AuthIdentity(second.ID, "keycloak", "sub-second")))
	assert.Equal(t, domain.PlanFree, second.Plan)
}
