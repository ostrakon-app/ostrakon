//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/hoka/becounted/internal/adapter/storage/postgres"
	"github.com/hoka/becounted/internal/config"
	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/service"
	"github.com/hoka/becounted/internal/testing/testhelpers"
)

// TestRefreshReuseGrace covers two concurrent refreshes of the same token
// against a real database: the second (replayed) refresh gets an access token
// only, and the child issued by the first still refreshes afterwards.
func TestRefreshReuseGrace(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	cfg := config.AuthConfig{
		JWTSecret:         "test-secret-key-for-testing-purposes-only",
		OSPPepper:         "test-osp-pepper-at-least-32-characters",
		JWTExpiry:         15 * time.Minute,
		RefreshExpiry:     time.Hour,
		RefreshReuseGrace: 10 * time.Second,
		OSPLength:         16,
		ArgonMemory:       1024,
		ArgonIterations:   1,
		ArgonParallelism:  1,
		ArgonSaltLength:   16,
		ArgonKeyLength:    32,
	}
	svc := service.NewAuthService(
		postgres.NewAccountRepository(db.DB),
		postgres.NewRefreshTokenRepository(db.DB),
		service.NewJWTService(cfg),
		cfg,
	)
	svc.WithSessionService(service.NewSessionService(postgres.NewSessionRepository(db.DB)))

	reg, err := svc.Register(ctx, domain.ClientInfo{})
	require.NoError(t, err)
	login, err := svc.Login(ctx, reg.OSP, domain.ClientInfo{UserAgent: "ua"})
	require.NoError(t, err)

	// First refresh rotates the login token and yields the child.
	first, err := svc.Refresh(ctx, login.RefreshToken)
	require.NoError(t, err)
	require.NotEmpty(t, first.RefreshToken)

	// Second refresh with the old token: grace, access token only.
	second, err := svc.Refresh(ctx, login.RefreshToken)
	require.NoError(t, err)
	assert.NotEmpty(t, second.AccessToken)
	assert.Empty(t, second.RefreshToken)

	// The child from the first refresh is still valid: the family was kept.
	third, err := svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)
	assert.NotEmpty(t, third.RefreshToken)
}
