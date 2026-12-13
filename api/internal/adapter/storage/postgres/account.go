package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
	"github.com/ostrakon-app/ostrakon/api/internal/core/port"
)

var _ port.AccountRepository = (*AccountRepository)(nil)

// accountUniqueViolation maps a unique violation on an account identity index
// to its port sentinel. It returns nil for anything else.
func accountUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "idx_accounts_username_lower":
		return port.ErrUsernameTaken
	case "idx_accounts_email_lower":
		return port.ErrEmailTaken
	}
	return nil
}

type AccountRepository struct {
	db              *DB
	eventChunk      int
	afterEventChunk func(deleted int64)
}

func NewAccountRepository(db *DB) *AccountRepository {
	return &AccountRepository{db: db, eventChunk: deleteAccountEventChunk}
}

func (r *AccountRepository) Create(ctx context.Context, account *domain.Account) error {
	query := `
		INSERT INTO accounts (id, username, email, password_hash, plan, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		account.ID,
		account.Username,
		account.Email,
		account.PasswordHash,
		account.Plan,
		account.CreatedAt,
	)
	if err != nil {
		if mapped := accountUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to create account: %w", err)
	}

	return nil
}

// bootstrapLockKey is the transaction-level advisory lock that serializes the
// registrations racing to be the first account of an empty instance.
const bootstrapLockKey int64 = 0x6f73_7472_6b6e_0001

// CreateBootstrap inserts the account, as the admin when no account exists. The
// reserved system account (nil UUID, plan admin, no usable credential, created by
// migration 019 to own the Global Clicker) is not an account for this purpose.
// The emptiness check and the insert run in one transaction under an advisory lock:
// without it two concurrent registrations on an empty database would both see no
// account and both become admin. The lock is only taken while no account
// exists (checked first without it), so a running instance never contends.
func (r *AccountRepository) CreateBootstrap(ctx context.Context, account *domain.Account) error {
	var exists bool
	if err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id <> $1)`, uuid.Nil).Scan(&exists); err != nil {
		return fmt.Errorf("failed to check for accounts: %w", err)
	}
	if exists {
		return r.Create(ctx, account)
	}

	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin account creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	plan, err := bootstrapPlan(ctx, tx, account.Plan)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO accounts (id, username, email, password_hash, plan, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		account.ID, account.Username, account.Email, account.PasswordHash, plan, account.CreatedAt)
	if err != nil {
		if mapped := accountUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to create account: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit account creation: %w", err)
	}
	account.Plan = plan
	return nil
}

// bootstrapPlan returns the plan an account gets inside tx: admin when no account
// exists yet, else the requested plan. The advisory lock is only taken while no
// account exists, and the emptiness is read again after it, so concurrent first
// accounts yield exactly one admin. The lock is held until tx ends.
func bootstrapPlan(ctx context.Context, tx pgx.Tx, requested domain.PlanTier) (domain.PlanTier, error) {
	const anyAccount = `SELECT EXISTS (SELECT 1 FROM accounts WHERE id <> $1)`
	var exists bool
	if err := tx.QueryRow(ctx, anyAccount, uuid.Nil).Scan(&exists); err != nil {
		return "", fmt.Errorf("failed to check for accounts: %w", err)
	}
	if exists {
		return requested, nil
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, bootstrapLockKey); err != nil {
		return "", fmt.Errorf("failed to lock account bootstrap: %w", err)
	}
	// Read after the lock: a registration that held it first is committed and
	// visible now (READ COMMITTED sees it on this new statement).
	if err := tx.QueryRow(ctx, anyAccount, uuid.Nil).Scan(&exists); err != nil {
		return "", fmt.Errorf("failed to check for accounts: %w", err)
	}
	if !exists {
		return domain.PlanAdmin, nil
	}
	return requested, nil
}

// HasAccountOnPlans is a cheap EXISTS on accounts.plan, system account excluded.
func (r *AccountRepository) HasAccountOnPlans(ctx context.Context, plans []domain.PlanTier) (bool, error) {
	names := make([]string, len(plans))
	for i, p := range plans {
		names[i] = string(p)
	}
	var exists bool
	err := r.db.Pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM accounts WHERE id <> $1 AND plan::text = ANY($2))`,
		uuid.Nil, names).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check for accounts on plans: %w", err)
	}
	return exists, nil
}

func (r *AccountRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Account, error) {
	query := `
		SELECT id, username, email, password_hash, plan, created_at, deletion_requested_at, display_name
		FROM accounts
		WHERE id = $1
	`

	var account domain.Account
	err := r.db.Pool.QueryRow(ctx, query, id).Scan(
		&account.ID,
		&account.Username,
		&account.Email,
		&account.PasswordHash,
		&account.Plan,
		&account.CreatedAt,
		&account.DeletionRequestedAt,
		&account.DisplayName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get account: %w", err)
	}

	return &account, nil
}

func (r *AccountRepository) GetByUsername(ctx context.Context, username string) (*domain.Account, error) {
	query := `
		SELECT id, username, email, password_hash, plan, created_at, deletion_requested_at, display_name
		FROM accounts
		WHERE LOWER(username) = LOWER($1)
	`

	var account domain.Account
	err := r.db.Pool.QueryRow(ctx, query, username).Scan(
		&account.ID,
		&account.Username,
		&account.Email,
		&account.PasswordHash,
		&account.Plan,
		&account.CreatedAt,
		&account.DeletionRequestedAt,
		&account.DisplayName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get account by username: %w", err)
	}

	return &account, nil
}

func (r *AccountRepository) GetByEmail(ctx context.Context, email string) (*domain.Account, error) {
	query := `
		SELECT id, username, email, password_hash, plan, created_at, deletion_requested_at, display_name
		FROM accounts
		WHERE LOWER(email) = LOWER($1)
	`

	var account domain.Account
	err := r.db.Pool.QueryRow(ctx, query, email).Scan(
		&account.ID,
		&account.Username,
		&account.Email,
		&account.PasswordHash,
		&account.Plan,
		&account.CreatedAt,
		&account.DeletionRequestedAt,
		&account.DisplayName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get account by email: %w", err)
	}

	return &account, nil
}

func (r *AccountRepository) GetAll(ctx context.Context) ([]*domain.Account, error) {
	query := `
		SELECT id, username, email, password_hash, plan, created_at, deletion_requested_at, display_name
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
			&account.Username,
			&account.Email,
			&account.PasswordHash,
			&account.Plan,
			&account.CreatedAt,
			&account.DeletionRequestedAt,
			&account.DisplayName,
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

func (r *AccountRepository) UpdatePasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	query := `UPDATE accounts SET password_hash = $1 WHERE id = $2`

	result, err := r.db.Pool.Exec(ctx, query, hash, id)
	if err != nil {
		return fmt.Errorf("failed to update password hash: %w", err)
	}

	if result.RowsAffected() == 0 {
		return nil
	}

	return nil
}

// SetFirstPasswordHash sets password_hash only when it is NULL or empty (no
// password, as domain.Account.HasPassword), atomically.
func (r *AccountRepository) SetFirstPasswordHash(ctx context.Context, id uuid.UUID, hash string) (bool, error) {
	result, err := r.db.Pool.Exec(ctx, `UPDATE accounts SET password_hash = $2 WHERE id = $1 AND (password_hash IS NULL OR password_hash = '')`, id, hash)
	if err != nil {
		return false, fmt.Errorf("failed to set first password hash: %w", err)
	}
	return result.RowsAffected() == 1, nil
}

func (r *AccountRepository) SetCredentials(ctx context.Context, id uuid.UUID, username, email, passwordHash string) error {
	query := `UPDATE accounts SET username = $2, email = $3, password_hash = $4 WHERE id = $1`

	_, err := r.db.Pool.Exec(ctx, query, id, username, email, passwordHash)
	if err != nil {
		if mapped := accountUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to set account credentials: %w", err)
	}

	return nil
}

func (r *AccountRepository) UpdateUsername(ctx context.Context, id uuid.UUID, username string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE accounts SET username = $2 WHERE id = $1`, id, username)
	if err != nil {
		if mapped := accountUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to update account username: %w", err)
	}
	return nil
}

func (r *AccountRepository) EmailExists(ctx context.Context, email string) (bool, error) {
	var exists bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE LOWER(email) = LOWER($1))`, email).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check email: %w", err)
	}
	return exists, nil
}

func (r *AccountRepository) UsernameExists(ctx context.Context, username string) (bool, error) {
	var exists bool
	err := r.db.Pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE LOWER(username) = LOWER($1))`, username).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check username: %w", err)
	}
	return exists, nil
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
// millions of events would do it all in one statement; chunking keeps each
// statement bounded.
const deleteAccountEventChunk = 10000

// execer is satisfied by both pgx.Tx and *pgxpool.Pool: a statement run on the
// pool is its own short transaction.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// deleteEventChunk removes at most limit events of the given triggers in one
// statement and returns how many it removed.
func deleteEventChunk(ctx context.Context, q execer, triggerIDs []uuid.UUID, limit int) (int64, error) {
	tag, err := q.Exec(ctx, `
		DELETE FROM events e
		USING (
			SELECT trigger_id, time FROM events
			WHERE trigger_id = ANY($1)
			LIMIT $2
		) doomed
		WHERE e.trigger_id = doomed.trigger_id AND e.time = doomed.time`,
		triggerIDs, limit)
	if err != nil {
		return 0, fmt.Errorf("failed to delete events: %w", err)
	}
	return tag.RowsAffected(), nil
}

// deleteEventsInChunks removes the events of the given triggers in bounded
// statements inside tx. Used by tenant deletion; account purge runs
// deleteEventChunk one transaction per chunk instead.
func deleteEventsInChunks(ctx context.Context, tx pgx.Tx, triggerIDs []uuid.UUID) error {
	for len(triggerIDs) > 0 {
		n, err := deleteEventChunk(ctx, tx, triggerIDs, deleteAccountEventChunk)
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
	}
	return nil
}

func (r *AccountRepository) UpdateDisplayName(ctx context.Context, id uuid.UUID, name *string) error {
	_, err := r.db.Pool.Exec(ctx, `UPDATE accounts SET display_name = $2 WHERE id = $1`, id, name)
	if err != nil {
		return fmt.Errorf("failed to update account display name: %w", err)
	}
	return nil
}

func (r *AccountRepository) GetDisplayNames(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	names := make(map[uuid.UUID]string)
	if len(ids) == 0 {
		return names, nil
	}

	rows, err := r.db.Pool.Query(ctx,
		`SELECT id, display_name FROM accounts WHERE id = ANY($1) AND display_name IS NOT NULL`, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to query display names: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("failed to scan display name: %w", err)
		}
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating display names: %w", err)
	}
	return names, nil
}
