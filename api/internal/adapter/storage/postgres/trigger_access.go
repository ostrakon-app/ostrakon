package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	
	"github.com/lib/pq"

	"github.com/hoka/becounted/internal/core/domain"
)

// TriggerAccessRepository implements port.TriggerAccessRepository
type TriggerAccessRepository struct {
	db *DB
}

// NewTriggerAccessRepository creates a new trigger access repository
func NewTriggerAccessRepository(db *DB) *TriggerAccessRepository {
	return &TriggerAccessRepository{db: db}
}

// Grant creates or updates an access grant (upsert)
func (r *TriggerAccessRepository) Grant(ctx context.Context, access *domain.TriggerAccess) error {
	query := `
		INSERT INTO trigger_access (id, trigger_id, subject_type, subject_id, permissions, granted_by, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (trigger_id, subject_type, subject_id)
		DO UPDATE SET permissions = $5, granted_by = $6
	`

	_, err := r.db.Pool.Exec(ctx, query,
		access.ID,
		access.TriggerID,
		access.SubjectType,
		access.SubjectID,
		pq.Array(access.Permissions),
		access.GrantedBy,
		access.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to grant access: %w", err)
	}

	return nil
}

// Revoke removes an access grant
func (r *TriggerAccessRepository) Revoke(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) error {
	query := `DELETE FROM trigger_access WHERE trigger_id = $1 AND subject_type = $2 AND subject_id = $3`

	result, err := r.db.Pool.Exec(ctx, query, triggerID, subjectType, subjectID)
	if err != nil {
		return fmt.Errorf("failed to revoke access: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("access grant not found")
	}

	return nil
}

// RevokeByID removes an access grant by its ID
func (r *TriggerAccessRepository) RevokeByID(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM trigger_access WHERE id = $1`

	result, err := r.db.Pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to revoke access: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("access grant not found")
	}

	return nil
}

// GetByID returns an access grant by ID
func (r *TriggerAccessRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.TriggerAccess, error) {
	query := `
		SELECT id, trigger_id, subject_type, subject_id, permissions, granted_by, created_at
		FROM trigger_access
		WHERE id = $1
	`

	var access domain.TriggerAccess
	var permissions []string

	err := r.db.Pool.QueryRow(ctx, query, id).Scan(
		&access.ID,
		&access.TriggerID,
		&access.SubjectType,
		&access.SubjectID,
		&permissions,
		&access.GrantedBy,
		&access.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get access by ID: %w", err)
	}

	access.Permissions = permissions
	return &access, nil
}

// GetByTrigger returns all access grants for a trigger
func (r *TriggerAccessRepository) GetByTrigger(ctx context.Context, triggerID uuid.UUID) ([]*domain.TriggerAccess, error) {
	query := `
		SELECT id, trigger_id, subject_type, subject_id, permissions, granted_by, created_at
		FROM trigger_access
		WHERE trigger_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.Pool.Query(ctx, query, triggerID)
	if err != nil {
		return nil, fmt.Errorf("failed to get access by trigger: %w", err)
	}
	defer rows.Close()

	var accesses []*domain.TriggerAccess
	for rows.Next() {
		var access domain.TriggerAccess
		var permissions []string

		if err := rows.Scan(
			&access.ID,
			&access.TriggerID,
			&access.SubjectType,
			&access.SubjectID,
			&permissions,
			&access.GrantedBy,
			&access.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan access: %w", err)
		}

		access.Permissions = permissions
		accesses = append(accesses, &access)
	}

	return accesses, nil
}

// GetBySubject returns all access grants for a subject (account or API key)
func (r *TriggerAccessRepository) GetBySubject(ctx context.Context, subjectType string, subjectID uuid.UUID) ([]*domain.TriggerAccess, error) {
	query := `
		SELECT id, trigger_id, subject_type, subject_id, permissions, granted_by, created_at
		FROM trigger_access
		WHERE subject_type = $1 AND subject_id = $2
		ORDER BY created_at DESC
	`

	rows, err := r.db.Pool.Query(ctx, query, subjectType, subjectID)
	if err != nil {
		return nil, fmt.Errorf("failed to get access by subject: %w", err)
	}
	defer rows.Close()

	var accesses []*domain.TriggerAccess
	for rows.Next() {
		var access domain.TriggerAccess
		var permissions []string

		if err := rows.Scan(
			&access.ID,
			&access.TriggerID,
			&access.SubjectType,
			&access.SubjectID,
			&permissions,
			&access.GrantedBy,
			&access.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan access: %w", err)
		}

		access.Permissions = permissions
		accesses = append(accesses, &access)
	}

	return accesses, nil
}

// CheckPermission checks if a subject has a specific permission on a trigger
// Implements permission hierarchy: manage implies all, stats implies read
func (r *TriggerAccessRepository) CheckPermission(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID, permission string) (bool, error) {
	// Build list of acceptable permissions based on hierarchy
	// manage → stats, hit, read
	// stats → read
	acceptablePermissions := []string{permission}

	switch permission {
	case domain.PermissionRead:
		// read can be satisfied by: read, stats, manage
		acceptablePermissions = append(acceptablePermissions, domain.PermissionStats, domain.PermissionManage)
	case domain.PermissionStats:
		// stats can be satisfied by: stats, manage
		acceptablePermissions = append(acceptablePermissions, domain.PermissionManage)
	case domain.PermissionHit:
		// hit can be satisfied by: hit, manage
		acceptablePermissions = append(acceptablePermissions, domain.PermissionManage)
	}

	query := `
		SELECT EXISTS(
			SELECT 1 FROM trigger_access
			WHERE trigger_id = $1
			  AND subject_type = $2
			  AND subject_id = $3
			  AND permissions && $4
		)
	`

	var exists bool
	err := r.db.Pool.QueryRow(ctx, query, triggerID, subjectType, subjectID, acceptablePermissions).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("failed to check permission: %w", err)
	}

	return exists, nil
}

// GetAccess returns the access grant for a specific subject on a trigger (if any)
func (r *TriggerAccessRepository) GetAccess(ctx context.Context, triggerID uuid.UUID, subjectType string, subjectID uuid.UUID) (*domain.TriggerAccess, error) {
	query := `
		SELECT id, trigger_id, subject_type, subject_id, permissions, granted_by, created_at
		FROM trigger_access
		WHERE trigger_id = $1 AND subject_type = $2 AND subject_id = $3
	`

	var access domain.TriggerAccess
	var permissions []string

	err := r.db.Pool.QueryRow(ctx, query, triggerID, subjectType, subjectID).Scan(
		&access.ID,
		&access.TriggerID,
		&access.SubjectType,
		&access.SubjectID,
		&permissions,
		&access.GrantedBy,
		&access.CreatedAt,
	)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get access: %w", err)
	}

	access.Permissions = permissions
	return &access, nil
}
