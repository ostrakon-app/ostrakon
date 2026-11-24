package service

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/ostrakon-app/ostrakon/api/internal/buildinfo"
	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// timescaleVersionTTL bounds how often the extension version is read: it only
// changes on a database upgrade.
const timescaleVersionTTL = 5 * time.Minute

// SystemInfoService reports the build identity and database state of the
// running deployment.
type SystemInfoService struct {
	repo        port.SystemInfoRepository
	build       buildinfo.Info
	environment string
	edition     string
	plans       bool
	now         func() time.Time

	mu            sync.Mutex
	timescale     string
	timescaleAt   time.Time
	timescaleRead bool
}

// NewSystemInfoService creates a new SystemInfoService.
func NewSystemInfoService(repo port.SystemInfoRepository, build buildinfo.Info, environment string) *SystemInfoService {
	return &SystemInfoService{repo: repo, build: build, environment: environment, now: time.Now}
}

// WithEdition sets the edition and whether plan limits apply, both reported by Get.
func (s *SystemInfoService) WithEdition(edition string, plansEnabled bool) *SystemInfoService {
	s.edition = edition
	s.plans = plansEnabled
	return s
}

// Get returns the deployment info. A failing timescaledb lookup degrades to an
// empty version; a failing migration lookup is an error.
func (s *SystemInfoService) Get(ctx context.Context) (*domain.SystemInfo, error) {
	applied, dirty, err := s.repo.MigrationStatus(ctx)
	if err != nil {
		return nil, fmt.Errorf("systemInfo.Get: %w", err)
	}
	expected, err := s.repo.ExpectedMigration()
	if err != nil {
		return nil, fmt.Errorf("systemInfo.Get: %w", err)
	}

	return &domain.SystemInfo{
		Version:      s.build.Version,
		Commit:       s.build.Commit,
		BuildDate:    s.build.BuildDate,
		Environment:  s.environment,
		Edition:      s.edition,
		PlansEnabled: s.plans,
		Migration: domain.MigrationStatus{
			Applied:  applied,
			Expected: expected,
			Dirty:    dirty,
		},
		TimescaleDBVersion: s.timescaleVersion(ctx),
	}, nil
}

// timescaleVersion returns the cached extension version, refreshing it after
// the TTL. Failures are cached as "" for the TTL so a broken lookup is not
// retried on every request.
func (s *SystemInfoService) timescaleVersion(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.timescaleRead && s.now().Sub(s.timescaleAt) < timescaleVersionTTL {
		return s.timescale
	}

	version, err := s.repo.TimescaleDBVersion(ctx)
	if err != nil {
		slog.Warn("timescaledb version lookup failed", "error", err)
		version = ""
	}
	s.timescale = version
	s.timescaleAt = s.now()
	s.timescaleRead = true
	return version
}
