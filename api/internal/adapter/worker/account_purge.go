package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/hokanosekai/becounted/api/internal/core/port"
)

// purgeBatch bounds how many pending accounts one cycle picks up.
const purgeBatch = 50

// AccountPurgeWorker erases the data of accounts whose deletion was requested
// (AuthService.DeleteAccount cut their access and stamped them). The pending
// state lives in the database, so a restart resumes where the previous run
// stopped; the repository's advisory lock keeps several instances from purging
// the same account.
type AccountPurgeWorker struct {
	accountRepo port.AccountRepository
	interval    time.Duration
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

// NewAccountPurgeWorker creates a new account purge worker
func NewAccountPurgeWorker(accountRepo port.AccountRepository, interval time.Duration) *AccountPurgeWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &AccountPurgeWorker{
		accountRepo: accountRepo,
		interval:    interval,
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Start starts the purge worker
func (w *AccountPurgeWorker) Start() {
	w.wg.Add(1)
	go w.run()
	slog.Info("account purge worker started", "interval", w.interval)
}

// Stop stops the purge worker and waits for the purge in flight to give up. It
// leaves the account pending: the next run resumes it.
func (w *AccountPurgeWorker) Stop() {
	w.cancel()
	w.wg.Wait()
	slog.Info("account purge worker stopped")
}

func (w *AccountPurgeWorker) run() {
	defer w.wg.Done()

	// Run immediately on start: purges interrupted by a restart resume here.
	w.cycle()

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			w.cycle()
		case <-w.ctx.Done():
			return
		}
	}
}

// cycle purges the pending accounts one after the other. A panic or an error on
// one account is logged and the next cycle retries it.
func (w *AccountPurgeWorker) cycle() {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("account purge worker panicked", "panic", r)
		}
	}()

	ids, err := w.accountRepo.ListPendingDeletion(w.ctx, purgeBatch)
	if err != nil {
		if w.ctx.Err() == nil {
			slog.Error("failed to list accounts pending deletion", "error", err)
		}
		return
	}

	for _, id := range ids {
		if w.ctx.Err() != nil {
			return
		}
		purged, err := w.accountRepo.PurgeAccount(w.ctx, id)
		switch {
		case err != nil:
			if w.ctx.Err() == nil {
				slog.Error("failed to purge account", "error", err, "account_id", id)
			}
		case purged:
			slog.Info("account purged", "account_id", id)
		}
	}
}
