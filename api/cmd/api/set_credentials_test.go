package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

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

		username, email, err := applySetCredentials(ctx, repo, cfg, acc.ID.String(), "  Alice_1 ", " Alice@Example.COM ", "correct-horse-battery")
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

		_, _, err := applySetCredentials(ctx, repo, cfg, acc.ID.String(), "Admin", "alice@example.com", "correct-horse-battery")
		assert.ErrorIs(t, err, domain.ErrUsernameReserved)
	})

	t.Run("keeps a reserved username the account already holds", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		reserved := "admin"
		acc.Username = &reserved
		require.NoError(t, repo.Create(ctx, acc))

		username, _, err := applySetCredentials(ctx, repo, cfg, acc.ID.String(), "Admin", "alice@example.com", "correct-horse-battery")
		require.NoError(t, err)
		assert.Equal(t, "admin", username)
	})

	t.Run("rejects uuid.Nil system account", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		_, _, err := applySetCredentials(ctx, repo, cfg, uuid.Nil.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "system account")
	})

	t.Run("rejects unknown account", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		_, _, err := applySetCredentials(ctx, repo, cfg, uuid.New().String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not found")
	})

	t.Run("rejects invalid username, email, and short password", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		_, _, err := applySetCredentials(ctx, repo, cfg, acc.ID.String(), "a@b", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)

		_, _, err = applySetCredentials(ctx, repo, cfg, acc.ID.String(), "alice", "not-an-email", "correct-horse-battery")
		require.Error(t, err)

		_, _, err = applySetCredentials(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "short")
		require.Error(t, err)
	})

	t.Run("reports duplicate username or email", func(t *testing.T) {
		repo := mock.NewMockAccountRepository()
		acc := factory.ValidAccount()
		require.NoError(t, repo.Create(ctx, acc))

		repo.SetCredentialsErr = port.ErrUsernameTaken
		_, _, err := applySetCredentials(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already taken")

		repo.SetCredentialsErr = port.ErrEmailTaken
		_, _, err = applySetCredentials(ctx, repo, cfg, acc.ID.String(), "alice", "alice@example.com", "correct-horse-battery")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "already taken")
	})
}
