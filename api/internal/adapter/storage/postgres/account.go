package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
	"github.com/hoka/becounted/internal/core/port"
)

type AccountRepository struct {
	db *DB
}

func NewAccountRepository(db *DB) *AccountRepository {
	return &AccountRepository{db: db}
}

func (r *AccountRepository) Create(ctx context.Context, account *domain.Account) error {
	query := `
		INSERT INTO accounts (id, passphrase_hash, passphrase_blind_index, plan, created_at)
		VALUES ($1, $2, $3, $4, $5)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		account.ID,
		account.PassphraseHash,
		account.PassphraseBlindIndex,
		account.Plan,
		account.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create account: %w", err)
	}

	return nil
}

func (r *AccountRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	query := `
		SELECT id, passphrase_hash, passphrase_blind_index, plan, created_at
		FROM accounts
		WHERE id = $1
	`

	var account domain.Account
	err := r.db.Pool.QueryRow(ctx, query, id).Scan(
		&account.ID,
		&account.PassphraseHash,
		&account.PassphraseBlindIndex,
		&account.Plan,
		&account.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get account: %w", err)
	}

	return &account, nil
}

func (r *AccountRepository) GetByBlindIndex(ctx context.Context, blindIndex string) (*domain.Account, error) {
	query := `
		SELECT id, passphrase_hash, passphrase_blind_index, plan, created_at
		FROM accounts
		WHERE passphrase_blind_index = $1
	`

	var account domain.Account
	err := r.db.Pool.QueryRow(ctx, query, blindIndex).Scan(
		&account.ID,
		&account.PassphraseHash,
		&account.PassphraseBlindIndex,
		&account.Plan,
		&account.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get account by blind index: %w", err)
	}

	return &account, nil
}

func (r *AccountRepository) GetAll(ctx context.Context) ([]*domain.Account, error) {
	query := `
		SELECT id, passphrase_hash, passphrase_blind_index, plan, created_at
		FROM accounts
		ORDER BY created_at DESC
	`

	rows, err := r.db.Pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query accounts: %w", err)
	}
	defer rows.Close()

	var accounts []*domain.Account
	for rows.Next() {
		var account domain.Account
		err := rows.Scan(
			&account.ID,
			&account.PassphraseHash,
			&account.PassphraseBlindIndex,
			&account.Plan,
			&account.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan account: %w", err)
		}
		accounts = append(accounts, &account)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating accounts: %w", err)
	}

	return accounts, nil
}

func (r *AccountRepository) UpdatePlan(ctx context.Context, id uuid.UUID, plan domain.PlanTier) error {
	query := `UPDATE accounts SET plan = $1 WHERE id = $2`

	result, err := r.db.Pool.Exec(ctx, query, plan, id)
	if err != nil {
		return fmt.Errorf("failed to update plan: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

func (r *AccountRepository) UpdatePassphraseHash(ctx context.Context, id uuid.UUID, hash string, blindIndex *string) error {
	query := `UPDATE accounts SET passphrase_hash = $1, passphrase_blind_index = $2 WHERE id = $3`

	result, err := r.db.Pool.Exec(ctx, query, hash, blindIndex, id)
	if err != nil {
		return fmt.Errorf("failed to update passphrase: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

func (r *AccountRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM accounts WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete account: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

// deleteAccountEventChunk bounds the number of event rows removed per
// statement. Deleting a trigger cascades to its events, but an account with
// millions of events would do it all in one statement inside an HTTP request;
// chunking keeps each statement bounded.
const deleteAccountEventChunk = 10000

// deleteEventsInChunks removes the events of the given triggers in bounded
// statements inside tx. Shared by account and tenant deletion.
func deleteEventsInChunks(ctx context.Context, tx pgx.Tx, triggerIDs []uuid.UUID) error {
	for len(triggerIDs) > 0 {
		tag, err := tx.Exec(ctx, `
			DELETE FROM events e
			USING (
				SELECT trigger_id, time FROM events
				WHERE trigger_id = ANY($1)
				LIMIT $2
			) doomed
			WHERE e.trigger_id = doomed.trigger_id AND e.time = doomed.time`,
			triggerIDs, deleteAccountEventChunk)
		if err != nil {
			return fmt.Errorf("failed to delete events: %w", err)
		}
		if tag.RowsAffected() == 0 {
			break
		}
	}
	return nil
}

// DeleteAccount erases the account and everything it owns in one transaction.
//
// Most rows reference accounts with ON DELETE CASCADE (triggers, API keys,
// refresh tokens, sessions, login events, panes, tenant memberships and owned
// tenants), but two references are RESTRICT and must be removed first:
// trigger_access.granted_by and trigger_invitations.created_by/used_by. Groups
// and tenant-owned triggers carry no foreign key on their polymorphic owner_id,
// so they are deleted explicitly instead of being left orphaned.
func (r *AccountRepository) DeleteAccount(ctx context.Context, id uuid.UUID) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin account deletion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Lock every tenant owned by the account before checking its members. An
	// INSERT into tenant_members takes a FOR KEY SHARE lock on the tenant row,
	// which conflicts with FOR UPDATE: a concurrent join either commits before
	// this lock (and the check below sees it) or waits for this transaction to
	// end. Without the lock the check would be a time-of-check/time-of-use race.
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

	// RESTRICT references: the final account DELETE would fail while these
	// rows exist. subject_id is polymorphic (account or API key) and stores the
	// account UUID in both cases.
	if _, err := tx.Exec(ctx, `
		DELETE FROM trigger_access
		WHERE granted_by = $1 OR subject_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete trigger access grants: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM trigger_invitations
		WHERE created_by = $1 OR used_by = $1`, id); err != nil {
		return fmt.Errorf("failed to delete trigger invitations: %w", err)
	}

	// Triggers about to disappear: those the account owns and those owned by
	// the account's tenants (every owned tenant is solo and goes away too).
	triggerRows, err := tx.Query(ctx, `
		SELECT id FROM triggers
		WHERE (owner_type = 'account' AND owner_id = $1)
		   OR (owner_type = 'tenant' AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1))`, id)
	if err != nil {
		return fmt.Errorf("failed to list triggers to delete: %w", err)
	}
	var triggerIDs []uuid.UUID
	for triggerRows.Next() {
		var triggerID uuid.UUID
		if err := triggerRows.Scan(&triggerID); err != nil {
			triggerRows.Close()
			return fmt.Errorf("failed to scan trigger to delete: %w", err)
		}
		triggerIDs = append(triggerIDs, triggerID)
	}
	triggerRows.Close()
	if err := triggerRows.Err(); err != nil {
		return fmt.Errorf("failed to list triggers to delete: %w", err)
	}

	// Delete the events in bounded chunks before the triggers go. The final
	// trigger DELETE still cascades whatever is left (normally nothing).
	if err := deleteEventsInChunks(ctx, tx, triggerIDs); err != nil {
		return err
	}

	// Rows owned by the account's tenants: no foreign key on owner_id, so the
	// tenant cascade would leave them orphaned. Shared tenants were refused
	// above, so every owned tenant is about to disappear.
	if _, err := tx.Exec(ctx, `
		DELETE FROM triggers
		WHERE owner_type = 'tenant'
		  AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1)`, id); err != nil {
		return fmt.Errorf("failed to delete tenant triggers: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM groups
		WHERE owner_type = 'tenant'
		  AND owner_id IN (SELECT id FROM tenants WHERE owner_id = $1)`, id); err != nil {
		return fmt.Errorf("failed to delete tenant groups: %w", err)
	}

	// Account-owned triggers and groups. Deleting a trigger cascades to its
	// quotas, access grants, invitations and panes. The account_id column is
	// deliberately not matched: tenant- and system-owned triggers keep the
	// reserved system account there, and matching it would delete rows the
	// account does not own.
	if _, err := tx.Exec(ctx, `
		DELETE FROM triggers
		WHERE owner_type = 'account' AND owner_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete triggers: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM groups
		WHERE owner_type = 'account' AND owner_id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete groups: %w", err)
	}

	// The account row cascades to refresh tokens, API keys, sessions, login
	// events, panes, tenant memberships and owned tenants.
	if _, err := tx.Exec(ctx, `DELETE FROM accounts WHERE id = $1`, id); err != nil {
		return fmt.Errorf("failed to delete account: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit account deletion: %w", err)
	}

	return nil
}
