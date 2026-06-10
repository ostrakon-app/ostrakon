package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
)

type TenantMemberRepository struct {
	db *DB
}

func NewTenantMemberRepository(db *DB) *TenantMemberRepository {
	return &TenantMemberRepository{db: db}
}

const tenantMemberColumns = `id, tenant_id, account_id, role, invited_by, joined_at`

func scanTenantMember(row interface{ Scan(...any) error }) (*domain.TenantMember, error) {
	var member domain.TenantMember
	err := row.Scan(
		&member.ID,
		&member.TenantID,
		&member.AccountID,
		&member.Role,
		&member.InvitedBy,
		&member.JoinedAt,
	)
	if err != nil {
		return nil, err
	}
	return &member, nil
}

func (r *TenantMemberRepository) Create(ctx context.Context, member *domain.TenantMember) error {
	query := `
		INSERT INTO tenant_members (id, tenant_id, account_id, role, invited_by, joined_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`

	_, err := r.db.Pool.Exec(ctx, query,
		member.ID,
		member.TenantID,
		member.AccountID,
		member.Role,
		member.InvitedBy,
		member.JoinedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create tenant member: %w", err)
	}

	return nil
}

func (r *TenantMemberRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TenantMember, error) {
	query := `SELECT ` + tenantMemberColumns + ` FROM tenant_members WHERE id = $1`

	member, err := scanTenantMember(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get tenant member: %w", err)
	}

	return member, nil
}

func (r *TenantMemberRepository) GetByTenantID(ctx context.Context, tenantID uuid.UUID) ([]*domain.TenantMember, error) {
	query := `SELECT ` + tenantMemberColumns + ` FROM tenant_members WHERE tenant_id = $1 ORDER BY joined_at ASC`

	rows, err := r.db.Pool.Query(ctx, query, tenantID)
	if err != nil {
		return nil, fmt.Errorf("failed to query tenant members: %w", err)
	}
	defer rows.Close()

	var members []*domain.TenantMember
	for rows.Next() {
		member, err := scanTenantMember(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant member: %w", err)
		}
		members = append(members, member)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating tenant members: %w", err)
	}

	return members, nil
}

func (r *TenantMemberRepository) GetByAccountID(ctx context.Context, accountID uuid.UUID) ([]*domain.TenantMember, error) {
	query := `SELECT ` + tenantMemberColumns + ` FROM tenant_members WHERE account_id = $1 ORDER BY joined_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, accountID)
	if err != nil {
		return nil, fmt.Errorf("failed to query memberships: %w", err)
	}
	defer rows.Close()

	var members []*domain.TenantMember
	for rows.Next() {
		member, err := scanTenantMember(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan tenant member: %w", err)
		}
		members = append(members, member)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating memberships: %w", err)
	}

	return members, nil
}

func (r *TenantMemberRepository) GetMembership(ctx context.Context, tenantID, accountID uuid.UUID) (*domain.TenantMember, error) {
	query := `SELECT ` + tenantMemberColumns + ` FROM tenant_members WHERE tenant_id = $1 AND account_id = $2`

	member, err := scanTenantMember(r.db.Pool.QueryRow(ctx, query, tenantID, accountID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get membership: %w", err)
	}

	return member, nil
}

func (r *TenantMemberRepository) IsMember(ctx context.Context, tenantID, accountID uuid.UUID) (bool, error) {
	query := `SELECT EXISTS(SELECT 1 FROM tenant_members WHERE tenant_id = $1 AND account_id = $2)`

	var exists bool
	err := r.db.Pool.QueryRow(ctx, query, tenantID, accountID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check membership: %w", err)
	}

	return exists, nil
}

func (r *TenantMemberRepository) UpdateRole(ctx context.Context, id uuid.UUID, role domain.TenantRole) error {
	query := `UPDATE tenant_members SET role = $1 WHERE id = $2`

	result, err := r.db.Pool.Exec(ctx, query, role, id)
	if err != nil {
		return fmt.Errorf("failed to update member role: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("member not found")
	}

	return nil
}

func (r *TenantMemberRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM tenant_members WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete member: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("member not found")
	}

	return nil
}

func (r *TenantMemberRepository) DeleteByTenantAndAccount(ctx context.Context, tenantID, accountID uuid.UUID) error {
	query := `DELETE FROM tenant_members WHERE tenant_id = $1 AND account_id = $2`

	result, err := r.db.Pool.Exec(ctx, query, tenantID, accountID)
	if err != nil {
		return fmt.Errorf("failed to delete member: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("member not found")
	}

	return nil
}
