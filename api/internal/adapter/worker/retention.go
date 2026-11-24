package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// RetentionWorker handles cleanup of expired data
type RetentionWorker struct {
	eventRepo             port.EventRepository
	refreshTokenRepo      port.RefreshTokenRepository
	sessionRepo           port.SessionRepository
	tenantInvitationRepo  port.TenantInvitationRepository
	triggerInvitationRepo port.TriggerInvitationRepository
	interval              time.Duration
	wg                    sync.WaitGroup
	ctx                   context.Context
	cancel                context.CancelFunc
}

// NewRetentionWorker creates a new retention worker
func NewRetentionWorker(
	eventRepo port.EventRepository,
	refreshTokenRepo port.RefreshTokenRepository,
	interval time.Duration,
) *RetentionWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &RetentionWorker{
		eventRepo:        eventRepo,
		refreshTokenRepo: refreshTokenRepo,
		interval:         interval,
		ctx:              ctx,
		cancel:           cancel,
	}
}

// WithTenantInvitationRepo adds tenant invitation cleanup
func (w *RetentionWorker) WithTenantInvitationRepo(repo port.TenantInvitationRepository) *RetentionWorker {
	w.tenantInvitationRepo = repo
	return w
}

// WithTriggerInvitationRepo adds trigger invitation cleanup
func (w *RetentionWorker) WithTriggerInvitationRepo(repo port.TriggerInvitationRepository) *RetentionWorker {
	w.triggerInvitationRepo = repo
	return w
}

// WithSessionRepo adds expired/revoked session cleanup
func (w *RetentionWorker) WithSessionRepo(repo port.SessionRepository) *RetentionWorker {
	w.sessionRepo = repo
	return w
}

// Start starts the retention worker
func (w *RetentionWorker) Start() {
	w.wg.Add(1)
	go w.run()
	slog.Info("retention worker started", "interval", w.interval)
}

// Stop stops the retention worker and waits for the run in flight to give up:
// its queries share the worker context, so they abort on cancel. The deletes
// are idempotent, the next start resumes.
func (w *RetentionWorker) Stop() {
	w.cancel()
	w.wg.Wait()
	slog.Info("retention worker stopped")
}

// run restarts the loop after a panic with exponential backoff, up to
// maxRestarts, and returns when the worker is stopped.
func (w *RetentionWorker) run() {
	defer w.wg.Done()

	const maxRestarts = 5
	const baseBackoff = 1 * time.Second

	for restartCount := 0; ; restartCount++ {
		if !w.runProtected(restartCount) {
			return
		}
		if restartCount >= maxRestarts {
			slog.Error("retention worker exceeded max restarts, not restarting",
				"max_restarts", maxRestarts)
			return
		}

		backoff := baseBackoff * time.Duration(1<<restartCount) // 1s, 2s, 4s, 8s, 16s
		slog.Info("restarting retention worker after backoff",
			"backoff", backoff, "restart_count", restartCount+1)
		select {
		case <-time.After(backoff):
		case <-w.ctx.Done():
			return
		}
	}
}

// runProtected runs the loop and reports whether it panicked.
func (w *RetentionWorker) runProtected(restartCount int) (panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("retention worker panicked", "panic", r, "restart_count", restartCount)
			panicked = true
		}
	}()

	w.runLoop()
	return false
}

func (w *RetentionWorker) runLoop() {
	// Run immediately on start
	w.cleanup()

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.cleanup()
		case <-w.ctx.Done():
			return
		}
	}
}

func (w *RetentionWorker) cleanup() {
	ctx, cancel := context.WithTimeout(w.ctx, 5*time.Minute)
	defer cancel()

	// Delete expired events
	eventsDeleted, err := w.eventRepo.DeleteExpired(ctx)
	if err != nil {
		slog.Error("failed to delete expired events", "error", err)
	} else if eventsDeleted > 0 {
		slog.Info("deleted expired events", "count", eventsDeleted)
	}

	// Delete expired refresh tokens
	tokensDeleted, err := w.refreshTokenRepo.DeleteExpired(ctx)
	if err != nil {
		slog.Error("failed to delete expired refresh tokens", "error", err)
	} else if tokensDeleted > 0 {
		slog.Info("deleted expired refresh tokens", "count", tokensDeleted)
	}

	// Delete old rotated tokens (kept for 24h reuse detection window)
	rotatedDeleted, err := w.refreshTokenRepo.DeleteOldRotated(ctx)
	if err != nil {
		slog.Error("failed to delete old rotated tokens", "error", err)
	} else if rotatedDeleted > 0 {
		slog.Info("deleted old rotated tokens", "count", rotatedDeleted)
	}

	// Delete expired tenant invitations
	if w.tenantInvitationRepo != nil {
		tenantInvitationsDeleted, err := w.tenantInvitationRepo.DeleteExpired(ctx)
		if err != nil {
			slog.Error("failed to delete expired tenant invitations", "error", err)
		} else {
			slog.Info("deleted expired tenant invitations", "count", tenantInvitationsDeleted)
		}
	}

	// Delete expired trigger invitations
	if w.triggerInvitationRepo != nil {
		triggerInvitationsDeleted, err := w.triggerInvitationRepo.DeleteExpired(ctx)
		if err != nil {
			slog.Error("failed to delete expired trigger invitations", "error", err)
		} else if triggerInvitationsDeleted > 0 {
			slog.Info("deleted expired trigger invitations", "count", triggerInvitationsDeleted)
		}
	}

	// Delete expired and long-revoked sessions
	if w.sessionRepo != nil {
		sessionsDeleted, err := w.sessionRepo.DeleteExpired(ctx)
		if err != nil {
			slog.Error("failed to delete expired sessions", "error", err)
		} else if sessionsDeleted > 0 {
			slog.Info("deleted expired sessions", "count", sessionsDeleted)
		}
	}
}
