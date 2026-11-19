package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hokanosekai/becounted/api/internal/core/domain"
	"github.com/hokanosekai/becounted/api/internal/core/port"
)

type TenantInvitationRepository struct {
	db *DB
}

func NewTenantInvitationRepository(db *DB) *TenantInvitationRepository {
	return &TenantInvitationRepository{db: db}
}

const tenantInvitationColumns = `id, tenant_id, token, role, created_by, expires_at, used_by, used_at, created_at`

func scanTenantInvitation(row interface{ Scan(...any) error }) (*domain.TenantInvitation, error) {
	var inv domain.TenantInvitation
	err := row.Scan(
		&inv.ID,
		&inv.TenantID,
		&inv.Token,
		&inv.Role,
		&inv.CreatedBy,
		&inv.ExpiresAt,
		&inv.UsedBy,
		&inv.UsedAt,
		&inv.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &inv, nil
}

func (r *TenantInvitationRepository) Create(ctx context.Context, invitation *domain.TenantInvitation) error {
	query := `
		INSERT INTO tenant_invitations (id, tenant_id, token, role, created_by, expires_at, used_by, used_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		invitation.ID,
		invitation.TenantID,
		invitation.Token,
		invitation.Role,
		invitation.CreatedBy,
		invitation.ExpiresAt,
		invitation.UsedBy,
		invitation.UsedAt,
		invitation.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create tenant invitation: %w", err)
	}

	return nil
}

func (r *TenantInvitationRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantInvitation, error) {
	query := `SELECT ` + tenantInvitationColumns + ` FROM tenant_invitations WHERE id = $1`

	inv, err := scanTenantInvitation(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant invitation: %w", err)
	}

	return inv, nil
}

func (r *TenantInvitationRepository) GetByToken(ctx context.Context, token string) (*domain.TenantInvitation, error) {
	query := `SELECT ` + tenantInvitationColumns + ` FROM tenant_invitations WHERE token = $1`

	inv, err := scanTenantInvitation(r.db.Pool.QueryRow(ctx, query, token))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant invitation by token: %w", err)
	}

	return inv, nil
}

func (r *TenantInvitationRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantInvitation, error) {
	query := `SELECT ` + tenantInvitationColumns + ` FROM tenant_invitations WHERE tenant_id = $1 ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to query tenant invitations: %w", err)
	}
	defer rows.Close()

	var invitations []*domain.TenantInvitation
	for rows.Next() {
		inv, err := scanTenantInvitation(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant invitation: %w", err)
		}
		invitations = append(invitations, inv)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tenant invitations: %w", err)
	}

	return invitations, nil
}

// MarkUsed atomically claims an invitation: the single UPDATE only matches an unused,
// unexpired row, so of N concurrent callers exactly one succeeds.
func (r *TenantInvitationRepository) MarkUsed(ctx context.Context, id uuid.UUID, usedBy uuid.UUID) error {
	query := `UPDATE tenant_invitations SET used_by = $1, used_at = $2 WHERE id = $3 AND used_by IS NULL AND expires_at > $2`

	result, err := r.db.Pool.Exec(ctx, query, usedBy, time.Now(), id)
	if err != nil {
		return fmt.Errorf("failed to mark invitation as used: %w", err)
	}

	if result.RowsAffected() == 0 {
		return port.ErrInvitationUnavailable
	}

	return nil
}

func (r *TenantInvitationRepository) Delete(ctx context.Context, tenantID, id uuid.UUID) error {
	query := `DELETE FROM tenant_invitations WHERE id = $1 AND tenant_id = $2`

	if _, err := r.db.Pool.Exec(ctx, query, id, tenantID); err != nil {
		return fmt.Errorf("failed to delete tenant invitation: %w", err)
	}

	return nil
}

func (r *TenantInvitationRepository) DeleteExpired(ctx context.Context) (int64, error) {
	query := `DELETE FROM tenant_invitations WHERE expires_at < $1 AND used_by IS NULL`

	result, err := r.db.Pool.Exec(ctx, query, time.Now())
	if err != nil {
		return 0, fmt.Errorf("failed to delete expired invitations: %w", err)
	}

	return result.RowsAffected(), nil
}
