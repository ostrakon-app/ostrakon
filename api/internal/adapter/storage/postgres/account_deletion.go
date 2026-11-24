package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

// WithEventChunkSize overrides how many events one purge transaction removes.
func (r *AccountRepository) WithEventChunkSize(n int) *AccountRepository {
	if n > 0 {
		r.eventChunk = n
	}
	return r
}

// WithAfterEventChunk registers a callback run after each committed event chunk
// of a purge, with the number of events it removed. Test seam: it lets a test
// interrupt a purge between two chunks.
func (r *AccountRepository) WithAfterEventChunk(fn func(deleted int64)) *AccountRepository {
	r.afterEventChunk = fn
	return r
}

// RequestDeletion marks the account as being deleted and cuts its access, in one
// short transaction. The data purge itself is PurgeAccount's job.
//
// It refuses with ErrSharedTenantOwned, changing nothing, when the account owns
// a tenant that still has other members. Otherwise it stamps
// deletion_requested_at (kept as is when already set, so a retry is harmless)
// and deletes the refresh tokens, sessions and API keys: nothing can log in,
// refresh or call the API afterwards.
func (r *AccountRepository) RequestDeletion(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin account deletion request: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockOwnedTenantsRefuseShared(ctx, tx, id); err != nil {
		return err
	}

	// Open invitations would let a third party join a tenant that is about to be
	// destroyed: a join already past the lock above either made the check refuse,
	// or waits for this transaction and then finds no invitation. A join that
	// read its invitation earlier but inserts later is caught by the purge's own
	// check.
	if _, err := tx.Exec(ctx, `
		DELETE FROM tenant_invitations
		WHERE tenant_id IN (SELECT id FROM tenants WHERE owner_id = $1)`, id); err != nil {
		return fmt.Errorf("failed to delete owned tenant invitations: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE accounts SET deletion_requested_at = COALESCE(deletion_requested_at, now())
		WHERE id = $1`, id); err != nil {
		return fmt.Errorf("failed to mark account for deletion: %w", err)
	}
	for _, stmt := range []string{
		`DELETE FROM refresh_tokens WHERE account_id = $1`,
		`DELETE FROM sessions WHERE account_id = $1`,
		`DELETE FROM api_keys WHERE account_id = $1`,
	} {
		if _, err := tx.Exec(ctx, stmt, id); err != nil {
			return fmt.Errorf("failed to revoke credentials: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit account deletion request: %w", err)
	}
	return nil
}

// ListPendingDeletion returns the accounts whose deletion was requested and not
// yet purged, oldest request first.
func (r *AccountRepository) ListPendingDeletion(ctx context.Context, limit int) ([]uuid.UUID, error) {
	rows, err := r.db.Pool.Query(ctx, `
		SELECT id FROM accounts
		WHERE deletion_requested_at IS NOT NULL
		ORDER BY deletion_requested_at
		LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to list accounts pending deletion: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan account pending deletion: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating accounts pending deletion: %w", err)
	}
	return ids, nil
}

// PurgeAccount erases the data of an account whose deletion was requested, in
// short transactions: the RESTRICT references, then the events chunk by chunk,
// then the rest of the cascade and the account row in one final transaction.
//
// It is resumable and idempotent: every step only deletes what is still there,
// so a purge interrupted at any point is simply run again. A session-level
// advisory lock, held on a dedicated connection for the whole purge, keeps two
// instances from purging the same account; if it is taken PurgeAccount returns
// false, nil. The lock dies with the connection, so a crashed instance never
// leaves an account stuck. It reports true when the purge ran to the end (or
// the account was already gone) and refuses, with false, an account that is not
// pending deletion.
func (r *AccountRepository) PurgeAccount(ctx context.Context, id uuid.UUID) (bool, error) {
	conn, err := r.db.Pool.Acquire(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to acquire purge connection: %w", err)
	}
	defer conn.Release()

	lockName := "account-purge:" + id.String()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtextextended($1, 0))`, lockName).Scan(&locked); err != nil {
		return false, fmt.Errorf("failed to lock account purge: %w", err)
	}
	if !locked {
		return false, nil
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtextextended($1, 0))`, lockName); err != nil {
			// A lock left on a pooled connection would block the next purge of
			// this account: drop the connection, which releases it.
			_ = conn.Conn().Close(unlockCtx)
		}
	}()

	var pending bool
	err = r.db.Pool.QueryRow(ctx, `SELECT deletion_requested_at IS NOT NULL FROM accounts WHERE id = $1`, id).Scan(&pending)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, nil // purged by a previous run
	}
	if err != nil {
		return false, fmt.Errorf("failed to read account deletion state: %w", err)
	}
	if !pending {
		return false, nil
	}

	// Each statement below is its own short transaction on the pool.
	if err := deleteAccountRestrictRows(ctx, r.db.Pool, id); err != nil {
		return false, err
	}

	triggerIDs, err := listAccountTriggerIDs(ctx, r.db.Pool, id)
	if err != nil {
		return false, err
	}
	for len(triggerIDs) > 0 {
		n, err := deleteEventChunk(ctx, r.db.Pool, triggerIDs, r.eventChunk)
		if err != nil {
			return false, err
		}
		if n == 0 {
			break
		}
		if r.afterEventChunk != nil {
			r.afterEventChunk(n)
		}
	}
	// Their hourly aggregate rows go with the next policy run at the latest; do it now.
	if err := refreshEventsHourly(ctx, r.db.Pool); err != nil {
		slog.Warn("events_hourly not refreshed after account purge", "account_id", id, "error", err)
	}

	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to begin account purge: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Re-run the ownership check under lock: a member who joined after the
	// request (an accept already in flight) must not lose their workspace. Abort
	// and leave the account pending for an operator to look at.
	if err := lockOwnedTenantsRefuseShared(ctx, tx, id); err != nil {
		if errors.Is(err, port.ErrSharedTenantOwned) {
			slog.Error("account purge aborted: an owned tenant gained members after the deletion request",
				"account_id", id)
		}
		return false, err
	}
	if err := deleteAccountOwnedRows(ctx, tx, id); err != nil {
		return false, err
	}
	// The account row cascades to refresh tokens, API keys, sessions, login
	// events, panes, tenant memberships and owned tenants.
	if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE id = $1 AND deletion_requested_at IS NOT NULL`, id); err != nil {
		return false, fmt.Errorf("failed to delete account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("failed to commit account purge: %w", err)
	}
	return true, nil
}

// The cascade of an account deletion, split into the steps the purge runs.
// Most rows reference accounts with ON DELETE CASCADE (triggers, API keys,
// refresh tokens, sessions, login events, panes, tenant memberships and owned
// tenants), but two references are RESTRICT and must be removed first:
// trigger_access.granted_by and trigger_invitations.created_by/used_by. Groups
// and tenant-owned triggers carry no foreign key on their polymorphic owner_id,
// so they are deleted explicitly instead of being left orphaned.

// deleteAccountRestrictRows removes the RESTRICT references: the final account
// DELETE would fail while these rows exist. subject_id is polymorphic (account
// or API key) and stores the account UUID in both cases.
func deleteAccountRestrictRows(ctx context.Context, q execer, id uuid.UUID) error {
	if _, err := q.Exec(ctx, `
		DELETE FROM trigger_access
		WHERE granted_by = $1 OR subject_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete trigger access grants: %w", err)
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM trigger_invitations
		WHERE created_by = $1 OR used_by = $1`, id); err != nil {
		return fmt.Errorf("failed to delete trigger invitations: %w", err)
	}
	return nil
}

// listAccountTriggerIDs returns the triggers about to disappear: those the
// account owns and those owned by the account's tenants (every owned tenant is
// solo and goes away too).
func listAccountTriggerIDs(ctx context.Context, q interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `
		SELECT id FROM triggers
		WHERE (owner_type = 'account' AND owner_id = $1)
		   OR (owner_type = 'tenant' AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1))`, id)
	if err != nil {
		return nil, fmt.Errorf("failed to list triggers to delete: %w", err)
	}
	defer rows.Close()

	var triggerIDs []uuid.UUID
	for rows.Next() {
		var triggerID uuid.UUID
		if err := rows.Scan(&triggerID); err != nil {
			return nil, fmt.Errorf("failed to scan trigger to delete: %w", err)
		}
		triggerIDs = append(triggerIDs, triggerID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to list triggers to delete: %w", err)
	}
	return triggerIDs, nil
}

// deleteAccountOwnedRows removes the triggers and groups owned by the account
// and by its tenants. The events are expected to be gone already (chunked); the
// trigger DELETE still cascades whatever is left, plus quotas, access grants,
// invitations and panes.
func deleteAccountOwnedRows(ctx context.Context, q execer, id uuid.UUID) error {
	// Rows owned by the account's tenants: no foreign key on owner_id, so the
	// tenant cascade would leave them orphaned. Shared tenants were refused at
	// request time, so every owned tenant is about to disappear.
	if _, err := q.Exec(ctx, `
		DELETE FROM triggers
		WHERE owner_type = 'tenant'
		  AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1)`, id); err != nil {
		return fmt.Errorf("failed to delete tenant triggers: %w", err)
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM groups
		WHERE owner_type = 'tenant'
		  AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1)`, id); err != nil {
		return fmt.Errorf("failed to delete tenant groups: %w", err)
	}

	// Account-owned triggers and groups. The account_id column is deliberately
	// not matched: tenant- and system-owned triggers keep the reserved system
	// account there, and matching it would delete rows the account does not own.
	if _, err := q.Exec(ctx, `
		DELETE FROM triggers
		WHERE owner_type = 'account' AND owner_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete triggers: %w", err)
	}
	if _, err := q.Exec(ctx, `
		DELETE FROM groups
		WHERE owner_type = 'account' AND owner_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete groups: %w", err)
	}
	return nil
}

// lockOwnedTenantsRefuseShared locks every tenant owned by the account, then
// returns ErrSharedTenantOwned if any of them has another member.
//
// An INSERT into tenant_members takes a FOR KEY SHARE lock on the tenant row,
// which conflicts with FOR UPDATE: a concurrent join either commits before this
// lock (and the check sees it) or waits for the transaction to end. Without the
// lock the check would be a time-of-check/time-of-use race.
func lockOwnedTenantsRefuseShared(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	tenantRows, err := tx.Query(ctx, `SELECT id FROM tenants WHERE owner_id = $1 FOR UPDATE`, id)
	if err != nil {
		return fmt.Errorf("failed to lock owned tenants: %w", err)
	}
	// Drain the rows: the lock is taken on read, the IDs themselves are not
	// needed. The rows must be closed before the next statement on this
	// connection.
	for tenantRows.Next() {
	}
	tenantRows.Close()
	if err := tenantRows.Err(); err != nil {
		return fmt.Errorf("failed to lock owned tenants: %w", err)
	}

	// Refuse to destroy a shared workspace: the owner must transfer or delete
	// the tenant first.
	var sharedTenant bool
	err = tx.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1
			FROM tenants t
			JOIN tenant_members m ON m.tenant_id = t.id
			WHERE t.owner_id = $1 AND m.account_id <> $1
		)`, id).Scan(&sharedTenant)
	if err != nil {
		return fmt.Errorf("failed to check tenant ownership: %w", err)
	}
	if sharedTenant {
		return port.ErrSharedTenantOwned
	}
	return nil
}
