package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/config"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
	"github.com/ostrakon-app/ostrakon/api/internal/core/service"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func testCLIAuthConfig() config.AuthConfig {
	return config.AuthConfig{
		ArgonMemory:      1024,
		ArgonIterations:  1,
		ArgonParallelism: 1,
		ArgonSaltLength:  16,
		ArgonKeyLength:   32,
	}
}

// applyNoRevoke runs applySetCredentials without a session revoker.
func applyNoRevoke(ctx context.Context, repo port.AccountRepository, cfg config.AuthConfig, id, username, email, password string) (string, string, error) {
	res, err := applySetCredentials(ctx, repo, nil, cfg, id, username, email, password)
	if err != nil {
		return "", "", err
	}
	return res.Username, res.Email, nil
}

func TestSetCredentials_NoPasswordFlag(t *testing.T) {
	assert.Nil(t, setCredentialsCmd.Flags().Lookup("password"), "password must never be a CLI flag")
}

func TestReadPasswordFromInput_Stdin(t *testing.T) {
	t.Run("reads password and strips trailing newline only", func(t *testing.T) {
		var errOut bytes.Buffer
		pw, err := readPasswordFromInput(strings.NewReader("  my-secret-pass  \r\n"), &errOut)
		require.NoError(t, err)
		assert.Equal(t, "  my-secret-pass  ", pw)
	})

	t.Run("reads password without trailing newline", func(t *testing.T) {
		var errOut bytes.Buffer
		pw, err := readPasswordFromInput(strings.NewReader("my-secret-pass"), &errOut)
		require.NoError(t, err)
		assert.Equal(t, "my-secret-pass", pw)
	})

	t.Run("rejects empty stdin", func(t *testing.T) {
		var errOut bytes.Buffer
		_, err := readPasswordFromInput(strings.NewReader("\n"), &errOut)
		require.Error(t, err)
	})
}

func TestApplySetCredentials(t *testing.T) {
	ctx := context.Background()
	cfg := testCLIAuthConfig()

	t.Run("normalizes, hashes, and updates credentials", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		username, email, err := applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "  Alice_1 ", " Alice@Example.COM ", "correct-horse-battery")
		require.NoError(t, err)
		assert.Equal(t, "alice_1", username)
		assert.Equal(t, "alice@example.com", email)

		stored, err := repo.GetByID(ctx, acc.ID)
		require.NoError(t, err)
		require.NotNil(t, stored.Username)
		require.NotNil(t, stored.Email)
		require.NotNil(t, stored.PasswordHash)
		assert.Equal(t, "alice_1", *stored.Username)
		assert.Equal(t, "alice@example.com", *stored.Email)

		ok, err := service.VerifyArgon2("correct-horse-battery", *stored.PasswordHash, cfg)
		require.NoError(t, err)
		assert.True(t, ok)
	})

	t.Run("refuses a reserved username for another account", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		_, _, err := applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "Admin", "alice@example.com", "correct-horse-battery")
		assert.ErrorIs(t, err, domain.ErrUsernameReserved)
	})

	t.Run("keeps a reserved username the account already holds", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		reserved := "admin"
		acc.Username = &reserved
		require.NoError(t, repo.Create(ctx, acc))

		username, _, err := applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "Admin", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		assert.Equal(t, "admin", username)
	})

	t.Run("rejects uuid.Nil system account", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		_, _, err := applyNoRevoke(ctx, repo, cfg, uuid.Nil.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system account")
	})

	t.Run("rejects unknown account", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		_, _, err := applyNoRevoke(ctx, repo, cfg, uuid.New().String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("rejects invalid username, email, and short password", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		_, _, err := applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "a@b", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)

		_, _, err = applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "alice", "not-an-email", "correct-horse-battery")
		require.Error(t, err)

		_, _, err = applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "short")
		require.Error(t, err)
	})

	t.Run("reports duplicate username or email", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		repo.SetCredentialsErr = port.ErrUsernameTaken
		_, _, err := applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already taken")

		repo.SetCredentialsErr = port.ErrEmailTaken
		_, _, err = applyNoRevoke(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already taken")
	})
}

type revokeFixture struct {
	accounts  *mock.MockAccountRepository
	refresh   *mock.MockRefreshTokenRepository
	sessions  *mock.MockSessionRepository
	denylist  *mock.MockCredentialCache
	revoker   *sessionRevoker
	account   *domain.Account
	familyIDs []uuid.UUID
}

// newRevokeFixture builds an account holding two logged-in sessions.
func newRevokeFixture(t *testing.T) *revokeFixture {
	t.Helper()
	ctx := context.Background()
	f := &revokeFixture{
		accounts: mock.NewMockAccountRepository(),
		refresh:  mock.NewMockRefreshTokenRepository(),
		denylist: mock.NewMockCredentialCache(),
	}
	f.sessions = mock.NewMockSessionRepository().WithRefreshTokens(f.refresh)
	svc := service.NewSessionService(f.sessions).WithSessionDenylist(f.denylist, 15*time.Minute)
	f.revoker = &sessionRevoker{refreshTokens: f.refresh, sessions: svc}

	f.account = factory.ValidAccount()
	require.NoError(t, f.accounts.Create(ctx, f.account))

	for i := 0; i < 2; i++ {
		family := uuid.New()
		hash := "hash-" + family.String()
		expires := time.Now().Add(time.Hour)
		token := domain.NewRefreshToken(f.account.ID, hash, expires)
		token.FamilyID = family
		require.NoError(t, f.refresh.Create(ctx, token))
		require.NoError(t, f.sessions.Create(ctx, domain.NewSession(f.account.ID, family, hash, domain.ClientInfo{}, expires)))
		f.familyIDs = append(f.familyIDs, family)
	}
	return f
}

func (f *revokeFixture) deniedFamilies() []uuid.UUID {
	// A family known to both the session row and its refresh token is denied
	// twice by SessionService.RevokeAll; the set is what matters.
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, d := range f.denylist.DeniedSessions() {
		if !seen[d.SessionID] {
			seen[d.SessionID] = true
			out = append(out, d.SessionID)
		}
	}
	return out
}

func TestApplySetCredentials_RevokesSessions(t *testing.T) {
	ctx := context.Background()
	cfg := testCLIAuthConfig()

	t.Run("password set revokes tokens and sessions and denies families", func(t *testing.T) {
		f := newRevokeFixture(t)

		res, err := applySetCredentials(ctx, f.accounts, f.revoker, cfg, f.account.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		assert.True(t, res.Changed)
		require.NoError(t, res.Revoked.Err)
		assert.Equal(t, 2, res.Revoked.Sessions)
		assert.Equal(t, 2, res.Revoked.Families)

		active, err := f.sessions.ListActiveByAccountID(ctx, f.account.ID)
		require.NoError(t, err)
		assert.Empty(t, active)
		for _, family := range f.familyIDs {
			got, err := f.refresh.GetByFamilyGeneration(ctx, family, 0)
			require.NoError(t, err)
			assert.Nil(t, got, "refresh token must be deleted")
		}
		assert.ElementsMatch(t, f.familyIDs, f.deniedFamilies())
	})

	t.Run("unchanged credentials revoke nothing", func(t *testing.T) {
		f := newRevokeFixture(t)
		_, err := applySetCredentials(ctx, f.accounts, nil, cfg, f.account.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)

		// The account is already in the requested state: sessions must survive.
		res, err := applySetCredentials(ctx, f.accounts, f.revoker, cfg, f.account.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		assert.False(t, res.Changed)
		assert.Zero(t, res.Revoked.Sessions)

		active, err := f.sessions.ListActiveByAccountID(ctx, f.account.ID)
		require.NoError(t, err)
		assert.Len(t, active, 2)
		assert.Empty(t, f.deniedFamilies())
	})

	t.Run("redis down still revokes in the database", func(t *testing.T) {
		f := newRevokeFixture(t)
		f.denylist.DenySessionErr = errors.New("redis: connection refused")

		res, err := applySetCredentials(ctx, f.accounts, f.revoker, cfg, f.account.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		require.NoError(t, res.Revoked.Err)
		assert.Equal(t, 2, res.Revoked.Sessions)

		active, err := f.sessions.ListActiveByAccountID(ctx, f.account.ID)
		require.NoError(t, err)
		assert.Empty(t, active)
		assert.Empty(t, f.deniedFamilies())
	})

	t.Run("nil revoker keeps sessions", func(t *testing.T) {
		f := newRevokeFixture(t)
		res, err := applySetCredentials(ctx, f.accounts, nil, cfg, f.account.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		assert.True(t, res.Changed)

		active, err := f.sessions.ListActiveByAccountID(ctx, f.account.ID)
		require.NoError(t, err)
		assert.Len(t, active, 2)
	})
}

func TestSetCredentials_KeepSessionsFlag(t *testing.T) {
	assert.NotNil(t, setCredentialsCmd.Flags().Lookup("keep-sessions"))
}
