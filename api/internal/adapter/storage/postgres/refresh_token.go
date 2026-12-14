package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ostrakon-app/ostrakon/api/internal/core/domain"
)

type RefreshTokenRepository struct {
	db *DB
}

func NewRefreshTokenRepository(db *DB) *RefreshTokenRepository {
	return &RefreshTokenRepository{db: db}
}

func (r *RefreshTokenRepository) Create(ctx context.Context, token *domain.RefreshToken) error {
	query := `
		INSERT INTO refresh_tokens (id, account_id, token_hash, family_id, generation, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		token.ID,
		token.AccountID,
		token.TokenHash,
		token.FamilyID,
		token.Generation,
		token.ExpiresAt,
		token.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create refresh token: %w", err)
	}

	return nil
}

func (r *RefreshTokenRepository) GetByHash(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	query := `
		SELECT id, account_id, token_hash, family_id, generation,
		       expires_at, created_at, revoked_at, rotated_at
		FROM refresh_tokens
		WHERE token_hash = $1
	`

	var token domain.RefreshToken
	err := r.db.Pool.QueryRow(ctx, query, hash).Scan(
		&token.ID,
		&token.AccountID,
		&token.TokenHash,
		&token.FamilyID,
		&token.Generation,
		&token.ExpiresAt,
		&token.CreatedAt,
		&token.RevokedAt,
		&token.RotatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get refresh token: %w", err)
	}

	return &token, nil
}

func (r *RefreshTokenRepository) GetByFamilyGeneration(ctx context.Context, familyID uuid.UUID, generation int) (*domain.RefreshToken, error) {
	query := `
		SELECT id, account_id, token_hash, family_id, generation,
		       expires_at, created_at, revoked_at, rotated_at
		FROM refresh_tokens
		WHERE family_id = $1 AND generation = $2
		ORDER BY created_at DESC
		LIMIT 1
	`

	var token domain.RefreshToken
	err := r.db.Pool.QueryRow(ctx, query, familyID, generation).Scan(
		&token.ID,
		&token.AccountID,
		&token.TokenHash,
		&token.FamilyID,
		&token.Generation,
		&token.ExpiresAt,
		&token.CreatedAt,
		&token.RevokedAt,
		&token.RotatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get refresh token by family generation: %w", err)
	}

	return &token, nil
}

func (r *RefreshTokenRepository) DeleteByID(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM refresh_tokens WHERE id = $1`

	_, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete refresh token: %w", err)
	}

	return nil
}

func (r *RefreshTokenRepository) DeleteByAccountID(ctx context.Context, accountID uuid.UUID) ([]uuid.UUID, error) {
	query := `DELETE FROM refresh_tokens WHERE account_id = $1 RETURNING family_id`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to delete refresh tokens: %w", err)
	}
	defer rows.Close()

	seen := make(map[uuid.UUID]struct{})
	var families []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan deleted refresh token family: %w", err)
		}
		if _, ok := seen[id]; !ok {
			seen[id] = struct{}{}
			families = append(families, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to delete refresh tokens: %w", err)
	}

	return families, nil
}

func (r *RefreshTokenRepository) DeleteExpired(ctx context.Context) (int64, error) {
	query := `DELETE FROM refresh_tokens WHERE expires_at < NOW()`

	result, err := r.db.Pool.Exec(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to delete expired tokens: %w", err)
	}

	return result.RowsAffected(), nil
}

// Rotate marks a token rotated and stores its child in one transaction. The
// conditional UPDATE is the compare-and-set: of two concurrent refreshes of the
// same token only one matches the row, the other blocks on its lock, then sees
// rotated_at set and reports false once the winner has committed its child.
func (r *RefreshTokenRepository) Rotate(ctx context.Context, id uuid.UUID, child *domain.RefreshToken) (bool, error) {
	tx, err := r.db.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to begin rotation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	tag, err := tx.Exec(ctx,
		`UPDATE refresh_tokens SET rotated_at = NOW()
		 WHERE id = $1 AND rotated_at IS NULL AND revoked_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("failed to mark token as rotated: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO refresh_tokens (id, account_id, token_hash, family_id, generation, expires_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		child.ID, child.AccountID, child.TokenHash, child.FamilyID, child.Generation, child.ExpiresAt, child.CreatedAt)
	if err != nil {
		return false, fmt.Errorf("failed to store rotated refresh token: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("failed to commit rotation: %w", err)
	}
	return true, nil
}

// RevokeFamily revokes all tokens in a family (for reuse detection security)
func (r *RefreshTokenRepository) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	query := `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE family_id = $1 AND revoked_at IS NULL
	`

	_, err := r.db.Pool.Exec(ctx, query, familyID)
	if err != nil {
		return fmt.Errorf("failed to revoke token family: %w", err)
	}

	return nil
}

// DeleteOldRotated deletes rotated tokens older than 24 hours
// These are kept temporarily for reuse detection
func (r *RefreshTokenRepository) DeleteOldRotated(ctx context.Context) (int64, error) {
	query := `
		DELETE FROM refresh_tokens
		WHERE rotated_at IS NOT NULL
		AND rotated_at < NOW() - INTERVAL '24 hours'
	`

	result, err := r.db.Pool.Exec(ctx, query)
	if err != nil {
		return 0, fmt.Errorf("failed to delete old rotated tokens: %w", err)
	}

	return result.RowsAffected(), nil
}
