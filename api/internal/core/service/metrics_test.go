package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/factory"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

// metricValue reads one series of the default registry (0 when absent), so a
// test can assert the delta a call produced.
func metricValue(t *testing.T, name string, labels map[string]string) float64 {
	t.Helper()
	families, err := prometheus.DefaultGatherer.Gather()
	require.NoError(t, err)
	for _, f := range families {
		if f.GetName() != name {
			continue
		}
	next:
		for _, m := range f.GetMetric() {
			got := map[string]string{}
			for _, l := range m.GetLabel() {
				got[l.GetName()] = l.GetValue()
			}
			for k, v := range labels {
				if got[k] != v {
					continue next
				}
			}
			if m.GetCounter() != nil {
				return m.GetCounter().GetValue()
			}
		}
	}
	return 0
}

// delta runs fn and returns how much the series moved.
func delta(t *testing.T, name string, labels map[string]string, fn func()) float64 {
	t.Helper()
	before := metricValue(t, name, labels)
	fn()
	return metricValue(t, name, labels) - before
}

func TestAuthMetrics(t *testing.T) {
	ctx := context.Background()
	newSvc := func() *AuthService {
		accountRepo := mock.NewMockAccountRepository()
		return setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
	}

	t.Run("register", func(t *testing.T) {
		svc := newSvc()
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_register_total", map[string]string{"result": "ok"}, func() {
			_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
			require.NoError(t, err)
		}))
	})

	t.Run("register error", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		accountRepo.CreateErr = fmt.Errorf("db error")
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_register_total", map[string]string{"result": "error"}, func() {
			_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
			require.Error(t, err)
		}))
	})

	t.Run("login ok and bad credentials", func(t *testing.T) {
		svc := newSvc()
		_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_login_total", map[string]string{"result": "ok"}, func() {
			_, err := svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
			require.NoError(t, err)
		}))
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_login_total", map[string]string{"result": "bad_credentials"}, func() {
			_, err := svc.Login(ctx, "alice", "wrong-password-123", domain.ClientInfo{})
			require.ErrorIs(t, err, ErrInvalidCredentials)
		}))
	})

	t.Run("login error", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		_, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)
		accountRepo.GetByUsernameErr = fmt.Errorf("db down")

		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_login_total", map[string]string{"result": "error"}, func() {
			_, err := svc.Login(ctx, "alice", testPassword, domain.ClientInfo{})
			require.Error(t, err)
		}))
	})

	t.Run("refresh ok, invalid and expired", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		refreshRepo := mock.NewMockRefreshTokenRepository()
		svc := setupAuthService(accountRepo, refreshRepo)
		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_refresh_total", map[string]string{"result": "ok"}, func() {
			_, err := svc.Refresh(ctx, reg.RefreshToken)
			require.NoError(t, err)
		}))
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_refresh_total", map[string]string{"result": "invalid"}, func() {
			_, err := svc.Refresh(ctx, "unknown-token")
			require.ErrorIs(t, err, ErrInvalidRefreshToken)
		}))

		token, hash, err := GenerateRefreshToken()
		require.NoError(t, err)
		account := factory.ValidAccount()
		require.NoError(t, accountRepo.Create(ctx, account))
		require.NoError(t, refreshRepo.Create(ctx, domain.NewRefreshToken(account.ID, hash, time.Now().Add(-time.Hour))))
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_refresh_total", map[string]string{"result": "expired"}, func() {
			_, err := svc.Refresh(ctx, token)
			require.ErrorIs(t, err, ErrInvalidRefreshToken)
		}))
	})

	t.Run("refresh reuse", func(t *testing.T) {
		svc := newSvc()
		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)
		_, err = svc.Refresh(ctx, reg.RefreshToken)
		require.NoError(t, err)

		// The test config has no grace window: replaying the rotated token is reuse.
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_refresh_total", map[string]string{"result": "reuse"}, func() {
			_, err := svc.Refresh(ctx, reg.RefreshToken)
			require.ErrorIs(t, err, ErrRefreshTokenReuse)
		}))
	})

	t.Run("logout-all", func(t *testing.T) {
		svc := newSvc()
		reg, err := svc.Register(ctx, "alice", "alice@example.com", testPassword, domain.ClientInfo{})
		require.NoError(t, err)

		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_logout_all_total", nil, func() {
			require.NoError(t, svc.LogoutAll(ctx, reg.AccountID, domain.ClientInfo{}))
		}))
	})

	t.Run("account deletion counts only accepted requests", func(t *testing.T) {
		accountRepo := mock.NewMockAccountRepository()
		svc := setupAuthService(accountRepo, mock.NewMockRefreshTokenRepository())
		account := storeAccountWithPassword(t, accountRepo, svc, "valid-password-123")

		assert.Equal(t, 0.0, delta(t, "ostrakon_auth_account_deleted_total", nil, func() {
			require.ErrorIs(t, svc.DeleteAccount(ctx, account.ID, "wrong-password-123", "", false), ErrInvalidCredentials)
		}))
		assert.Equal(t, 1.0, delta(t, "ostrakon_auth_account_deleted_total", nil, func() {
			require.NoError(t, svc.DeleteAccount(ctx, account.ID, "valid-password-123", "", false))
		}))
	})
}

func TestQuotaRejectionMetrics(t *testing.T) {
	t.Run("public events count refused events of a batch", func(t *testing.T) {
		f := newAuthIngestQuotaFixture(t)
		caller := jwtCtxStranger()

		labels := map[string]string{"plan": "unknown", "kind": "public_events"}
		got := delta(t, "ostrakon_quota_rejections_total", labels, func() {
			_, err := f.svc.IngestBatch(caller.ctx, caller.id, f.trigger.ID, batchOf(5), domain.AuthTypeJWT, IngestOptions{})
			require.NoError(t, err)
		})
		assert.Equal(t, float64(5-publicQuotaLimit), got, "3 of the 5 events do not fit")

		got = delta(t, "ostrakon_quota_rejections_total", labels, func() {
			err := f.svc.Ingest(caller.ctx, caller.id, f.trigger.ID, nil, domain.AuthTypeJWT, IngestOptions{})
			require.ErrorIs(t, err, ErrQuotaExceeded)
		})
		assert.Equal(t, 1.0, got)
	})

	t.Run("trigger limit carries the plan", func(t *testing.T) {
		triggerRepo := mock.NewMockTriggerRepository()
		accountRepo := mock.NewMockAccountRepository()
		svc := setupTriggerService(triggerRepo, accountRepo)
		account := seedAccount(accountRepo, domain.PlanFree)
		for i := 0; i < 5; i++ {
			tr := factory.ValidTrigger(account.ID)
			tr.Name = fmt.Sprintf("trigger-%d", i)
			require.NoError(t, triggerRepo.Create(context.Background(), tr))
		}

		got := delta(t, "ostrakon_quota_rejections_total", map[string]string{"plan": "free", "kind": "triggers"}, func() {
			_, err := svc.Create(context.Background(), account.ID, nil, "one-too-many",
				nil, nil, nil, nil, nil, false, nil, nil, nil, nil)
			require.ErrorIs(t, err, ErrTriggerLimitReached)
		})
		assert.Equal(t, 1.0, got)
	})
}

type strangerCaller struct {
	ctx context.Context
	id  uuid.UUID
}

func jwtCtxStranger() strangerCaller {
	id := uuid.New()
	return strangerCaller{ctx: jwtCtx(id), id: id}
}
