package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// setupGraceService wires the auth service with session tracking and the
// refresh reuse grace enabled.
func setupGraceService() (*AuthService, *mock.MockRefreshTokenRepository, *mock.MockSessionRepository) {
	accountRepo := mock.NewMockAccountRepository()
	refreshTokenRepo := mock.NewMockRefreshTokenRepository()
	sessionRepo := mock.NewMockSessionRepository().WithRefreshTokens(refreshTokenRepo)

	cfg := testAuthConfig()
	cfg.RefreshReuseGrace = 10 * time.Second
	svc := NewAuthService(accountRepo, refreshTokenRepo, NewJWTService(cfg), cfg)
	svc.WithSessionService(NewSessionService(sessionRepo))
	return svc, refreshTokenRepo, sessionRepo
}

// rotateOnce logs in and refreshes once, returning the original token, its
// rotated row and the first refresh result (which carries the child).
func rotateOnce(t *testing.T, svc *AuthService, repo *mock.MockRefreshTokenRepository) (string, *domain.RefreshToken, *LoginResult) {
	t.Helper()
	ctx := context.Background()
	_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	login, err := svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	first, err := svc.Refresh(ctx, login.RefreshToken)
	require.NoError(t, err)
	old, err := repo.GetByHash(ctx, HashSHA256(login.RefreshToken))
	require.NoError(t, err)
	require.NotNil(t, old)
	require.True(t, old.IsRotated())
	return login.RefreshToken, old, first
}

func rotatedAgo(repo *mock.MockRefreshTokenRepository, rt *domain.RefreshToken, d time.Duration) {
	at := time.Now().Add(-d)
	repo.Mutate(rt.ID, func(t *domain.RefreshToken) { t.RotatedAt = &at })
}

func TestAuthService_RefreshReuseGrace(t *testing.T) {
	ctx := context.Background()

	t.Run("replay inside the window returns an access token only", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)

		result, err := svc.Refresh(ctx, oldToken)

		require.NoError(t, err)
		assert.NotEmpty(t, result.AccessToken)
		assert.Empty(t, result.RefreshToken, "the window never issues a refresh token")

		// Family intact: the child delivered by the first refresh still works.
		next, err := svc.Refresh(ctx, first.RefreshToken)
		require.NoError(t, err)
		assert.NotEmpty(t, next.RefreshToken)
	})

	t.Run("replay after the window revokes the family", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 11*time.Second)

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
		_, err = svc.Refresh(ctx, first.RefreshToken)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("replay inside the window with a rotated child revokes the family", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		// The child is itself used and rotated: the chain moved on.
		_, err := svc.Refresh(ctx, first.RefreshToken)
		require.NoError(t, err)

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})

	t.Run("replay inside the window with a revoked child revokes the family", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		child, err := repo.GetByHash(ctx, HashSHA256(first.RefreshToken))
		require.NoError(t, err)
		now := time.Now()
		repo.Mutate(child.ID, func(t *domain.RefreshToken) { t.RevokedAt = &now })

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})

	t.Run("replay inside the window with a revoked session is refused", func(t *testing.T) {
		svc, repo, sessionRepo := setupGraceService()
		oldToken, old, _ := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		require.NoError(t, sessionRepo.RevokeByFamilyID(ctx, old.FamilyID))

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken)
	})

	t.Run("grace of zero disables the window", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		svc.cfg.RefreshReuseGrace = 0
		oldToken, old, _ := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, time.Second)

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})
}

func TestAuthService_RefreshReuseGraceEdges(t *testing.T) {
	ctx := context.Background()

	t.Run("replay at 9s is still inside the window", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, _ := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 9*time.Second)

		result, err := svc.Refresh(ctx, oldToken)

		require.NoError(t, err)
		assert.Empty(t, result.RefreshToken)
	})

	t.Run("a future RotatedAt (clock skew) is not a grace", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, _ := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, -time.Hour)

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})

	t.Run("replay inside the window with an expired child revokes the family", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		child, err := repo.GetByHash(ctx, HashSHA256(first.RefreshToken))
		require.NoError(t, err)
		repo.Mutate(child.ID, func(t *domain.RefreshToken) { t.ExpiresAt = time.Now().Add(-time.Minute) })

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})

	t.Run("a token two generations back is reuse and revokes the family", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, first := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		// child -> grandchild: the replayed token is now N-2.
		second, err := svc.Refresh(ctx, first.RefreshToken)
		require.NoError(t, err)

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
		_, err = svc.Refresh(ctx, second.RefreshToken)
		assert.ErrorIs(t, err, ErrInvalidRefreshToken, "the family must be revoked")
	})

	t.Run("a child lookup error falls back to reuse detection", func(t *testing.T) {
		svc, repo, _ := setupGraceService()
		oldToken, old, _ := rotateOnce(t, svc, repo)
		rotatedAgo(repo, old, 2*time.Second)
		repo.GetByFamilyGenerationErr = assert.AnError

		result, err := svc.Refresh(ctx, oldToken)

		assert.Nil(t, result)
		assert.ErrorIs(t, err, ErrRefreshTokenReuse)
	})
}

// Two refreshes of the same token racing: exactly one rotation wins and stores
// a child, the other gets an access token only. Without an atomic rotation both
// create a child and fork the family.
func TestAuthService_ConcurrentRefreshDoesNotForkFamily(t *testing.T) {
	ctx := context.Background()
	svc, repo, _ := setupGraceService()
	_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	login, err := svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
	require.NoError(t, err)
	login0, err := repo.GetByHash(ctx, HashSHA256(login.RefreshToken))
	require.NoError(t, err)

	const n = 8
	results := make([]*LoginResult, n)
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			results[i], errs[i] = svc.Refresh(ctx, login.RefreshToken)
		}(i)
	}
	close(start)
	wg.Wait()

	var winners, graced int
	var childToken string
	for i := range results {
		require.NoError(t, errs[i], "no concurrent refresh may be refused or revoke the family")
		assert.NotEmpty(t, results[i].AccessToken)
		if results[i].RefreshToken != "" {
			winners++
			childToken = results[i].RefreshToken
		} else {
			graced++
		}
	}
	assert.Equal(t, 1, winners, "exactly one refresh rotates")
	assert.Equal(t, n-1, graced)

	child, err := repo.GetByFamilyGeneration(ctx, login0.FamilyID, login0.Generation+1)
	require.NoError(t, err)
	require.NotNil(t, child)
	assert.Equal(t, HashSHA256(childToken), child.TokenHash, "the only child is the winner's")

	next, err := svc.Refresh(ctx, childToken)
	require.NoError(t, err)
	assert.NotEmpty(t, next.RefreshToken)
}

func TestAuthService_RefreshReuseGraceKeepsSessionID(t *testing.T) {
	svc, repo, _ := setupGraceService()
	oldToken, old, _ := rotateOnce(t, svc, repo)
	rotatedAgo(repo, old, 2*time.Second)

	result, err := svc.Refresh(context.Background(), oldToken)

	require.NoError(t, err)
	claims, err := svc.jwtService.Validate(result.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, old.FamilyID, claims.SID)
}
