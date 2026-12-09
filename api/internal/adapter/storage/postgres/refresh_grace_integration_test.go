//go:build integration

package postgres_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/adapter/storage/postgres"
	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/testhelpers"
)

// TestRefreshReuseGrace covers two concurrent refreshes of the same token
// against a real database: the second (replayed) refresh gets an access token
// only, and the child issued by the first still refreshes afterwards.
func TestRefreshReuseGrace(t *testing.T) {
	db := testhelpers.NewTestDB(t)
	ctx := context.Background()

	cfg := config.AuthConfig{
		JWTSecret:         "test-secret-key-for-testing-purposes-only",
		JWTExpiry:         15 * time.Minute,
		RefreshExpiry:     time.Hour,
		RefreshReuseGrace: 10 * time.Second,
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

	reg, err := svc.Register(ctx, "graceuser", "grace@example.test", "correct-horse-battery", domain.ClientInfo{})
	require.NoError(t, err)
	login, err := svc.Login(ctx, reg.Username, "correct-horse-battery", domain.ClientInfo{UserAgent: "ua"})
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

	// Concurrent refreshes of one token: the conditional rotation lets exactly
	// one win, the others are served by the grace and nothing is revoked.
	const n = 6
	contested := third.RefreshToken
	results := make([]*service.LoginResult, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = svc.Refresh(ctx, contested)
		}(i)
	}
	close(start)
	wg.Wait()

	winners := 0
	var winner string
	for i := range results {
		require.NoError(t, errs[i])
		if results[i].RefreshToken != "" {
			winners++
			winner = results[i].RefreshToken
		}
	}
	assert.Equal(t, 1, winners)
	after, err := svc.Refresh(ctx, winner)
	require.NoError(t, err)
	assert.NotEmpty(t, after.RefreshToken)
}
