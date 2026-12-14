package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

// sessionColumns selects the inet column as text so it scans into a Go string,
// and maps a NULL family_id (legacy rows) to the zero UUID.
const sessionColumns = `id, account_id, COALESCE(family_id, '00000000-0000-0000-0000-000000000000'::uuid),
	refresh_token_hash, user_agent, COALESCE(host(ip), ''), created_at, last_seen_at, expires_at, revoked_at`

// sessionRevokedGrace keeps revoked sessions around briefly so a repeated
// revoke is idempotent and recent revocations stay inspectable.
const sessionRevokedGrace = "7 days"

// SessionRepository implements port.SessionRepository.
type SessionRepository struct {
	db *DB
}

// NewSessionRepository creates a new session repository.
func NewSessionRepository(db *DB) *SessionRepository {
	return &SessionRepository{db: db}
}

func scanSession(row interface{ Scan(...any) error }) (*domain.Session, error) {
	var session domain.Session
	err := row.Scan(
		&session.ID,
		&session.AccountID,
		&session.FamilyID,
		&session.RefreshTokenHash,
		&session.UserAgent,
		&session.IP,
		&session.CreatedAt,
		&session.LastSeenAt,
		&session.ExpiresAt,
		&session.RevokedAt,
	)
	if err != nil {
		return nil, err
	}
	return &session, nil
}

func (r *SessionRepository) Create(ctx context.Context, session *domain.Session) error {
	query := `
		INSERT INTO sessions (id, account_id, family_id, refresh_token_hash, user_agent, ip, created_at, last_seen_at, expires_at)
		VALUES ($1, $2, NULLIF($3::uuid, '00000000-0000-0000-0000-000000000000'::uuid), $4, $5, NULLIF($6::text, '')::inet, $7, $8, $9)
	`
	_, err := r.db.Pool.Exec(ctx, query,
		session.ID,
		session.AccountID,
		session.FamilyID,
		session.RefreshTokenHash,
		session.UserAgent,
		session.IP,
		session.CreatedAt,
		session.LastSeenAt,
		session.ExpiresAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create session: %w", err)
	}
	return nil
}

func (r *SessionRepository) GetByFamilyID(ctx context.Context, familyID uuid.UUID) (*domain.Session, error) {
	query := `SELECT ` + sessionColumns + ` FROM sessions WHERE family_id = $1 LIMIT 1`

	session, err := scanSession(r.db.Pool.QueryRow(ctx, query, familyID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get session by family: %w", err)
	}
	return session, nil
}

func (r *SessionRepository) ListActiveByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.Session, error) {
	query := `SELECT ` + sessionColumns + ` FROM sessions
		WHERE account_id = $1 AND revoked_at IS NULL AND expires_at > NOW()
		ORDER BY last_seen_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query active sessions: %w", err)
	}
	defer rows.Close()

	var sessions []*domain.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating sessions: %w", err)
	}
	return sessions, nil
}

func (r *SessionRepository) RotateRefreshToken(ctx context.Context, oldHash, newHash string, expiresAt, lastSeenAt time.Time) (bool, error) {
	// family_id is deliberately untouched: it identifies the login for the
	// whole token chain.
	query := `
		UPDATE sessions
		SET refresh_token_hash = $2, expires_at = $3, last_seen_at = $4
		WHERE refresh_token_hash = $1 AND revoked_at IS NULL
	`
	result, err := r.db.Pool.Exec(ctx, query, oldHash, newHash, expiresAt, lastSeenAt)
	if err != nil {
		return false, fmt.Errorf("failed to rotate session refresh token: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

// Revoke revokes the session and deletes its refresh token atomically. A
// concurrent refresh either sees the revoked session (and is rejected) or
// commits before this transaction, in which case the rotated token still
// belongs to the same family and is rejected by the family check.
func (r *SessionRepository) Revoke(ctx context.Context, id, accountID uuid.UUID) (*domain.Session, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to begin revoke transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// COALESCE keeps the first revocation timestamp and makes a repeated revoke
	// return the row, so a retry after a partial failure can still delete the
	// refresh token.
	query := `UPDATE sessions SET revoked_at = COALESCE(revoked_at, NOW())
		WHERE id = $1 AND account_id = $2
		RETURNING ` + sessionColumns

	session, err := scanSession(tx.QueryRow(ctx, query, id, accountID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to revoke session: %w", err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM refresh_tokens WHERE token_hash = $1`, session.RefreshTokenHash); err != nil {
		return nil, fmt.Errorf("failed to delete revoked session refresh token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("failed to commit revoke transaction: %w", err)
	}
	return session, nil
}

func (r *SessionRepository) RevokeByRefreshTokenHash(ctx context.Context, hash string) ([]uuid.UUID, error) {
	query := `UPDATE sessions SET revoked_at = NOW()
		WHERE refresh_token_hash = $1 AND revoked_at IS NULL
		RETURNING family_id`

	families, err := r.queryFamilyIDs(ctx, query, hash)
	if err != nil {
		return nil, fmt.Errorf("failed to revoke session by refresh token: %w", err)
	}
	return families, nil
}

func (r *SessionRepository) RevokeByFamilyID(ctx context.Context, familyID uuid.UUID) error {
	query := `UPDATE sessions SET revoked_at = NOW()
		WHERE family_id = $1 AND revoked_at IS NULL`

	if _, err := r.db.Pool.Exec(ctx, query, familyID); err != nil {
		return fmt.Errorf("failed to revoke session by family: %w", err)
	}
	return nil
}

func (r *SessionRepository) RevokeByAccountID(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	query := `UPDATE sessions SET revoked_at = NOW()
		WHERE account_id = $1 AND revoked_at IS NULL
		RETURNING family_id`

	families, err := r.queryFamilyIDs(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to revoke account sessions: %w", err)
	}
	return families, nil
}

// queryFamilyIDs runs a statement that RETURNs family_id and collects the ids.
func (r *SessionRepository) queryFamilyIDs(ctx context.Context, query string, args ...any) ([]uuid.UUID, error) {
	rows, err := r.db.Pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var families []uuid.UUID
	for rows.Next() {
		// family_id is nullable (legacy rows): a session without one has no
		// access token bound to it.
		var id *uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		if id != nil {
			families = append(families, *id)
		}
	}
	return families, rows.Err()
}

func (r *SessionRepository) DeleteExpired(ctx context.Context) (int64, error) {
	query := fmt.Sprintf(`
		DELETE FROM sessions
		WHERE expires_at < NOW()
		   OR (revoked_at IS NOT NULL AND revoked_at < NOW() - INTERVAL '%s')
	`, sessionRevokedGrace)

	result, err := r.db.Pool.Exec(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to delete expired sessions: %w", err)
	}
	return result.RowsAffected(), nil
}
