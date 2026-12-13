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

var _ port.AuthIdentityRepository = (*AuthIdentityRepository)(nil)

const authIdentityColumns = `id, account_id, provider, issuer, subject, email, created_at`

// identityUniqueViolation maps a unique violation on auth_identities to its port
// sentinel. It returns nil for anything else.
func identityUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" {
		return nil
	}
	switch pgErr.ConstraintName {
	case "auth_identities_provider_subject_key":
		return port.ErrIdentityTaken
	case "auth_identities_account_provider_key":
		return port.ErrProviderAlreadyLinked
	}
	return nil
}

// AuthIdentityRepository implements port.AuthIdentityRepository.
type AuthIdentityRepository struct {
	db *DB
}

// NewAuthIdentityRepository creates a new auth identity repository.
func NewAuthIdentityRepository(db *DB) *AuthIdentityRepository {
	return &AuthIdentityRepository{db: db}
}

func scanAuthIdentity(row interface{ Scan(...any) error }) (*domain.AuthIdentity, error) {
	var identity domain.AuthIdentity
	err := row.Scan(
		&identity.ID,
		&identity.AccountID,
		&identity.Provider,
		&identity.Issuer,
		&identity.Subject,
		&identity.Email,
		&identity.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &identity, nil
}

const insertAuthIdentity = `
	INSERT INTO auth_identities (id, account_id, provider, issuer, subject, email, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
`

func (r *AuthIdentityRepository) GetByProviderSubject(ctx context.Context, provider, subject string) (*domain.AuthIdentity, error) {
	row := r.db.Pool.QueryRow(ctx,
		`SELECT `+authIdentityColumns+` FROM auth_identities WHERE provider = $1 AND subject = $2`, provider, subject)
	identity, err := scanAuthIdentity(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get auth identity: %w", err)
	}
	return identity, nil
}

func (r *AuthIdentityRepository) ListByAccount(ctx context.Context, accountID uuid.UUID) ([]domain.AuthIdentity, error) {
	rows, err := r.db.Pool.Query(ctx,
		`SELECT `+authIdentityColumns+` FROM auth_identities WHERE account_id = $1 ORDER BY created_at, id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query auth identities: %w", err)
	}
	defer rows.Close()

	var identities []domain.AuthIdentity
	for rows.Next() {
		identity, err := scanAuthIdentity(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan auth identity: %w", err)
		}
		identities = append(identities, *identity)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating auth identities: %w", err)
	}
	return identities, nil
}

func (r *AuthIdentityRepository) Create(ctx context.Context, identity *domain.AuthIdentity) error {
	_, err := r.db.Pool.Exec(ctx, insertAuthIdentity,
		identity.ID, identity.AccountID, identity.Provider, identity.Issuer, identity.Subject, identity.Email, identity.CreatedAt)
	if err != nil {
		if mapped := identityUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to create auth identity: %w", err)
	}
	return nil
}

func (r *AuthIdentityRepository) CreateAccountWithIdentity(ctx context.Context, account *domain.Account, identity *domain.AuthIdentity) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin account creation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Same rule as a password registration: the first account of an empty
	// instance is its admin.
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

	_, err = tx.Exec(ctx, insertAuthIdentity,
		identity.ID, identity.AccountID, identity.Provider, identity.Issuer, identity.Subject, identity.Email, identity.CreatedAt)
	if err != nil {
		if mapped := identityUniqueViolation(err); mapped != nil {
			return mapped
		}
		return fmt.Errorf("failed to create auth identity: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit account creation: %w", err)
	}
	account.Plan = plan
	return nil
}

func (r *AuthIdentityRepository) DeleteGuarded(ctx context.Context, accountID uuid.UUID, provider string, usableProviders []string) error {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin identity delete: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The row lock serializes concurrent unlinks of the same account, so both
	// cannot count the other identity as the one that remains.
	var hasPassword bool
	err = tx.QueryRow(ctx, `SELECT password_hash IS NOT NULL FROM accounts WHERE id = $1 FOR UPDATE`, accountID).Scan(&hasPassword)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return port.ErrIdentityNotFound
		}
		return fmt.Errorf("failed to lock account: %w", err)
	}

	var linked bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM auth_identities WHERE account_id = $1 AND provider = $2)`, accountID, provider).Scan(&linked)
	if err != nil {
		return fmt.Errorf("failed to check auth identity: %w", err)
	}
	if !linked {
		return port.ErrIdentityNotFound
	}

	if !hasPassword {
		var others int
		err = tx.QueryRow(ctx,
			`SELECT count(*) FROM auth_identities WHERE account_id = $1 AND provider <> $2 AND provider = ANY($3)`,
			accountID, provider, usableProviders).Scan(&others)
		if err != nil {
			return fmt.Errorf("failed to count login methods: %w", err)
		}
		if others < 1 {
			return port.ErrLastLoginMethod
		}
	}

	if _, err := tx.Exec(ctx, `DELETE FROM auth_identities WHERE account_id = $1 AND provider = $2`, accountID, provider); err != nil {
		return fmt.Errorf("failed to delete auth identity: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit identity delete: %w", err)
	}
	return nil
}
