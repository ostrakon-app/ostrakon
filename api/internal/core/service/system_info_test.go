package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ostrakon-app/ostrakon/api/internal/buildinfo"
	"github.com/ostrakon-app/ostrakon/api/internal/testing/mock"
)

func newSystemInfoTestService(repo *mock.MockSystemInfoRepository) (*SystemInfoService, *time.Time) {
	svc := NewSystemInfoService(repo, buildinfo.Info{Version: "v1.2.3", Commit: "abc", BuildDate: "2026-11-18T00:00:00Z"}, "prod")
	clock := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return clock }
	return svc, &clock
}

func TestSystemInfoService_Get(t *testing.T) {
	t.Run("assembles build, environment and migration state", func(t *testing.T) {
		repo := mock.NewMockSystemInfoRepository()
		repo.Applied, repo.Expected, repo.Dirty, repo.Timescale = 41, 42, true, "2.24.0"
		svc, _ := newSystemInfoTestService(repo)

		info, err := svc.Get(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "v1.2.3", info.Version)
		assert.Equal(t, "abc", info.Commit)
		assert.Equal(t, "prod", info.Environment)
		assert.EqualValues(t, 41, info.Migration.Applied)
		assert.EqualValues(t, 42, info.Migration.Expected)
		assert.True(t, info.Migration.Dirty)
		assert.Equal(t, "2.24.0", info.TimescaleDBVersion)
	})

	t.Run("reports the edition and whether plans are enabled", func(t *testing.T) {
		svc, _ := newSystemInfoTestService(mock.NewMockSystemInfoRepository())
		svc.WithEdition("saas", true)

		info, err := svc.Get(context.Background())
		require.NoError(t, err)
		assert.Equal(t, "saas", info.Edition)
		assert.True(t, info.PlansEnabled)
	})

	t.Run("a migration lookup failure is an error", func(t *testing.T) {
		repo := mock.NewMockSystemInfoRepository()
		repo.MigrationStatusErr = errors.New("boom")
		svc, _ := newSystemInfoTestService(repo)

		_, err := svc.Get(context.Background())
		require.Error(t, err)
	})

	t.Run("a timescaledb failure degrades to an empty version", func(t *testing.T) {
		repo := mock.NewMockSystemInfoRepository()
		repo.TimescaleDBVersionErr = errors.New("boom")
		svc, _ := newSystemInfoTestService(repo)

		info, err := svc.Get(context.Background())
		require.NoError(t, err)
		assert.Empty(t, info.TimescaleDBVersion)
	})

	t.Run("timescaledb version is cached until the TTL expires", func(t *testing.T) {
		repo := mock.NewMockSystemInfoRepository()
		repo.Timescale = "2.24.0"
		svc, clock := newSystemInfoTestService(repo)

		for i := 0; i < 3; i++ {
			_, err := svc.Get(context.Background())
			require.NoError(t, err)
		}
		assert.Equal(t, 1, repo.TimescaleCalls)

		*clock = clock.Add(timescaleVersionTTL + time.Second)
		repo.Timescale = "2.25.0"
		info, err := svc.Get(context.Background())
		require.NoError(t, err)
		assert.Equal(t, 2, repo.TimescaleCalls)
		assert.Equal(t, "2.25.0", info.TimescaleDBVersion)
	})
}
