package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/hoka/becounted/internal/core/domain"
)

const groupColumns = `id, name, color, icon, owner_type, owner_id, created_at, updated_at`

type GroupRepository struct {
	db *DB
}

func NewGroupRepository(db *DB) *GroupRepository {
	return &GroupRepository{db: db}
}

func scanGroup(row interface{ Scan(...any) error }) (*domain.Group, error) {
	var group domain.Group
	err := row.Scan(
		&group.ID, &group.Name, &group.Color, &group.Icon,
		&group.OwnerType, &group.OwnerID,
		&group.CreatedAt, &group.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &group, nil
}

func (r *GroupRepository) Create(ctx context.Context, group *domain.Group) error {
	query := `
		INSERT INTO groups (id, name, color, icon, owner_type, owner_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := r.db.Pool.Exec(ctx, query,
		group.ID,
		group.Name,
		group.Color,
		group.Icon,
		group.OwnerType,
		group.OwnerID,
		group.CreatedAt,
		group.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to create group: %w", err)
	}
	return nil
}

func (r *GroupRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.Group, error) {
	query := `SELECT ` + groupColumns + ` FROM groups WHERE id = $1`

	group, err := scanGroup(r.db.Pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get group: %w", err)
	}
	return group, nil
}

func (r *GroupRepository) GetByOwner(ctx context.Context, ownerType string, ownerID uuid.UUID) ([]*domain.Group, error) {
	query := `SELECT ` + groupColumns + ` FROM groups WHERE owner_type = $1 AND owner_id = $2 ORDER BY created_at DESC`

	rows, err := r.db.Pool.Query(ctx, query, ownerType, ownerID)
	if err != nil {
		return nil, fmt.Errorf("failed to query groups by owner: %w", err)
	}
	defer rows.Close()

	var groups []*domain.Group
	for rows.Next() {
		group, err := scanGroup(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan group: %w", err)
		}
		groups = append(groups, group)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating groups: %w", err)
	}

	return groups, nil
}

func (r *GroupRepository) GetByOwnerAndName(ctx context.Context, ownerType string, ownerID uuid.UUID, name string) (*domain.Group, error) {
	query := `SELECT ` + groupColumns + ` FROM groups WHERE owner_type = $1 AND owner_id = $2 AND name = $3`

	group, err := scanGroup(r.db.Pool.QueryRow(ctx, query, ownerType, ownerID, name))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get group by name: %w", err)
	}
	return group, nil
}

func (r *GroupRepository) Update(ctx context.Context, group *domain.Group) error {
	query := `UPDATE groups SET name = $1, color = $2, icon = $3, updated_at = $4 WHERE id = $5`

	result, err := r.db.Pool.Exec(ctx, query,
		group.Name,
		group.Color,
		group.Icon,
		group.UpdatedAt,
		group.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update group: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("group not found")
	}

	return nil
}

func (r *GroupRepository) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM groups WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to delete group: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("group not found")
	}

	return nil
}
